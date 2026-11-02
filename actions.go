package main

import (
	"context"
	"os"
	"time"

	"github.com/egoist/mygo"
)

// ---------------------------------------------------------------------------
// Actions (all called on the UI thread)
// ---------------------------------------------------------------------------

// selectDistro switches the active distro. With a download still running or
// paused it asks the user first (confirmDiscard modal), then performs the
// switch; a finished download (done/error/cancelled) is dropped silently.
func (a *App) selectDistro(i int) {
	if i < 0 || i >= len(distros) || i == a.uiSel.distroIdx {
		return
	}
	if a.activeDownload() != nil {
		a.confirmDiscard = true
		a.pendingAction = func() { a.doSelectDistro(i) }
		return
	}
	if a.currentDownload() != nil {
		a.clearDownload()
	}
	a.doSelectDistro(i)
}

func (a *App) doSelectDistro(i int) {
	prev := distros[a.uiSel.distroIdx]
	if a.uiSel.release != "" {
		a.selMem[prev.ID] = selMem{release: a.uiSel.release, arch: a.uiSel.arch}
	}
	a.uiSel.distroIdx = i
	a.uiSel.mirrorID = "official"
	if id := a.cfg.DefaultMirror[distros[i].ID]; id != "" && distros[i].hasMirror(id) {
		a.uiSel.mirrorID = id
	}
	a.uiSel.mirrorName = mirrorDisplayName(a.uiSel.mirrorID)
	if m, ok := a.selMem[distros[i].ID]; ok {
		// Restore the remembered selection; ensureSelections corrects it if
		// the release is no longer offered.
		a.uiSel.release, a.uiSel.releaseDisp = m.release, versionDisplay(m.release)
		a.uiSel.arch = m.arch
	} else {
		a.uiSel.arch = distros[i].Archs[0]
		a.uiSel.release, a.uiSel.releaseDisp = "", ""
	}
	a.uiSel.imageIdx = 0
	a.uiSel.lastRel, a.uiSel.lastArch = "", ""
	a.uiSel.pendingImageLoad = true
	a.resetLoads()
	a.loadReleases()
}

// selectMirror switches the mirror site of the current distro and reloads
// the release list from the new base URL. With a download in flight it asks
// first, like selectDistro.
func (a *App) selectMirror(siteID string) {
	d := distros[a.uiSel.distroIdx]
	if siteID == a.uiSel.mirrorID {
		return
	}
	if !d.hasMirror(siteID) {
		return // not offered for this distro
	}
	if a.activeDownload() != nil {
		a.confirmDiscard = true
		a.pendingAction = func() { a.doSelectMirror(siteID) }
		return
	}
	if a.currentDownload() != nil {
		a.clearDownload()
	}
	a.doSelectMirror(siteID)
}

func (a *App) doSelectMirror(siteID string) {
	a.uiSel.mirrorID = siteID
	a.uiSel.mirrorName = mirrorDisplayName(siteID)
	a.uiSel.release, a.uiSel.releaseDisp = "", ""
	a.uiSel.imageIdx = 0
	a.uiSel.lastRel, a.uiSel.lastArch = "", ""
	a.resetLoads()
	a.loadReleases()
}

// resetLoads clears the async-loaded lists and any running download state
// before starting a load with a different (distro, mirror) scope. Callers
// resolve an in-flight download first (confirm modal or a finished state),
// so no running goroutine is orphaned here.
func (a *App) resetLoads() {
	a.mu.Lock()
	a.loadToken++
	a.releases, a.releaseStatus, a.releaseErr = nil, StatusIdle, ""
	a.images, a.imageStatus, a.imageErr = nil, StatusIdle, ""
	a.dl, a.banner = nil, ""
	a.mu.Unlock()
}

// refreshLists is the manual "fetch again" action: it drops the current
// distro's cached lists so the next load bypasses the TTL and re-fetches
// releases and images from the network. With a download in flight it asks
// first.
func (a *App) refreshLists() {
	d := distros[a.uiSel.distroIdx]
	if a.activeDownload() != nil {
		a.confirmDiscard = true
		a.pendingAction = func() {
			fetchCacheInst.invalidateDistro(d.ID)
			a.resetLoads() // drop the stale image list while re-fetching
			a.loadReleases() // ensureSelections re-loads images once releases arrive
		}
		return
	}
	if a.currentDownload() != nil {
		a.clearDownload()
	}
	fetchCacheInst.invalidateDistro(d.ID)
	a.resetLoads() // drop the stale image list while re-fetching
	a.loadReleases() // ensureSelections re-loads images once releases arrive
}

// activeDownload returns the download that is still working (running or
// paused). Done/error/cancelled downloads have no goroutine to lose, and a
// verifying download already renamed its file into place, so neither
// deserves a confirm.
func (a *App) activeDownload() *Download {
	d := a.currentDownload()
	if d == nil {
		return nil
	}
	switch st := d.Status(); st {
	case DLRunning, DLPaused:
		return d
	}
	return nil
}

// discardDownload is the "switch and cancel" action of the confirm modal:
// it cancels the running download, drops it, and runs the deferred switch.
func (a *App) discardDownload() {
	a.cancelDownload()
	a.clearDownload()
	if a.pendingAction != nil {
		a.pendingAction()
		a.pendingAction = nil
	}
}

// currentBase returns the active base URL for the given distro (official
// Origin or the selected mirror root). "" means the selected mirror does
// not carry the distro, which the caller reports as an error.
func (a *App) currentBase(d *Distro) string {
	return d.mirrorRoot(a.uiSel.mirrorID)
}

func (a *App) loadReleases() {
	d := distros[a.uiSel.distroIdx]
	base := a.currentBase(d)
	a.mu.Lock()
	a.loadToken++
	tok := a.loadToken
	if base == "" {
		a.releaseStatus, a.releaseErr = StatusError, Tf("err.mirror.noIso", d.Name)
		a.banner = ""
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	// A fresh cache entry renders immediately, no network round-trip.
	if rels, ok := fetchCacheInst.getReleases(releaseCacheKey(d.ID, base)); ok {
		a.releases, a.releaseStatus = rels, StatusReady
		a.releaseErr, a.banner = "", ""
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	a.releaseStatus, a.releaseErr = StatusLoading, ""
	a.banner = Tf("banner.fetchingVersions", d.Name)
	a.mu.Unlock()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rels, err := d.Releases(ctx, d, base)
		a.mu.Lock()
		if tok != a.loadToken {
			a.mu.Unlock()
			return
		}
		if err != nil {
			a.releaseStatus, a.releaseErr = StatusError, err.Error()
		} else {
			a.releases, a.releaseStatus = rels, StatusReady
			fetchCacheInst.putReleases(releaseCacheKey(d.ID, base), rels)
		}
		a.banner = "" // the transient notice ends with the load, success or not
		a.mu.Unlock()
	})
}

// ensureSelections runs on the UI thread before the selectors are drawn:
// it initializes the release/arch selection once the async list arrives,
// and reports whether either was (re)initialized this frame. It never
// triggers an image load until the release list is ready, so the loader
// never runs with an empty release.
func (a *App) ensureSelections(releases []string, relStatus Status) bool {
	d := distros[a.uiSel.distroIdx]
	init := false
	if relStatus == StatusReady && len(releases) > 0 {
		if !containsString(releases, a.uiSel.release) {
			a.uiSel.release = releases[0]
			a.uiSel.releaseDisp = versionDisplay(a.uiSel.release)
			init = true
		}
	}
	if !containsString(d.Archs, a.uiSel.arch) {
		a.uiSel.arch = d.Archs[0]
		init = true
	}
	if relStatus != StatusReady || len(releases) == 0 {
		return false
	}
	return init
}

func (a *App) loadImages() {
	d := distros[a.uiSel.distroIdx]
	base, rel, arch := a.currentBase(d), a.uiSel.release, a.uiSel.arch
	a.mu.Lock()
	a.loadToken++
	tok := a.loadToken
	if base == "" {
		a.imageStatus, a.imageErr = StatusError, Tf("err.mirror.noIso", d.Name)
		a.banner = ""
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	// A fresh cache entry renders immediately, no network round-trip. The
	// Kind labels were rendered in whatever language was active at fetch
	// time, so the key includes the language to avoid stale labels after a
	// language switch.
	imgKey := imageCacheKey(d.ID, base, rel, arch, currentLang())
	if imgs, ok := fetchCacheInst.getImages(imgKey); ok {
		a.images, a.imageStatus = imgs, StatusReady
		a.imageErr, a.banner = "", ""
		a.mu.Unlock()
		a.svc.Invalidate()
		return
	}
	a.imageStatus, a.imageErr = StatusLoading, ""
	a.banner = Tf("banner.fetchingImages", d.Name, rel, arch)
	a.mu.Unlock()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		imgs, err := d.Images(ctx, d, base, rel, arch)
		a.mu.Lock()
		if tok != a.loadToken {
			a.mu.Unlock()
			return
		}
		if err != nil {
			a.imageStatus, a.imageErr = StatusError, err.Error()
		} else {
			a.images, a.imageStatus = imgs, StatusReady
			fetchCacheInst.putImages(imgKey, imgs)
		}
		a.mu.Unlock()
	})
}

func (a *App) chooseSaveDir() {
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    a.win,
		Title:     T("dl.chooseDirTitle"),
		Directory: true,
		Message:   T("dl.chooseDirMsg"),
	})
	if err == nil && len(dirs) > 0 {
		a.uiSel.saveDir = dirs[0]
	}
}

// ---------------------------------------------------------------------------
// Download
// ---------------------------------------------------------------------------

func (a *App) selectedImage() (Image, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.imageStatus != StatusReady || a.uiSel.imageIdx < 0 || a.uiSel.imageIdx >= len(a.images) {
		return Image{}, false
	}
	return a.images[a.uiSel.imageIdx], true
}

func (a *App) pauseDownload() {
	a.mu.Lock()
	d := a.dl
	a.mu.Unlock()
	if d != nil {
		d.Pause()
	}
}

func (a *App) resumeDownload() {
	a.mu.Lock()
	d := a.dl
	a.mu.Unlock()
	if d != nil {
		d.Resume()
	}
}

func (a *App) cancelDownload() {
	a.mu.Lock()
	d := a.dl
	a.mu.Unlock()
	if d != nil {
		d.Cancel()
	}
}

func (a *App) clearDownload() {
	a.mu.Lock()
	a.dl = nil
	a.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Resumable partial downloads (cache-dir sidecars)
// ---------------------------------------------------------------------------

// findResumable returns the resumable entry matching the current distro and
// image filename, or nil. UI-thread only.
func (a *App) findResumable(distroID, filename string) *resumeEntry {
	for i := range a.resumables {
		e := &a.resumables[i]
		if e.Meta.DistroID == distroID && e.Meta.Filename == filename {
			return e
		}
	}
	return nil
}

// removeResumable drops the entry identified by its sidecar path from the
// in-memory list. Called when the entry becomes an active download or is
// discarded by the stale-URL modal.
func (a *App) removeResumable(metaPath string) {
	out := a.resumables[:0]
	for _, e := range a.resumables {
		if e.MetaPath != metaPath {
			out = append(out, e)
		}
	}
	a.resumables = out
}

// startResumableDownload begins a download seeded from a sidecar: the new
// Download starts at sidecar.done and issues a Range request from that offset.
func (a *App) startResumableDownload(e *resumeEntry, img Image) {
	a.mu.Lock()
	if a.dl != nil {
		a.mu.Unlock()
		return
	}
	d := newDownload(img, a.uiSel.saveDir, a.svc, e.Meta.DistroID)
	d.threads = a.cfg.effectiveThreads()
	d.Done = e.Meta.Done
	d.Total = e.Meta.Total
	if d.SHA == "" {
		d.SHA = e.Meta.SHA256
	}
	a.removeResumable(e.MetaPath)
	a.dl = d
	a.banner = ""
	a.mu.Unlock()
	d.Start()
}

// considerResumable is called from the detail card when no download is
// active. It matches the selected image against the cache: a matching URL
// yields a one-shot hook that starts the resumed download; a changed URL arms
// the stale-source modal (once per entry per session).
func (a *App) considerResumable(distroID string, img Image) {
	e := a.findResumable(distroID, img.Name)
	if e == nil || a.keptStale[e.MetaPath] {
		return
	}
	if e.Meta.URL == img.URL {
		return // the detail card renders the resume affordance; the button calls startResumableDownload
	}
	if a.stalePrompt == nil {
		pct := 0
		if e.Meta.Total > 0 {
			pct = int(float64(e.Meta.Done) / float64(e.Meta.Total) * 100)
		}
		a.stalePrompt = &stalePromptState{entry: *e, newURL: img.URL, pct: pct}
		a.staleOpen = true
	}
}

// discardStaleEntry is the "discard and re-download" choice in the stale-URL
// modal: it deletes the old partial + sidecar so the user starts fresh.
func (a *App) discardStaleEntry() {
	if a.stalePrompt == nil {
		return
	}
	e := a.stalePrompt.entry
	os.Remove(e.PartPath)
	os.Remove(e.MetaPath)
	a.removeResumable(e.MetaPath)
	a.stalePrompt = nil
	a.staleOpen = false
}

// keepStaleEntry is the "keep old files" choice: the partial stays on disk
// but is parked (removed from the attachable list this session, and the
// sidecar's Kept flag is persisted so it never re-prompts after a restart).
func (a *App) keepStaleEntry() {
	if a.stalePrompt == nil {
		return
	}
	e := a.stalePrompt.entry
	if m, err := loadMeta(e.MetaPath); err == nil {
		m.Kept = true
		_ = saveMeta(m)
	}
	a.keptStale[e.MetaPath] = true
	a.removeResumable(e.MetaPath)
	a.stalePrompt = nil
	a.staleOpen = false
}

func (a *App) revealDownloaded() {
	a.mu.Lock()
	d := a.dl
	a.mu.Unlock()
	if d != nil && d.Status() == DLDone {
		mygo.Shell.ShowItemInFolder(d.Dest)
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
