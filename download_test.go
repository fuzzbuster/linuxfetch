package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestDownloadEngine spins up a local HTTP server, downloads a file with
// the engine, pauses/resumes mid-way and checks the SHA-256 afterwards.
func TestDownloadEngine(t *testing.T) {
	// 64 MiB of random data, served slowly so the pause lands mid-download.
	data := make([]byte, 64<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	wantSHA := hex.EncodeToString(sum[:])

	var served atomic.Int64 // bytes actually served (for resume assertions)
	mux := http.NewServeMux()
	mux.HandleFunc("/linux.iso", func(w http.ResponseWriter, r *http.Request) {
		// HEAD returns headers only (like a real mirror) so the range-support
		// probe does not stream a 64 MiB body.
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			return
		}
		start := int64(0)
		if r.Header.Get("Range") != "" {
			var s int64
			fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &s)
			start = s
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", s, len(data)-1, len(data)))
			w.WriteHeader(http.StatusPartialContent)
		}
		served.Add(int64(len(data)) - start)
		const chunk = 256 << 10
		for i := start; i < int64(len(data)); i += chunk {
			end := i + chunk
			if end > int64(len(data)) {
				end = int64(len(data))
			}
			w.Write(data[i:end])
			time.Sleep(8 * time.Millisecond) // ~32 MiB/s
		}
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{
		Name: "linux.iso", URL: "http://" + ln.Addr().String() + "/linux.iso",
		Size: int64(len(data)), SHA256: wantSHA,
	}, dir, noopServices{}, "ubuntu")
	dl.Start()

	// Let it run a little, then pause.
	time.Sleep(400 * time.Millisecond)
	dl.Pause()
	if dl.Status() != DLPaused {
		t.Fatalf("status = %v, want paused", dl.Status())
	}
	pausedDone, _, _, _, _ := dl.progress()
	if pausedDone == 0 {
		t.Fatal("no progress before pause")
	}

	// Resume and wait for completion.
	dl.Resume()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		switch dl.Status() {
		case DLDone:
			goto done
		case DLError:
			t.Fatalf("download error: %s", dl.Err())
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("status = %v (err %q), want done", dl.Status(), dl.Err())
done:
	if v := dl.Verified(); v == nil || !*v {
		t.Fatalf("verified = %v, want true", v)
	}

	got, err := os.ReadFile(filepath.Join(dir, "linux.iso"))
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if len(got) != len(data) {
		t.Fatalf("file size %d != %d", len(got), len(data))
	}
	if _, err := os.Stat(filepath.Join(dir, "linux.iso.part")); !os.IsNotExist(err) {
		t.Fatal(".part file should be removed after completion")
	}
	// A resume must not have restarted from zero: served must stay < 2x size.
	if served.Load() >= 2*int64(len(data)) {
		t.Fatalf("served %d bytes, resume seems broken", served.Load())
	}
}

// TestDownloadChecksumMismatch verifies a wrong SHA-256 is reported as a
// DLError (not a contradictory DLDone), the corrupt final file is removed,
// and Done/Total are reset so "retry" starts a clean download.
func TestDownloadChecksumMismatch(t *testing.T) {
	data := []byte("hello linuxfetch")
	mux := http.NewServeMux()
	mux.HandleFunc("/x.iso", func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{
		Name: "x.iso", URL: "http://" + ln.Addr().String() + "/x.iso",
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}, dir, noopServices{}, "ubuntu")
	dl.Start()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if dl.Status() == DLError || dl.Status() == DLDone {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// regression: checksum mismatch must land in DLError, not DLDone.
	if dl.Status() != DLError {
		t.Fatalf("status = %v (err %q), want DLError on checksum mismatch", dl.Status(), dl.Err())
	}
	if v := dl.Verified(); v == nil || *v {
		t.Fatalf("verified = %v, want false on mismatch", v)
	}
	if dl.Err() == "" {
		t.Fatal("expected a localized checksum error message")
	}
	// The corrupt renamed file must be gone; no .part either.
	if _, err := os.Stat(filepath.Join(dir, "x.iso")); !os.IsNotExist(err) {
		t.Fatalf("corrupt x.iso should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "x.iso.part")); !os.IsNotExist(err) {
		t.Fatalf("x.iso.part should not linger, stat err = %v", err)
	}
	// Done/Total must be reset so a retry starts a clean GET.
	if done, total, _, _, _ := dl.progress(); done != 0 || total != 0 {
		t.Fatalf("after mismatch: done=%d total=%d, want 0/0 for clean retry", done, total)
	}
}

// TestDownloadPauseThenCancel ensures Cancel retains actual cache data.
func TestDownloadPauseThenCancel(t *testing.T) {
	data := make([]byte, 8<<20)
	mux := http.NewServeMux()
	mux.HandleFunc("/y.iso", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			return
		}
		const chunk = 256 << 10
		for i := 0; i < len(data); i += chunk {
			end := i + chunk
			if end > len(data) {
				end = len(data)
			}
			w.Write(data[i:end])
			time.Sleep(5 * time.Millisecond) // ~50 MiB/s, slow enough to cancel mid-flight
		}
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{Name: "y.iso", URL: "http://" + ln.Addr().String() + "/y.iso"}, dir, noopServices{}, "ubuntu")
	dl.Start()
	deadline := time.Now().Add(5 * time.Second)
	for {
		done, _, _, _, _ := dl.progress()
		if done > 0 {
			break
		}
		if time.Now().After(deadline) {
			dl.Cancel()
			t.Fatal("no payload received before pause")
		}
		time.Sleep(time.Millisecond)
	}
	dl.Pause()
	dl.Cancel()
	if dl.Status() != DLCancelled {
		t.Fatalf("status = %v, want cancelled after cancel", dl.Status())
	}
	if st, err := os.Stat(dl.Part); err != nil || st.Size() == 0 {
		t.Fatalf("cancel must retain the cache payload: %v", err)
	}
	if _, err := os.Stat(dl.storage.metaFile); err != nil {
		t.Fatalf("cancel must retain the checkpoint: %v", err)
	}
}

// TestDownloadRetryAfterError verifies a failed download can be retried:
// the first request errors (server-side), the retry completes the file.
// This is the regression test for the dead "retry" button on DLError.
func TestDownloadRetryAfterError(t *testing.T) {
	data := []byte("retry me, i dare you")
	var first atomic.Bool
	first.Store(true)
	mux := http.NewServeMux()
	mux.HandleFunc("/r.iso", func(w http.ResponseWriter, r *http.Request) {
		// The HEAD size probe must not consume the failure; only the GET
		// transfer does.
		if r.Method == http.MethodGet && first.CompareAndSwap(true, false) {
			http.Error(w, "flaky", http.StatusInternalServerError)
			return
		}
		w.Write(data)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{Name: "r.iso", URL: "http://" + ln.Addr().String() + "/r.iso"}, dir, noopServices{}, "ubuntu")
	dl.Start()

	// Wait for the first (failing) attempt to land in DLError.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if dl.Status() == DLError {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if dl.Status() != DLError {
		t.Fatalf("status = %v, want error after first attempt", dl.Status())
	}

	// Retry must complete the download.
	dl.Resume()
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		switch dl.Status() {
		case DLDone:
			goto done
		case DLError:
			t.Fatalf("retry failed: %s", dl.Err())
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("status = %v (err %q), want done after retry", dl.Status(), dl.Err())
done:
	got, err := os.ReadFile(filepath.Join(dir, "r.iso"))
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("file content %q != %q", got, data)
	}
}

type noopServices struct{}

func (noopServices) Invalidate() {}

// TestChunkedDownloadUsesRange verifies that a server advertising
// Accept-Ranges: bytes with a multi-MiB file triggers the N-way chunked
// path: several parallel Range GETs that cover the whole file, and a final
// merged file matching the original bytes.
func TestChunkedDownloadUsesRange(t *testing.T) {
	data := make([]byte, 8<<20) // 8 MiB, above the 5 MiB chunk threshold
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			return
		}
		rh := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, rh)
		mu.Unlock()
		if rh == "" {
			w.Write(data)
			return
		}
		var s, e int64
		fmt.Sscanf(rh, "bytes=%d-%d", &s, &e)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", s, e, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(data[s : e+1])
	}))
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{Name: "chunk.iso", URL: srv.URL + "/chunk.iso", Size: int64(len(data))},
		dir, noopServices{}, "ubuntu")
	dl.threads = 4
	dl.Start()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if dl.Status() == DLDone || dl.Status() == DLError {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if dl.Status() != DLDone {
		t.Fatalf("status = %v (err %q), want done", dl.Status(), dl.Err())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(ranges) < 2 {
		t.Fatalf("expected parallel Range GETs, got %d requests: %v", len(ranges), ranges)
	}
	for _, rg := range ranges {
		if rg == "" {
			t.Fatalf("chunked path should use Range on every GET, got empty: %v", ranges)
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, "chunk.iso"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("merged file content does not match")
	}
}

// TestSingleConnectionFallback verifies that a server which does NOT advertise
// Accept-Ranges falls back to a single GET (no parallel Range fan-out).
func TestSingleConnectionFallback(t *testing.T) {
	data := make([]byte, 8<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	var gets int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			// Deliberately omit Accept-Ranges.
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			return
		}
		atomic.AddInt32(&gets, 1)
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dl := newDownload(Image{Name: "single.iso", URL: srv.URL + "/single.iso", Size: int64(len(data))},
		dir, noopServices{}, "ubuntu")
	dl.threads = 4 // asks for chunks, but the server won't cooperate
	dl.Start()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if dl.Status() == DLDone || dl.Status() == DLError {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if dl.Status() != DLDone {
		t.Fatalf("status = %v (err %q), want done", dl.Status(), dl.Err())
	}
	if got := atomic.LoadInt32(&gets); got != 1 {
		t.Fatalf("expected 1 GET on fallback, got %d", got)
	}
	got, err := os.ReadFile(filepath.Join(dir, "single.iso"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("file content does not match")
	}
}
