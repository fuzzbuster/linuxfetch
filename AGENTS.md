# AGENTS.md

Guidance for AI coding agents working in this repository. Follow these conventions unless the user explicitly asks otherwise.

## Project

LinuxFetch is a native desktop GUI for downloading Linux distribution ISOs, modeled after [CrystalFetch](https://github.com/Distributive-Network/CrystalFetch) and built with [mygo](https://github.com/egoist/mygo) (Go native GUI, macOS/Windows/Linux). The app discovers releases and images from the official sources plus a preconfigured set of Chinese mirrors (combined-URL scheme, no dynamic mirror-list fetching), and ships offline fallback reference versions per distro.

- UI language: Simplified Chinese by default, switchable to English in the settings page (all strings via `i18n.go`).
- Package layout: single `package main` app (entry `main.go`, view `view.go`, state `app.go`, sources, download engine).
- Requires Go 1.27.3+ (mygo v0.7.3).

## Code conventions

- **One Go file, at most 500 lines.** If a file is about to exceed that, split it by concern. Sources are one file per distro (`ubuntu.go`, `debian.go`, `fedora.go`, `arch.go`, `opensuse.go`, `mint.go`, `kali.go`, `rocky.go`, `alma.go`, `centos.go` plus shared `major_shared.go`); UI strings live in `i18n.go` (zh/en key tables, `T()/Tf()/Errf()`), user settings in `config.go`/`settings.go`.
- **Conventional Commits** for every commit: `feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `chore:`, `ci:`, `build:`. Use the imperative mood, keep the subject under 72 characters, and put the scope in parentheses when useful (e.g. `feat(mirrors): add USTC rocky path`).
- Keep functions small and single-purpose; prefer explicit names over comments that restate the code.
- Comments are written in English for code, Chinese for user-facing strings.
- **Distro addresses are data, not code**: origins, mirror paths and reference versions live in `distros.json` (embedded via `//go:embed` and unmarshalled in `distros.go`; releases/images are function-name strings resolved through the registries there — unknown names must panic at startup). The reference updater (`scripts/update_references.py`) rewrites `distros.json`, never Go code. openSUSE's rolling version uses the canonical value `Tumbleweed`; localized labels live in `i18n.go`.
- User settings (language, disabled/custom mirrors, per-distro default mirror) persist to `config.json` via `config.go` (`loadConfig`/`save`/`applyConfig`); `configPath` is a var so tests can override it. Custom mirrors copy the path table of a built-in site via `MirrorSite.Template`.
- Source discovery follows a **fixed-layout contract**: only parse pages that look like plain directory listings (`isDirListing` in `parse.go`: "Index of" title, `../` parent link, ≥3 relative directory links, or a release-artifact link). Anything else must yield an **empty list**, never a misparse — the UI then falls back to reference versions / stable file names. If a real source changes its layout, extend the shape test with a unit test, don't relax parsing ad hoc.
- The mirror table lives in `mirrors.go` (sites + combined-URL logic, `allSites()/enabledSites()`, custom mirrors) and `distros.json` `mirrorPaths` (per-distro paths). Reference versions live in `distros.json` `referenceVersions`; update them from the live sources, keep them as current stable releases.
- Do not add new dependencies without a strong reason; stdlib plus mygo covers the current needs.

## Documentation

- Write project documentation in English by default, including agent guidance, glossaries, ADRs, and design documents. Use other languages for explicitly localized documents such as `README_ZH.md`, or when the user requests them.
- **All markdown files in this repo use `UPPER_SNAKE_CASE` for the base name and lowercase `.md` extension.** Examples: `AGENTS.md`, `README.md`, `README_ZH.md`, `CHANGELOG.md`. No lowercase-base-name markdown files (e.g. `readme.zh.md`) are allowed.

## Testing

- Unit tests run with plain `go test .` and must pass before committing. Cover parsing, version sorting, mirror URL composition, download engine (resume/verify/cancel), and UI rendering via `ui.Tester` offscreen snapshots.
- Live tests are gated behind the `live` build tag: `go test -tags live -v .`. They hit real official sources and mirrors, so failures may be environmental (403/RST from the test network) — see the README's "Known limitations". `TestLiveMirrors` is the strict gate (each distro needs ≥1 working mirror); `TestLiveMirrorMatrix` logs full coverage without failing.
- Verify layout changes with `go test -run 'TestRender(Previews|MinSizes)$' -count=1 .`; inspect the PNGs in the system temporary directory's `linuxfetch-previews` folder. Keep generated screenshots outside version control.
- A regression deserves a test with a comment explaining what went wrong.

## Building

```sh
go run .                                   # dev run
go test .                                  # unit tests
go test -tags live -v .                    # live source tests (network)
go run github.com/egoist/mygo/cmd/mygo@v0.7.3 build -o build .   # .app + dmg
```

Release packaging (`.app` + DMG) is automated in `.github/workflows/release.yml` on version tags; reference/mirror freshness is maintained by `.github/workflows/update-references.yml` (weekly cron + manual trigger).
