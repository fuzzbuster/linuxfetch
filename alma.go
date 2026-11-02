package main

import (
	"context"
	"net/url"
)

func almaImages(ctx context.Context, d *Distro, base, release, arch string) ([]Image, error) {
	rb := base + url.PathEscape(release) + "/isos/" + url.PathEscape(arch) + "/"
	return majorIsoImages(ctx, rb, "AlmaLinux-", nil)
}
