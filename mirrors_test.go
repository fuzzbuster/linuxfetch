package main

import (
	"strings"
	"testing"
)

func TestMirrorRootCombination(t *testing.T) {
	ub := distros[0]
	if ub.ID != "ubuntu" {
		t.Fatalf("distros[0] = %s, want ubuntu", ub.ID)
	}
	// Official -> Origin.
	if got := ub.mirrorRoot("official"); got != "https://releases.ubuntu.com/" {
		t.Errorf("official root = %q", got)
	}
	// Combined URL: site root + distro path.
	if got := ub.mirrorRoot("tuna"); got != "https://mirrors.tuna.tsinghua.edu.cn/ubuntu-releases/" {
		t.Errorf("tuna root = %q", got)
	}
	// Distro not carried by a site -> "".
	if got := ub.mirrorRoot("tencent"); got != "" {
		t.Errorf("tencent root = %q, want empty", got)
	}
	// Unknown site id -> "".
	if got := ub.mirrorRoot("nope"); got != "" {
		t.Errorf("unknown site root = %q, want empty", got)
	}
	// Rocky uses per-site path overrides.
	for _, d := range distros {
		if d.ID == "rocky" {
			if got := d.mirrorRoot("aliyun"); got != "https://mirrors.aliyun.com/rockylinux/" {
				t.Errorf("rocky aliyun root = %q", got)
			}
			if got := d.mirrorRoot("ustc"); got != "https://mirrors.ustc.edu.cn/rocky/" {
				t.Errorf("rocky ustc root = %q", got)
			}
		}
		// Volcano Engine naming differs per distro: debian is a plain name,
		// fedora follows the official pub layout, kali is not hosted (its
		// volces dir is the apt package mirror, not ISO images).
		switch d.ID {
		case "ubuntu":
			if got := d.mirrorRoot("volces"); got != "https://mirrors.volces.com/ubuntu-releases/" {
				t.Errorf("ubuntu volces root = %q", got)
			}
		case "debian":
			if got := d.mirrorRoot("volces"); got != "https://mirrors.volces.com/debian/" {
				t.Errorf("debian volces root = %q", got)
			}
		case "fedora":
			if got := d.mirrorRoot("volces"); got != "https://mirrors.volces.com/fedora/linux/releases/" {
				t.Errorf("fedora volces root = %q", got)
			}
		case "kali":
			if got := d.mirrorRoot("volces"); got != "" {
				t.Errorf("kali volces root = %q, want empty (no ISO mirror)", got)
			}
		}
	}
	// Mint is carried by TUNA (linuxmint-cd/stable) and USTC
	// (linuxmint-cd/stable) in addition to Aliyun; the academic mirrors
	// keep the ISO versions under stable/ (debian/hwe/stable/testing
	// layout) while Aliyun uses the linuxmint/stable layout.
	for _, d := range distros {
		if d.ID == "mint" {
			if got := d.mirrorRoot("tuna"); got != "https://mirrors.tuna.tsinghua.edu.cn/linuxmint-cd/stable/" {
				t.Errorf("mint tuna root = %q", got)
			}
			if got := d.mirrorRoot("ustc"); got != "https://mirrors.ustc.edu.cn/linuxmint-cd/stable/" {
				t.Errorf("mint ustc root = %q", got)
			}
		}
	}
}

func TestMirrorOptionsFiltering(t *testing.T) {
	for _, d := range distros {
		opts := d.mirrorOptions()
		if len(opts) == 0 || opts[0] != "官方源" {
			t.Errorf("%s: mirrorOptions = %v, want official first", d.ID, opts)
		}
		// Every offered site must resolve to a real base URL.
		for _, name := range opts {
			site, ok := mirrorSiteByDisplay(name)
			if !ok {
				t.Errorf("%s: option %q not a known site", d.ID, name)
				continue
			}
			if d.mirrorRoot(site.ID) == "" {
				t.Errorf("%s: option %q has empty root", d.ID, name)
			}
		}
		// Mint offers official + Aliyun + TUNA (linuxmint-cd) + USTC
		// (linuxmint/stable); the two academic mirrors were verified against
		// their official registries on 2026-10-31.
		if d.ID == "mint" {
			want := []string{"官方源", "清华 TUNA", "阿里云", "中科大 USTC"}
			if strings.Join(opts, ",") != strings.Join(want, ",") {
				t.Errorf("mint options = %v, want %v", opts, want)
			}
		}
		// All distros must offer at least one non-official mirror, so the
		// feature is actually visible.
		if len(opts) < 2 {
			t.Errorf("%s: only %v offered, want at least one mirror", d.ID, opts)
		}
	}
}

func TestReferenceVersionsPresent(t *testing.T) {
	for _, d := range distros {
		if len(d.ReferenceVersions) == 0 {
			t.Errorf("%s: no reference versions", d.ID)
		}
	}
}

func TestVersionOptionsFallback(t *testing.T) {
	a := newApp()
	a.uiSel.distroIdx = 0 // ubuntu
	// Online list wins when ready.
	if got := a.versionOptions([]string{"26.10", "26.04.1"}, StatusReady); len(got) != 2 || got[0] != "26.10" {
		t.Errorf("ready options = %v", got)
	}
	// Reference versions as fallback otherwise.
	if got := a.versionOptions(nil, StatusLoading); len(got) != 4 || got[0] != "26.10" {
		t.Errorf("loading options = %v", got)
	}
	if got := a.versionOptions(nil, StatusError); len(got) != 4 {
		t.Errorf("error options = %v", got)
	}
	if got := a.versionOptions([]string{}, StatusReady); len(got) != 4 {
		t.Errorf("empty-ready options = %v", got)
	}
}

func TestOpensuseTWRootDerivation(t *testing.T) {
	if got := opensuseTWRoot("https://download.opensuse.org/distribution/leap/"); got != "https://download.opensuse.org/tumbleweed/" {
		t.Errorf("official TW root = %q", got)
	}
	if got := opensuseTWRoot("https://mirrors.tuna.tsinghua.edu.cn/opensuse/distribution/leap/"); got != "https://mirrors.tuna.tsinghua.edu.cn/opensuse/tumbleweed/" {
		t.Errorf("mirror TW root = %q", got)
	}
	if got := opensuseTWRoot("https://mirrors.aliyun.com/opensuse/distribution/leap/"); got != "https://mirrors.aliyun.com/opensuse/tumbleweed/" {
		t.Errorf("aliyun TW root = %q", got)
	}
}
