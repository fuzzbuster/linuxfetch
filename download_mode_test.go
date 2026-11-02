package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestEffectiveDownloadMode ensures empty and unknown strings normalize to
// "builtin", while the three known values pass through unchanged.
func TestEffectiveDownloadMode(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty defaults to builtin", "", DlModeBuiltin},
		{"unknown falls back to builtin", "rpc", DlModeBuiltin},
		{"whitespace-ish unknown", "  ", DlModeBuiltin},
		{"builtin passes through", DlModeBuiltin, DlModeBuiltin},
		{"copy_cmd passes through", DlModeCopyCmd, DlModeCopyCmd},
		{"aria2_spawn passes through", DlModeAria2Spawn, DlModeAria2Spawn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Config{DownloadMode: tc.in}.effectiveDownloadMode()
			if got != tc.want {
				t.Errorf("effectiveDownloadMode(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestRequiresAria2 pins which modes need the aria2c binary on PATH. The
// built-in engine must not; copy_cmd and aria2_spawn must.
func TestRequiresAria2(t *testing.T) {
	if requiresAria2(DlModeBuiltin) {
		t.Errorf("builtin mode should not require aria2c")
	}
	if !requiresAria2(DlModeCopyCmd) {
		t.Errorf("copy_cmd should require aria2c")
	}
	if !requiresAria2(DlModeAria2Spawn) {
		t.Errorf("aria2_spawn should require aria2c")
	}
	if requiresAria2("rpc") || requiresAria2("") {
		t.Errorf("unknown/empty modes should not require aria2c")
	}
}

// TestBuildAriaCmdThreads pins that the thread count drives both -x and -s
// flags. This is the contract the copy-to-clipboard flow relies on: the
// user's configured chunk count shows up verbatim in the command they paste.
func TestBuildAriaCmdThreads(t *testing.T) {
	cases := []struct {
		threads int
		wantX   string
		wantS   string
	}{
		{1, "-x1", "-s1"},
		{4, "-x4", "-s4"},
		{8, "-x8", "-s8"},
		{0, "-x4", "-s4"}, // zero clamps to default
		{16, "-x8", "-s8"}, // over-max clamps to 8
	}
	for _, tc := range cases {
		got := BuildAriaCmd("https://example.com/x.iso", "/tmp/x.iso", tc.threads)
		if !strings.Contains(got, tc.wantX) {
			t.Errorf("threads=%d: cmd %q missing %q", tc.threads, got, tc.wantX)
		}
		if !strings.Contains(got, tc.wantS) {
			t.Errorf("threads=%d: cmd %q missing %q", tc.threads, got, tc.wantS)
		}
	}
}

// TestDownloadModeConfigRoundtrip ensures the DownloadMode field survives a
// save/load cycle and is omitted from JSON when empty (so existing user
// configs stay clean).
func TestDownloadModeConfigRoundtrip(t *testing.T) {
	dir := t.TempDir()
	old := configPath
	configPath = func() string { return filepath.Join(dir, "cfg", "config.json") }
	defer func() { configPath = old }()

	cfg := Config{Language: "zh", DownloadMode: DlModeAria2Spawn}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	got := loadConfig()
	if got.DownloadMode != DlModeAria2Spawn {
		t.Errorf("DownloadMode roundtrip = %q, want %q", got.DownloadMode, DlModeAria2Spawn)
	}

	// Empty DownloadMode must not leak into the JSON body.
	b, err := json.Marshal(Config{Language: "zh"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "downloadMode") {
		t.Errorf("empty DownloadMode leaked into JSON: %s", string(b))
	}

	// A non-empty mode must appear.
	b, _ = json.Marshal(Config{Language: "zh", DownloadMode: DlModeCopyCmd})
	if !strings.Contains(string(b), `"downloadMode":"copy_cmd"`) {
		t.Errorf("non-empty DownloadMode missing from JSON: %s", string(b))
	}
}

// TestDlModeOrder is a cheap guard that the UI Segmented index maps to the
// three expected persisted values in order. If someone reorders the slice,
// old user configs would silently pick a different mode on next launch.
func TestDlModeOrder(t *testing.T) {
	if len(dlModeOrder) != 3 {
		t.Fatalf("dlModeOrder should have 3 entries, got %d", len(dlModeOrder))
	}
	want := []string{DlModeBuiltin, DlModeCopyCmd, DlModeAria2Spawn}
	for i, w := range want {
		if dlModeOrder[i] != w {
			t.Errorf("dlModeOrder[%d] = %q, want %q", i, dlModeOrder[i], w)
		}
	}
}
