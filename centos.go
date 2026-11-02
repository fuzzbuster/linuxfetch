package main

import (
	"context"
	"net/url"
	"regexp"
)

func centosReleases(ctx context.Context, d *Distro, base string) ([]string, error) {
	body, err := httpGet(ctx, base)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, h := range dirs(listingLinks(body)) {
		if m := regexp.MustCompile(`^(\d+)-stream$`).FindStringSubmatch(h); m != nil {
			vers = append(vers, h)
		}
	}
	if len(vers) == 0 {
		return nil, Errf("err.noVersionDirs", base)
	}
	sortVersionsDesc(vers)
	return vers, nil
}

func centosImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/BaseOS/" + url.PathEscape(arch) + "/iso/"
	return majorIsoImages(ctx, rb, "CentOS-Stream-", centosKind)
}

// majorIsoImages lists the ISOs of one directory, skips "-latest-"
// aliases, attaches SHA-256 from CHECKSUM/SHA256SUM and the file size.
func centosKind(name string) string {
	return majorIsoKind(name)
}
