package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func waitDownload(t *testing.T, d *Download) {
	t.Helper()
	d.mu.Lock()
	done := d.done
	d.mu.Unlock()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		d.Cancel()
		t.Fatal("download did not finish")
	}
}

func writeCachePayload(t *testing.T, s *downloadStorage, path string, data []byte) {
	t.Helper()
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Regression: scanning ignored .part.N files, and changing thread count
// reinterpreted old segment bytes as different offsets, producing corrupt ISOs.
func TestRestoreSegmentsWithChangedConnections(t *testing.T) {
	data := make([]byte, 8<<20)
	for i := range data {
		data[i] = byte((i*31 + i/(1<<20)) % 251)
	}
	sum := sha256.Sum256(data)
	for _, threads := range []int{1, 4, 8} {
		t.Run(fmt.Sprint(threads), func(t *testing.T) {
			os.RemoveAll(cacheDirOverride)
			var mu sync.Mutex
			var ranges []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				ranges = append(ranges, r.Header.Get("Range"))
				mu.Unlock()
				http.ServeContent(w, r, "x.iso", time.Time{}, bytes.NewReader(data))
			}))
			defer srv.Close()
			img := Image{Name: "x.iso", URL: srv.URL, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
			originalDir := t.TempDir()
			d := newDownload(img, originalDir, noopServices{}, "ubuntu")
			d.storage.setSegments(img.Size, 2)
			d.storage.meta.Done = 7 // intentionally stale checkpoint
			for i, seg := range d.storage.meta.Segments {
				writeCachePayload(t, d.storage, d.chunkPath(i), data[seg.Start:seg.Start+(1<<20)])
			}
			entries, err := scanResumables()
			if err != nil || len(entries) != 1 || entries[0].Problem != "" {
				t.Fatalf("scan failed: %v, %+v", err, entries)
			}
			if entries[0].Meta.Done != 2<<20 {
				t.Fatalf("scan progress = %d, want bytes on disk", entries[0].Meta.Done)
			}
			restored := restoreDownload(entries[0], img, t.TempDir(), noopServices{})
			restored.threads = threads
			restored.Start()
			waitDownload(t, restored)
			if restored.Status() != DLDone {
				t.Fatalf("restore failed: %s", restored.Err())
			}
			if restored.Dest != filepath.Join(originalDir, img.Name) {
				t.Fatalf("resume changed destination: %s", restored.Dest)
			}
			got, err := os.ReadFile(restored.Dest)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("restored bytes differ: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(ranges) != 2 {
				t.Fatalf("want original two intervals, got %v", ranges)
			}
			want := map[string]bool{"bytes=1048576-4194303": true, "bytes=5242880-8388607": true}
			for _, r := range ranges {
				if !want[r] {
					t.Fatalf("wrong resume interval: %s", r)
				}
			}
			if v := restored.Verified(); v == nil || !*v {
				t.Fatal("restored checksum was not verified")
			}
		})
	}
}

// Regression: new downloads used the retained file's display name as cache
// identity and overwrote it; statistics also excluded retained entries.
func TestRetainedDownloadSurvivesSameName(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	img := Image{Name: "same.iso", URL: "https://old.invalid", Size: 100}
	old := newDownload(img, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, old.storage, old.Part, []byte("retain these bytes"))
	if err := old.storage.keep(); err != nil {
		t.Fatal(err)
	}
	fresh := newDownload(img, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, fresh.storage, fresh.Part, []byte("new bytes"))
	if old.Part == fresh.Part {
		t.Fatal("same filename reused the old cache identity")
	}
	if got, err := os.ReadFile(old.Part); err != nil || string(got) != "retain these bytes" {
		t.Fatalf("retained bytes were replaced: %q, %v", got, err)
	}
	entries, _ := scanResumables()
	if len(entries) != 1 || entries[0].MetaPath != fresh.storage.metaFile {
		t.Fatalf("unexpected resume offers: %+v", entries)
	}
	a := &App{}
	a.refreshCacheStats()
	if a.settings.cacheCount != 2 {
		t.Fatalf("clear confirmation hides retained record: %d", a.settings.cacheCount)
	}
	if _, count, err := clearCache(); err != nil || count != 2 {
		t.Fatalf("clear cache count=%d, err=%v", count, err)
	}
	if _, err := os.Stat(old.Part); !os.IsNotExist(err) {
		t.Fatal("clear did not remove retained bytes")
	}
}

// Regression: merging deleted earlier chunks before discovering a missing
// later chunk, and writing directly to the target destroyed the previous ISO.
func TestPublicationFailurePreservesSourcesAndTarget(t *testing.T) {
	for _, failure := range []string{"missing segment", "rename"} {
		t.Run(failure, func(t *testing.T) {
			os.RemoveAll(cacheDirOverride)
			d := newDownload(Image{Name: "x.iso", Size: 8}, t.TempDir(), noopServices{}, "ubuntu")
			if failure == "missing segment" {
				d.storage.meta.Segments = []downloadSegment{{Start: 0, End: 3}, {Start: 4, End: 7}}
				writeCachePayload(t, d.storage, d.chunkPath(0), []byte("abcd"))
				if err := os.WriteFile(d.Dest, []byte("previous ISO"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				writeCachePayload(t, d.storage, d.Part, []byte("abcdefgh"))
				if err := os.Mkdir(d.Dest, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(d.Dest, "old"), []byte("previous ISO"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			d.finalize()
			if d.Status() != DLError {
				t.Fatalf("publication must fail, got %v", d.Status())
			}
			path := d.Dest
			source := d.chunkPath(0)
			if failure == "rename" {
				path = filepath.Join(path, "old")
				source = d.Part
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "previous ISO" {
				t.Fatalf("previous target changed: %q, %v", got, err)
			}
			if _, err := os.Stat(source); err != nil {
				t.Fatalf("publication failure removed source: %v", err)
			}
			entries, _ := scanResumables()
			if len(entries) != 1 {
				t.Fatal("failed publication lost its resume record")
			}
		})
	}
}

// A checksum mismatch must never publish over a previously saved ISO.
func TestChecksumFailureKeepsPreviousISO(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	d := newDownload(Image{Name: "x.iso", Size: 3, SHA256: "wrong"}, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, d.storage, d.Part, []byte("bad"))
	if err := os.WriteFile(d.Dest, []byte("previous ISO"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.finalize()
	if d.Status() != DLError || d.Verified() == nil || *d.Verified() {
		t.Fatal("checksum mismatch was not reported")
	}
	if got, err := os.ReadFile(d.Dest); err != nil || string(got) != "previous ISO" {
		t.Fatalf("checksum mismatch replaced old ISO: %q, %v", got, err)
	}
	if _, err := os.Stat(d.Part); !os.IsNotExist(err) {
		t.Fatal("proven corrupt cache must be discarded for a fresh retry")
	}
}

// Complete caches go straight to publication, including segmented caches
// paused after their final byte; no HEAD or out-of-bounds Range is needed.
func TestCompleteCachePublishesOffline(t *testing.T) {
	for _, segmented := range []bool{false, true} {
		t.Run(fmt.Sprint(segmented), func(t *testing.T) {
			os.RemoveAll(cacheDirOverride)
			d := newDownload(Image{Name: "x.iso", URL: "http://127.0.0.1:1", Size: 8}, t.TempDir(), noopServices{}, "ubuntu")
			if segmented {
				d.storage.meta.Segments = []downloadSegment{{Start: 0, End: 3}, {Start: 4, End: 7}}
				writeCachePayload(t, d.storage, d.chunkPath(0), []byte("abcd"))
				writeCachePayload(t, d.storage, d.chunkPath(1), []byte("efgh"))
			} else {
				writeCachePayload(t, d.storage, d.Part, []byte("abcdefgh"))
			}
			d.Start()
			waitDownload(t, d)
			if d.Status() != DLDone {
				t.Fatalf("complete cache failed offline: %s", d.Err())
			}
			if got, err := os.ReadFile(d.Dest); err != nil || string(got) != "abcdefgh" {
				t.Fatalf("wrong published data: %q, %v", got, err)
			}
		})
	}
}

// Legacy chunks cannot reveal the original interval count after a file was
// lost. Keep them visible for a redownload decision, never guess the layout.
func TestLegacyChunksRequireRedownload(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	m := resumeMeta{DistroID: "ubuntu", Filename: "old.iso", URL: "https://same.invalid", Total: 8 << 20}
	if err := saveMeta(&m); err != nil {
		t.Fatal(err)
	}
	part := partPath(m.DistroID, m.Filename)
	if err := os.WriteFile(part+".0", []byte("unknown offset"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := scanResumables()
	if err != nil || len(entries) != 1 || entries[0].Problem == "" {
		t.Fatalf("legacy chunks not flagged: %v, %+v", err, entries)
	}
	a := &App{resumables: entries, keptStale: map[string]bool{}}
	a.considerResumable("ubuntu", Image{Name: m.Filename, URL: m.URL})
	if a.stalePrompt == nil {
		t.Fatal("same URL must still warn about unknown legacy layout")
	}
	a.discardStaleEntry()
	if _, err := os.Stat(part + ".0"); !os.IsNotExist(err) {
		t.Fatal("discard missed the legacy chunk")
	}
}

// Tracked staging files are cache data even though they reside beside the
// destination. Clearing them must leave unrelated files in that folder alone.
func TestClearCacheIncludesStaging(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	d := newDownload(Image{Name: "x.iso", Size: 3}, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, d.storage, d.Part, []byte("abc"))
	path, err := d.storage.stage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Dest, []byte("previous ISO"), 0o644); err != nil {
		t.Fatal(err)
	}
	metaSize, _ := payloadSize(d.storage.metaFile)
	n, count, err := cacheStats()
	if err != nil || count != 1 || n != metaSize+6 {
		t.Fatalf("stats exclude staging: bytes=%d, count=%d, err=%v", n, count, err)
	}
	if _, _, err := clearCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("staging file survived cache clearing")
	}
	if got, err := os.ReadFile(d.Dest); err != nil || string(got) != "previous ISO" {
		t.Fatal("clear touched the existing ISO")
	}
}

// Independent same-named downloads may coexist. The latest transfer must be
// offered first after restart, rather than a random cache-ID sort order.
func TestScanOffersMostRecentDownload(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	img := Image{Name: "same.iso", URL: "https://example.invalid", Size: 100}
	old := newDownload(img, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, old.storage, old.Part, []byte("old"))
	fresh := newDownload(img, t.TempDir(), noopServices{}, "ubuntu")
	writeCachePayload(t, fresh.storage, fresh.Part, []byte("new"))
	old.storage.meta.LastHeartbeat = time.Now().Add(-time.Hour)
	if err := writeMeta(old.storage.metaFile, &old.storage.meta); err != nil {
		t.Fatal(err)
	}
	entries, err := scanResumables()
	if err != nil || len(entries) != 2 || entries[0].MetaPath != fresh.storage.metaFile {
		t.Fatalf("latest download not offered first: %v, %+v", err, entries)
	}
}
