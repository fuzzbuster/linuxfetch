package main

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Status describes the state of an asynchronous load (release list or
// image list).
type Status int

const (
	StatusIdle Status = iota
	StatusLoading
	StatusReady
	StatusError
)

func (s Status) String() string {
	switch s {
	case StatusIdle:
		return "idle"
	case StatusLoading:
		return "loading"
	case StatusReady:
		return "ready"
	case StatusError:
		return "error"
	}
	return "unknown"
}

// App is the whole application state. Fields under mu are written by
// background goroutines (network fetches, the downloader) and read by the
// UI thread; the rest (grouped in uiSel) is touched only on the UI thread,
// so no lock is needed for it.
type App struct {
	mu  sync.Mutex
	svc ui.Services
	win *mygo.Window

	// uiSel is written and read only on the UI thread.
	uiSel struct {
		distroIdx   int
		mirrorID    string // authoritative mirror site id
		mirrorName  string // display name synced from mirrorID (localized)
		arch        string
		release     string
		releaseDisp string // display label of the selected version
		imageIdx    int
		saveDir     string
		lastRel     string // release already loaded into images
		lastArch    string // arch already loaded into images
		// pendingImageLoad forces an image reload once the release list
		// arrives, even when the (remembered) release is still offered —
		// e.g. right after doSelectDistro restored a per-distro memory.
		pendingImageLoad bool
		// bootLoaded fires the initial loadReleases() once mainView first
		// runs with a real Services handle; without it the fresh app sits on
		// an empty image list forever.
		bootLoaded bool
		// dlModeIdx is the on-screen index of the download-mode Segmented
		// (see dlModeOrder). It is kept in sync with cfg.DownloadMode on
		// every frame; changing it persists the new mode.
		dlModeIdx int
	}

	// Guarded by mu.
	loadToken     int // bumped on every new load; stale results discard
	releases      []string
	releaseStatus Status
	releaseErr    string
	images        []Image
	imageStatus   Status
	imageErr      string
	dl            *Download
	banner        string // transient notice shown in the status bar
	bannerKind    string // "" (info/accent) or "warning" (amber dot)
	// toastMsg/toastUntil drive the lightweight "settings saved" style
	// confirmations: they render in the status bar (or settings page top)
	// and auto-clear on the next frame after toastUntil.
	toastMsg   string
	toastUntil time.Time
	// extDl is a background aria2c process launched via the
	// "aria2_spawn" download mode. Unlike dl it is not wired into the
	// download state machine; the UI only shows a one-line status and a
	// dismiss button. nil = no external download running.
	extDl *aria2cProc

	distroList ui.ListState
	imgList    ui.ListState

	// UI navigation and settings (UI thread only).
	page     string // "main" or "settings"
	cfg      Config
	settings settingsState

	// Per-distro selection memory (UI thread only): switching away and back
	// restores the version/architecture the user last picked.
	selMem map[string]selMem

	// Confirm-before-switch state (UI thread only): when a download is in
	// flight, switching distro/mirror or refreshing asks first.
	confirmDiscard bool
	pendingAction  func()

	// aria2c external downloader probe result. Empty string means aria2c is
	// not installed; otherwise it is the first line of `aria2c --version`.
	// Populated once at startup in newApp; read-only on the UI thread.
	aria2cVersion string

	// Resumable partial downloads discovered in the cache dir at startup
	// (UI thread only). Entries whose recorded URL no longer matches the
	// live source are parked behind the stalePrompt modal.
	resumables []resumeEntry
	// keptStale records sidecar paths the user chose to keep after a URL
	// change (this session); the sidecar's on-disk Kept flag makes the
	// decision survive restarts.
	keptStale map[string]bool
	// stalePrompt, when non-nil, renders the "source URL changed" modal.
	stalePrompt *stalePromptState
	// staleOpen is the ui.Modal open flag; true while stalePrompt is armed.
	staleOpen bool
	// ariaMissingOpen arms the "aria2c not installed" modal shown when the
	// user picks an aria2c-backed mode while the binary is absent.
	ariaMissingOpen bool
}

// stalePromptState is the modal shown when a resumable's recorded URL no
// longer matches the URL the live source resolves for the same file.
type stalePromptState struct {
	entry  resumeEntry
	newURL string
	pct    int
}

type selMem struct {
	release string
	arch    string
}

func newApp() *App {
	a := &App{}
	a.page = "main"
	a.uiSel.saveDir = defaultDownloadDir()
	a.uiSel.mirrorID = "official"
	a.uiSel.mirrorName = mirrorDisplayName("official")
	a.selMem = make(map[string]selMem)
	a.keptStale = map[string]bool{}
	a.applyConfig(loadConfig())
	// Probe aria2c once at startup. This is a cheap filesystem lookup plus a
	// sub-second --version; failures (not installed, PATH blocked) just
	// leave aria2cVersion empty and the settings page shows install hints.
	if v, err := aria2cAvailable(); err == nil {
		a.aria2cVersion = v
	}
	// Discover partial downloads left in the cache dir by a previous run,
	// then drop any whose final ISO already exists in the save folder.
	a.resumables, _ = scanResumables()
	a.cleanupCompletedResumables()
	return a
}

// cleanupCompletedResumables drops resumables whose final ISO is already
// present in the save folder with the exact expected size (the user finished
// the download out-of-band, or a previous run renamed it into place without
// clearing the sidecar). Their .part and sidecar are removed.
func (a *App) cleanupCompletedResumables() {
	if len(a.resumables) == 0 {
		return
	}
	kept := a.resumables[:0]
	for _, e := range a.resumables {
		dest := filepath.Join(a.uiSel.saveDir, e.Meta.Filename)
		if st, err := os.Stat(dest); err == nil && e.Meta.Total > 0 && st.Size() == e.Meta.Total {
			os.Remove(e.PartPath)
			os.Remove(e.MetaPath)
			continue
		}
		kept = append(kept, e)
	}
	a.resumables = kept
}

// openSettings switches to the settings page.
func (a *App) openSettings() {
	a.page = "settings"
	a.settings.sync()
	a.refreshCacheStats()
}

// closeSettings returns to the main page. It persists any settings-page
// edits that are bound directly to the Config struct (e.g. the aria2c RPC
// fields), which other sections already save on change. It intentionally
// does NOT fire a "settings saved" toast: returning to the main page is not
// itself a settings action.
func (a *App) closeSettings() {
	_ = a.cfg.save()
	a.page = "main"
}

// toastNow shows a transient confirmation in the status bar for ~3 seconds.
// It is meant for lightweight "your change was persisted" feedback and
// deliberately does not clobber a longer-lived warning banner.
func (a *App) toastNow(msgKey string, args ...any) {
	a.mu.Lock()
	a.toastMsg = Tf(msgKey, args...)
	a.toastUntil = time.Now().Add(3 * time.Second)
	a.mu.Unlock()
	a.svc.Invalidate()
}

// saveSettings persists the config and, on success, fires the
// "settings saved" toast. Callers that already know they are inside a
// settings action use this instead of cfg.save() directly.
func (a *App) saveSettings() {
	if err := a.cfg.save(); err != nil {
		return
	}
	a.toastNow("settings.saved")
}

// maybeClearToast expires the toast on the UI thread when its deadline has
// passed. Called at the top of every frame so the toast does not need a
// background timer goroutine.
func (a *App) maybeClearToast() {
	a.mu.Lock()
	if a.toastMsg != "" && time.Now().After(a.toastUntil) {
		a.toastMsg = ""
	}
	a.mu.Unlock()
}

// snapshotToast returns the current toast message and its deadline. The
// caller decides whether to render it.
func (a *App) snapshotToast() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.toastMsg
}

// snapshotBanner returns the current persistent banner and its kind.
func (a *App) snapshotBanner() (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.banner, a.bannerKind
}

// mirrorDisplayName resolves the localized dropdown label for a site id.
func mirrorDisplayName(id string) string {
	if s, ok := mirrorSiteByID(id); ok {
		return s.displayName()
	}
	return ""
}

// syncMirrorName keeps the localized dropdown label in step with the
// authoritative mirrorID (e.g. after a language switch).
func (a *App) syncMirrorName() {
	d := distros[a.uiSel.distroIdx]
	if !d.hasMirror(a.uiSel.mirrorID) {
		a.uiSel.mirrorID = "official"
	}
	if n := mirrorDisplayName(a.uiSel.mirrorID); n != "" {
		a.uiSel.mirrorName = n
	}
}

// syncReleaseDisp keeps the displayed version label in step with the raw
// release value (e.g. "Tumbleweed（滚动版）" ↔ "Tumbleweed" after a language
// switch or selection change).
func (a *App) syncReleaseDisp() {
	if a.uiSel.release != "" {
		a.uiSel.releaseDisp = versionDisplay(a.uiSel.release)
	}
}

func defaultDownloadDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Downloads")
	}
	return "."
}

// snapshot returns stable copies of the guarded state for the view.
func (a *App) snapshot() (releases []string, relStatus Status, relErr string,
	images []Image, imgStatus Status, imgErr string, dl *Download, banner string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	releases = append([]string(nil), a.releases...)
	relStatus, relErr = a.releaseStatus, a.releaseErr
	images = append([]Image(nil), a.images...)
	imgStatus, imgErr = a.imageStatus, a.imageErr
	dl = a.dl
	banner = a.banner
	return
}

// async runs fn on a background goroutine and repaints the window when it
// returns. Panics inside fn are logged, not crashed.
func (a *App) async(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("linuxfetch: background panic: %v", r)
			}
			a.svc.Invalidate()
		}()
		fn()
	}()
}
