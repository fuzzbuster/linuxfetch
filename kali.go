package main

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

var kaliVersionRe = regexp.MustCompile(`^kali-\d{4}\.\d+$`)

func kaliReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, h := range dirs(listingLinks(body)) {
		if kaliVersionRe.MatchString(h) {
			vers = append(vers, h)
		}
	}
	if len(vers) == 0 {
		return nil, Errf("err.noVersionsDir", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

func kaliImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/"
	body, err := httpGet(ctx, rb)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	if sb, err := httpGet(ctx, rb+"SHA256SUMS"); err == nil {
		sums = parseChecksums(sb)
	}
	var names []string
	for _, name := range files(listingLinks(body)) {
		if !strings.HasSuffix(strings.ToLower(name), ".iso") {
			continue
		}
		if !strings.Contains(name, "-"+arch+".iso") {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, Errf("err.kaliNoIso", release, arch)
	}
	urls := make([]string, len(names))
	for i, name := range names {
		urls[i] = rb + name
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(names))
	for _, name := range names {
		kind := "ISO"
		switch {
		case strings.Contains(name, "installer"):
			kind = T("kind.installer")
		case strings.Contains(name, "live"):
			kind = T("kind.live")
		}
		imgs = append(imgs, Image{
			Name:   name,
			URL:    rb + name,
			Size:   sizes[rb+name],
			SHA256: sums[name],
			Kind:   kind,
		})
	}
	return imgs, nil
}
