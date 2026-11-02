package main

import (
	"path/filepath"
	"strconv"
	"time"
)

// ---------------------------------------------------------------------------
// Download-mode dispatch. The primary "Download ISO" button routes here based
// on Config.DownloadMode: built-in engine, copy aria2c command to clipboard,
// or spawn aria2c as a background process. RPC mode is configured but not yet
// wired (see settings.ariaRpcComingSoon).
// ---------------------------------------------------------------------------

func (a *App) startDownload() {
	img, ok := a.selectedImage()
	if !ok {
		return
	}
	a.startDownloadForMode(img)
}

// startDownloadForMode dispatches the primary "download" button by the
// configured download mode. The built-in engine goes through the normal
// Download state machine; copy_cmd writes an aria2c command to the clipboard;
// aria2_spawn launches aria2c as a background process (extDl).
func (a *App) startDownloadForMode(img Image) {
	mode := a.cfg.effectiveDownloadMode()
	switch mode {
	case DlModeCopyCmd:
		a.copyAriaCommand(img)
	case DlModeAria2Spawn:
		a.spawnAria2cDownload(img)
	default:
		a.startBuiltinDownload(img)
	}
}

// startBuiltinDownload starts the built-in Range-chunked download. It is the
// same behavior the app had before the download-mode selector existed.
func (a *App) startBuiltinDownload(img Image) {
	a.mu.Lock()
	if a.dl != nil || a.extDl != nil {
		a.banner = T("dl.conflict")
		a.bannerKind = "warning"
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	d := newDownload(img, a.uiSel.saveDir, a.svc, distros[a.uiSel.distroIdx].ID)
	d.threads = a.cfg.effectiveThreads()
	a.dl = d
	a.banner = ""
	a.bannerKind = ""
	a.mu.Unlock()
	d.Start()
}

// copyAriaCommand composes an aria2c command line for img and puts it on
// the system clipboard, then shows a transient toast telling the user to
// run it in a terminal.
func (a *App) copyAriaCommand(img Image) {
	outPath := filepath.Join(a.uiSel.saveDir, img.Name)
	cmd := BuildAriaCmd(img.URL, outPath, a.cfg.effectiveThreads())
	a.svc.WriteClipboard(cmd)
	a.toast(T("dl.copiedToClipboard"))
}

// spawnAria2cDownload launches aria2c in the background to fetch img into
// the configured save directory. On success the process handle is stored in
// extDl so the detail card can show a one-line status; on failure the error
// is surfaced via a toast.
func (a *App) spawnAria2cDownload(img Image) {
	a.mu.Lock()
	if a.dl != nil || a.extDl != nil {
		a.banner = T("dl.conflict")
		a.bannerKind = "warning"
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	a.mu.Unlock()
	p, err := SpawnAria2c(img.URL, a.uiSel.saveDir, img.Name)
	if err != nil {
		a.toast(Tf("dl.ariaSpawnFailed", err.Error()))
		return
	}
	a.mu.Lock()
	a.extDl = p
	a.banner = ""
	a.bannerKind = ""
	a.mu.Unlock()
	a.toast(Tf("dl.ariaSpawned", strconv.Itoa(p.PID)))
}

// dismissExtDl hides the "external download running" status line. It does
// not kill the aria2c process; aria2c manages its own lifecycle.
func (a *App) dismissExtDl() {
	a.mu.Lock()
	a.extDl = nil
	a.mu.Unlock()
}

// toast shows a transient notice in the status bar for about 5 seconds,
// then clears it — but only if the banner still holds that exact text, so a
// later action that replaced the banner is not clobbered.
func (a *App) toast(text string) {
	a.mu.Lock()
	a.banner = text
	a.bannerKind = "" // default info/accent notice
	a.mu.Unlock()
	a.svc.Invalidate()
	go func() {
		time.Sleep(5 * time.Second)
		a.mu.Lock()
		if a.banner == text {
			a.banner = ""
			a.bannerKind = ""
		}
		a.mu.Unlock()
		a.svc.Invalidate()
	}()
}

// extDlSnapshot returns the current external aria2c process, or nil.
func (a *App) extDlSnapshot() *aria2cProc {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.extDl
}
