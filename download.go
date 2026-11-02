package main

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"time"
)

// DLStatus is the state of a download.
type DLStatus int

const (
	DLIdle DLStatus = iota
	DLRunning
	DLPaused
	DLDone
	DLVerifying
	DLError
	DLCancelled
)

func (s DLStatus) String() string {
	switch s {
	case DLIdle:
		return T("dl.status.waiting")
	case DLRunning:
		return T("dl.status.downloading")
	case DLPaused:
		return T("dl.status.paused")
	case DLDone:
		return T("dl.status.done")
	case DLVerifying:
		return T("dl.status.verifying")
	case DLError:
		return T("dl.status.failed")
	case DLCancelled:
		return T("dl.status.cancelled")
	}
	return ""
}

// invalidator requests a UI repaint from any goroutine.
type invalidator interface{ Invalidate() }

// Download transfers one ISO. Storage owns its identity, fixed layout,
// checkpoint, and publication; connection count only controls concurrency.
type Download struct {
	mu        sync.Mutex
	lifecycle sync.Mutex
	svc       invalidator
	URL       string
	Name      string
	Dest      string
	Part      string
	SHA       string
	distroID  string
	threads   int
	storage   *downloadStorage

	Total    int64
	Done     int64
	Speed    float64
	status   DLStatus
	errKey   string
	errArgs  []any
	verified *bool

	cancel context.CancelFunc
	done   chan struct{} // closed after all writes and checkpoint saves finish

	lastT          time.Time
	lastDone       int64
	lastPaint      time.Time
	lastCheckpoint time.Time
}

func newDownload(img Image, saveDir string, svc invalidator, distroID string) *Download {
	name := img.Name
	if name == "" {
		name = filepath.Base(img.URL)
	}
	if distroID == "" {
		distroID = "misc"
	}
	dest := filepath.Join(saveDir, name)
	store := newDownloadStorage(distroID, name, img.URL, img.SHA256, dest, img.Size)
	return &Download{
		svc: svc, URL: img.URL, Name: name, Dest: dest, Part: store.part,
		SHA: img.SHA256, Total: img.Size, distroID: distroID, threads: 4, storage: store,
	}
}

func restoreDownload(e resumeEntry, img Image, saveDir string, svc invalidator) *Download {
	d := newDownload(img, saveDir, svc, e.Meta.DistroID)
	d.storage = storageFromEntry(e)
	d.Part, d.Total = e.PartPath, e.Meta.Total
	if e.Meta.Destination != "" {
		d.Dest = e.Meta.Destination
	}
	if d.SHA == "" {
		d.SHA = e.Meta.SHA256
	}
	return d
}

func (d *Download) Status() DLStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}

// Err renders the failure in the language active at call time.
func (d *Download) Err() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.errKey == "" {
		return ""
	}
	return Tf(d.errKey, d.errArgs...)
}

func (d *Download) Verified() *bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.verified
}

func (d *Download) progress() (done, total int64, speed float64, status DLStatus, verified *bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Done, d.Total, d.Speed, d.status, d.verified
}

// launch installs cancellation and completion handles before starting a writer.
// A retry also joins the previous run's final checkpoint.
func (d *Download) launch(resume bool) {
	d.lifecycle.Lock()
	defer d.lifecycle.Unlock()
	d.mu.Lock()
	if (!resume && d.status != DLIdle) || (resume && d.status != DLPaused && d.status != DLError) {
		d.mu.Unlock()
		return
	}
	previous := d.done
	d.mu.Unlock()
	if previous != nil {
		<-previous
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	d.mu.Lock()
	d.cancel, d.done = cancel, finished
	d.status, d.errKey, d.errArgs, d.verified = DLRunning, "", nil, nil
	d.Speed, d.lastT, d.lastDone = 0, time.Now(), d.Done
	d.mu.Unlock()
	d.svc.Invalidate()
	go d.run(ctx, finished)
}

func (d *Download) Start()  { d.launch(false) }
func (d *Download) Resume() { d.launch(true) }

func (d *Download) stop(status DLStatus) {
	d.lifecycle.Lock()
	defer d.lifecycle.Unlock()
	d.mu.Lock()
	if status == DLPaused && d.status != DLRunning && d.status != DLVerifying {
		d.mu.Unlock()
		return
	}
	if d.status != DLDone {
		d.status = status
	}
	cancel, finished := d.cancel, d.done
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if finished != nil {
		<-finished
	}
	d.svc.Invalidate()
}

func (d *Download) Pause() { d.stop(DLPaused) }

// Cancel retains payloads and joins transfer, verification, and checkpointing.
func (d *Download) Cancel() { d.stop(DLCancelled) }

func (d *Download) fail(key string, args ...any) {
	d.mu.Lock()
	if d.status != DLPaused && d.status != DLCancelled {
		d.status, d.errKey, d.errArgs = DLError, key, args
	}
	d.mu.Unlock()
	d.svc.Invalidate()
}

func (d *Download) checkpointLocked() error {
	d.storage.meta.URL, d.storage.meta.SHA256 = d.URL, d.SHA
	d.storage.meta.Destination = d.Dest
	d.storage.meta.Done, d.storage.meta.Total = d.Done, d.Total
	d.lastCheckpoint = time.Now()
	return d.storage.save()
}

func (d *Download) run(ctx context.Context, finished chan struct{}) {
	defer func() {
		d.mu.Lock()
		var err error
		if d.status != DLDone {
			err = d.checkpointLocked()
		}
		d.mu.Unlock()
		if err != nil {
			d.fail("dl.err.cache", err.Error())
		}
		close(finished)
	}()
	if ctx.Err() != nil {
		return
	}
	done, err := d.storage.progress()
	if err != nil {
		d.fail("dl.cacheUnsafe")
		return
	}
	d.storage.meta.Version = 1
	if err := d.storage.removeStaging(); err != nil {
		d.fail("dl.err.cache", err.Error())
		return
	}
	d.storage.meta.Staging = ""
	client := &http.Client{}
	total := d.storage.meta.Total
	if total <= 0 {
		if n, err := headSize(ctx, client, d.URL); err == nil && n > 0 {
			total = n
		}
	}
	if ctx.Err() != nil {
		return
	}
	// An existing single file stays single; an existing layout stays fixed.
	if !d.storage.hasPayload() && len(d.storage.meta.Segments) == 0 && d.threads > 1 && total >= 5<<20 {
		if ok, err := serverSupportsRanges(ctx, client, d.URL); err == nil && ok {
			d.storage.setSegments(total, d.threads)
		}
	}
	d.mu.Lock()
	d.Done, d.Total = done, total
	err = d.checkpointLocked()
	d.mu.Unlock()
	if err != nil {
		d.fail("dl.err.cache", err.Error())
		return
	}
	if total > 0 && done == total {
		d.finalizeContext(ctx)
		return
	}
	if len(d.storage.meta.Segments) > 0 {
		d.runChunked(ctx, client)
		return
	}
	d.runSingle(ctx, client, done, total)
}

// advance records only bytes successfully written and throttles checkpointing
// and repaints. Chunk workers share the same lock.
func (d *Download) advance(n int64) error {
	d.mu.Lock()
	d.Done += n
	now := time.Now()
	el := now.Sub(d.lastT).Seconds()
	if el >= 0.5 {
		inst := float64(d.Done-d.lastDone) / el
		if d.Speed == 0 {
			d.Speed = inst
		} else {
			d.Speed = 0.7*d.Speed + 0.3*inst
		}
		d.lastT, d.lastDone = now, d.Done
	}
	var err error
	if now.Sub(d.lastCheckpoint) >= 5*time.Second {
		err = d.checkpointLocked()
	}
	repaint := now.Sub(d.lastPaint) >= 100*time.Millisecond
	if repaint {
		d.lastPaint = now
	}
	d.mu.Unlock()
	if repaint {
		d.svc.Invalidate()
	}
	return err
}
