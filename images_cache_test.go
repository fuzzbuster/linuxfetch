package main

import (
	"testing"
)

// TestLoadImagesUsesCache is the regression for: getImages/putImages were
// defined in cache.go but loadImages never called them, so every distro /
// version / arch switch re-hit the network even within the TTL. A warm
// cache must make loadImages flip to StatusReady synchronously.
func TestLoadImagesUsesCache(t *testing.T) {
	a := newApp()
	a.uiSel.distroIdx = 0 // ubuntu
	a.uiSel.mirrorID = "official"
	a.uiSel.arch = "amd64"
	a.uiSel.release = "24.04.2"

	d := distros[0]
	base := a.currentBase(d)
	key := imageCacheKey(d.ID, base, "24.04.2", "amd64", currentLang())
	warm := []Image{{Name: "cached.iso", Size: 111}}
	fetchCacheInst.putImages(key, warm)
	defer fetchCacheInst.invalidateDistro(d.ID)

	a.loadImages()

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.imageStatus != StatusReady {
		t.Fatalf("imageStatus = %v, want ready from cache", a.imageStatus)
	}
	if len(a.images) != 1 || a.images[0].Name != "cached.iso" {
		t.Fatalf("images = %+v, want the cached slice", a.images)
	}
}
