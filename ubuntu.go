package main

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// Ubuntu — releases.ubuntu.com directory listings
// ---------------------------------------------------------------------------

func ubuntuReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	vers := versionDirs(listingLinks(body))
	if len(vers) == 0 {
		return nil, Errf("err.noVersionDirs", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

var ubuntuIsoRe = regexp.MustCompile(`(?i)^ubuntu-[0-9.]+-[a-z-]+-(amd64|arm64)\.iso$`)

func ubuntuImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/"
	body, err := httpGet(ctx, rb)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	if sb, err := httpGet(ctx, rb+"SHA256SUMS"); err == nil {
		sums = parseChecksums(sb)
	}
	seen := map[string]bool{}
	var names []string
	for _, name := range files(listingLinks(body)) {
		if !strings.HasSuffix(strings.ToLower(name), ".iso") || seen[name] {
			continue
		}
		if !strings.Contains(name, "-"+arch+".iso") {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, Errf("err.noIsoArch", arch, rb)
	}
	urls := make([]string, len(names))
	for i, name := range names {
		urls[i] = rb + name
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(names))
	for _, name := range names {
		imgs = append(imgs, Image{
			Name:   name,
			URL:    rb + name,
			Size:   sizes[rb+name],
			SHA256: sums[name],
			Kind:   ubuntuKind(name),
		})
	}
	return imgs, nil
}

func ubuntuKind(name string) string {
	switch {
	case strings.Contains(name, "desktop"):
		return T("kind.desktop")
	case strings.Contains(name, "live-server"):
		return T("kind.serverLive")
	case strings.Contains(name, "legacy-server"):
		return T("kind.serverOld")
	case strings.Contains(name, "server"):
		return T("kind.server")
	case strings.Contains(name, "base"):
		return T("kind.base")
	}
	return "ISO"
}

// ---------------------------------------------------------------------------
// Debian — cdimage.debian.org directory listings
// ---------------------------------------------------------------------------
