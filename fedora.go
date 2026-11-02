package main

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Fedora — official JSON API (getfedora.org/releases.json); on mirrors the
// releases/<ver>/<variant>/<arch>/iso/ directory layout.
// ---------------------------------------------------------------------------

type fedoraEntry struct {
	Version    string `json:"version"`
	Arch       string `json:"arch"`
	Link       string `json:"link"`
	Variant    string `json:"variant"`
	Subvariant string `json:"subvariant"`
	SHA256     string `json:"sha256"`
	Size       string `json:"size"`
}

var (
	fedoraCacheMu  sync.Mutex
	fedoraCacheAt  time.Time
	fedoraCacheVal []fedoraEntry
)

func fedoraEntries(ctx context.Context) ([]fedoraEntry, error) {
	fedoraCacheMu.Lock()
	defer fedoraCacheMu.Unlock()
	if fedoraCacheVal != nil && time.Since(fedoraCacheAt) < 15*time.Minute {
		return fedoraCacheVal, nil
	}
	body, err := httpGet(ctx, "https://getfedora.org/releases.json")
	if err != nil {
		return nil, err
	}
	var entries []fedoraEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, Errf("err.fedoraJSON", err)
	}
	fedoraCacheVal, fedoraCacheAt = entries, time.Now()
	return entries, nil
}

var fedoraDevLabelRe = regexp.MustCompile(`(?i)(beta|pre|rc|devel|rawhide)`)

func fedoraReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	if base == d.Origin {
		entries, err := fedoraEntries(ctx)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		var vers []string
		for _, e := range entries {
			if fedoraDevLabelRe.MatchString(e.Version) {
				continue
			}
			if !seen[e.Version] {
				seen[e.Version] = true
				vers = append(vers, e.Version)
			}
		}
		if len(vers) == 0 {
			return nil, Errf("err.fedoraNoStable")
		}
		sortVersionsDesc(vers)
		return vers, nil
	}
	// Mirror: parse the releases/<ver> directory names (single-number
	// version dirs like "44", not the X.Y form used elsewhere).
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, h := range dirs(listingLinks(body)) {
		if fedoraMirrorVersionRe.MatchString(h) {
			vers = append(vers, h)
		}
	}
	if len(vers) == 0 {
		return nil, Errf("err.noVersionDirs", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

var fedoraMirrorVersionRe = regexp.MustCompile(`^\d+$`)

// fedoraMirrorVariants are the edition/variant subdirectories scanned on
// mirrors; the common desktop and server flavors come first.
var fedoraMirrorVariants = []string{"Workstation", "Server", "KDE", "Everything", "Silverblue", "Spins"}

func fedoraImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	if base == d.Origin {
		entries, err := fedoraEntries(ctx)
		if err != nil {
			return nil, err
		}
		var imgs []Image
		for _, e := range entries {
			if e.Version != release || e.Arch != arch || e.Link == "" {
				continue
			}
			size, _ := strconv.ParseInt(e.Size, 10, 64)
			imgs = append(imgs, Image{
				Name:   filepath.Base(e.Link),
				URL:    e.Link,
				Size:   size,
				SHA256: strings.ToLower(e.SHA256),
				Kind:   fedoraVariantName(e.Variant),
			})
		}
		if len(imgs) == 0 {
			return nil, Errf("err.fedoraNoImages", release, arch)
		}
		return imgs, nil
	}
	// Mirror: scan <release>/<variant>/<arch>/iso/ for each common variant.
	type cand struct {
		url  string
		name string
		kind string
	}
	var cands []cand
	for _, v := range fedoraMirrorVariants {
		dir := base + url.PathEscape(release) + "/" + v + "/" + url.PathEscape(arch) + "/iso/"
		body, err := httpGet(ctx, dir)
		if err != nil {
			continue
		}
		for _, name := range files(listingLinks(body)) {
			if !strings.HasSuffix(strings.ToLower(name), ".iso") {
				continue
			}
			cands = append(cands, cand{dir + name, name, fedoraVariantName(v)})
		}
	}
	if len(cands) == 0 {
		return nil, Errf("err.fedoraMirrorNoIso", release, arch)
	}
	urls := make([]string, len(cands))
	for i, cd := range cands {
		urls[i] = cd.url
	}
	sizes := probeSizes(ctx, urls)
	imgs := make([]Image, 0, len(cands))
	for _, cd := range cands {
		imgs = append(imgs, Image{
			Name: cd.name,
			URL:  cd.url,
			Size: sizes[cd.url],
			Kind: cd.kind,
		})
	}
	return imgs, nil
}

func fedoraVariantName(v string) string {
	keys := map[string]string{
		"Workstation": "fedora.workstation", "Server": "fedora.server", "KDE": "fedora.kde",
		"Silverblue": "fedora.silverblue", "Kinoite": "fedora.kinoite",
		"Spins": "fedora.spins", "Labs": "fedora.labs", "IoT": "fedora.iot",
		"Cloud": "fedora.cloud", "Container": "fedora.container", "Everything": "fedora.everything",
		"Onyx": "fedora.onyx", "Sericea": "fedora.sericea",
	}
	if k, ok := keys[v]; ok {
		return T(k)
	}
	return v
}

// ---------------------------------------------------------------------------
// Arch Linux — official JSON API (archlinux.org/releng/releases/json/); on
// mirrors the iso/ directory of dated snapshots plus the "latest" alias.
// ---------------------------------------------------------------------------
