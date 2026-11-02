#!/usr/bin/env python3
"""Refresh referenceVersions in distros.json from the live official sources.
Best-effort: a distro keeps its current list when probing fails or the page
shape is unexpected. The Go app embeds distros.json, so no Go code is ever
rewritten by this script. Run from the repository root.

    python3 scripts/update_references.py
"""

import json
import re
import sys
import urllib.request

UA = {"User-Agent": "LinuxFetch-refresher/1.0 (+https://github.com/egoist)"}
TIMEOUT = 20

NOISE = re.compile(
    r"^(assets?|static|css|js|fonts?|img|images|media|lib|vendor|include|icons?|cdicons?|project|\.well-known)$",
    re.I,
)


def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    with urllib.request.urlopen(req, timeout=TIMEOUT) as r:
        return r.read().decode("utf-8", "replace")


def href_dirs(html):
    out = []
    for m in re.finditer(r'href=["\']([^"\']+)["\']', html):
        h = m.group(1)
        h = re.sub(r"^\./", "", h)
        if not h.endswith("/") or h.startswith(("/", "http", "?", "#", "..")):
            continue
        h = h.rstrip("/")
        if h and not NOISE.match(h):
            out.append(h)
    return out


def sort_desc(vals):
    def key(v):
        return [int(p) if p.isdigit() else p for p in re.split(r"(\d+)", v)]

    return sorted(set(vals), key=key, reverse=True)


def drop_bare_aliases(vals):
    """Drop bare "26.04" when a "26.04.x" point release of the same series is
    also listed (Ubuntu-style alias dirs)."""
    out = []
    for v in vals:
        if re.match(r"^\d+\.\d+$", v) and any(v + "." in w for w in vals):
            continue
        out.append(v)
    return out


def usable(version, base, suffix):
    """True when the images dir for `version` actually serves a listing."""
    try:
        url = base + version + suffix
        with urllib.request.urlopen(urllib.request.Request(url, headers=UA), timeout=TIMEOUT) as r:
            return r.status == 200
    except Exception:
        return False


def main():
    refs = {}

    # Ubuntu: releases root dirs.
    try:
        html = fetch("https://releases.ubuntu.com/")
        vs = [d for d in href_dirs(html) if re.match(r"^\d+\.\d+(\.\d+)*$", d)]
        if vs:
            refs["ubuntu"] = sort_desc(vs)[:4]
    except Exception as e:
        print("ubuntu: skip", e)

    # Debian: cdimage root dirs; keep "current" first.
    try:
        html = fetch("https://cdimage.debian.org/debian-cd/")
        vs = [d for d in href_dirs(html) if re.match(r"^\d+\.\d+\.\d+$", d)]
        if vs:
            refs["debian"] = ["current"] + sort_desc(vs)[:2]
    except Exception as e:
        print("debian: skip", e)

    # Fedora: official JSON, stable versions only.
    try:
        entries = json.loads(fetch("https://getfedora.org/releases.json"))
        vs = []
        for e in entries:
            if e.get("link") and not re.search(r"(beta|pre|rc|devel|rawhide)", e["version"], re.I):
                vs.append(e["version"])
        if vs:
            refs["fedora"] = sort_desc(vs)[:3]
    except Exception as e:
        print("fedora: skip", e)

    # Arch: official JSON dates; "latest" is mirror-only, appended last.
    try:
        doc = json.loads(fetch("https://archlinux.org/releng/releases/json/"))
        vs = [r["version"] for r in doc.get("releases", []) if r.get("iso_url")]
        if vs:
            refs["arch"] = sort_desc(vs)[:2] + ["latest"]
    except Exception as e:
        print("arch: skip", e)

    # openSUSE: keep Tumbleweed first, probe a mirror for Leap versions
    # (the official root is a landing page without links).
    try:
        base = "https://mirrors.aliyun.com/opensuse/distribution/leap/"
        html = fetch(base)
        vs = [d for d in href_dirs(html) if re.match(r"^\d+\.\d+$", d)]
        good = [v for v in sort_desc(vs) if usable(v, base, "iso/")]
        if good:
            refs["opensuse"] = ["Tumbleweed（滚动版）"] + good[:2]
    except Exception as e:
        print("opensuse: skip", e)

    # Mint: kernel.org flat mirror.
    try:
        html = fetch("https://mirrors.edge.kernel.org/linuxmint/stable/")
        vs = [d for d in href_dirs(html) if re.match(r"^\d+\.\d+$", d)]
        if vs:
            refs["mint"] = sort_desc(vs)[:3]
    except Exception as e:
        print("mint: skip", e)

    # Kali: official may RST; fall back to a mirror.
    try:
        html = fetch("https://cdimage.kali.org/kali-images/")
    except Exception:
        html = None
        try:
            html = fetch("https://mirrors.aliyun.com/kali-images/")
        except Exception as e:
            print("kali: skip", e)
    if html:
        vs = [d for d in href_dirs(html) if re.match(r"^kali-\d{4}\.\d+$", d)]
        if vs:
            refs["kali"] = sort_desc(vs)[:2]

    # Rocky / Alma: official roots; probe both. Directory presence at the
    # root is not enough — the iso dir must actually serve a listing.
    for d, url in (("rocky", "https://download.rockylinux.org/pub/rocky/"),
                   ("alma", "https://repo.almalinux.org/almalinux/")):
        try:
            html = fetch(url)
            vs = [x for x in href_dirs(html) if re.match(r"^\d+(\.\d+)*$", x)]
            vs = drop_bare_aliases(sort_desc(vs))
            good = [v for v in vs if usable(v, url, "isos/x86_64/")]
            if good:
                refs[d] = good[:3]
        except Exception as e:
            print(d + ": skip", e)

    # CentOS Stream: official may 403; use a mirror.
    try:
        html = fetch("https://mirrors.aliyun.com/centos-stream/")
        vs = [m.group(1) for m in re.finditer(r'href=["\'](\d+)-stream/["\']', html)]
        if vs:
            refs["centos"] = sort_desc(vs)[:2]
    except Exception as e:
        print("centos: skip", e)

    if not refs:
        print("nothing refreshed; aborting")
        sys.exit(1)

    # Rewrite referenceVersions in distros.json (the single data source the
    # Go app embeds); never patch Go source code.
    with open("distros.json", encoding="utf-8") as f:
        doc = json.load(f)
    changed = []
    for d in doc["distros"]:
        vs = drop_bare_aliases(refs.get(d["id"], []))
        if vs and vs != d.get("referenceVersions", []):
            d["referenceVersions"] = vs
            changed.append(d["id"])
            print("updated %s -> %s" % (d["id"], vs))
    with open("distros.json", "w", encoding="utf-8") as f:
        json.dump(doc, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print("changed:", ", ".join(changed) or "(none)")


if __name__ == "__main__":
    main()
