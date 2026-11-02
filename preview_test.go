package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRenderPreviews renders the window off-screen with several app states
// and saves PNGs, verifying the view builds without panics. Every state is
// captured in the light and the dark appearance. The images are also useful
// as a visual preview of the UI.
func TestRenderPreviews(t *testing.T) {
	out := filepath.Join(os.TempDir(), "linuxfetch-previews")
	os.MkdirAll(out, 0o755)

	// State 1: fresh app, distro list only.
	a := newApp()
	shot(t, a, filepath.Join(out, "1-fresh.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-1-fresh.png"), 1040, 720, true)

	// State 2: Ubuntu with releases and images loaded, an image selected,
	// mirror set to 阿里云 (its dropdown value is displayed in the UI).
	a = buildUbuntuReady()
	shot(t, a, filepath.Join(out, "2-ubuntu-ready.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-2-ubuntu-ready.png"), 1040, 720, true)

	// State 3: download in progress.
	a.mu.Lock()
	dl := newDownload(Image{
		Name: "ubuntu-24.04.2-desktop-amd64.iso",
		URL:  "https://releases.ubuntu.com/24.04.2/ubuntu-24.04.2-desktop-amd64.iso",
		Size: 6_100_000_000, SHA256: "0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b",
	}, a.uiSel.saveDir, noopServices{}, "ubuntu")
	dl.mu.Lock()
	dl.Total = 6_100_000_000
	dl.Done = 2_400_000_000
	dl.Speed = 18_500_000
	dl.status = DLRunning
	dl.mu.Unlock()
	a.dl = dl
	a.mu.Unlock()
	shot(t, a, filepath.Join(out, "3-downloading.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-3-downloading.png"), 1040, 720, true)

	// State 4: download complete and verified.
	a.mu.Lock()
	dl.mu.Lock()
	dl.Done = dl.Total
	dl.status = DLDone
	ok := true
	dl.verified = &ok
	dl.mu.Unlock()
	a.mu.Unlock()
	shot(t, a, filepath.Join(out, "4-done.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-4-done.png"), 1040, 720, true)

	// State 5: settings page (language + default mirrors + site switches).
	a = newApp()
	a.page = "settings"
	a.settings.sync()
	shot(t, a, filepath.Join(out, "5-settings.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-5-settings.png"), 1040, 720, true)

	// State 6: download cancelled — the panel must offer "download again"
	// and "close", not a broken "retry".
	a = buildUbuntuReady()
	a.mu.Lock()
	dlc := newDownload(Image{
		Name: "ubuntu-24.04.2-desktop-amd64.iso",
		URL:  "https://releases.ubuntu.com/24.04.2/ubuntu-24.04.2-desktop-amd64.iso",
		Size: 6_100_000_000,
	}, a.uiSel.saveDir, noopServices{}, "ubuntu")
	dlc.mu.Lock()
	dlc.status = DLCancelled
	dlc.mu.Unlock()
	a.dl = dlc
	a.mu.Unlock()
	shot(t, a, filepath.Join(out, "6-cancelled.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-6-cancelled.png"), 1040, 720, true)

	// State 7: the confirm modal shown when switching distro/mirror while a
	// download is running.
	a = buildUbuntuReady()
	a.mu.Lock()
	dlr := newDownload(Image{
		Name: "ubuntu-24.04.2-desktop-amd64.iso",
		URL:  "https://releases.ubuntu.com/24.04.2/ubuntu-24.04.2-desktop-amd64.iso",
		Size: 6_100_000_000,
	}, a.uiSel.saveDir, noopServices{}, "ubuntu")
	dlr.mu.Lock()
	dlr.status = DLRunning
	dlr.mu.Unlock()
	a.dl = dlr
	a.mu.Unlock()
	a.confirmDiscard = true
	a.pendingAction = func() {}
	shot(t, a, filepath.Join(out, "7-confirm.png"), 1040, 720, false)
	shot(t, a, filepath.Join(out, "dark-7-confirm.png"), 1040, 720, true)

	t.Logf("previews written to %s", out)
}

// TestRenderMinSizes captures the main pane and the settings page at the
// smallest window size (920×640), so layout regressions at the minimum
// window are visible, not only at the default 1040×720.
func TestRenderMinSizes(t *testing.T) {
	out := filepath.Join(os.TempDir(), "linuxfetch-previews")
	os.MkdirAll(out, 0o755)

	a := buildUbuntuReady()
	shot(t, a, filepath.Join(out, "min-main.png"), 920, 640, false)

	a = newApp()
	a.page = "settings"
	a.settings.sync()
	shot(t, a, filepath.Join(out, "min-settings.png"), 920, 640, false)
}

// buildUbuntuReady returns the app in state 2: Ubuntu selected, releases
// and images loaded from the Aliyun mirror, first image selected.
func buildUbuntuReady() *App {
	a := newApp()
	a.uiSel.distroIdx = 0
	a.uiSel.mirrorID = "aliyun"
	a.uiSel.mirrorName = mirrorDisplayName("aliyun")
	a.uiSel.arch = "amd64"
	a.uiSel.release = "24.04.2"
	a.uiSel.lastRel, a.uiSel.lastArch = "24.04.2", "amd64"
	a.mu.Lock()
	a.releases = []string{"24.04.2", "25.10", "22.04.5"}
	a.releaseStatus = StatusReady
	a.images = []Image{
		{Name: "ubuntu-24.04.2-desktop-amd64.iso", URL: "https://mirrors.aliyun.com/ubuntu-releases/24.04.2/ubuntu-24.04.2-desktop-amd64.iso", Size: 6_100_000_000, SHA256: "0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b", Kind: "桌面版"},
		{Name: "ubuntu-24.04.2-live-server-amd64.iso", URL: "https://mirrors.aliyun.com/ubuntu-releases/24.04.2/ubuntu-24.04.2-live-server-amd64.iso", Size: 2_700_000_000, SHA256: "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b", Kind: "服务器（Live）"},
		{Name: "ubuntu-24.04.2-desktop-arm64.iso", URL: "https://mirrors.aliyun.com/ubuntu-releases/24.04.2/ubuntu-24.04.2-desktop-arm64.iso", Size: 5_900_000_000, SHA256: "abcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdef", Kind: "桌面版"},
	}
	a.imageStatus = StatusReady
	a.uiSel.imageIdx = 0
	a.mu.Unlock()
	return a
}

// shot renders the app at w×h and saves the PNG; dark selects the dark
// appearance.
func shot(t *testing.T, a *App, path string, w, h int, dark bool) {
	t.Helper()
	ter := ui.NewTester(a.view, w, h)
	if dark {
		ter.SetDark(true)
	}
	ter.Frame()
	img := ter.Image()
	if img == nil {
		t.Fatalf("tester returned no image for %s", path)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
