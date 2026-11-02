package main

import (
	"strings"
	"sync"
	"time"
)

// cacheTTL bounds how long a fetched release/image list stays usable. Long
// enough that switching back to a previously visited source renders
// instantly, short enough that stale releases do not linger.
const cacheTTL = 15 * time.Minute

// fetchCache caches release and image lists keyed by the exact (distro,
// source, release, arch) scope the app requested. Only the app-level loaders
// read and write it; the per-distro discovery functions stay stateless so
// live tests always hit the network.
type fetchCache struct {
	mu   sync.Mutex
	rels map[string]cachedReleases
	imgs map[string]cachedImages
}

type cachedReleases struct {
	at   time.Time
	rels []string
}

type cachedImages struct {
	at   time.Time
	imgs []Image
}

var fetchCacheInst = &fetchCache{
	rels: make(map[string]cachedReleases),
	imgs: make(map[string]cachedImages),
}

func releaseCacheKey(distroID, base string) string {
	return distroID + "\x00" + base
}

func imageCacheKey(distroID, base, release, arch, lang string) string {
	return distroID + "\x00" + base + "\x00" + release + "\x00" + arch + "\x00" + lang
}

func (fc *fetchCache) getReleases(key string) ([]string, bool) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	it, ok := fc.rels[key]
	if !ok || time.Since(it.at) > cacheTTL {
		return nil, false
	}
	return append([]string(nil), it.rels...), true
}

func (fc *fetchCache) putReleases(key string, rels []string) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.rels[key] = cachedReleases{at: time.Now(), rels: append([]string(nil), rels...)}
}

func (fc *fetchCache) getImages(key string) ([]Image, bool) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	it, ok := fc.imgs[key]
	if !ok || time.Since(it.at) > cacheTTL {
		return nil, false
	}
	return append([]Image(nil), it.imgs...), true
}

func (fc *fetchCache) putImages(key string, imgs []Image) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.imgs[key] = cachedImages{at: time.Now(), imgs: append([]Image(nil), imgs...)}
}

// invalidateDistro drops every cached entry of one distro. The UI calls it
// from the refresh button so a manual "re-fetch" bypasses the TTL and hits
// the network again.
func (fc *fetchCache) invalidateDistro(distroID string) {
	prefix := distroID + "\x00"
	fc.mu.Lock()
	defer fc.mu.Unlock()
	for k := range fc.rels {
		if strings.HasPrefix(k, prefix) {
			delete(fc.rels, k)
		}
	}
	for k := range fc.imgs {
		if strings.HasPrefix(k, prefix) {
			delete(fc.imgs, k)
		}
	}
}
