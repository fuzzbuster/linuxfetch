package main

import (
	"strings"
	"testing"
)

// TestI18nKeys ensures every key is present in both locales and that T never
// falls back to the raw key for a known key in either language.
func TestI18nKeys(t *testing.T) {
	zh, en := locales["zh"], locales["en"]
	if len(zh) != len(en) {
		t.Errorf("locale size mismatch: zh=%d en=%d", len(zh), len(en))
	}
	for k := range zh {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q missing in en", k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("key %q missing in zh", k)
		}
	}
	for k, v := range zh {
		if strings.Contains(v, "%") && !strings.Contains(k, "line") && !strings.Contains(k, "typeSize") && !strings.Contains(k, "chooseDir") && !strings.Contains(k, "desktopOf") && !strings.Contains(k, "eta.") && !strings.Contains(k, "ago.") && !strings.Contains(k, "stale.") {
			// format strings are allowed only where designed; ensure args exist
			if !strings.Contains(v, "%s") && !strings.Contains(v, "%v") {
				t.Errorf("zh key %q has unexpected format verb: %q", k, v)
			}
		}
	}
	// Fallback behavior: an unknown key returns the key itself.
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key fallback = %q", got)
	}
}

// TestVersionDisplayRoundtrip checks the Tumbleweed label mapping.
func TestVersionDisplayRoundtrip(t *testing.T) {
	SetLang("zh")
	if got := versionDisplay(opensuseTumbleweed); got != "Tumbleweed（滚动版）" {
		t.Errorf("zh display = %q", got)
	}
	SetLang("en")
	if got := versionDisplay(opensuseTumbleweed); got != "Tumbleweed (rolling)" {
		t.Errorf("en display = %q", got)
	}
	opts := []string{opensuseTumbleweed, "16.1"}
	disp := versionDisplays(opts)
	if rawVersion(disp[0], opts) != opensuseTumbleweed {
		t.Errorf("rawVersion roundtrip = %q", rawVersion(disp[0], opts))
	}
	if rawVersion("16.1", opts) != "16.1" {
		t.Errorf("plain version mangled: %q", rawVersion("16.1", opts))
	}
	SetLang("zh")
}

// TestSetLangRejectsUnknown keeps SetLang conservative.
func TestSetLangRejectsUnknown(t *testing.T) {
	SetLang("ja")
	if currentLang() != "zh" {
		t.Errorf("invalid lang accepted: %q", currentLang())
	}
}

// TestDistroTaglineEnglishNoChinese is the regression for: the main-pane
// distro header rendered d.Tagline (a hardcoded Chinese string from
// distros.json) instead of the i18n key, so the subtitle stayed Chinese in
// English mode. Every distro's en tagline must be non-empty and contain no
// CJK characters.
func TestDistroTaglineEnglishNoChinese(t *testing.T) {
	SetLang("en")
	defer SetLang("zh")
	for _, d := range distros {
		got := distroTagline(d)
		if got == "" {
			t.Errorf("en tagline for %s is empty", d.ID)
			continue
		}
		for _, r := range got {
			if r >= 0x4E00 && r <= 0x9FFF {
				t.Errorf("en tagline for %s still contains Chinese: %q", d.ID, got)
				break
			}
		}
	}
}

// TestLangConcurrent is the regression for a data race on the active
// language: the downloader formats error messages with T/Tf on its own
// goroutine while the UI thread calls SetLang. Run with -race.
func TestLangConcurrent(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			_ = T("app.tagline")
			_ = Tf("dl.line.progress", "a", "b", "c", "d")
		}
	}()
	for i := 0; i < 2000; i++ {
		SetLang("en")
		SetLang("zh")
	}
	<-done
	SetLang("zh")
}

// TestETALocalized verifies the ETA text follows the active language instead
// of hardcoding Chinese (regression for humanETA).
func TestETALocalized(t *testing.T) {
	SetLang("zh")
	if got := humanETA(90); got != "1 分 30 秒" {
		t.Errorf("zh ETA = %q", got)
	}
	if got := humanETA(5); got != "5 秒" {
		t.Errorf("zh short ETA = %q", got)
	}
	if got := humanETA(7500); got != "2 小时 5 分" {
		t.Errorf("zh long ETA = %q", got)
	}
	SetLang("en")
	if got := humanETA(90); got != "1 m 30 s" {
		t.Errorf("en ETA = %q", got)
	}
	if got := humanETA(5); got != "5 s" {
		t.Errorf("en short ETA = %q", got)
	}
	if got := humanETA(7500); got != "2 h 5 m" {
		t.Errorf("en long ETA = %q", got)
	}
	if got := humanETA(0); got != "—" {
		t.Errorf("zero ETA = %q", got)
	}
	SetLang("zh")
}
