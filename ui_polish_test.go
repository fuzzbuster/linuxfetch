package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestToastLifecycle covers the lightweight "settings saved" toast:
// toastNow arms it with a 3s deadline, maybeClearToast keeps it alive before
// the deadline and drops it after.
func TestToastLifecycle(t *testing.T) {
	a := newApp()
	SetLang("zh")
	defer SetLang("zh")

	if got := a.snapshotToast(); got != "" {
		t.Fatalf("fresh toast = %q, want empty", got)
	}
	a.toastNow("settings.saved")
	if got := a.snapshotToast(); got != "设置已保存" {
		t.Fatalf("toastNow = %q, want %q", got, "设置已保存")
	}

	// Before deadline: still present.
	a.maybeClearToast()
	if got := a.snapshotToast(); got != "设置已保存" {
		t.Fatalf("maybeClearToast before deadline cleared it: %q", got)
	}

	// Force expiry by pushing the deadline into the past.
	a.mu.Lock()
	a.toastUntil = time.Now().Add(-time.Second)
	a.mu.Unlock()
	a.maybeClearToast()
	if got := a.snapshotToast(); got != "" {
		t.Fatalf("expired toast = %q, want empty", got)
	}

	// English render.
	SetLang("en")
	a.toastNow("settings.saved")
	if got := a.snapshotToast(); got != "Settings saved" {
		t.Fatalf("en toast = %q, want %q", got, "Settings saved")
	}
}

// TestDlConflictBanner ensures that when a download is already running, a
// second startBuiltinDownload surfaces a warning banner instead of silently
// returning or overwriting the running download.
func TestDlConflictBanner(t *testing.T) {
	SetLang("zh")
	defer SetLang("zh")
	a := buildUbuntuReady()

	// Plant a running download.
	a.mu.Lock()
	dl := newDownload(Image{
		Name: "ubuntu-24.04.2-desktop-amd64.iso",
		URL:  "https://example.com/a.iso",
		Size: 1000,
	}, a.uiSel.saveDir, noopServices{}, "ubuntu")
	dl.mu.Lock()
	dl.status = DLRunning
	dl.mu.Unlock()
	a.dl = dl
	a.mu.Unlock()

	before := a.dl

	a.startBuiltinDownload(Image{Name: "other.iso", URL: "https://example.com/b.iso"})

	if a.dl != before {
		t.Fatalf("startBuiltinDownload overwrote running download")
	}
	banner, kind := a.snapshotBanner()
	if banner != T("dl.conflict") {
		t.Fatalf("conflict banner = %q, want %q", banner, T("dl.conflict"))
	}
	if kind != "warning" {
		t.Fatalf("conflict banner kind = %q, want %q", kind, "warning")
	}
}

// TestShortcutHintsRendered offscreen-renders the main window and asserts the
// ⌘R / ⌘, hints are visible next to the refresh button and settings row.
func TestShortcutHintsRendered(t *testing.T) {
	a := buildUbuntuReady()
	ter := ui.NewTester(a.view, 1040, 720)
	ter.Frame()
	if !ter.HasText("⌘R") {
		t.Errorf("refresh button shortcut hint missing; texts=%v", ter.Texts())
	}
	if !ter.HasText("⌘,") {
		t.Errorf("settings row shortcut hint missing; texts=%v", ter.Texts())
	}
}

// TestShortReadyText asserts the status bar no longer shows the long network
// disclaimer; it now renders the short "就绪" / "Ready" label.
func TestShortReadyText(t *testing.T) {
	SetLang("zh")
	defer SetLang("zh")
	a := buildUbuntuReady()
	ter := ui.NewTester(a.view, 1040, 720)
	ter.Frame()
	if !ter.HasText("就绪") {
		t.Errorf("expected short ready label; texts=%v", ter.Texts())
	}
	for _, s := range ter.Texts() {
		if strings.Contains(s, "下载前请确认网络可访问") ||
			strings.Contains(s, "Data comes from official sources") {
			t.Errorf("long disclaimer leaked into status bar: %q", s)
		}
	}
}

// TestToastRenderedOnSettings arms the toast directly and renders the
// settings page; the slim success strip must carry the toast text.
func TestToastRenderedOnSettings(t *testing.T) {
	SetLang("zh")
	defer SetLang("zh")
	a := newApp()
	a.page = "settings"
	a.settings.sync()
	a.toastNow("settings.saved")

	ter := ui.NewTester(a.view, 1040, 720)
	ter.Frame()
	if !ter.HasText("设置已保存") {
		t.Errorf("settings page toast strip missing; texts=%v", ter.Texts())
	}
}

// TestConflictBannerRendered offscreen-renders the main window with a planted
// warning banner and asserts the conflict text is visible in the status bar.
func TestConflictBannerRendered(t *testing.T) {
	SetLang("zh")
	defer SetLang("zh")
	a := buildUbuntuReady()
	a.mu.Lock()
	a.banner = T("dl.conflict")
	a.bannerKind = "warning"
	a.mu.Unlock()

	ter := ui.NewTester(a.view, 1040, 720)
	ter.Frame()
	if !ter.HasText(T("dl.conflict")) {
		t.Errorf("conflict banner text missing; texts=%v", ter.Texts())
	}
}
