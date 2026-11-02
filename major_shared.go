package main

import (
	"context"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// Major-based sources: Rocky, AlmaLinux, CentOS Stream
// ---------------------------------------------------------------------------

// majorVersionDirRe matches major ("10") and point ("10.2") version
// directories: official roots list both, mirrors usually only the point
// releases. Beta dirs ("10.3-beta") are excluded.
var majorVersionDirRe = regexp.MustCompile(`^\d+(\.\d+)*$`)

func majorDirsReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, h := range dirs(listingLinks(body)) {
		if majorVersionDirRe.MatchString(h) {
			vers = append(vers, h)
		}
	}
	if len(vers) == 0 {
		return nil, Errf("err.noVersionDirs", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

func majorIsoImages(ctx context.Context, base, prefix string, kindFn func(string) string) ([]Image, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	// Rocky/Alma publish "CHECKSUM" in "SHA256 (file) = hash" form;
	// CentOS Stream publishes "SHA256SUM" in the same form.
	for _, f := range []string{"CHECKSUM", "SHA256SUM"} {
		if sb, err := httpGet(ctx, base+f); err == nil {
			if m := parseParenChecksums(sb); len(m) > 0 {
				sums = m
				break
			}
			if m := parseChecksums(sb); len(m) > 0 {
				sums = m
				break
			}
		}
	}
	if kindFn == nil {
		kindFn = func(name string) string { return majorIsoKind(name) }
	}
	var names []string
	for _, name := range files(listingLinks(body)) {
		if !strings.HasSuffix(strings.ToLower(name), ".iso") {
			continue
		}
		if strings.Contains(name, "-latest-") {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, Errf("err.noIsoUnder", base)
	}
	urls := make([]string, len(names))
	for i, name := range names {
		urls[i] = base + name
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(names))
	for _, name := range names {
		imgs = append(imgs, Image{
			Name:   name,
			URL:    base + name,
			Size:   sizes[base+name],
			SHA256: sums[name],
			Kind:   kindFn(name),
		})
	}
	return imgs, nil
}

func majorIsoKind(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "dvd1"):
		return T("kind.fullDvd")
	case strings.Contains(low, "dvd2"):
		return T("kind.dvd2")
	case strings.Contains(low, "boot"):
		return T("kind.minboot")
	case strings.Contains(low, "minimal"):
		return T("kind.mininstall")
	case strings.Contains(low, "live"):
		return T("kind.live")
	case strings.Contains(low, "netinst"):
		return T("kind.netinst")
	}
	return "ISO"
}
