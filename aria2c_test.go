package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuildAriaCmd checks the composed command line: the URL, output dir and
// filename appear verbatim, and the thread count drives both -x and -s.
func TestBuildAriaCmd(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		outPath string
		threads int
		wantX   string
	}{
		{"default threads", "https://example.com/ubuntu.iso", "/home/user/Downloads/ubuntu.iso", 0, "-x4"},
		{"four threads", "https://example.com/ubuntu.iso", "/home/user/Downloads/ubuntu.iso", 4, "-x4 -s4"},
		{"eight threads clamped", "https://example.com/x.iso", "/tmp/x.iso", 16, "-x8 -s8"},
		{"negative clamped to default", "https://example.com/x.iso", "/tmp/x.iso", -3, "-x4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildAriaCmd(tc.url, tc.outPath, tc.threads)
			if !strings.Contains(got, tc.wantX) {
				t.Errorf("cmd = %q, want substring %q", got, tc.wantX)
			}
			if !strings.Contains(got, "-k1M") {
				t.Errorf("cmd missing -k1M: %q", got)
			}
			dir := filepath.Dir(tc.outPath)
			base := filepath.Base(tc.outPath)
			if !strings.Contains(got, dir) {
				t.Errorf("cmd missing output dir %q: %q", dir, got)
			}
			if !strings.Contains(got, base) {
				t.Errorf("cmd missing output name %q: %q", base, got)
			}
			if !strings.Contains(got, tc.url) {
				t.Errorf("cmd missing URL %q: %q", tc.url, got)
			}
			if !strings.HasPrefix(got, "aria2c ") {
				t.Errorf("cmd should start with aria2c: %q", got)
			}
		})
	}
}

// TestBuildAriaCmdQuotesSpaces ensures paths with spaces are shell-quoted so
// the resulting command line remains a single argv after word-splitting.
func TestBuildAriaCmdQuotesSpaces(t *testing.T) {
	got := BuildAriaCmd("https://example.com/a b.iso", "/home/user/My Downloads/a b.iso", 4)
	if !strings.Contains(got, "'/home/user/My Downloads'") {
		t.Errorf("dir not quoted: %q", got)
	}
	if !strings.Contains(got, "'a b.iso'") {
		t.Errorf("name not quoted: %q", got)
	}
}

// TestAria2cAvailableWhenMissing forces an empty PATH so LookPath cannot
// find aria2c, and asserts the function returns an error rather than a
// version string. This is the only test that does not rely on the host
// actually having aria2c installed.
func TestAria2cAvailableWhenMissing(t *testing.T) {
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir()) // empty dir on PATH → no binaries
	defer os.Setenv("PATH", oldPath)
	// t.Setenv cannot be used in parallel tests, but we don't run in parallel.

	_, err := aria2cAvailable()
	if err == nil {
		t.Fatal("expected error when aria2c is not on PATH, got nil")
	}
	if !strings.Contains(err.Error(), "aria2c") {
		t.Errorf("error should mention aria2c: %v", err)
	}
}

// TestAriaConfigRoundtrip ensures the new RPC fields survive a save/load
// cycle through config.json.
func TestAriaConfigRoundtrip(t *testing.T) {
	dir := t.TempDir()
	old := configPath
	configPath = func() string { return filepath.Join(dir, "cfg", "config.json") }
	defer func() { configPath = old }()

	cfg := Config{
		Language:       "zh",
		AriaRpcURL:     "http://127.0.0.1:6800/jsonrpc",
		AriaRpcSecret:  "mytoken",
		AriaAutoVerify: true,
	}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	got := loadConfig()
	if got.AriaRpcURL != "http://127.0.0.1:6800/jsonrpc" {
		t.Errorf("RpcURL roundtrip = %q", got.AriaRpcURL)
	}
	if got.AriaRpcSecret != "mytoken" {
		t.Errorf("RpcSecret roundtrip = %q", got.AriaRpcSecret)
	}
	if !got.AriaAutoVerify {
		t.Errorf("AutoVerify roundtrip = false")
	}

	// Empty optional fields must not be written into the JSON so the file
	// stays clean for users who never touch aria2c settings.
	b, _ := json.Marshal(Config{Language: "zh"})
	if strings.Contains(string(b), "ariaRpcUrl") {
		t.Errorf("empty optional field leaked into JSON: %s", string(b))
	}
}

// TestTailEmptyProc guards the zero-value nil receiver path: Tail must not
// panic on a nil *aria2cProc.
func TestTailEmptyProc(t *testing.T) {
	var p *aria2cProc
	if got := p.Tail(10); got != "" {
		t.Errorf("nil proc Tail = %q", got)
	}
	if err := p.Stop(); err != nil {
		t.Errorf("nil proc Stop returned error: %v", err)
	}
}
