package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRefreshClearsStaleLists guards the refresh path: while the release
// list re-fetches, the previous image list and any finished download must
// already be gone, so the stale images cannot be clicked and downloaded.
func TestRefreshClearsStaleLists(t *testing.T) {
	a := buildUbuntuReady()
	a.refreshLists()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.images != nil {
		t.Fatalf("refresh left stale images: %d", len(a.images))
	}
	if a.imageStatus != StatusIdle {
		t.Fatalf("refresh left imageStatus %v, want idle", a.imageStatus)
	}
	if a.dl != nil {
		t.Fatalf("refresh left download state behind")
	}
}

// TestFinalizeReplacesExisting covers the cross-platform rename: Windows
// os.Rename refuses to overwrite, so a pre-existing same-named file (a
// previous copy of the ISO) must be replaced instead of failing the download.
func TestFinalizeReplacesExisting(t *testing.T) {
	dir := t.TempDir()
	d := newDownload(Image{
		Name: "ubuntu-test.iso",
		URL:  "https://example.invalid/ubuntu-test.iso",
		Size: 1234,
	}, dir, noopServices{}, "ubuntu")
	// The engine normally creates this dir via saveMeta at run() start; the
	// test bypasses run() and writes the part directly, so make it here.
	if err := os.MkdirAll(filepath.Dir(d.Part), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Part, []byte("complete-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Dest, []byte("old-copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.finalize()
	if d.Status() != DLDone {
		t.Fatalf("status = %v, want done (err=%q)", d.Status(), d.Err())
	}
	got, err := os.ReadFile(d.Dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "complete-data" {
		t.Fatalf("dest = %q, want the new file to replace the old copy", got)
	}
	if _, err := os.Stat(d.Part); !os.IsNotExist(err) {
		t.Fatalf("partial file should be gone after finalize, stat err = %v", err)
	}
}

// TestForgetDefaultMirror guards settings cleanup: disabling or deleting a
// mirror site must drop it from every distro's default-mirror selection and
// reset the live selection so the app never points at an unselectable site.
func TestForgetDefaultMirror(t *testing.T) {
	a := newApp()
	a.cfg.DefaultMirror = map[string]string{"ubuntu": "aliyun", "debian": "tsinghua"}
	a.uiSel.distroIdx = 0
	a.uiSel.mirrorID = "aliyun"
	a.uiSel.mirrorName = mirrorDisplayName("aliyun")
	a.forgetDefaultMirror("aliyun")
	if _, ok := a.cfg.DefaultMirror["ubuntu"]; ok {
		t.Fatalf("ubuntu still defaults to the forgotten mirror")
	}
	if a.cfg.DefaultMirror["debian"] != "tsinghua" {
		t.Fatalf("unrelated default mirror was dropped")
	}
	if a.uiSel.mirrorID != "official" || a.uiSel.mirrorName != mirrorDisplayName("official") {
		t.Fatalf("live selection not reset to official: %q/%q", a.uiSel.mirrorID, a.uiSel.mirrorName)
	}
}
