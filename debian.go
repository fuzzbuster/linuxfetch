package main

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

func debianReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	vers := versionDirs(listingLinks(body))
	if len(vers) == 0 {
		return []string{"current"}, nil
	}
	sortVersionsDesc(vers)
	// Resolve "current": if it points to a version not already listed,
	// prepend it.
	if cur := resolveDebianCurrent(ctx, base); cur != "" && !containsString(vers, cur) {
		vers = append([]string{cur}, vers...)
	}
	return vers, nil
}

func resolveDebianCurrent(ctx context.Context, base string) string {
	body, err := httpGet(ctx, base+"current/amd64/iso-cd/")
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`debian-(\d+\.\d+\.\d+)-amd64-netinst\.iso`)
	for _, name := range files(listingLinks(body)) {
		if m := re.FindStringSubmatch(name); m != nil {
			return m[1]
		}
	}
	return ""
}

var debianIsoRe = regexp.MustCompile(`(?i)^debian-[0-9.]+-`)

func debianImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/" + url.PathEscape(arch) + "/iso-cd/"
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
			Kind:   debianKind(name),
		})
	}
	return imgs, nil
}

func debianKind(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "netinst"):
		return T("kind.netinst")
	case strings.Contains(low, "businesscard"):
		return T("kind.ncard")
	case strings.Contains(low, "dvd-1"):
		return T("kind.dvd1")
	case strings.Contains(low, "dvd-2"):
		return T("kind.dvd2")
	case strings.Contains(low, "dvd-3"):
		return T("kind.dvd3")
	case strings.Contains(low, "kde"):
		return T("kind.kde")
	case strings.Contains(low, "xfce"):
		return T("kind.xfce")
	case strings.Contains(low, "lxqt"):
		return T("kind.lxqt")
	case strings.Contains(low, "cinnamon"):
		return T("kind.cinnamon")
	case strings.Contains(low, "mac"):
		return T("kind.macNetinst")
	case strings.Contains(low, "live"):
		return T("kind.live")
	}
	return "ISO"
}
