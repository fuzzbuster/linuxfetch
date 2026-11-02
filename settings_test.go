package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestSaveCustomMirrorValidation is the regression for: the add-mirror
// dialog's red hint condition did not match saveCustomMirror's real reject
// rule, so several invalid inputs (empty name with valid root, or root that
// is not http://) silently failed to save with no feedback. The save
// function itself must reject exactly the inputs the UI warns about.
func TestSaveCustomMirrorValidation(t *testing.T) {
	dir := t.TempDir()
	old := configPath
	configPath = func() string { return filepath.Join(dir, "config.json") }
	defer func() { configPath = old }()

	// Start clean: no custom mirrors.
	savedGlobal := customMirrors
	defer func() { customMirrors = savedGlobal }()

	// Pick a valid template site name (aliyun display name in zh).
	SetLang("zh")
	tplName := mirrorDisplayName("aliyun")

	cases := []struct {
		name      string
		addName   string
		addRoot   string
		wantAdded bool
	}{
		{"both empty", "", "", false},
		{"empty name valid root", "", "https://mirror.example.com/", false},
		{"valid name empty root", "MyMirror", "", false},
		{"ftp root", "MyMirror", "ftp://mirror.example.com/", false},
		{"relative root", "MyMirror", "mirror.example.com/", false},
		{"valid http", "MyMirror", "http://mirror.example.com/", true},
		{"valid https no slash", "MyMirror2", "https://mirror2.example.com", true},
	}
	for _, tc := range cases {
		a := newApp()
		a.settings.addName = tc.addName
		a.settings.addRoot = tc.addRoot
		a.settings.addTplName = tplName
		before := len(a.cfg.CustomMirrors)
		a.saveCustomMirror()
		got := len(a.cfg.CustomMirrors)
		if tc.wantAdded && got != before+1 {
			t.Errorf("%s: expected mirror added, cfg.CustomMirrors=%d", tc.name, got)
		}
		if !tc.wantAdded && got != before {
			t.Errorf("%s: expected no mirror added, cfg.CustomMirrors=%d", tc.name, got)
		}
		if tc.wantAdded {
			last := a.cfg.CustomMirrors[len(a.cfg.CustomMirrors)-1]
			if !strings.HasSuffix(last.Root, "/") {
				t.Errorf("%s: root should get trailing slash, got %q", tc.name, last.Root)
			}
		}
	}
}
