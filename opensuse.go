package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// ---------------------------------------------------------------------------
// openSUSE — Leap (distribution/leap) + Tumbleweed (tumbleweed/iso)
// ---------------------------------------------------------------------------

const opensuseTumbleweed = "Tumbleweed"

// opensuseTWRoot derives the Tumbleweed root from the Leap base: both live
// under the same site root (…/distribution/leap vs …/tumbleweed).
func opensuseTWRoot(base string) string {
	if i := strings.LastIndex(base, "distribution/leap/"); i >= 0 {
		return base[:i] + "tumbleweed/"
	}
	return "https://download.opensuse.org/tumbleweed/"
}

func opensuseReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	vers := versionDirs(listingLinks(body))
	sortVersionsDesc(vers)
	if len(vers) == 0 {
		// The official leap root is now a landing page without links;
		// fall back to the documented stable Leap versions.
		for _, v := range d.ReferenceVersions {
			if !strings.Contains(v, "Tumbleweed") {
				vers = append(vers, v)
			}
		}
	}
	rels := []string{opensuseTumbleweed}
	rels = append(rels, vers...)
	return rels, nil
}

func opensuseImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	if strings.Contains(release, "Tumbleweed") {
		return opensuseTumbleweedImages(ctx, opensuseTWRoot(base), arch)
	}
	// openSUSE serves some directories as JavaScript tables; try the plain
	// HTML listing first and fall back to the documented stable file names.
	rb := base + url.PathEscape(release) + "/iso/"
	var urls []string
	if body, err := httpGet(ctx, rb); err == nil {
		for _, name := range files(listingLinks(body)) {
			if !strings.HasSuffix(strings.ToLower(name), ".iso") {
				continue
			}
			if !strings.Contains(name, "-"+arch+"-") && !strings.HasSuffix(name, "-"+arch+".iso") {
				continue
			}
			urls = append(urls, rb+name)
		}
	}
	// Fallback: documented stable names for Leap Media files.
	if len(urls) == 0 {
		for _, kind := range []string{"DVD", "NET"} {
			name := fmt.Sprintf("openSUSE-Leap-%s-%s-%s-Media.iso", release, kind, arch)
			urls = append(urls, rb+name)
		}
	}
	if len(urls) == 0 {
		return nil, Errf("err.leapNoIso", release, arch)
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(urls))
	for _, u := range urls {
		if sizes[u] < 0 {
			continue // stable-name probes that do not resolve are dropped
		}
		imgs = append(imgs, Image{
			Name: filepath.Base(u),
			URL:  u,
			Size: sizes[u],
			Kind: opensuseKind(filepath.Base(u)),
		})
	}
	if len(imgs) == 0 {
		return nil, Errf("err.leapNoIso", release, arch)
	}
	return imgs, nil
}

func opensuseTumbleweedImages(ctx context.Context, base, arch string) ([]Image, error) {
	// The directory listing is a JavaScript table; openSUSE documents the
	// stable "Current" alias that always points to the newest snapshot.
	// The ISOs live under the iso/ subdirectory of the tumbleweed root.
	names := []string{
		"openSUSE-Tumbleweed-DVD-" + arch + "-Current.iso",
		"openSUSE-Tumbleweed-NET-" + arch + "-Current.iso",
	}
	urls := make([]string, len(names))
	for i, name := range names {
		urls[i] = base + "iso/" + name
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(urls))
	for i, name := range names {
		if sizes[urls[i]] < 0 {
			continue
		}
		imgs = append(imgs, Image{
			Name: name,
			URL:  urls[i],
			Size: sizes[urls[i]],
			Kind: opensuseKind(name),
		})
	}
	if len(imgs) == 0 {
		return nil, Errf("err.twNoIso", arch)
	}
	return imgs, nil
}

func opensuseKind(name string) string {
	if strings.Contains(name, "-NET-") {
		return T("kind.netinst")
	}
	return T("kind.fullDvd")
}
