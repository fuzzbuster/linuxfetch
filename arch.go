package main

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type archJSON struct {
	Version  int `json:"version"`
	Releases []struct {
		Version   string `json:"version"`
		ISOURL    string `json:"iso_url"`
		SHA256Sum string `json:"sha256_sum"`
		Torrent   struct {
			FileLength int64 `json:"file_length"`
		} `json:"torrent"`
	} `json:"releases"`
}

var (
	archCacheMu  sync.Mutex
	archCacheAt  time.Time
	archCacheVal archJSON
)

func archEntries(ctx context.Context) (archJSON, error) {
	archCacheMu.Lock()
	defer archCacheMu.Unlock()
	if archCacheVal.Releases != nil && time.Since(archCacheAt) < 15*time.Minute {
		return archCacheVal, nil
	}
	body, err := httpGet(ctx, "https://archlinux.org/releng/releases/json/")
	if err != nil {
		return archJSON{}, err
	}
	var doc archJSON
	if err := json.Unmarshal(body, &doc); err != nil {
		return archJSON{}, Errf("err.archJSON", err)
	}
	archCacheVal, archCacheAt = doc, time.Now()
	return doc, nil
}

var archDateRe = regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)

func archReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	if base == d.Origin {
		doc, err := archEntries(ctx)
		if err != nil {
			return nil, err
		}
		var vers []string
		for _, r := range doc.Releases {
			if r.ISOURL != "" {
				vers = append(vers, r.Version)
			}
		}
		if len(vers) == 0 {
			return nil, Errf("err.archNoReleases")
		}
		sortVersionsDesc(vers)
		return vers, nil
	}
	// Mirror: iso/ contains dated snapshot dirs and a "latest" alias.
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, h := range dirs(listingLinks(body)) {
		if archDateRe.MatchString(h) {
			vers = append(vers, h)
		}
	}
	sortVersionsDesc(vers)
	vers = append([]string{"latest"}, vers...)
	return vers, nil
}

func archImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	if base == d.Origin {
		doc, err := archEntries(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range doc.Releases {
			if r.Version != release {
				continue
			}
			name := filepath.Base(r.ISOURL)
			return []Image{{
				Name:   name,
				URL:    "https://archlinux.org" + r.ISOURL,
				Size:   r.Torrent.FileLength,
				SHA256: strings.ToLower(r.SHA256Sum),
				Kind:   T("kind.officialIso"),
			}}, nil
		}
		return nil, Errf("err.archNoVersion", release)
	}
	// Mirror: iso/<release>/*.iso (+ sha256sums.txt when present).
	rb := base + url.PathEscape(release) + "/"
	body, err := httpGet(ctx, rb)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	if sb, err := httpGet(ctx, rb+"sha256sums.txt"); err == nil {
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
		return nil, Errf("err.archMirrorNoIso", arch, rb)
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
			Kind:   T("kind.officialIso"),
		})
	}
	return imgs, nil
}
