package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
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

// invalidator requests a UI repaint from any goroutine. ui.Services
// implements it; tests use a no-op.
type invalidator interface{ Invalidate() }

// Download downloads one ISO with pause/resume support and, when the
// source provides a SHA-256, verifies the file after completion. Partial
// data lives in the per-user cache dir (see resume.go), not the save dir,
// so a crash leaves no stray .part in the user's Downloads folder and the
// transfer can resume across app restarts.
type Download struct {
	mu       sync.Mutex
	svc      invalidator
	URL      string
	Name     string
	Dest     string // final file path (in saveDir)
	Part     string // partial file path (in cacheRoot/distro/)
	SHA      string // expected SHA-256 ("" = skip verification)
	distroID string
	threads  int // parallel Range connections (1 = single connection)

	Total    int64
	Done     int64
	Speed    float64 // bytes/second (smoothed)
	status   DLStatus
	errKey   string // i18n key of the failure message; args in errArgs
	errArgs  []any
	verified *bool

	cancel context.CancelFunc
	done   chan struct{} // closed when the current run() returns

	lastT     time.Time
	lastDone  int64
	lastPaint time.Time
}

func newDownload(img Image, saveDir string, svc invalidator, distroID string) *Download {
	name := img.Name
	if name == "" {
		name = filepath.Base(img.URL)
	}
	if distroID == "" {
		distroID = "misc"
	}
	return &Download{
		svc:      svc,
		URL:      img.URL,
		Name:     name,
		Dest:     filepath.Join(saveDir, name),
		Part:     partPath(distroID, name),
		SHA:      img.SHA256,
		Total:    img.Size,
		distroID: distroID,
		threads:  4,
	}
}

// removeCacheArtifacts deletes the partial file and its sidecar. Called on a
// successful finalize (the .part has been renamed into place, so only the
// sidecar lingers) and on a checksum mismatch (the partial is corrupt and a
// retry must start clean).
func (d *Download) removeCacheArtifacts() {
	os.Remove(d.Part)
	os.Remove(metaPath(d.distroID, d.Name))
}

func (d *Download) Status() DLStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}

// Err returns the localized failure message, rendered with the language
// active at call time so switching languages after a failure updates it.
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

func (d *Download) setStatus(s DLStatus) {
	d.mu.Lock()
	d.status = s
	d.mu.Unlock()
	d.svc.Invalidate()
}

// Start begins (or resumes) the transfer in a background goroutine.
func (d *Download) Start() {
	d.setStatus(DLRunning)
	go d.run()
}

// Pause stops the transfer and keeps the partial file. It waits for the
// running goroutine to exit, so a Resume right after never starts a second
// writer on the same .part file.
func (d *Download) Pause() {
	d.mu.Lock()
	if d.status != DLRunning {
		d.mu.Unlock()
		return
	}
	d.status = DLPaused
	cancel := d.cancel
	c := d.done
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if c != nil {
		<-c
	}
	d.svc.Invalidate()
}

// Resume continues a paused download from its partial file. It also
// restarts a failed one: when the partial file is still there the transfer
// resumes (range request), otherwise it starts over.
func (d *Download) Resume() {
	d.mu.Lock()
	switch d.status {
	case DLPaused, DLError:
	default:
		d.mu.Unlock()
		return
	}
	d.errKey, d.errArgs = "", nil
	if d.status == DLError {
		if _, err := os.Stat(d.Part); err != nil && d.Done > 0 {
			// Partial file is gone (renamed or removed): start over.
			d.Done, d.Total = 0, 0
		}
	}
	if d.status == DLPaused && d.Total > 0 && d.Done >= d.Total {
		// The transfer actually completed just before the pause: finish the
		// file instead of asking the server for a range past its end.
		d.status = DLVerifying
		d.mu.Unlock()
		d.svc.Invalidate()
		go d.finalize()
		return
	}
	d.status = DLRunning
	d.mu.Unlock()
	d.svc.Invalidate()
	go d.run()
}

// Cancel stops the download. Unlike v1, the partial file and sidecar are
// deliberately KEPT so the transfer can resume after an app restart; the
// settings page's "clear cache" button is the explicit discard path. It is a
// no-op once the file has been renamed into place (done/verifying).
func (d *Download) Cancel() {
	d.mu.Lock()
	if d.status == DLDone || d.status == DLVerifying || d.status == DLCancelled {
		d.mu.Unlock()
		return
	}
	d.status = DLCancelled
	cancel := d.cancel
	c := d.done
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if c != nil {
		<-c
	}
	d.svc.Invalidate()
}

// fail records a failure. The message is stored as an i18n key plus
// arguments and rendered on demand, so a language switch after the failure
// still shows the correct text.
func (d *Download) fail(key string, args ...any) {
	d.mu.Lock()
	d.status = DLError
	d.errKey = key
	d.errArgs = args
	d.mu.Unlock()
	d.svc.Invalidate()
}

func (d *Download) run() {
	ctx, cancel := context.WithCancel(context.Background())
	d.mu.Lock()
	d.cancel = cancel
	finished := make(chan struct{})
	d.done = finished
	running := d.status == DLRunning
	done, total := d.Done, d.Total
	d.mu.Unlock()
	defer func() {
		cancel()
		close(finished)
	}()
	if !running {
		return // paused or cancelled before this goroutine started
	}

	client := &http.Client{Timeout: 0}

	// Resolve the final URL and the total size on the first run.
	if total <= 0 && done == 0 {
		if n, err := headSize(ctx, client, d.URL); err == nil && n > 0 {
			d.mu.Lock()
			d.Total = n
			total = n
			d.mu.Unlock()
		}
	}

	// Sidecar: persist progress to disk every few seconds so a crash or
	// app close can resume on the next launch. The defer re-saves the latest
	// done on exit unless the transfer reached DLDone/DLVerifying (where
	// finalize already removed the artifacts).
	meta := &resumeMeta{
		URL: d.URL, Total: total, Done: done, SHA256: d.SHA,
		DistroID: d.distroID, Filename: d.Name,
		StartedAt: time.Now(), LastHeartbeat: time.Now(),
	}
	_ = saveMeta(meta)
	heartbeatDone := make(chan struct{})
	defer func() {
		close(heartbeatDone)
		if st := d.Status(); st == DLDone || st == DLVerifying {
			return // finalize cleaned up
		}
		d.mu.Lock()
		meta.Done = d.Done
		meta.Total = d.Total
		meta.LastHeartbeat = time.Now()
		d.mu.Unlock()
		_ = saveMeta(meta)
	}()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatDone:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				d.mu.Lock()
				meta.Done = d.Done
				meta.Total = d.Total
				meta.LastHeartbeat = time.Now()
				d.mu.Unlock()
				_ = saveMeta(meta)
			}
		}
	}()

	// Decide chunked vs single connection: chunk when the user asked for >1
	// thread, the size is known and worth splitting, and the server advertises
	// Range support. Otherwise fall through to the proven single connection.
	// Each .part.N chunk resumes from its own file size, so restart-after-crash
	// resume works without a sidecar chunk-offset array.
	if d.threads > 1 && total >= 5<<20 {
		if ok, err := serverSupportsRanges(ctx, client, d.URL); err == nil && ok {
			d.runChunked(ctx, client, total)
			return
		}
	}

	d.runSingle(ctx, client, done, total)
}

// finalize renames the completed partial file into place and verifies the
// SHA-256 when the source provides one. It runs on a background goroutine
// because verifying a multi-GB ISO takes a while.
func (d *Download) finalize() {
	// On Windows os.Rename fails when the target exists; a same-named file
	// is by definition a previous copy of this ISO, so replace it.
	os.Remove(d.Dest)
	if err := os.Rename(d.Part, d.Dest); err != nil {
		d.fail("dl.err.rename", err.Error())
		return
	}
	d.verifyFinal()
}

// verifyFinal runs the SHA-256 check (when configured) on the already-in-place
// d.Dest file: the single-part path has just renamed d.Part into it, and the
// chunked path has already merged the .part.N files into it. On success the
// cache artifacts are removed.
func (d *Download) verifyFinal() {
	d.mu.Lock()
	d.status = DLVerifying
	d.mu.Unlock()
	d.svc.Invalidate()

	if d.SHA == "" {
		d.mu.Lock()
		d.status = DLDone
		d.mu.Unlock()
		d.svc.Invalidate()
		d.removeCacheArtifacts()
		return
	}
	ok, verr := verifySHA256(d.Dest, d.SHA)
	if verr != nil {
		d.fail("dl.err.verify", verr.Error())
		return
	}
	if !ok {
		// Checksum mismatch: the renamed file is corrupt. Drop it, reset
		// counters so "retry" starts a clean download, and remove the sidecar
		// so a restart does not re-verify the same corrupt bytes.
		os.Remove(d.Dest)
		d.removeCacheArtifacts()
		d.mu.Lock()
		d.verified = &ok
		d.status = DLError
		d.errKey, d.errArgs = "dl.err.checksum", nil
		d.Done, d.Total = 0, 0
		d.mu.Unlock()
		d.svc.Invalidate()
		return
	}
	d.mu.Lock()
	d.verified = &ok
	d.status = DLDone
	d.mu.Unlock()
	d.svc.Invalidate()
	d.removeCacheArtifacts()
}

// advance updates downloaded bytes and the smoothed speed.
func (d *Download) advance(n int64) {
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
	// Throttle repaints to ~10 Hz. Guard lastPaint under the lock because the
	// chunked path calls advance from N parallel goroutines.
	paint := now
	repaint := paint.Sub(d.lastPaint) >= 100*time.Millisecond
	if repaint {
		d.lastPaint = paint
	}
	d.mu.Unlock()
	if repaint {
		d.svc.Invalidate()
	}
}

// probeClient/headSize/respStatus live in probe.go.

func verifySHA256(path, want string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	got := hex.EncodeToString(h.Sum(nil))
	return got == want, nil
}
