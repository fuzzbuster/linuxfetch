package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain redirects the cache root to a temp dir for the whole test binary,
// so tests never touch the user's real ~/Library/Caches/LinuxFetch.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "linuxfetch-test-cache")
	if err != nil {
		panic(err)
	}
	cacheDirOverride = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func writeSidecar(t *testing.T, distroID, filename, url string, done, total int64, kept bool) {
	t.Helper()
	m := &resumeMeta{
		URL: url, Total: total, Done: done, SHA256: "abc",
		DistroID: distroID, Filename: filename,
		StartedAt: time.Now().Add(-3 * 24 * time.Hour), LastHeartbeat: time.Now().Add(-3 * 24 * time.Hour),
		Kept: kept,
	}
	if err := saveMeta(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath(distroID, filename), []byte("partial-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestScanResumables writes a sidecar + .part, then asserts scan picks it up;
// a Kept sidecar and an orphan sidecar (no .part) are skipped.
func TestScanResumables(t *testing.T) {
	root := cacheDirOverride
	os.RemoveAll(root)

	writeSidecar(t, "ubuntu", "ubuntu-24.04.iso", "https://old.example/ubuntu.iso", 100, 1000, false)
	writeSidecar(t, "debian", "debian.iso", "https://old.example/debian.iso", 50, 500, true) // kept → skipped
	// orphan sidecar with no .part
	_ = saveMeta(&resumeMeta{URL: "x", DistroID: "fedora", Filename: "orphan.iso", Total: 1, Done: 0})

	entries, err := scanResumables()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1 (kept + orphan skipped): %+v", len(entries), entries)
	}
	e := entries[0]
	if e.Meta.DistroID != "ubuntu" || e.Meta.Filename != "ubuntu-24.04.iso" {
		t.Errorf("unexpected entry: %+v", e.Meta)
	}
	if e.PartPath == "" || e.MetaPath == "" {
		t.Error("entry missing paths")
	}
}

// TestClearCache removes the whole root and reports freed bytes/count.
func TestClearCache(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	writeSidecar(t, "ubuntu", "a.iso", "https://x", 1, 10, false)
	writeSidecar(t, "debian", "b.iso", "https://x", 1, 10, false)

	bytes, count, err := clearCache()
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2 sidecars", count)
	}
	if bytes <= 0 {
		t.Errorf("bytes = %d, want > 0", bytes)
	}
	if _, err := os.Stat(cacheDirOverride); !os.IsNotExist(err) {
		t.Fatal("cache root should be removed")
	}
}

// TestCacheSizeEmpty returns 0 for a missing root.
func TestCacheSizeEmpty(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	n, err := cacheSize()
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("cacheSize = %d, want 0", n)
	}
}

// TestCleanupCompletedResumables drops entries whose final ISO already exists
// in the save folder with the exact expected size.
func TestCleanupCompletedResumables(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	saveDir := t.TempDir()
	// finished: saveDir has the full-size ISO
	writeSidecar(t, "ubuntu", "done.iso", "https://x", 1000, 1000, false)
	if err := os.WriteFile(filepath.Join(saveDir, "done.iso"), make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	// still in progress: saveDir has nothing
	writeSidecar(t, "ubuntu", "partial.iso", "https://x", 100, 1000, false)

	a := newApp()
	a.uiSel.saveDir = saveDir
	a.resumables = nil
	entries, _ := scanResumables()
	a.resumables = entries
	a.cleanupCompletedResumables()

	if len(a.resumables) != 1 {
		t.Fatalf("got %d resumables, want 1 (partial kept): %+v", len(a.resumables), a.resumables)
	}
	if a.resumables[0].Meta.Filename != "partial.iso" {
		t.Errorf("kept wrong entry: %s", a.resumables[0].Meta.Filename)
	}
	// done.iso sidecar + part should be gone
	if _, err := os.Stat(metaPath("ubuntu", "done.iso")); !os.IsNotExist(err) {
		t.Error("completed sidecar should be removed")
	}
}

// TestStaleKeepRemovesButKeepsFile arms the URL-changed modal, clicks "keep
// old file", and asserts the entry leaves the attachable list while the
// sidecar remains on disk (marked Kept so it never re-prompts).
func TestStaleKeepRemovesButKeepsFile(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	writeSidecar(t, "ubuntu", "ubuntu.iso", "https://old.example/ubuntu.iso", 400, 1000, false)

	a := newApp()
	a.resumables, _ = scanResumables()
	if len(a.resumables) != 1 {
		t.Fatalf("setup: want 1 resumable, got %d", len(a.resumables))
	}
	// The live image resolves to a DIFFERENT url for the same filename.
	img := Image{Name: "ubuntu.iso", URL: "https://new.example/ubuntu.iso", Size: 1000}
	a.considerResumable("ubuntu", img)

	if a.stalePrompt == nil {
		t.Fatal("stale modal should be armed when URLs differ")
	}
	if !a.staleOpen {
		t.Error("staleOpen should be true")
	}
	a.keepStaleEntry()

	if a.stalePrompt != nil || a.staleOpen {
		t.Error("modal should be dismissed after keep")
	}
	if len(a.resumables) != 0 {
		t.Errorf("entry should be removed from resumables, got %d", len(a.resumables))
	}
	// sidecar still on disk, now marked Kept
	m, err := loadMeta(metaPath("ubuntu", "ubuntu.iso"))
	if err != nil {
		t.Fatalf("sidecar should remain on disk: %v", err)
	}
	if !m.Kept {
		t.Error("sidecar should be marked Kept")
	}
	// and the part file remains too
	if _, err := os.Stat(partPath("ubuntu", "ubuntu.iso")); err != nil {
		t.Error("part file should remain after keep")
	}
}

// TestStaleDiscardRemovesFile arms the modal and clicks "discard": both the
// .part and sidecar are deleted.
func TestStaleDiscardRemovesFile(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	writeSidecar(t, "ubuntu", "ubuntu.iso", "https://old.example/ubuntu.iso", 400, 1000, false)

	a := newApp()
	a.resumables, _ = scanResumables()
	img := Image{Name: "ubuntu.iso", URL: "https://new.example/ubuntu.iso", Size: 1000}
	a.considerResumable("ubuntu", img)
	if a.stalePrompt == nil {
		t.Fatal("stale modal should be armed")
	}
	a.discardStaleEntry()

	if len(a.resumables) != 0 {
		t.Errorf("entry should be removed, got %d", len(a.resumables))
	}
	if _, err := os.Stat(partPath("ubuntu", "ubuntu.iso")); !os.IsNotExist(err) {
		t.Error("part file should be removed after discard")
	}
	if _, err := os.Stat(metaPath("ubuntu", "ubuntu.iso")); !os.IsNotExist(err) {
		t.Error("sidecar should be removed after discard")
	}
}

// TestMatchingURLDoesNotPrompt ensures a matching URL attaches silently (the
// detail card renders the resume button) instead of opening the modal.
func TestMatchingURLDoesNotPrompt(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	writeSidecar(t, "ubuntu", "ubuntu.iso", "https://same.example/ubuntu.iso", 400, 1000, false)

	a := newApp()
	a.resumables, _ = scanResumables()
	img := Image{Name: "ubuntu.iso", URL: "https://same.example/ubuntu.iso", Size: 1000}
	a.considerResumable("ubuntu", img)
	if a.stalePrompt != nil {
		t.Error("matching URL must not arm the stale modal")
	}
	if e := a.findResumable("ubuntu", "ubuntu.iso"); e == nil {
		t.Error("matching entry should stay in resumables for the resume button")
	}
}

// TestEffectiveThreads clamps the configured chunk count into 1–8 with a
// default of 4 when unset.
func TestEffectiveThreads(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 4}, {-3, 4}, {1, 1}, {4, 4}, {8, 8}, {12, 8},
	}
	for _, c := range cases {
		if got := (Config{Threads: c.in}).effectiveThreads(); got != c.want {
			t.Errorf("Threads=%d → %d, want %d", c.in, got, c.want)
		}
	}
}

// TestDoClearCacheWipesAndDetaches writes a sidecar, runs doClearCache (no
// active download), and asserts the cache root is gone and resumables empty.
func TestDoClearCacheWipesAndDetaches(t *testing.T) {
	os.RemoveAll(cacheDirOverride)
	writeSidecar(t, "ubuntu", "wipe.iso", "https://x", 10, 100, false)
	writeSidecar(t, "debian", "wipe2.iso", "https://x", 10, 100, false)

	a := newApp()
	a.resumables, _ = scanResumables()
	if len(a.resumables) != 2 {
		t.Fatalf("setup: want 2 resumables, got %d", len(a.resumables))
	}
	a.doClearCache()

	if len(a.resumables) != 0 {
		t.Errorf("resumables not cleared: %d", len(a.resumables))
	}
	if a.settings.cacheBytes != 0 {
		t.Errorf("cacheBytes = %d, want 0", a.settings.cacheBytes)
	}
	if _, err := os.Stat(cacheDirOverride); !os.IsNotExist(err) {
		t.Error("cache root should be removed by doClearCache")
	}
}
