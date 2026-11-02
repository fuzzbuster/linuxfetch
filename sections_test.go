package main

import "testing"

// TestShowRefPill is the regression for: the "⚠ reference versions" pill
// flickered on every distro switch because it lit up during StatusLoading
// and on the idle first frame. It must only appear when we are truly
// serving built-in reference data (live fetch failed, or live list came
// back empty).
func TestShowRefPill(t *testing.T) {
	cases := []struct {
		name   string
		status Status
		count  int
		want   bool
	}{
		{"idle empty", StatusIdle, 0, false},
		{"loading", StatusLoading, 0, false},
		{"ready with list", StatusReady, 3, false},
		{"error", StatusError, 0, true},
		{"error with stale list", StatusError, 3, true},
		{"ready empty list", StatusReady, 0, true},
	}
	for _, tc := range cases {
		if got := showRefPill(tc.status, tc.count); got != tc.want {
			t.Errorf("%s: showRefPill = %v, want %v", tc.name, got, tc.want)
		}
	}
}
