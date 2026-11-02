package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// settingsState holds the UI-thread-only state of the settings page.
type settingsState struct {
	langIdx    int      // 0 = zh, 1 = en
	defDisp    []string // per-distro default mirror display labels
	siteSwitch []bool   // per-site enabled switches, synced from config
	addOpen    bool
	addName    string
	addRoot    string
	addTplName string // display name of the selected path template site

	threadsStr string // display value of the chunk-count combobox ("1".."8")
	cacheBytes int64  // bytes currently held in the download cache
	cacheCount int    // all download records, including retained entries
	clearOpen  bool   // confirm-clear-cache modal
}

// sync re-derives the settings page state from the current config and
// language. Call when entering the page or after any setting changes.
func (s *settingsState) sync() {
	if currentLang() == "zh" {
		s.langIdx = 0
	} else {
		s.langIdx = 1
	}
}

func (a *App) settingsView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {

		// ------------------------------------------------------ accent strip
		ui.Row(c).FillWidth().Height(3).Background(t.Accent)

		// ------------------------------------------------------ header
		ui.Row(c).Height(58).PaddingX(20).Gap(12).AlignItems(ui.Center).Children(func() {
			appMark(c, t)
			ui.Text(c, "LinuxFetch").FontSize(20).Bold()
			ui.Text(c, T("settings.title")).FontSize(13).TextColor(t.TextMuted)
			ui.Row(c).Grow(1)
			if ui.Button(c.Key("back-main"), T("btn.close")).Clicked() {
				a.closeSettings()
			}
		})

		// ------------------------------------------------------ toast strip
		// The settings page has no status bar; render a slim confirmation
		// strip when a "settings saved" toast is active.
		if msg := a.snapshotToast(); msg != "" {
			ui.Row(c).FillWidth().PaddingX(20).PaddingY(6).Children(func() {
				ui.Text(c, msg).FontSize(11).TextColor(t.Success)
			})
		}

		// Fill() pins the page to the top; without it a short settings page
		// is vertically centered in the window (same mygo scroll behavior the
		// main pane hit).
		ui.Scroll(c).Grow(1).Fill().Children(func() {
			ui.Column(c).Padding(20).Gap(12).FillWidth().Children(func() {

				// ------------------------------------------------ language
				a.langSection(c)

				ui.Divider(c)

				// ------------------------------------------------ default mirror
				a.defaultMirrorSection(c)

				ui.Divider(c)

				// ------------------------------------------------ mirror sites
				a.mirrorSitesSection(c)

				ui.Divider(c)

				// ------------------------------------------------ aria2c external downloader
				a.aria2cSection(c)

				ui.Divider(c)

				// ------------------------------------------------ built-in engine: chunk count + cache
				a.downloadSection(c)

				ui.Text(c, Tf("settings.configPath", configPath())).
					FontSize(11).TextColor(t.TextMuted)
			})
		})
	})
}

func (a *App) langSection(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		sectionTitle(c, t, T("settings.lang"))
		if sg := ui.Segmented(c, &a.settings.langIdx, "中文", "English"); sg.Changed() {
			l := "zh"
			if a.settings.langIdx == 1 {
				l = "en"
			}
			SetLang(l)
			a.cfg.Language = l
			a.saveSettings()
			a.settings.sync()
			c.Services().Invalidate()
		}
	})
}

func (a *App) defaultMirrorSection(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		sectionTitle(c, t, T("settings.defaultMirror"))
		if len(a.settings.defDisp) != len(distros) {
			a.settings.defDisp = make([]string, len(distros))
		}
		for i, d := range distros {
			opts := d.mirrorOptions()
			want := opts[0]
			if id := a.cfg.DefaultMirror[d.ID]; id != "" {
				if di := indexOfDisplay(opts, id); di >= 0 {
					want = opts[di]
				}
			}
			if a.settings.defDisp[i] != want {
				a.settings.defDisp[i] = want
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Width(196).Gap(8).AlignItems(ui.Center).Children(func() {
					distroChip(c, d, 18)
					ui.Text(c, d.Name).FontSize(13)
				})
				if cb := ui.Combobox(c, &a.settings.defDisp[i], opts).Grow(1); cb.Changed() {
					if id := d.mirrorSiteIDForOption(a.settings.defDisp[i]); id != "" {
						if id == "official" {
							delete(a.cfg.DefaultMirror, d.ID)
						} else {
							if a.cfg.DefaultMirror == nil {
								a.cfg.DefaultMirror = map[string]string{}
							}
							a.cfg.DefaultMirror[d.ID] = id
						}
						a.saveSettings()
						// Apply immediately when this is the active distro and
						// no download is running, so the main page already
						// shows the new mirror on return.
						if d.ID == distros[a.uiSel.distroIdx].ID && a.activeDownload() == nil {
							a.selectMirror(id)
						}
					}
				}
			})
		}
	})
}

// indexOfDisplay returns the index of the site id's display name in opts.
func indexOfDisplay(opts []string, id string) int {
	if s, ok := mirrorSiteByID(id); ok {
		n := s.displayName()
		for i, o := range opts {
			if o == n {
				return i
			}
		}
	}
	return -1
}

func (a *App) mirrorSitesSection(c *ui.Context) {
	t := c.Theme()
	sites := allSites()
	if len(a.settings.siteSwitch) != len(sites) {
		a.settings.siteSwitch = make([]bool, len(sites))
	}
	ui.Column(c).Gap(6).Children(func() {
		sectionTitle(c, t, T("settings.mirrors"))
		for i, s := range sites {
			on := !disabledMirrors[s.ID]
			if a.settings.siteSwitch[i] != on {
				a.settings.siteSwitch[i] = on
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Height(38).Children(func() {
				if s.ID != "official" {
					if ui.Switch(c, &a.settings.siteSwitch[i]).Changed() {
						if disabledMirrors == nil {
							disabledMirrors = map[string]bool{}
						}
						if a.settings.siteSwitch[i] {
							delete(disabledMirrors, s.ID)
						} else {
							disabledMirrors[s.ID] = true
							a.forgetDefaultMirror(s.ID)
						}
						a.cfg.DisabledMirrors = map[string]bool{}
						for id, off := range disabledMirrors {
							a.cfg.DisabledMirrors[id] = off
						}
						a.saveSettings()
					}
				} else {
					ui.Text(c, "●").FontSize(10).TextColor(t.Accent).Width(38)
				}
				ui.Column(c).Width(220).Children(func() {
					ui.Text(c, s.displayName()).FontSize(13)
				})
				ui.Text(c, s.Root).Font("monospace").FontSize(11).TextColor(t.TextMuted).
					Grow(1).MaxLines(1).Ellipsis("…")
				if s.ID != "official" && s.Key == "" { // custom mirror
					if ui.Button(c.Key("del-"+s.ID), T("settings.delMirror")).Clicked() {
						a.deleteCustomMirror(s.ID)
					}
				}
			})
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c.Key("add-mirror"), T("settings.addMirror")).Clicked() {
				a.settings.addOpen = true
				a.settings.addName, a.settings.addRoot = "", ""
				a.settings.addTplName = templateSites()[0].displayName()
			}
		})
		a.addMirrorDialog(c)
	})
}

func (a *App) deleteCustomMirror(id string) {
	kept := a.cfg.CustomMirrors[:0]
	for _, cm := range a.cfg.CustomMirrors {
		if cm.ID != id {
			kept = append(kept, cm)
		}
	}
	a.cfg.CustomMirrors = kept
	a.forgetDefaultMirror(id)
	a.saveSettings()
	a.rebuildCustomMirrors()
}

// forgetDefaultMirror drops the site from every distro's default mirror
// selection. Called when a site is disabled or deleted so the config never
// points at a mirror the user can no longer pick.
func (a *App) forgetDefaultMirror(id string) {
	for did, mid := range a.cfg.DefaultMirror {
		if mid == id {
			delete(a.cfg.DefaultMirror, did)
		}
	}
	if a.uiSel.mirrorID == id {
		a.uiSel.mirrorID = "official"
		a.uiSel.mirrorName = mirrorDisplayName("official")
	}
}

// templateSites are the built-in sites whose per-distro path table a custom
// mirror can copy.
func templateSites() []MirrorSite {
	return mirrorSites[1:]
}

func (a *App) addMirrorDialog(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c, &a.settings.addOpen, func() {
		tpl := templateSites()
		tplNames := make([]string, len(tpl))
		for i, s := range tpl {
			tplNames[i] = s.displayName()
		}
		if !containsString(tplNames, a.settings.addTplName) {
			a.settings.addTplName = tplNames[0]
		}
		ui.Column(c).Width(420).Gap(10).Children(func() {
			ui.Text(c, T("settings.addMirrorTitle")).FontSize(15).Bold()
			ui.Text(c, T("settings.addMirrorMsg")).FontSize(11).TextColor(t.TextMuted)

			ui.Text(c, T("settings.name")).FontSize(11).TextColor(t.TextMuted)
			ui.TextInput(c, &a.settings.addName)

			ui.Text(c, T("settings.rootURL")).FontSize(11).TextColor(t.TextMuted)
			ui.TextInput(c, &a.settings.addRoot)

			ui.Text(c, T("settings.template")).FontSize(11).TextColor(t.TextMuted)
			ui.Combobox(c, &a.settings.addTplName, tplNames).Grow(1)

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.Button(c.Key("add-cancel"), T("settings.cancel")).Clicked() {
					a.settings.addOpen = false
				}
				if ui.PrimaryButton(c.Key("add-save"), T("settings.save")).Clicked() {
					a.saveCustomMirror()
				}
			})
			nameBad := strings.TrimSpace(a.settings.addName) == ""
			rootBad := strings.TrimSpace(a.settings.addRoot) == "" ||
				!(strings.HasPrefix(a.settings.addRoot, "http://") || strings.HasPrefix(a.settings.addRoot, "https://"))
			if nameBad || rootBad {
				ui.Text(c, T("settings.fillFields")).FontSize(11).TextColor(t.Danger)
			}
		})
	})
}

// saveCustomMirror validates the add-mirror form and persists the new site.
func (a *App) saveCustomMirror() {
	name := strings.TrimSpace(a.settings.addName)
	root := strings.TrimSpace(a.settings.addRoot)
	if name == "" || root == "" {
		return
	}
	if !strings.HasPrefix(root, "http://") && !strings.HasPrefix(root, "https://") {
		return
	}
	if !strings.HasSuffix(root, "/") {
		root += "/"
	}
	tpl := templateSites()
	tplID := ""
	for _, s := range tpl {
		if s.displayName() == a.settings.addTplName {
			tplID = s.ID
			break
		}
	}
	if tplID == "" {
		return
	}
	cm := CustomMirror{
		ID:       "custom-" + name,
		Name:     name,
		Root:     root,
		Template: tplID,
	}
	for _, old := range a.cfg.CustomMirrors {
		if old.ID == cm.ID {
			return // already exists
		}
	}
	a.cfg.CustomMirrors = append(a.cfg.CustomMirrors, cm)
	a.saveSettings()
	a.rebuildCustomMirrors()
	a.settings.addOpen = false
}

// aria2cDefaultRpcURL is the default JSON-RPC endpoint when the user has
// not customized it.
const aria2cDefaultRpcURL = "http://localhost:6800/jsonrpc"

// aria2cSection renders the external downloader (aria2) settings: install
// status, RPC endpoint configuration, and the post-download verify toggle.
// RPC call itself is TODO; only the config is wired here.
func (a *App) aria2cSection(c *ui.Context) {
	t := c.Theme()
	// Default the RPC URL to the standard aria2 port on first open.
	if a.cfg.AriaRpcURL == "" {
		a.cfg.AriaRpcURL = aria2cDefaultRpcURL
	}
	ui.Column(c).Gap(8).Children(func() {
		sectionTitle(c, t, T("settings.aria2c"))
		ui.Text(c, T("settings.aria2cDesc")).FontSize(11).TextColor(t.TextMuted)

		// Status line
		if a.aria2cVersion == "" {
			ui.Text(c, T("settings.aria2cMissing")).FontSize(12).Bold().TextColor(t.Danger)
			ui.Text(c, T("settings.aria2cInstallHintMac")).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("settings.aria2cInstallHintLinux")).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("settings.aria2cInstallHintWin")).FontSize(11).TextColor(t.TextMuted)
		} else {
			ui.Text(c, Tf("settings.aria2cInstalled", a.aria2cVersion)).
				FontSize(12).Bold().TextColor(t.Success)
		}

		// RPC URL
		ui.Text(c, T("settings.ariaRpcComingSoon")).
			FontSize(11).Italic().TextColor(t.TextMuted)
		ui.Text(c, T("settings.aria2cRpcUrl")).FontSize(11).TextColor(t.TextMuted)
		ui.TextInput(c, &a.cfg.AriaRpcURL)

		// RPC secret (password-style input)
		ui.Text(c, T("settings.aria2cRpcSecret")).FontSize(11).TextColor(t.TextMuted)
		ui.TextInput(c, &a.cfg.AriaRpcSecret).Password()

		// Auto-verify checkbox
		ui.Checkbox(c, &a.cfg.AriaAutoVerify, T("settings.aria2cAutoVerify"))
	})
}

// threadOptions is the combobox list for the built-in engine's chunk count.
var threadOptions = []string{"1", "2", "3", "4", "5", "6", "7", "8"}

// downloadSection renders built-in engine settings: the per-file parallel
// chunk count and a button to wipe the partial-download cache.
func (a *App) downloadSection(c *ui.Context) {
	t := c.Theme()
	if a.settings.threadsStr == "" {
		a.settings.threadsStr = fmt.Sprintf("%d", a.cfg.effectiveThreads())
	}
	ui.Column(c).Gap(10).Children(func() {
		sectionTitle(c, t, T("settings.download"))

		// Chunk count
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, T("settings.threads")).FontSize(13)
				ui.Text(c, T("settings.threadsDesc")).FontSize(11).TextColor(t.TextMuted)
			})
			if cb := ui.Combobox(c, &a.settings.threadsStr, threadOptions).Width(90); cb.Changed() {
				if n, err := strconv.Atoi(a.settings.threadsStr); err == nil && n >= 1 && n <= 8 {
					a.cfg.Threads = n
					a.saveSettings()
				}
			}
		})

		// Clear cache
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, T("settings.clearCache")).FontSize(13).TextColor(t.Danger)
				ui.Text(c, Tf("settings.cacheSize", humanSize(a.settings.cacheBytes))).
					FontSize(11).TextColor(t.TextMuted)
			})
			if ui.Button(c.Key("clear-cache"), T("settings.clearCache")).Clicked() {
				a.refreshCacheStats()
				a.settings.clearOpen = true
			}
		})
		a.clearCacheModal(c)
	})
}

// clearCacheModal confirms wiping the partial-download cache. It warns when a
// download is currently active (which will be terminated).
func (a *App) clearCacheModal(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c, &a.settings.clearOpen, func() {
		ui.Column(c).Padding(18).Gap(12).Width(420).Children(func() {
			ui.Text(c, T("confirm.clear.title")).FontSize(15).Bold()
			ui.Text(c, Tf("confirm.clear.message", a.settings.cacheCount, humanSize(a.settings.cacheBytes))).
				FontSize(12).TextColor(t.TextMuted)
			if dl := a.activeDownload(); dl != nil {
				ui.Text(c, T("confirm.clear.warning")).FontSize(12).Bold().TextColor(t.Danger)
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.Button(c.Key("clear-cancel"), T("settings.cancel")).Clicked() {
					a.settings.clearOpen = false
				}
				if ui.PrimaryButton(c.Key("clear-confirm"), T("confirm.clear.confirm")).Clicked() {
					a.doClearCache()
				}
			})
		})
	})
}

// refreshCacheStats reads metadata and sizes without reading payload contents.
// Settings fields stay on the UI thread.
func (a *App) refreshCacheStats() {
	a.settings.cacheBytes, a.settings.cacheCount, _ = cacheStats()
}

// doClearCache terminates any active download and wipes the cache root.
func (a *App) doClearCache() {
	if d := a.currentDownload(); d != nil {
		d.Cancel()
	}
	if _, _, err := clearCache(); err != nil {
		a.toastNow("dl.err.cache", err.Error())
		a.refreshCacheStats()
		return
	}
	if d := a.currentDownload(); d != nil && d.Status() != DLDone {
		a.clearDownload()
	}
	a.resumables = nil
	a.stalePrompt, a.staleOpen = nil, false
	a.keptStale = map[string]bool{}
	a.settings.cacheBytes = 0
	a.settings.cacheCount = 0
	a.settings.clearOpen = false
}
