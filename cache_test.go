package main

import (
	"testing"
	"time"
)

// TestFetchCacheReleases covers the release cache round trip and the copy
// semantics: callers must never be able to poison cached lists by mutating
// the returned slice.
func TestFetchCacheReleases(t *testing.T) {
	fc := &fetchCache{rels: map[string]cachedReleases{}, imgs: map[string]cachedImages{}}
	key := releaseCacheKey("ubuntu", "https://example.com/")
	if _, ok := fc.getReleases(key); ok {
		t.Fatal("cache miss expected before put")
	}
	fc.putReleases(key, []string{"24.04", "25.10"})
	got, ok := fc.getReleases(key)
	if !ok || len(got) != 2 || got[0] != "24.04" {
		t.Fatalf("cache hit = %v, %v", got, ok)
	}
	got[0] = "hacked"
	if again, _ := fc.getReleases(key); again[0] != "24.04" {
		t.Fatalf("cache leaked mutation: %v", again)
	}
}

// TestFetchCacheImagesRoundtrip covers the image cache round trip.
func TestFetchCacheImagesRoundtrip(t *testing.T) {
	fc := &fetchCache{rels: map[string]cachedReleases{}, imgs: map[string]cachedImages{}}
	key := imageCacheKey("debian", "https://example.com/", "current", "amd64", "zh")
	fc.putImages(key, []Image{{Name: "a.iso", Size: 123}})
	got, ok := fc.getImages(key)
	if !ok || len(got) != 1 || got[0].Name != "a.iso" {
		t.Fatalf("images cache hit = %v, %v", got, ok)
	}
}

// TestFetchCacheExpiry makes sure entries older than cacheTTL miss again.
func TestFetchCacheExpiry(t *testing.T) {
	fc := &fetchCache{rels: map[string]cachedReleases{}, imgs: map[string]cachedImages{}}
	key := releaseCacheKey("x", "y")
	fc.putReleases(key, []string{"1"})
	fc.rels[key] = cachedReleases{at: time.Now().Add(-cacheTTL - time.Minute), rels: []string{"1"}}
	if _, ok := fc.getReleases(key); ok {
		t.Fatal("expired entry must miss")
	}
}

// TestFetchCacheInvalidateDistro checks that the manual refresh only drops
// the current distro's entries, leaving other distros untouched.
func TestFetchCacheInvalidateDistro(t *testing.T) {
	fc := &fetchCache{rels: map[string]cachedReleases{}, imgs: map[string]cachedImages{}}
	fc.putReleases(releaseCacheKey("ubuntu", "a"), []string{"1"})
	fc.putReleases(releaseCacheKey("ubuntu", "b"), []string{"2"})
	fc.putImages(imageCacheKey("ubuntu", "a", "24.04", "amd64", "zh"), []Image{{Name: "x"}})
	fc.putReleases(releaseCacheKey("debian", "a"), []string{"3"})
	fc.invalidateDistro("ubuntu")
	if _, ok := fc.getReleases(releaseCacheKey("ubuntu", "a")); ok {
		t.Fatal("ubuntu/a must be invalidated")
	}
	if _, ok := fc.getReleases(releaseCacheKey("ubuntu", "b")); ok {
		t.Fatal("ubuntu/b must be invalidated")
	}
	if _, ok := fc.getImages(imageCacheKey("ubuntu", "a", "24.04", "amd64", "zh")); ok {
		t.Fatal("ubuntu images must be invalidated")
	}
	if got, ok := fc.getReleases(releaseCacheKey("debian", "a")); !ok || got[0] != "3" {
		t.Fatal("other distro must survive invalidation")
	}
}
