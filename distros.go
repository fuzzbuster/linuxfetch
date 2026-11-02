package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed distros.json
var distrosJSON []byte

// distroConfig is the data-driven shape of one distribution entry. Addresses,
// mirror paths and reference versions live in distros.json (maintained by
// scripts/update_references.py); the discovery functions are registered in
// the maps below and referenced by name from the JSON.
type distroConfig struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Home              string            `json:"home"`
	Origin            string            `json:"origin"`
	Archs             []string          `json:"archs"`
	MirrorPaths       map[string]string `json:"mirrorPaths"`
	ReferenceVersions []string          `json:"referenceVersions"`
	Releases          string            `json:"releases"`
	Images            string            `json:"images"`
}

type releasesFn func(ctx context.Context, d *Distro, base string) ([]string, error)
type imagesFn func(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error)

var releasesRegistry = map[string]releasesFn{
	"ubuntuReleases":    ubuntuReleases,
	"debianReleases":    debianReleases,
	"fedoraReleases":    fedoraReleases,
	"archReleases":      archReleases,
	"opensuseReleases":  opensuseReleases,
	"mintReleases":      mintReleases,
	"kaliReleases":      kaliReleases,
	"majorDirsReleases": majorDirsReleases,
	"centosReleases":    centosReleases,
}

var imagesRegistry = map[string]imagesFn{
	"ubuntuImages":   ubuntuImages,
	"debianImages":   debianImages,
	"fedoraImages":   fedoraImages,
	"archImages":     archImages,
	"opensuseImages": opensuseImages,
	"mintImages":     mintImages,
	"kaliImages":     kaliImages,
	"rockyImages":    rockyImages,
	"almaImages":     almaImages,
	"centosImages":   centosImages,
}

// distros is built once from the embedded JSON; a bad registry name or
// missing data fails fast at startup.
var distros = func() []*Distro {
	var cfg struct {
		Distros []distroConfig `json:"distros"`
	}
	if err := json.Unmarshal(distrosJSON, &cfg); err != nil {
		panic("distros.json: " + err.Error())
	}
	out := make([]*Distro, 0, len(cfg.Distros))
	for _, dc := range cfg.Distros {
		rel, ok := releasesRegistry[dc.Releases]
		if !ok {
			panic(fmt.Sprintf("distros.json: unknown releases function %q", dc.Releases))
		}
		img, ok := imagesRegistry[dc.Images]
		if !ok {
			panic(fmt.Sprintf("distros.json: unknown images function %q", dc.Images))
		}
		out = append(out, &Distro{
			ID:                dc.ID,
			Name:              dc.Name,
			Home:              dc.Home,
			Origin:            dc.Origin,
			Archs:             dc.Archs,
			MirrorPaths:       dc.MirrorPaths,
			ReferenceVersions: dc.ReferenceVersions,
			Releases:          rel,
			Images:            img,
		})
	}
	return out
}()
