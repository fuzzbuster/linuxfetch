package main

import (
	"fmt"
	"sync/atomic"
)

// lang is the active UI language ("zh" or "en"). It defaults to Chinese and
// can be changed at runtime (settings page) via SetLang. It is read from
// background goroutines too (the downloader formats its error messages with
// T), so the value must be safe for concurrent reads and writes.
var lang atomic.Value

func init() {
	lang.Store("zh")
}

// currentLang returns the active language code, defaulting to Chinese.
func currentLang() string {
	if s, ok := lang.Load().(string); ok {
		return s
	}
	return "zh"
}

// locales holds every user-facing string in both supported languages. The
// tables live in i18n_zh.go and i18n_en.go; this map just joins them so T()
// stays a single lookup. Keys are stable identifiers; format strings use fmt
// verbs and are rendered with Tf.
var locales = map[string]map[string]string{
	"zh": zhLocales,
	"en": enLocales,
}

// T returns the translation of key in the active language. A missing key
// falls back to Chinese, then to the key itself so gaps stay visible.
func T(key string) string {
	if m, ok := locales[currentLang()]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	if s, ok := locales["zh"][key]; ok {
		return s
	}
	return key
}

// Tf formats the translation of key with the given arguments.
func Tf(key string, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}

// Errf returns an error whose message is the formatted translation of key.
func Errf(key string, args ...any) error {
	return fmt.Errorf("%s", Tf(key, args...))
}

// SetLang switches the UI language ("zh" or "en").
func SetLang(l string) {
	if _, ok := locales[l]; ok {
		lang.Store(l)
	}
}

// versionDisplay localizes a version string for the dropdown (e.g. the
// canonical "Tumbleweed" becomes "Tumbleweed（滚动版）" in Chinese). The raw
// value is always passed to the source functions.
func versionDisplay(v string) string {
	if v == opensuseTumbleweed {
		return T("vers.tumbleweed")
	}
	return v
}

// rawVersion maps a displayed version back to its canonical value.
func rawVersion(disp string, opts []string) string {
	for i, d := range versionDisplays(opts) {
		if d == disp {
			return opts[i]
		}
	}
	return disp
}

func versionDisplays(vals []string) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = versionDisplay(v)
	}
	return out
}

// distroTagline localizes the sidebar tagline of a distro.
func distroTagline(d *Distro) string {
	return T("distro.tagline." + d.ID)
}
