package main

import (
	"context"
	"net/url"
	"strings"
)

// ---------------------------------------------------------------------------
// Linux Mint — linuxmint/stable (official kernel.org mirror or a mirror)
// ---------------------------------------------------------------------------

var mintDesktops = []string{"cinnamon", "xfce", "mate"}

func mintReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	vers := versionDirs(listingLinks(body))
	if len(vers) == 0 {
		return nil, Errf("err.noVersionsDir", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

func mintImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/"
	body, err := httpGet(ctx, rb)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	for _, f := range []string{"SHA256SUMS", "sha256sum.txt"} {
		if sb, err := httpGet(ctx, rb+f); err == nil {
			if m := parseChecksums(sb); len(m) > 0 {
				sums = m
				break
			}
		}
	}
	type cand struct {
		url  string
		name string
		kind string
	}
	var cands []cand
	// The official kernel.org mirror serves the ISOs flat in the version
	// directory; other mirrors may keep each desktop in its own subdir.
	for _, name := range files(listingLinks(body)) {
		if !strings.HasSuffix(strings.ToLower(name), ".iso") {
			continue
		}
		de := ""
		for _, cand := range mintDesktops {
			if strings.Contains(name, "-"+cand+"-") {
				de = cand
				break
			}
		}
		if de == "" {
			continue
		}
		cands = append(cands, cand{rb + name, name, Tf("kind.desktopOf", strings.ToUpper(de[:1])+de[1:])})
	}
	if len(cands) == 0 {
		for _, de := range mintDesktops {
			deb, err := httpGet(ctx, rb+de+"/")
			if err != nil {
				continue
			}
			for _, name := range files(hrefs(deb)) {
				if !strings.HasSuffix(strings.ToLower(name), ".iso") {
					continue
				}
				cands = append(cands, cand{rb + de + "/" + name, name, Tf("kind.desktopOf", strings.ToUpper(de[:1])+de[1:])})
			}
		}
	}
	if len(cands) == 0 {
		return nil, Errf("err.mintNoIso", release)
	}
	urls := make([]string, len(cands))
	for i, cd := range cands {
		urls[i] = cd.url
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(cands))
	for _, cd := range cands {
		imgs = append(imgs, Image{
			Name:   cd.name,
			URL:    cd.url,
			Size:   sizes[cd.url],
			SHA256: sums[cd.name],
			Kind:   cd.kind,
		})
	}
	return imgs, nil
}

// ---------------------------------------------------------------------------
// Kali — kali-images directory listings
// ---------------------------------------------------------------------------
