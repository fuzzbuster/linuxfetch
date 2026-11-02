package main

import (
	"path/filepath"
	"testing"
)

// TestConfigRoundtrip saves and reloads a config through a temp path.
func TestConfigRoundtrip(t *testing.T) {
	dir := t.TempDir()
	old := configPath
	configPath = func() string { return filepath.Join(dir, "cfg", "config.json") }
	defer func() { configPath = old }()

	cfg := Config{
		Language: "en",
		DisabledMirrors: map[string]bool{"tuna": true},
		CustomMirrors: []CustomMirror{
			{ID: "custom-1", Name: "MyMirror", Root: "https://mirror.example.com/", Template: "aliyun"},
		},
		DefaultMirror: map[string]string{"ubuntu": "aliyun"},
	}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	got := loadConfig()
	if got.Language != "en" || !got.DisabledMirrors["tuna"] || got.DefaultMirror["ubuntu"] != "aliyun" {
		t.Errorf("roundtrip mismatch: %+v", got)
	}
	if len(got.CustomMirrors) != 1 || got.CustomMirrors[0].Root != "https://mirror.example.com/" {
		t.Errorf("custom mirror roundtrip mismatch: %+v", got.CustomMirrors)
	}
}

// TestApplyConfig wires language, disabled sites and custom mirrors into the
// runtime mirror tables and per-distro path composition.
func TestApplyConfig(t *testing.T) {
	dir := t.TempDir()
	oldCfg := configPath
	configPath = func() string { return filepath.Join(dir, "cfg.json") }
	defer func() { configPath = oldCfg }()

	a := newApp()
	a.applyConfig(Config{
		Language:        "en",
		DisabledMirrors: map[string]bool{"tuna": true},
		CustomMirrors: []CustomMirror{
			{ID: "custom-1", Name: "MyMirror", Root: "https://mirror.example.com/", Template: "aliyun"},
		},
		DefaultMirror: map[string]string{"ubuntu": "aliyun"},
	})
	if currentLang() != "en" {
		t.Errorf("language not applied: %q", currentLang())
	}
	if _, ok := mirrorSiteByID("tuna"); ok {
		t.Error("disabled site still resolvable")
	}
	if s, ok := mirrorSiteByID("custom-1"); !ok || s.Root != "https://mirror.example.com/" {
		t.Errorf("custom site missing: %+v", s)
	}
	// Custom mirror inherits aliyun's ubuntu path.
	ub := distroByID("ubuntu")
	if got := ub.mirrorRoot("custom-1"); got != "https://mirror.example.com/ubuntu-releases/" {
		t.Errorf("custom root = %q", got)
	}
	// Mint has no aliyun-backed custom path for a template it lacks? Mint
	// carries aliyun, so custom mirrors of aliyun should serve it too.
	mt := distroByID("mint")
	if got := mt.mirrorRoot("custom-1"); got != "https://mirror.example.com/linuxmint/stable/" {
		t.Errorf("mint custom root = %q", got)
	}
	SetLang("zh")
}

func distroByID(id string) *Distro {
	for _, d := range distros {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// TestDefaultMirrorSelection uses a config's default when selecting a distro.
func TestDefaultMirrorSelection(t *testing.T) {
	a := newApp()
	a.cfg.DefaultMirror = map[string]string{"ubuntu": "aliyun"}
	a.selectDistro(1) // debian first, to make 0 a real change
	a.selectDistro(0) // ubuntu
	if a.uiSel.mirrorID != "aliyun" {
		t.Errorf("default mirror not applied: %q", a.uiSel.mirrorID)
	}
	a.selectDistro(3) // arch has no default → official
	if a.uiSel.mirrorID != "official" {
		t.Errorf("unexpected mirror for arch: %q", a.uiSel.mirrorID)
	}
}

// TestSettingsStateSync keeps the language segmented index in step.
func TestSettingsStateSync(t *testing.T) {
	SetLang("en")
	s := settingsState{}
	s.sync()
	if s.langIdx != 1 {
		t.Errorf("langIdx = %d", s.langIdx)
	}
	SetLang("zh")
	s.sync()
	if s.langIdx != 0 {
		t.Errorf("langIdx = %d", s.langIdx)
	}
}
