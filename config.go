package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// CustomMirror is one user-added mirror site persisted in config.json.
type CustomMirror struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Root     string `json:"root"`
	Template string `json:"template"` // built-in site id whose paths are copied
}

// Config is the persisted user settings. Zero values mean "defaults".
type Config struct {
	Language        string            `json:"language"`        // "zh" / "en"
	DisabledMirrors map[string]bool   `json:"disabledMirrors"` // site ids turned off
	CustomMirrors   []CustomMirror    `json:"customMirrors"`   // user-added sites
	DefaultMirror   map[string]string `json:"defaultMirror"`   // distro id → site id

	// aria2c external downloader integration. RPC mode is configured here but
	// not yet wired into the download engine (TODO: RPC mode).
	AriaRpcURL     string `json:"ariaRpcUrl,omitempty"`     // default http://localhost:6800/jsonrpc
	AriaRpcSecret  string `json:"ariaRpcSecret,omitempty"` // RPC secret token (empty = none)
	AriaAutoVerify bool   `json:"ariaAutoVerify,omitempty"` // verify with aria2c after download

	// Threads is the built-in engine's per-file parallel Range connection
	// count (1–8). Zero means the default (4).
	Threads int `json:"threads,omitempty"`

	// DownloadMode selects how the primary download button acts:
	// "builtin" (built-in Range-chunked engine), "copy_cmd" (copy an
	// aria2c command line to the clipboard) or "aria2_spawn" (spawn aria2c
	// as a background process). Empty and unknown values are normalized to
	// "builtin" by effectiveDownloadMode.
	DownloadMode string `json:"downloadMode,omitempty"`
}

// effectiveThreads clamps the configured thread count into 1–8, defaulting
// to 4 when unset.
func (c Config) effectiveThreads() int {
	if c.Threads <= 0 {
		return 4
	}
	if c.Threads > 8 {
		return 8
	}
	return c.Threads
}

// Download mode values persisted in Config.DownloadMode.
const (
	DlModeBuiltin    = "builtin"
	DlModeCopyCmd    = "copy_cmd"
	DlModeAria2Spawn = "aria2_spawn"
)

// dlModeOrder lists the persisted values in the order the UI Segmented
// presents them. Index in this slice is the on-segmented index.
var dlModeOrder = []string{DlModeBuiltin, DlModeCopyCmd, DlModeAria2Spawn}

// effectiveDownloadMode normalizes the persisted mode to one of the three
// known values; empty and unknown strings fall back to "builtin".
func (c Config) effectiveDownloadMode() string {
	switch c.DownloadMode {
	case DlModeCopyCmd, DlModeAria2Spawn:
		return c.DownloadMode
	default:
		return DlModeBuiltin
	}
}

// requiresAria2 reports whether the download mode needs the aria2c binary on
// PATH. The built-in engine does not.
func requiresAria2(mode string) bool {
	return mode == DlModeCopyCmd || mode == DlModeAria2Spawn
}

// configPath is the user config file location; tests override it.
var configPath = func() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "linuxfetch", "config.json")
}

// loadConfig reads the user config, falling back to defaults on any error.
func loadConfig() Config {
	cfg := Config{}
	if b, err := os.ReadFile(configPath()); err == nil {
		if json.Unmarshal(b, &cfg) == nil {
			return cfg
		}
	}
	return cfg
}

// save writes the config back to disk, creating the directory as needed.
func (c *Config) save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(configPath(), b, 0o644)
}

// applyConfig makes a loaded config effective at runtime: language, mirror
// site list, disabled sites and per-distro defaults.
func (a *App) applyConfig(cfg Config) {
	a.cfg = cfg
	if cfg.Language != "" {
		SetLang(cfg.Language)
	}
	customMirrors = nil
	for _, cm := range cfg.CustomMirrors {
		if cm.Name == "" || cm.Root == "" || cm.Template == "" {
			continue
		}
		if _, ok := mirrorSiteByID(cm.ID); ok {
			continue // id collision with a built-in
		}
		customMirrors = append(customMirrors, MirrorSite{
			ID: cm.ID, Name: cm.Name, Root: cm.Root, Template: cm.Template,
		})
	}
	disabledMirrors = map[string]bool{}
	for id, off := range cfg.DisabledMirrors {
		if off && id != "official" {
			disabledMirrors[id] = true
		}
	}
}

// rebuildCustomMirrors re-derives the runtime custom sites from the config
// after edits in the settings page.
func (a *App) rebuildCustomMirrors() {
	a.applyConfig(a.cfg)
}
