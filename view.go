package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// view dispatches to the active page. MyGo calls it after every input event
// and after Services.Invalidate from a background goroutine, so the UI is a
// pure function of the app state.
func (a *App) view(c *ui.Context) {
	a.maybeClearToast()
	if a.page == "settings" {
		a.settingsView(c)
		return
	}
	a.mainView(c)
}

// mainView builds the downloader interface of the window on the main
// thread: distro sidebar, selectors, image list and download panel.
func (a *App) mainView(c *ui.Context) {
	a.svc = c.Services()
	t := c.Theme()

	rels, relStatus, relErr := a.snapshotReleases()
	imgs, imgStatus, imgErr, dl, banner, bannerKind := a.snapshotImages()
	toast := a.snapshotToast()
	d := distros[a.uiSel.distroIdx]

	// Keep localized labels in step with the authoritative values.
	a.syncMirrorName()
	a.syncReleaseDisp()

	// regression: first launch never auto-loaded releases. Kick off the
	// initial fetch once, now that a.svc is wired up.
	if !a.uiSel.bootLoaded && relStatus == StatusIdle && imgStatus == StatusIdle {
		a.uiSel.bootLoaded = true
		a.loadReleases()
	}

	// Initialize selections the moment async lists arrive (UI thread).
	if a.ensureSelections(rels, relStatus) || a.uiSel.pendingImageLoad {
		a.uiSel.pendingImageLoad = false
		a.uiSel.lastRel, a.uiSel.lastArch = a.uiSel.release, a.uiSel.arch
		a.loadImages()
	}
	if imgStatus == StatusReady && (a.uiSel.imageIdx < 0 || a.uiSel.imageIdx >= len(imgs)) {
		a.uiSel.imageIdx = 0
	}
	hasImage := imgStatus == StatusReady && len(imgs) > 0 && a.uiSel.imageIdx < len(imgs)

	ui.Column(c).Fill().Children(func() {

		// Window-level shortcuts (Cmd+R refresh, Cmd+, settings).
		c.OnShortcut(ui.Cmd, ui.KeyR, a.refreshLists)
		c.OnShortcut(ui.Cmd, ui.KeyComma, a.openSettings)

		// ------------------------------------------------------ accent strip
		ui.Row(c).FillWidth().Height(3).Background(t.Accent)

		// ------------------------------------------------------ header
		ui.Row(c).Height(58).PaddingX(20).Gap(12).AlignItems(ui.Center).Children(func() {
			appMark(c, t)
			ui.Text(c, "LinuxFetch").FontSize(20).Bold()
			ui.Text(c, T("app.tagline")).FontSize(13).TextColor(t.TextMuted)
		})

		// ------------------------------------------------------ body
		ui.Row(c).Grow(1).Children(func() {

			// --------------------------------------------- sidebar
			ui.Column(c).Width(268).FillHeight().Background(t.Surface).Children(func() {
				ui.Text(c, T("sidebar.distros")).FontSize(11).Bold().TextColor(t.TextMuted).PaddingX(14).PaddingY(12)
				// Rows are 44px so all ten distros plus the settings entry fit
				// the minimum window height (640) without clipping the last
				// entries or crowding the status bar.
				ui.List(c, &a.distroList, len(distros), func(i int) {
					dd := distros[i]
					sel := i == a.uiSel.distroIdx
					bg := t.Background
					row := ui.Row(c).Height(44).PaddingX(14).Gap(10).AlignItems(ui.Center)
					if sel {
						bg = t.Selection
					} else if row.Hovered() {
						bg = t.SurfaceHover
					}
					row.Background(bg).Children(func() {
						if sel {
							ui.Column(c).Width(3).Height(24).Background(t.Accent).Radius(2)
						}
						distroChip(c, dd, 24)
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							ui.Text(c, dd.Name).FontSize(13).Bold()
							ui.Text(c, distroTagline(dd)).FontSize(11).TextColor(t.TextMuted)
						})
					})
					if row.Clicked() {
						a.selectDistro(i)
					}
				}).Grow(1)

				ui.Divider(c)
				settingsRow := ui.Row(c).Height(44).PaddingX(14).Gap(10).AlignItems(ui.Center)
				if settingsRow.Hovered() {
					settingsRow.Background(t.SurfaceHover)
				}
				settingsRow.Children(func() {
					ui.Text(c, "⚙ ").FontSize(14).TextColor(t.TextMuted)
					ui.Text(c, T("sidebar.settings")).FontSize(13).TextColor(t.TextMuted)
					ui.Row(c).Grow(1)
					ui.Text(c, "⌘,").FontSize(11).TextColor(t.TextMuted)
				})
				if settingsRow.Clicked() {
					a.openSettings()
				}
			})

			// --------------------------------------------- main pane
			// Fill() pins the pane to the top: mygo centers a Grow(1) scroll
			// container's content vertically when it is shorter than the
			// viewport, which floated the panel mid-window while lists were
			// loading (fresh state) and added a baseline offset in the ready
			// state. The 38px top padding puts the first pane row on the same
			// line as the first sidebar row.
			ui.Scroll(c).Grow(1).Fill().Children(func() {
				ui.Column(c).Padding(38, 20, 20, 20).Gap(12).FillWidth().Children(func() {

					a.distroHeader(c, d)
					a.selectors(c, rels, relStatus, relErr)
					a.imageSection(c, imgs, imgStatus, imgErr)
					if hasImage {
						a.detailAndDownload(c, imgs[a.uiSel.imageIdx], dl)
					}

				})
			})
		})

		// ------------------------------------------------------ status bar
		ui.Row(c).Height(30).PaddingX(20).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			dot := t.TextMuted
			switch {
			case bannerKind == "warning" && banner != "":
				dot = t.Warning
			case banner != "" || a.downloading():
				dot = t.Accent
			case relStatus == StatusError || imgStatus == StatusError:
				dot = t.Danger
			}
			ui.Text(c, "●").FontSize(9).TextColor(dot)
			line := a.statusLine(relStatus, relErr, imgStatus, imgErr, banner, dl)
			if toast != "" {
				line = toast
			}
			ui.Text(c, line).
				FontSize(11).TextColor(t.TextMuted).Grow(1)
			right, rightColor := a.statusRight(d, t, dl)
			if right != "" {
				ui.Text(c, right).FontSize(11).TextColor(rightColor)
			}
		})

		// Switching distro/mirror or refreshing while a download runs asks
		// first; the modal lives at the window root, not inside the scroll.
		if a.confirmDiscard {
			a.confirmSwitch(c)
		}
		// A resumable whose source URL changed since it was started asks the
		// user whether to discard the old partial or keep it parked.
		if a.stalePrompt != nil {
			a.staleSwitch(c)
		}
	})
}

// staleSwitch renders the modal shown when a cache partial's recorded URL no
// longer matches the live source for the same file.
func (a *App) staleSwitch(c *ui.Context) {
	t := c.Theme()
	sp := a.stalePrompt
	ui.Modal(c, &a.staleOpen, func() {
		ui.Column(c).Padding(18).Gap(12).Width(440).Children(func() {
			ui.Text(c, T("stale.title")).FontSize(15).Bold()
			message := Tf("stale.message", sp.pct)
			if sp.entry.Problem != "" {
				message = T(sp.entry.Problem)
			}
			ui.Text(c, message).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, Tf("stale.oldUrl", truncateURL(sp.entry.Meta.URL, 60))).
				Font("monospace").FontSize(11).TextColor(t.TextMuted).MaxLines(2).Ellipsis("…")
			ui.Text(c, Tf("stale.newUrl", truncateURL(sp.newURL, 60))).
				Font("monospace").FontSize(11).TextColor(t.TextMuted).MaxLines(2).Ellipsis("…")
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.Button(c.Key("stale-keep"), T("stale.keep")).Clicked() {
					a.keepStaleEntry()
				}
				if ui.PrimaryButton(c.Key("stale-discard"), T("stale.discard")).Clicked() {
					a.discardStaleEntry()
				}
			})
		})
	})
}

func truncateURL(u string, n int) string {
	if len(u) <= n {
		return u
	}
	return u[:n] + "…"
}

// confirmSwitch renders the modal that asks whether to discard the running
// download before the deferred switch runs.
func (a *App) confirmSwitch(c *ui.Context) {
	t := c.Theme()
	name := ""
	if dl := a.currentDownload(); dl != nil {
		name = dl.Name
	}
	ui.Modal(c, &a.confirmDiscard, func() {
		ui.Column(c).Padding(18).Gap(12).Width(380).Children(func() {
			ui.Text(c, T("confirm.discard.title")).FontSize(15).Bold()
			ui.Text(c, Tf("confirm.discard.message", name)).FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.Button(c.Key("discard-keep"), T("confirm.discard.keep")).Clicked() {
					a.confirmDiscard = false
					a.pendingAction = nil
				}
				if ui.PrimaryButton(c.Key("discard-leave"), T("confirm.discard.leave")).Clicked() {
					a.confirmDiscard = false
					a.discardDownload()
				}
			})
		})
	})
}

// ---------------------------------------------------------------------------
// Status bar helpers
// ---------------------------------------------------------------------------

func (a *App) statusLine(relStatus Status, relErr string, imgStatus Status, imgErr string, banner string, dl *Download) string {
	if banner != "" {
		return banner
	}
	// Fetch errors outrank the download state: the download pane already
	// shows transfer details, the status bar must surface failures.
	if relStatus == StatusError {
		return T("status.versionFetchFailed") + relErr
	}
	if imgStatus == StatusError {
		return T("status.imageFetchFailed") + imgErr
	}
	if dl != nil {
		return dl.Status().String()
	}
	return T("status.ready")
}

// statusRight renders the right side of the status bar: transfer progress
// while a download runs, otherwise the current distro, version and arch.
func (a *App) statusRight(d *Distro, t *ui.Theme, dl *Download) (string, ui.Color) {
	if dl != nil {
		done, total, _, st, _ := dl.progress()
		switch st {
		case DLRunning:
			if total > 0 {
				return fmt.Sprintf("%d%%", int(float64(done)/float64(total)*100)), t.Accent
			}
		case DLVerifying:
			return T("dl.line.verifying"), t.Accent
		}
	}
	right := d.Name
	if a.uiSel.releaseDisp != "" {
		right += " " + a.uiSel.releaseDisp + " / " + a.uiSel.arch
	}
	return right, t.TextMuted
}

func (a *App) downloading() bool {
	dl := a.currentDownload()
	return dl != nil && dl.Status() == DLRunning
}

func (a *App) currentDownload() *Download {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dl
}

func (a *App) snapshotReleases() ([]string, Status, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.releases...), a.releaseStatus, a.releaseErr
}

func (a *App) snapshotImages() ([]Image, Status, string, *Download, string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Image(nil), a.images...), a.imageStatus, a.imageErr, a.dl, a.banner, a.bannerKind
}
