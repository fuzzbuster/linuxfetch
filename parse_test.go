package main

import (
	"testing"
)

func TestHrefsAndDirs(t *testing.T) {
	body := []byte(`<html><body>
<a href="24.04.2/">24.04.2/</a>
<a href="25.10/">25.10/</a>
<a href="../">Parent</a>
<a href="?C=N;O=D">Name</a>
<td class="name"><a href="./22.3/">22.3/</a></td>
<a href="ubuntu-24.04.2-desktop-amd64.iso">iso</a>
</body></html>`)
	hs := hrefs(body)
	ds := dirs(hs)
	f := files(hs)
	if len(ds) != 3 {
		t.Fatalf("dirs = %v, want 3 entries", ds)
	}
	if len(f) != 1 || f[0] != "ubuntu-24.04.2-desktop-amd64.iso" {
		t.Fatalf("files = %v", f)
	}
	want := map[string]bool{"24.04.2": true, "25.10": true, "22.3": true}
	for _, d := range ds {
		if !want[d] {
			t.Fatalf("unexpected dir %q", d)
		}
	}
}

func TestHrefsAbsolutePaths(t *testing.T) {
	// USTC serves directory listings with in-site absolute paths
	// (href="/linuxmint-cd/stable/19.3/"); the parser must reduce them to
	// their last segment exactly like relative links. Regression: USTC
	// combinations used to parse empty and silently fall back to other
	// mirrors.
	body := []byte(`<html><body>
<a href="/linuxmint-cd/stable/19.3/">19.3/</a>
<a href="/linuxmint-cd/stable/22.3/">22.3/</a>
<a href="/linuxmint-cd/stable/22.3/linuxmint-22.3-cinnamon-64bit.iso">iso</a>
<a href="https://github.com/ustclug/yadex">upstream</a>
<a href="/">root</a>
</body></html>`)
	hs := hrefs(body)
	ds := dirs(hs)
	f := files(hs)
	want := map[string]bool{"19.3": true, "22.3": true}
	if len(ds) != 2 {
		t.Fatalf("dirs = %v, want 2 entries", ds)
	}
	for _, d := range ds {
		if !want[d] {
			t.Fatalf("unexpected dir %q", d)
		}
	}
	if len(f) != 1 || f[0] != "linuxmint-22.3-cinnamon-64bit.iso" {
		t.Fatalf("files = %v", f)
	}
}

func TestParseChecksums(t *testing.T) {
	body := []byte("abc123\n" +
		"0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b  ubuntu-24.04.2-desktop-amd64.iso\n" +
		"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b *ubuntu-24.04.2-live-server-amd64.iso\n")
	m := parseChecksums(body)
	if len(m) != 2 {
		t.Fatalf("map = %v", m)
	}
	if m["ubuntu-24.04.2-desktop-amd64.iso"] != "0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b" {
		t.Errorf("desktop hash wrong: %q", m["ubuntu-24.04.2-desktop-amd64.iso"])
	}
}

func TestParseParenChecksums(t *testing.T) {
	body := []byte("SHA256 (Rocky-10.0-x86_64-dvd1.iso) = 0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b\n" +
		"# comment\n" +
		"SHA256 (Rocky-10.0-x86_64-boot.iso) = 1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b\n")
	m := parseParenChecksums(body)
	if len(m) != 2 {
		t.Fatalf("map = %v", m)
	}
	if m["Rocky-10.0-x86_64-dvd1.iso"] != "0f9e2a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1a0b" {
		t.Errorf("dvd1 hash wrong")
	}
}

func TestVersionSort(t *testing.T) {
	got := []string{"22.3", "22.10", "22.1", "24.04.2", "21", "13.7.0", "9"}
	sortVersionsDesc(got)
	want := []string{"24.04.2", "22.10", "22.3", "22.1", "21", "13.7.0", "9"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sorted = %v, want %v", got, want)
		}
	}
}

func TestVersionDirFilter(t *testing.T) {
	hs := []string{"24.04.2/", "25.10/", "current/", "old/", "kali-2025.1/", "10-stream/"}
	vd := versionDirs(hs)
	if len(vd) != 2 || vd[0] != "24.04.2" || vd[1] != "25.10" {
		t.Fatalf("versionDirs = %v", vd)
	}
}

func TestHumanSize(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{1 << 20, "1.0 MiB"},
		{int64(2.5 * (1 << 30)), "2.50 GiB"},
		{-1, "—"},
	}
	for _, c := range cases {
		if got := humanSize(c.in); got != c.want {
			t.Errorf("humanSize(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestUbuntuKind(t *testing.T) {
	if k := ubuntuKind("ubuntu-24.04.2-desktop-amd64.iso"); k != "桌面版" {
		t.Errorf("kind = %q", k)
	}
	if k := ubuntuKind("ubuntu-24.04.2-live-server-amd64.iso"); k != "服务器（Live）" {
		t.Errorf("kind = %q", k)
	}
}

func TestIsDirListing(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"apache listing", `<html><head><title>Index of /ubuntu/</title></head><body><a href="../">..</a><a href="24.04/">24.04/</a><a href="24.04.2/">24.04.2/</a></body></html>`, true},
		{"parent link only", `<html><body><a href="../">Parent</a><a href="44/">44/</a></body></html>`, true},
		{"ubuntu custom page with isos", `<html><body><a href="netboot/">netboot/</a><a href="ubuntu-24.04.2-desktop-amd64.iso">iso</a><a href="SHA256SUMS">sums</a></body></html>`, true},
		{"landing page nav only", `<html><body><a href="/debug/">debug</a><a href="/factory/">factory</a><a href="/source/">source</a><a href="/update/">update</a></body></html>`, false},
		{"js shell with assets", `<html><body><a href="assets/app.js">js</a><a href="static/x.css">css</a><a href="img/logo.png">img</a></body></html>`, false},
		{"single dir no artifacts", `<html><body><a href="netboot/">netboot/</a></body></html>`, false},
		// USTC serves "Directory Listing" pages with a slash-less parent
		// link (href="..") and absolute in-site path links only; the parent
		// link alone must qualify it as a listing.
		{"ustc directory listing", `<html><head><title>Directory Listing</title></head><body><a href="..">..</a><a href="/ubuntu-releases/24.04/">24.04/</a><a href="/ubuntu-releases/24.04.2/">24.04.2/</a><a href="/ubuntu-releases/24.04.3/">24.04.3/</a></body></html>`, true},
	}
	for _, c := range cases {
		if got := isDirListing([]byte(c.body)); got != c.want {
			t.Errorf("%s: isDirListing = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAliyunPortalListing(t *testing.T) {
	// Aliyun replaced the plain listing of /ubuntu-releases/ with a portal
	// page (title "ubuntu-releases安装包下载-开源镜像站-阿里云") whose
	// version directories are bare relative links ("14.04", "24.04.5").
	// Mint/Rocky/Alma portals mix trailing slashes ("19.3/", "10.0/"); the
	// slash must be normalized exactly once. listingLinks must enumerate.
	body := []byte(`<html><head><title>ubuntu-releases安装包下载-开源镜像站-阿里云</title></head><body>
<a href="../">..</a>
<a href="14.04">14.04</a>
<a href="14.04.6">14.04.6</a>
<a href="16.04/">16.04/</a>
<a href="16.04.7/">16.04.7/</a>
<a href="18.04">18.04</a>
<a href="18.04.6">18.04.6</a>
</body></html>`)
	// Note: the portal keeps a "../" parent link, so isDirListing passes;
	// the version links lack the trailing slash dirs() requires, which is
	// exactly why portalLinks must win over the generic path.
	vs := versionDirs(listingLinks(body))
	want := map[string]bool{"14.04": true, "14.04.6": true, "16.04": true, "16.04.7": true, "18.04": true, "18.04.6": true}
	if len(vs) != 6 {
		t.Fatalf("versionDirs = %v, want 6 entries", vs)
	}
	for _, v := range vs {
		if !want[v] {
			t.Fatalf("unexpected version %q", v)
		}
	}
	// A non-Aliyun portal page (e.g. Huawei's JS shell) must stay empty.
	huawei := []byte(`<html><head><title>华为云开源镜像站</title></head><body><a href="/mirror/">mirror</a><script src="main.js"></script></body></html>`)
	if got := listingLinks(huawei); got != nil {
		t.Fatalf("Huawei JS shell must yield nil, got %v", got)
	}
}
