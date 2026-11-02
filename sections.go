package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Section builders of the main pane. They live in this file (not view.go)
// so the window scaffold and the sections stay under the per-file line
// budget; the download pane and the list sizing helpers are here too.

func (a *App) distroHeader(c *ui.Context, d *Distro) {
	t := c.Theme()
	ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
		distroChip(c, d, 36)
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, d.Name).FontSize(24).Bold()
			ui.Text(c, distroTagline(d)).FontSize(13).TextColor(t.TextMuted)
		})
		ui.Link(c, T("btn.website"), d.Home)
		ui.Link(c, T("btn.mirrorHelp"), mirrorHelpURL(d.ID))
	})
}

func (a *App) selectors(c *ui.Context, rels []string, relStatus Status, relErr string) {
	t := c.Theme()
	d := distros[a.uiSel.distroIdx]

	// Mirror source: only the sites that actually carry this distro.
	mirrorNames := d.mirrorOptions()
	if !containsString(mirrorNames, a.uiSel.mirrorName) {
		a.uiSel.mirrorName = mirrorNames[0]
	}

	// Version options: the live list once it arrives, otherwise the
	// distro's reference versions (offline fallback). The dropdown binds to
	// localized labels; the raw values drive the source functions.
	versionOpts := a.versionOptions(rels, relStatus)
	dispOpts := versionDisplays(versionOpts)
	usingRef := showRefPill(relStatus, len(rels))
	if usingRef && a.uiSel.release == "" && len(versionOpts) > 0 {
		a.uiSel.release = versionOpts[0]
		a.uiSel.releaseDisp = dispOpts[0]
	}

	// The selectors sit flat on the pane — the download panel below is the
	// single emphasized card, so the toolbar does not compete with it.
	ui.Column(c).Gap(10).Children(func() {

		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			if cb := ui.Combobox(c, &a.uiSel.mirrorName, mirrorNames).Label(T("form.mirror")).Width(200); cb.Changed() {
				if site, ok := mirrorSiteByDisplay(a.uiSel.mirrorName); ok {
					a.selectMirror(site.ID)
				}
			}
			switch relStatus {
			case StatusLoading:
				ui.Text(c, T("status.fetchingVersions")).FontSize(12).TextColor(t.TextMuted)
			case StatusError:
				ui.Text(c, T("status.versionsFallback")).FontSize(12).TextColor(t.Danger)
			}
			ui.Row(c).Grow(1)
			if ui.Button(c.Key("refresh-lists"), T("btn.refresh")).Clicked() {
				a.refreshLists()
			}
			ui.Text(c, "⌘R").FontSize(11).TextColor(t.TextMuted)
		})

		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			if len(versionOpts) > 0 {
				if cb := ui.Combobox(c, &a.uiSel.releaseDisp, dispOpts).Label(T("form.version")).Width(230); cb.Changed() {
					a.uiSel.release = rawVersion(a.uiSel.releaseDisp, versionOpts)
					a.uiSel.lastRel, a.uiSel.lastArch = "", ""
					a.loadImages()
				}
			}
			if len(d.Archs) > 0 {
				if cb := ui.Combobox(c, &a.uiSel.arch, d.Archs).Label(T("form.arch")).Width(150); cb.Changed() {
					a.uiSel.lastRel, a.uiSel.lastArch = "", ""
					a.loadImages()
				}
			}
			if usingRef {
				pill(c, t.Warning, "⚠ "+T("status.refVersions"))
			}
		})
	})
}

// versionOptions returns the live release list when available, otherwise
// the distro's reference versions as an offline fallback.
func (a *App) versionOptions(rels []string, relStatus Status) []string {
	if relStatus == StatusReady && len(rels) > 0 {
		return rels
	}
	return distros[a.uiSel.distroIdx].ReferenceVersions
}

// showRefPill reports whether the "reference versions" warning pill should
// be shown. It is only true when the UI is actually serving built-in
// reference data because the live source errored or returned an empty list;
// idle/loading states must not light it up.
func showRefPill(relStatus Status, relCount int) bool {
	return relStatus == StatusError || (relStatus == StatusReady && relCount == 0)
}

func (a *App) imageSection(c *ui.Context, imgs []Image, status Status, errMsg string) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		title := T("images.title")
		if status == StatusReady && len(imgs) > 0 {
			title = Tf("images.count", fmt.Sprintf("%d", len(imgs)))
		}
		sectionTitle(c, t, title)
		switch status {
		case StatusLoading:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Height(44).Children(func() {
				ui.Spinner(c)
				ui.Text(c, T("status.fetchingImages")).FontSize(12).TextColor(t.TextMuted)
			})
		case StatusError:
			ui.Column(c).Gap(8).Height(60).Children(func() {
				ui.Text(c, T("status.fetchFailed")+errMsg).FontSize(12).TextColor(t.Danger)
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key("retry-img"), T("btn.retry")).Clicked() {
						a.loadImages()
					}
				})
			})
		case StatusReady:
			if len(imgs) == 0 {
				ui.Text(c, T("status.noImages")).FontSize(12).TextColor(t.TextMuted)
				return
			}
			ui.List(c, &a.imgList, len(imgs), func(i int) {
				im := imgs[i]
				sel := i == a.uiSel.imageIdx
				bg := t.Background
				row := ui.Row(c).Height(44).PaddingX(12).Gap(10).AlignItems(ui.Center)
				if sel {
					bg = t.Selection
				} else if row.Hovered() {
					bg = t.SurfaceHover
				}
				row.Background(bg).Radius(6).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, im.Name).FontSize(13).Bold().MaxLines(1).Ellipsis("…")
						meta := im.Kind + "  " + humanSize(im.Size)
						if im.SHA256 != "" {
							meta += "  sha256 " + shortHash(im.SHA256) + "…"
						}
						ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
					})
				})
				if row.Clicked() {
					a.uiSel.imageIdx = i
				}
			}).Height(imageListHeight(len(imgs))).Border(1, t.Border).Radius(10).Padding(4)
		}
	})
}

// imageListHeight sizes the image list by content (rows are 44px tall) but
// clamps it so a single image does not stretch and a long list stays
// scrollable inside the pane.
func imageListHeight(n int) float32 {
	h := 44*n + 8
	if h > 320 {
		return 320
	}
	if h < 112 {
		return 112
	}
	return float32(h)
}

func (a *App) detailAndDownload(c *ui.Context, im Image, dl *Download) {
	t := c.Theme()
	card(ui.Column(c).Gap(10), t).Children(func() {

		// ------------------------------------------------ file details
		ui.Column(c).Gap(4).Children(func() {
			sectionTitle(c, t, T("images.selected"))
			ui.Text(c, im.Name).FontSize(14).Bold()
			ui.Text(c, Tf("images.typeSize", im.Kind, humanSize(im.Size))).FontSize(12)
			if im.SHA256 != "" {
				ui.Text(c, T("dl.shaLabel")+im.SHA256).Font("monospace").FontSize(11).TextColor(t.TextMuted)
			} else {
				ui.Text(c, T("status.noChecksum")).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Text(c, im.URL).Font("monospace").FontSize(11).TextColor(t.TextMuted).
				MaxLines(1).Ellipsis("…")
		})

		ui.Divider(c)

		// ------------------------------------------------ save location
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("status.saveTo")).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, a.saveDirForImage(im, dl)).FontSize(12).Grow(1).MaxLines(1).Ellipsis("…")
			if ui.Button(c.Key("savedir"), T("btn.change")).Disabled(dl != nil).Clicked() {
				a.chooseSaveDir()
			}
		})

		if dl == nil {
			// ------------------------------------------------ start
			// Match the selected image against cache-dir partials: a matching
			// URL offers one-click resume; a changed URL arms the modal.
			distroID := distros[a.uiSel.distroIdx].ID
			a.considerResumable(distroID, im)
			e := a.findResumable(distroID, im.Name)
			resumeMatch := e != nil && e.Problem == "" && e.Meta.URL == im.URL && !a.keptStale[e.MetaPath]

			mode := a.cfg.effectiveDownloadMode()
			// Resume only applies to the built-in engine's partial sidecars;
			// aria2c-managed downloads are not tracked here.
			if mode != DlModeBuiltin {
				resumeMatch = false
			}

			ui.Column(c).Gap(8).Children(func() {
				if resumeMatch && e != nil {
					pct := 0
					if e.Meta.Total > 0 {
						pct = int(float64(e.Meta.Done) / float64(e.Meta.Total) * 100)
					}
					ui.Text(c, Tf("dl.resumeFound", pct, humanAgo(e.Meta.LastHeartbeat))).
						FontSize(12).TextColor(t.Accent)
				}

				// When an external aria2c process is running, replace the
				// start button with a one-line status + dismiss. aria2c owns
				// its own pause/resume/cancel; we just surface the PID.
				if ext := a.extDlSnapshot(); ext != nil {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, Tf("dl.extRunning", ext.PID, ext.LogPath)).
							FontSize(12).TextColor(t.Accent).Grow(1)
						if ui.Button(c.Key("ext-dismiss"), T("dl.extDismiss")).Clicked() {
							a.dismissExtDl()
						}
					})
					return
				}

				// Download-mode Segmented: built-in / copy aria2c command /
				// spawn aria2c. RPC is intentionally absent (coming soon).
				a.renderDlModeSelector(c, t, mode)

				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					label := T("btn.downloadIso")
					if resumeMatch {
						label = T("btn.continueDownload")
					}
					if ui.PrimaryButton(c.Key("download"), label).Width(160).Clicked() {
						if resumeMatch && e != nil {
							a.startResumableDownload(e, im)
						} else {
							a.startDownloadForMode(im)
						}
					}
					ui.Text(c, T("dl.autoVerify")).
						FontSize(11).TextColor(t.TextMuted)
				})

				// One-line hint describing the active download mode.
				hint := T("dl.method.builtinHint")
				switch mode {
				case DlModeCopyCmd:
					hint = T("dl.method.copyHint")
				case DlModeAria2Spawn:
					hint = T("dl.method.spawnHint")
				}
				ui.Text(c, hint).FontSize(11).TextColor(t.TextMuted)
			})
			return
		}

		// ------------------------------------------------ progress
		a.downloadPane(c, dl)
	})
}

func (a *App) downloadPane(c *ui.Context, dl *Download) {
	t := c.Theme()
	done, total, speed, status, verified := dl.progress()

	frac := 0.0
	if total > 0 {
		// Servers occasionally report a size that drifts from what the
		// transfer delivered; clamp so the bar never overflows or shows
		// more than 100%.
		frac = float64(done) / float64(total)
		if frac > 1 {
			frac = 1
		}
	}
	ui.Progress(c, frac).Height(10).Radius(5).Grow(1)

	var line string
	switch status {
	case DLRunning:
		eta := "—"
		if speed > 0 && total > 0 {
			eta = humanETA(float64(total-done) / speed)
		}
		prefix := ""
		if dl.threads > 1 {
			prefix = Tf("dl.line.threads", dl.threads)
		}
		line = prefix + Tf("dl.line.progress", humanSize(done), humanSize(total), humanSpeed(speed), eta)
	case DLPaused:
		line = Tf("dl.line.paused", humanSize(done), humanSize(total))
	case DLVerifying:
		line = T("dl.line.verifying")
	case DLDone:
		line = Tf("dl.line.done", humanSize(total))
	case DLError:
		line = T("dl.line.failed") + dl.Err()
	case DLCancelled:
		line = T("dl.line.cancelled")
	default:
		line = T("dl.line.waiting")
	}
	ui.Text(c, line).FontSize(12)

	// verification verdict
	switch {
	case status == DLDone && verified != nil:
		if *verified {
			ui.Text(c, T("dl.verify.ok")).FontSize(12).TextColor(t.Success)
		} else {
			ui.Text(c, T("dl.verify.bad")).FontSize(12).TextColor(t.Danger)
		}
	}

	ui.Row(c).Gap(8).Children(func() {
		switch status {
		case DLRunning:
			if ui.Button(c.Key("pause"), T("btn.pause")).Clicked() {
				a.pauseDownload()
			}
			if ui.Button(c.Key("cancel"), T("btn.cancel")).Clicked() {
				a.cancelDownload()
			}
		case DLPaused:
			if ui.PrimaryButton(c.Key("resume"), T("btn.resume")).Clicked() {
				a.resumeDownload()
			}
			if ui.Button(c.Key("cancel2"), T("btn.cancel")).Clicked() {
				a.cancelDownload()
			}
		case DLDone:
			if ui.Button(c.Key("reveal"), T("btn.reveal")).Clicked() {
				a.revealDownloaded()
			}
			if ui.Button(c.Key("again"), T("btn.redownload")).Clicked() {
				a.clearDownload()
				a.startDownload()
			}
		case DLError:
			// Retry resumes the partial file when the transfer failed
			// mid-way; close drops the panel.
			if ui.Button(c.Key("retry-dl"), T("btn.retry")).Clicked() {
				a.resumeDownload()
			}
			if ui.Button(c.Key("cancel3"), T("btn.close")).Clicked() {
				a.clearDownload()
			}
		case DLCancelled:
			if ui.Button(c.Key("again-c"), T("btn.redownload")).Clicked() {
				a.clearDownload()
				a.startDownload()
			}
			if ui.Button(c.Key("close-c"), T("btn.close")).Clicked() {
				a.clearDownload()
			}
		case DLVerifying:
			ui.Spinner(c)
			ui.Text(c, T("dl.verifyingHint")).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

func shortHash(sha string) string {
	if len(sha) < 8 {
		if sha == "" {
			return "—"
		}
		return sha
	}
	return strings.ToUpper(sha[:8])
}

// renderDlModeSelector draws the three-way Segmented next to the download
// button. It is bound to uiSel.dlModeIdx, which is kept in sync with
// cfg.DownloadMode on every frame. Picking an aria2c-backed mode while
// aria2c is absent snaps the selection back to built-in and opens the
// install-hint modal instead of persisting an unusable choice.
func (a *App) renderDlModeSelector(c *ui.Context, t *ui.Theme, mode string) {
	// Sync the on-screen index with the persisted mode. If the persisted
	// value somehow maps off the known list, built-in (index 0) wins.
	wantIdx := 0
	for i, m := range dlModeOrder {
		if m == mode {
			wantIdx = i
			break
		}
	}
	a.uiSel.dlModeIdx = wantIdx

	labels := []string{
		T("dl.method.native"),
		T("dl.method.ariaCopy"),
		T("dl.method.ariaShell"),
	}
	oldIdx := a.uiSel.dlModeIdx
	if sg := ui.Segmented(c, &a.uiSel.dlModeIdx, labels...); sg.Changed() {
		newMode := dlModeOrder[a.uiSel.dlModeIdx]
		if requiresAria2(newMode) && a.aria2cVersion == "" {
			// Snap back to the previously selected mode and explain why.
			a.uiSel.dlModeIdx = oldIdx
			a.ariaMissingOpen = true
		} else {
			a.cfg.DownloadMode = newMode
			a.saveSettings()
		}
	}
	a.ariaMissingModal(c, t)
}

// ariaMissingModal renders the "aria2c not installed" dialog shown when the
// user tries to pick copy_cmd or aria2_spawn without the binary on PATH.
func (a *App) ariaMissingModal(c *ui.Context, t *ui.Theme) {
	ui.Modal(c, &a.ariaMissingOpen, func() {
		ui.Column(c).Padding(18).Gap(10).Width(420).Children(func() {
			ui.Text(c, T("dl.ariaMissingTitle")).FontSize(15).Bold()
			ui.Text(c, T("dl.ariaMissingMsg")).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, T("dl.ariaInstallMac")).Font("monospace").FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("dl.ariaInstallLinux")).Font("monospace").FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("dl.ariaInstallWindows")).Font("monospace").FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.PrimaryButton(c.Key("aria-missing-ok"), T("dl.ariaMissingOK")).Clicked() {
					a.ariaMissingOpen = false
				}
			})
		})
	})
}
