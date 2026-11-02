# LinuxFetch

A **Linux distribution ISO downloader** modeled after [CrystalFetch](https://github.com/Distributive-Network/CrystalFetch), written with [mygo](https://github.com/egoist/mygo) (a Go native GUI framework for macOS / Windows / Linux).

Pick a distro on the left → choose **mirror / version / architecture** → browse the image list → download with **pause / resume / cancel**, followed by an automatic **SHA-256 verification**. Mirror sites from MirrorZ are preconfigured using a **combined-URL scheme** (no dynamic mirror-list fetching), and every distro ships **reference versions** as an offline fallback.

For documentation in Simplified Chinese, see [README_ZH.md](README_ZH.md).

## Features

- **10 distributions**: Ubuntu / Debian / Fedora / Arch Linux / openSUSE / Linux Mint / Kali Linux / Rocky Linux / AlmaLinux / CentOS Stream
- **Multiple mirrors**: each distro lists the mirrors that actually carry it (Tsinghua TUNA / Aliyun / USTC / Huawei Cloud / Tencent Cloud / Volcano Engine), with the official source always first; combined URLs are `mirror root + distro path`, no list API dependency
- **Settings page**: switch UI language (Simplified Chinese / English), pick a default mirror per distro, enable/disable mirror sites, and add custom mirrors (name + root URL + path template) — all persisted to `~/.config/linuxfetch/config.json`
- **i18n**: the full UI ships in Simplified Chinese and English; openSUSE's rolling version label is localized as "Tumbleweed (rolling)" in English
- **JSON configuration**: distro addresses (origins, mirror paths, reference versions) live in `distros.json`, embedded via `go:embed` and consumed with `json.Unmarshal` — the reference updater rewrites JSON, not Go code
- **Reference versions (offline fallback)**: when the live release list cannot be fetched (offline, site redesign), the UI switches to a built-in reference version list and labels it "Reference versions"
- Distro → version → architecture → image selection flow with auto-refreshing dropdowns
- Image list shows file name, kind, size and SHA-256 fingerprint from the chosen source (official or mirror)
- Download engine
  - HTTP Range resume (`.part` files) — continue after an unexpected exit
  - Live progress, exponential-smoothed speed, ETA
  - Pause / resume / cancel
  - Automatic SHA-256 verification on completion with a prominent result
  - Change the save directory at any time; reveal in Finder when done
- Dark / light theme follows the system
- Async loading with anti-stale tokens: fast switching never lets old results overwrite new selections

## Mirror support

Mirror sites and per-distro paths are **preconfigured** (`mirrors.go` + `distros.json` `mirrorPaths`); a download URL is `site root + distro path + version/arch subpath`. Distros without a site simply don't offer it in the dropdown. Distros with a single mirror work the same way (Mint is carried by Aliyun, TUNA and USTC). Custom mirrors added in the settings page copy the path table of a chosen built-in site (their `template`).

| Site | Root | Ubuntu | Debian | Fedora | Arch | openSUSE | Mint | Kali | Rocky | Alma | CentOS |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Tsinghua TUNA | mirrors.tuna.tsinghua.edu.cn | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint-cd/stable | kali-images | — | — | centos-stream |
| Aliyun | mirrors.aliyun.com | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint/stable | kali-images | rockylinux | almalinux | centos-stream |
| USTC | mirrors.ustc.edu.cn | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint-cd/stable | kali-images | rocky | — | — |
| Huawei Cloud | mirrors.huaweicloud.com | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | — | kali-images | rocky | almalinux | centos-stream |
| Tencent Cloud | mirrors.cloud.tencent.com | — | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | — | kali-images | rocky | almalinux | centos-stream |
| Volcano Engine | mirrors.volces.com | ubuntu-releases | debian | fedora/linux/releases | — | opensuse/distribution/leap | — | — | — | almalinux | centos-stream |

> Note: USTC's centos-stream layout is unstable, Tencent's ubuntu-releases 404s, and Volcano Engine has no Arch / Kali / Rocky ISO mirror (its `kali/` dir is the apt package mirror, not ISO images), so those combinations are absent from the table (and from the dropdowns). Huawei's `rocky/` is a JS-rendered portal (no static version links), so it stays out of the Rocky row too. Aliyun turned several root paths (ubuntu-releases, linuxmint/stable, rockylinux, almalinux) into portal pages on 2026-10-31; the parser recognizes them, but the Rocky/Alma version subpages are currently JS shells (`isos/x86_64` 404s) until Aliyun finishes the migration. All fetches, size probes and downloads use one non-browser UA (`LinuxFetch/1.0`): a browser-like UA makes TUNA/USTC's WAF answer 403 or a JS verification page ("Verifying - USTC Mirrors"), while the plain agent is served normally (verified on the cloud host on 2026-10-31 for every configured source; USTC ISOs return real files, e.g. 564 MB / 10.2 GB).

Version / image directories on mirrors are isomorphic with the official sources and reuse the same parsing: Fedora mirrors are enumerated via `releases/<version>/<variant>/<arch>/iso/` (the official JSON is only used on the official source); Arch mirrors via `iso/<date>/` + `sha256sums.txt` (including the `latest` alias); openSUSE Tumbleweed's root is derived from the chosen mirror's Leap root, and both Leap and Tumbleweed use official stable file names.

## Reference versions (offline fallback)

Each distro carries a built-in reference list (current stable versions at the time of writing), used automatically when the live list is unavailable:

`scripts/update_references.py` reads shared MirrorZ / `isoinfo.json` ISO indexes from USTC and TUNA first. Source URLs and per-distro filename rules, version limits and aliases are configured in `distros.json` (`referenceSources` / `referenceUpdate`). Distros absent from the indexes use their official JSON API or a verified ISO directory. Partial indexes retain existing references to avoid losing newer versions when a mirror lags; failed discovery keeps that distro's list. The updater only writes changed reference arrays and preserves the rest of the file's formatting.

```sh
python3 scripts/update_references.py --dry-run  # Preview live changes without writing
python3 scripts/update_references.py            # Refresh the embedded reference data
python3 -B -m unittest discover -s scripts -p 'test_*.py'
```

| Distro | Reference versions |
| --- | --- |
| Ubuntu | 26.10 · 26.04.1 · 24.04.5 · 22.04.5 |
| Debian | current · 13.7.0 |
| Fedora | 44 · 43 · 42 |
| Arch Linux | 2026.10.01 · 2026.09.01 · latest (mirror-only) |
| openSUSE | Tumbleweed (rolling) · 15.6 · 15.5 |
| Linux Mint | 22.3 · 22.2 · 22.1 |
| Kali Linux | kali-2026.3 · kali-2026.2 |
| Rocky Linux | 10.2 · 9.8 · 8.10 |
| AlmaLinux | 10.2 · 9.8 · 8.10 |
| CentOS Stream | 10 · 9 |

## Support matrix

| Distro | Official source | Version discovery | Checksums | Notes |
| --- | --- | --- | --- | --- |
| Ubuntu | releases.ubuntu.com | dir listing + SHA256SUMS | `hash [*]file` | desktop / server (Live) ISOs |
| Debian | cdimage.debian.org | version/arch dirs | SHA256SUMS | netinst / DVD-N |
| Fedora | getfedora.org/releases.json | official JSON | embedded sha256 | all variants |
| Arch Linux | archlinux.org/releng | official JSON | embedded sha256 | monthly rolling ISO |
| openSUSE | download.opensuse.org | version dirs / stable names | SHA256SUMS | Tumbleweed / Leap |
| Linux Mint | mirrors.edge.kernel.org | version dirs + sha256sum.txt | `hash  file` | Cinnamon / Xfce / MATE |
| Kali Linux | cdimage.kali.org | version dirs + SHA256SUMS | `hash [*]file` | installer / live / netinst |
| Rocky Linux | download.rockylinux.org | version/arch dirs | `SHA256 (f) = h` | DVD / Minimal / Boot |
| AlmaLinux | repo.almalinux.org | version/arch dirs | `SHA256 (f) = h` | DVD / Minimal / Boot |
| CentOS Stream | mirror.stream.centos.org | version/arch dirs | `SHA256 (f) = h` | Boot / DVD / Minimal |

## Build & run

Prereqs: Go 1.27+ (required by mygo v0.7.3); macOS packaging additionally needs the system signing toolchain.

```sh
# Dev run
go run .

# All unit tests (download engine: resume, verify, cancel; mirror table; reference versions)
go test .

# Live tests against real sources (needs network)
go test -tags live -v .
#   TestLiveAllDistros         official sources per distro (Kali/CentOS official may be 403/RST from some networks)
#   TestLiveMirrors            at least one working mirror per distro (strict gate)
#   TestLiveMirrorMatrix       every distro × mirror combo probe (log-only coverage)
#   TestLiveReferenceVersions  verify each reference version

# Package the macOS app (.app + dmg)
go run github.com/egoist/mygo/cmd/mygo@v0.7.3 build -o build .
# Outputs: build/darwin-arm64/LinuxFetch.app and linuxfetch-0.1.0-arm64.dmg
```

Release tags (`v*`) are packaged automatically by `.github/workflows/release.yml`; reference/mirror freshness is maintained by `.github/workflows/update-references.yml` (weekly cron + manual dispatch).

## Project layout

```
main.go          entry: 1040×720 window, loads the view
app.go           app state machine: page routing, async distro/version/image loading, download actions, save-dir picker
view.go          declarative main view: sidebar, mirror/version/arch selectors, image list, download panel, status bar
settings.go      settings page: language, per-distro default mirror, mirror site switches, add/delete custom mirrors
config.go        user config (config.json): load / save / apply (language, disabled & custom mirrors, defaults)
i18n.go          UI strings for zh/en, T()/Tf()/Errf(), version display localization
sources.go       shared Image/Distro types + probing helpers
ubuntu.go …      per-distro source fetchers (one file per distro + major_shared.go)
distros.go       distro registry built from distros.json via go:embed
distros.json     JSON configuration: origins, mirror paths, reference versions and update policies
scripts/         reference updater (shared ISO indexes + official fallback) and its tests
mirrors.go       mirror registry: site roots + combined-URL logic + dropdown options
download.go      download engine (Range resume + SHA-256 verify + speed/ETA)
parse.go         HTML listing parsing (fixed-layout), checksum parsing, version sort, formatting
*_test.go        unit / download engine / live source / offscreen UI tests
mygo.json        mygo packaging config
AGENTS.md        conventions for AI agents and contributors
```

## Settings & configuration

The settings page (⚙ entry at the bottom of the sidebar) exposes:

- **Language** — switch Simplified Chinese ⇄ English; the whole UI re-localizes instantly and the choice is persisted.
- **Default mirror** — one dropdown per distro; the chosen mirror is preselected whenever that distro is opened.
- **Mirror sites** — enable/disable sites (the official source is always on); custom mirrors can be added with a name, a root URL (http/https) and a path template copied from a built-in site, and deleted again.

Everything is persisted to `~/.config/linuxfetch/config.json` (macOS: `~/Library/Application Support/linuxfetch/config.json`) and applied on the next launch.

## Screenshots

Generate offscreen previews (`ui.Tester`), including light, dark and minimum-window layouts:

```sh
go test -run 'TestRender(Previews|MinSizes)$' -count=1 -v .
```

The test logs the output folder (`linuxfetch-previews` in the system temporary directory). Generated screenshots are kept outside version control.

## Known limitations

- Official sources can be rate-limited by networks: Kali official (cdimage.kali.org) has repeatedly RSTed, and CentOS official (mirror.stream.centos.org) intermittently 403s — server-side behavior, not code issues; each distro has other working mirrors, so switch networks or mirrors. TUNA and USTC's WAF only attacks *browser-like* UAs: all fetches, probes and downloads therefore use `LinuxFetch/1.0` (the download UA), which every configured source serves normally — USTC even returns real ISOs (564 MB / 10.2 GB verified on the cloud host). Using a browser UA in a manual curl against TUNA/USTC will produce a false-negative 403/JS challenge page. Huawei's `rocky/` is a JS portal with no static version links (not parsable by the fixed-layout contract); Aliyun's Rocky/Alma version subpages are JS shells while its portal migration is in progress — those cells fall back to the other configured mirrors.
- openSUSE's official leap root was redesigned into a landing page (no version links); version discovery automatically falls back to reference versions (Tumbleweed + stable Leap). Mirror Leap directories still enumerate normally.
- openSUSE's MirrorCache directory pages are JS-rendered tables that cannot be parsed directly; Tumbleweed / Leap use the documented stable file names, and size probing falls back to a one-byte Range GET when HEAD is rejected by redirecting mirrors.
- Without a GUI session the real window cannot be captured; UI verification uses mygo's offscreen renderer (`ui.Tester`).
