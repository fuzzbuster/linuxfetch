package main

import (
	"context"
	"sync"
	"time"
)

// Image is one downloadable file (usually an ISO) with optional metadata.
type Image struct {
	Name   string
	URL    string
	Size   int64  // -1 when unknown
	SHA256 string // "" when unknown
	Kind   string // human label: 桌面版 / 服务器 / 网络安装 …
}

// Distro describes one Linux distribution and how to discover its
// releases and images. Every source function receives the active base URL
// (the selected mirror's root for this distro), so the same discovery code
// works for the official source and for each mirror that carries the
// distro. Functions that rely on an official JSON API detect the official
// base (d.Origin) and fall back to directory parsing on mirrors.
//
// The data fields (Origin, MirrorPaths, ReferenceVersions, Archs, …) are
// loaded from distros.json via distros.go; the discovery functions are
// looked up by name in the registries there.
type Distro struct {
	ID      string
	Name    string
	Home    string
	Origin  string // official base URL
	Archs   []string
	// MirrorPaths maps a mirror site ID to the path of this distro's files
	// under that site's root (no leading/trailing slash). Missing sites are
	// not offered for this distro.
	MirrorPaths map[string]string
	// ReferenceVersions is the offline fallback list shown in the version
	// dropdown when the live release list cannot be fetched.
	ReferenceVersions []string

	Releases func(ctx context.Context, d *Distro, base string) ([]string, error)
	Images   func(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error)
}

// probeSizes resolves the sizes of many URLs concurrently with a bounded
// worker pool, so an image list with several ISOs no longer waits for serial
// HEAD requests (which can take 15s each on slow mirrors). Every URL starts
// at -1 (unknown); successful probes overwrite it. Two attempts per URL with
// a 6s cap: flaky mirrors (e.g. download.opensuse.org) reset connections
// transiently, and the first probe often fails while the second succeeds.
func probeSizes(ctx context.Context, urls []string) map[string]int64 {
	out := make(map[string]int64, len(urls))
	for _, u := range urls {
		out[u] = -1
	}
	if len(urls) == 0 {
		return out
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, u := range urls {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			for attempt := 0; attempt < 2; attempt++ {
				cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
				v, err := headSize(cctx, probeClient, u)
				cancel()
				if err == nil && v > 0 {
					mu.Lock()
					out[u] = v
					mu.Unlock()
					return
				}
			}
		}(u)
	}
	wg.Wait()
	return out
}
