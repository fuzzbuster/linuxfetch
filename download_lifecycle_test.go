package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A barrier at verification entry makes clearing deterministic. Cancel must
// join this run before clearing, and no final checkpoint may recreate cache.
type verificationBarrier struct {
	d       *Download
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *verificationBarrier) Invalidate() {
	if b.d != nil && b.d.Status() == DLVerifying {
		b.once.Do(func() {
			close(b.entered)
			<-b.release
		})
	}
}

func TestClearCacheJoinsVerification(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	b := &verificationBarrier{entered: make(chan struct{}), release: make(chan struct{})}
	d := newDownload(Image{Name: "x.iso", Size: 8}, t.TempDir(), b, "ubuntu")
	b.d = d
	writeCachePayload(t, d.storage, d.Part, []byte("abcdefgh"))
	if err := os.WriteFile(d.Dest, []byte("previous ISO"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{dl: d}
	d.Start()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		d.Cancel()
		t.Fatal("download did not enter verification")
	}
	cleared := make(chan struct{})
	go func() {
		a.doClearCache()
		close(cleared)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for d.Status() != DLCancelled {
		if time.Now().After(deadline) {
			close(b.release)
			t.Fatal("clear did not cancel verification")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-cleared:
		t.Fatal("cleared cache before verification exited")
	default:
	}
	close(b.release)
	select {
	case <-cleared:
	case <-time.After(5 * time.Second):
		t.Fatal("clear did not join verification")
	}
	if _, err := os.Stat(cacheDirOverride); !os.IsNotExist(err) {
		t.Fatal("checkpoint recreated cleared cache")
	}
	if got, err := os.ReadFile(d.Dest); err != nil || string(got) != "previous ISO" {
		t.Fatal("cancelled verification published over previous ISO")
	}
	if a.currentDownload() != nil {
		t.Fatal("clear left a retryable task attached to deleted data")
	}
}

// Start must install its cancellation handle before the goroutine runs; a
// rapid cancel then clear cannot leave an unjoined writer behind.
func TestImmediateCancelAndClear(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "x.iso", time.Time{}, bytes.NewReader([]byte("abcdefgh")))
	}))
	defer srv.Close()
	for range 20 {
		os.RemoveAll(cacheDirOverride)
		d := newDownload(Image{Name: "x.iso", URL: srv.URL, Size: 8}, t.TempDir(), noopServices{}, "ubuntu")
		d.Start()
		d.Cancel()
		if _, _, err := clearCache(); err != nil {
			t.Fatal(err)
		}
		d.mu.Lock()
		finished := d.done
		d.mu.Unlock()
		select {
		case <-finished:
		default:
			t.Fatal("cancel returned while its writer was active")
		}
		if _, err := os.Stat(cacheDirOverride); !os.IsNotExist(err) {
			t.Fatal("cancelled writer recreated cleared cache")
		}
	}
}

// Legacy single-file prefixes remain resumable even when new settings request
// chunking. A stale byte counter must not become the HTTP Range offset.
func TestLegacySingleResumeUsesDiskPrefix(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	data := make([]byte, 6<<20)
	for i := range data {
		data[i] = byte(i % 251)
	}
	var gets atomic.Int32
	var gotRange atomic.Value
	gotRange.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
			gotRange.Store(r.Header.Get("Range"))
		}
		http.ServeContent(w, r, "legacy.iso", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	m := resumeMeta{DistroID: "ubuntu", Filename: "legacy.iso", URL: srv.URL, Total: int64(len(data)), Done: 7}
	if err := saveMeta(&m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath("ubuntu", m.Filename), data[:1<<20], 0o644); err != nil {
		t.Fatal(err)
	}
	entries, _ := scanResumables()
	if len(entries) != 1 || entries[0].Problem != "" {
		t.Fatal("legacy single prefix was not resumable")
	}
	d := restoreDownload(entries[0], Image{Name: m.Filename, URL: m.URL}, t.TempDir(), noopServices{})
	d.threads = 8
	d.Start()
	waitDownload(t, d)
	if d.Status() != DLDone || gets.Load() != 1 || gotRange.Load() != "bytes=1048576-" {
		t.Fatalf("wrong legacy resume: status=%v gets=%d range=%q err=%s", d.Status(), gets.Load(), gotRange.Load(), d.Err())
	}
	if got, err := os.ReadFile(d.Dest); err != nil || !bytes.Equal(got, data) {
		t.Fatal("legacy resume produced wrong bytes")
	}
}

// Selecting a new resume folder updates the persisted record, not just the
// global save-directory label. A subsequent restart must honor that choice.
func TestResumeDestinationCanBeRelocated(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	a := buildUbuntuReady()
	img := a.images[0]
	d := newDownload(img, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, d.storage, d.Part, []byte("prefix"))
	staging, err := os.CreateTemp(filepath.Dir(d.Dest), ".linuxfetch-"+filepath.Base(d.storage.metaFile)+"-")
	if err != nil {
		t.Fatal(err)
	}
	staging.Close()
	d.storage.meta.Staging = staging.Name()
	if err := d.storage.save(); err != nil {
		t.Fatal(err)
	}
	a.resumables, _ = scanResumables()
	if got := a.saveDirForImage(img, nil); got != filepath.Dir(d.Dest) {
		t.Fatalf("UI did not show original resume folder: %s", got)
	}
	newDir := t.TempDir()
	a.setSaveDir(newDir)
	if _, err := os.Stat(staging.Name()); !os.IsNotExist(err) {
		t.Fatal("relocation lost track of staging in the old folder")
	}
	entries, err := scanResumables()
	if err != nil || len(entries) != 1 {
		t.Fatalf("relocated record missing: %v", err)
	}
	resumed := restoreDownload(entries[0], img, t.TempDir(), noopServices{})
	if resumed.Dest != filepath.Join(newDir, img.Name) {
		t.Fatalf("restart ignored relocated folder: %s", resumed.Dest)
	}
}

// A wrong Content-Range cannot be appended to an otherwise valid prefix.
func TestWrongRangeResponsePreservesPrefix(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes 0-7/8")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("abcdefgh"))
	}))
	defer srv.Close()
	d := newDownload(Image{Name: "x.iso", URL: srv.URL, Size: 8}, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, d.storage, d.Part, []byte("abc"))
	d.Start()
	waitDownload(t, d)
	if d.Status() != DLError {
		t.Fatal("shifted range response was accepted")
	}
	if got, err := os.ReadFile(d.Part); err != nil || string(got) != "abc" {
		t.Fatal("invalid range response corrupted cached prefix")
	}
}
