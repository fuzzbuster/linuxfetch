//go:build live

package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Live tests hit the official distribution sources. Run with:
//
//	go test -tags live -run TestLive -v
func TestLiveAllDistros(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	for _, d := range distros {
		t.Run(d.ID, func(t *testing.T) {
			rels, err := d.Releases(ctx, d, d.Origin)
			if err != nil {
				t.Fatalf("Releases: %v", err)
			}
			if len(rels) == 0 {
				t.Fatalf("no releases")
			}
			t.Logf("%s releases: %v", d.Name, rels[:min(3, len(rels))])

			// Images for the newest release + first arch.
			arch := d.Archs[0]
			imgs, err := d.Images(ctx, d, d.Origin, rels[0], arch)
			if err != nil {
				t.Fatalf("Images(%s, %s): %v", rels[0], arch, err)
			}
			if len(imgs) == 0 {
				t.Fatalf("no images")
			}
			for _, im := range imgs[:min(2, len(imgs))] {
				t.Logf("  %s (%s, %s, sha=%s)", im.Name, im.Kind, humanSize(im.Size), shortHash(im.SHA256))
				if im.URL == "" {
					t.Fatalf("empty URL for %s", im.Name)
				}
			}
		})
	}
}

// TestLiveMirrors validates the combined-URL mirror table per distro: at
// least one configured mirror must serve a release list and an ISO. Mirrors
// that block this test network (403/reset) are skipped individually — the
// guarantee under test is that every distro ships at least one working
// non-official path, not that any particular mirror is reachable.
func TestLiveMirrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for _, d := range distros {
		t.Run(d.ID, func(t *testing.T) {
			var okBase string
			var lastErr error
			for _, s := range mirrorSites {
				if s.ID == "official" {
					continue
				}
				base := d.mirrorRoot(s.ID)
				if base == "" {
					continue
				}
				rels, err := d.Releases(ctx, d, base)
				if err != nil {
					lastErr = err
					t.Logf("  %s skip: %v", s.Name, err)
					continue
				}
				if len(rels) == 0 {
					lastErr = fmt.Errorf("%s 空版本列表", base)
					t.Logf("  %s skip: 空版本列表", s.Name)
					continue
				}
				arch := d.Archs[0]
				imgs, err := d.Images(ctx, d, base, rels[0], arch)
				if err != nil || len(imgs) == 0 {
					lastErr = fmt.Errorf("%s: %v", base, err)
					t.Logf("  %s skip: %v", s.Name, err)
					continue
				}
				okBase = base
				t.Logf("✓ %s 经 %s: 版本 %v，最新 %s 取到 %d 个映像，首个 %s",
					d.Name, s.Name, rels[:min(3, len(rels))], rels[0], len(imgs), imgs[0].Name)
				break
			}
			if okBase == "" {
				if lastErr != nil {
					t.Fatalf("全部镜像不可用: %v", lastErr)
				}
				t.Fatalf("没有已配置的非官方镜像")
			}
		})
	}
}

// TestLiveMirrorMatrix checks every distro × mirror site combination in the
// table: the release list must parse wherever the site carries the distro.
// Failures are logged rather than fatal, because several mirrors throttle
// or block this test network (403/429/reset); the matrix is for coverage
// reporting, TestLiveMirrors is the strict gate.
func TestLiveMirrorMatrix(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	for _, d := range distros {
		for _, s := range mirrorSites {
			if s.ID == "official" {
				continue
			}
			base := d.mirrorRoot(s.ID)
			if base == "" {
				continue
			}
			t.Run(d.ID+"@"+s.ID, func(t *testing.T) {
				rels, err := d.Releases(ctx, d, base)
				if err != nil {
					t.Logf("✗ %s/%s: %v", d.Name, s.Name, err)
					return
				}
				t.Logf("✓ %s/%s: %d versions (%v…)", d.Name, s.Name, len(rels), rels[:min(2, len(rels))])
			})
		}
	}
}

// TestLiveReferenceVersions checks that the offline reference versions can
// actually be resolved to images from the official source, so the fallback
// list stays usable. Failures are logged, not fatal: a reference version is
// a best-effort convenience.
func TestLiveReferenceVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for _, d := range distros {
		arch := d.Archs[0]
		for _, v := range d.ReferenceVersions {
			// Tumbleweed needs the derived root, like the app does.
			base := d.Origin
			if strings.Contains(v, "Tumbleweed") {
				base = opensuseTWRoot(base)
			}
			imgs, err := d.Images(ctx, d, base, v, arch)
			if err != nil {
				t.Logf("%s reference %s: ✗ %v", d.Name, v, err)
				continue
			}
			t.Logf("%s reference %s: ✓ %d image(s), e.g. %s", d.Name, v, len(imgs), imgs[0].Name)
		}
	}
}
