package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBootAutoLoadsReleases is the regression for: fresh app sat on an
// empty image list forever because nothing called loadReleases() until the
// user clicked a distro row or refresh. mainView must fire the initial
// load once the Services handle is wired up.
func TestBootAutoLoadsReleases(t *testing.T) {
	a := newApp()
	// Pre-seed the releases cache so loadReleases takes the synchronous
	// cache-hit path instead of making a real network request.
	d := distros[a.uiSel.distroIdx]
	base := a.currentBase(d)
	fetchCacheInst.putReleases(releaseCacheKey(d.ID, base), []string{"24.04.2"})
	defer fetchCacheInst.invalidateDistro(d.ID)

	if a.uiSel.bootLoaded {
		t.Fatal("bootLoaded should start false")
	}
	ter := ui.NewTester(a.view, 800, 600)
	ter.Frame()

	if !a.uiSel.bootLoaded {
		t.Fatal("bootLoaded should be set after the first frame")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.releaseStatus == StatusIdle {
		t.Fatalf("releaseStatus still idle after boot, want loading/ready/error")
	}
	if len(a.releases) == 0 {
		t.Fatal("releases should be populated after boot cache hit")
	}
}
