package main

import "testing"

// TestStatusLinePriority pins the status bar priority: banner (in-flight)
// first, fetch errors before download state, download state before idle.
// The download state is shown bare (no "status:" prefix) — the status bar
// label already says what the line is about.
func TestStatusLinePriority(t *testing.T) {
	a := newApp()
	if got := a.statusLine(StatusReady, "", StatusReady, "", "", nil); got != T("status.ready") {
		t.Errorf("idle line = %q", got)
	}
	if got := a.statusLine(StatusError, "boom", StatusReady, "", "", nil); got != T("status.versionFetchFailed")+"boom" {
		t.Errorf("rel error line = %q", got)
	}
	dl := newDownload(Image{Name: "x.iso"}, "/tmp", noopServices{}, "ubuntu")
	if got := a.statusLine(StatusReady, "", StatusError, "imgboom", "", dl); got != T("status.imageFetchFailed")+"imgboom" {
		t.Errorf("img error must outrank download state, got %q", got)
	}
	if got := a.statusLine(StatusLoading, "", StatusLoading, "", "banner-now", nil); got != "banner-now" {
		t.Errorf("banner line = %q", got)
	}
	if got := a.statusLine(StatusReady, "", StatusReady, "", "", dl); got != T("dl.status.waiting") {
		t.Errorf("download line = %q", got)
	}
}
