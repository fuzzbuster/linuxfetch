#!/usr/bin/env python3
"""Refresh referenceVersions using the sources and policies in distros.json.

Read shared MirrorZ / isoinfo indexes first, then use the official source for
uncovered distros. Failed discovery preserves the existing reference list.

    python3 scripts/update_references.py --dry-run
    python3 scripts/update_references.py
"""

import argparse
import json
import re
import urllib.request
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

DATA_PATH = Path(__file__).resolve().parents[1] / "distros.json"
HEADERS = {"User-Agent": "LinuxFetch/1.0"}
TIMEOUT = 20
NOISE = re.compile(
    r"^(assets?|static|css|js|fonts?|img|images|media|lib|vendor|include|icons?|cdicons?|project|\.well-known)/?$",
    re.I,
)
NUMBER = re.compile(r"\d+(?:\.\d+)*")
ARTIFACT = re.compile(r"\.(iso|img|tar|tar\.gz|tar\.xz|qcow2|zsync|sha256|sha256sums?)$", re.I)
PRERELEASE = re.compile(
    r"(?:^|[^a-z0-9])(alpha|beta|rc\d*|pre|devel|development|rawhide|daily)(?:$|[^a-z0-9])",
    re.I,
)


def fetch(url):
    request = urllib.request.Request(url, headers=HEADERS)
    with urllib.request.urlopen(request, timeout=TIMEOUT) as response:
        return response.read(32 << 20).decode("utf-8", "replace")


class ListingParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.links = []

    def handle_starttag(self, tag, attrs):
        if tag == "a":
            for key, value in attrs:
                if key == "href" and value:
                    self.links.append(value.removeprefix("./"))


def listing_links(html):
    """Accept directory listings and the explicitly recognized Aliyun portal."""
    parser = ListingParser()
    parser.feed(html)
    links = [
        link for link in parser.links
        if not link.startswith(("http", "//", "?", "#", ".."))
    ]
    relative = [link for link in links if not link.startswith("/")]
    title = re.search(r"<title\b[^>]*>(.*?)</title>", html, re.I | re.S)
    if title and "安装包下载-开源镜像站-阿里云" in title.group(1):
        versions = [link.rstrip("/") for link in relative if NUMBER.fullmatch(link.rstrip("/"))]
        if len(versions) >= 3:
            return [version + "/" for version in versions]
    is_listing = (
        bool(title and re.search(r"index of", title.group(1), re.I))
        or any(link in ("..", "../") for link in parser.links)
        or sum(link.endswith("/") and not NOISE.fullmatch(link) for link in relative) >= 3
        or any(ARTIFACT.search(link) for link in relative)
    )
    if not is_listing:
        return []
    return [
        link.rstrip("/").rsplit("/", 1)[-1] + ("/" if link.endswith("/") else "")
        if link.startswith("/") else link
        for link in links
    ]


def sort_desc(versions):
    def key(version):
        return [
            (0, int(part)) if part.isdigit() else (1, part.casefold())
            for part in re.split(r"(\d+)", version)
        ]

    return sorted(set(versions), key=key, reverse=True)


def drop_bare_aliases(versions):
    """Keep point releases instead of their bare major / series aliases."""
    return [
        version for version in versions
        if not any(other.startswith(version + ".") for other in versions)
    ]


def load_indexes(urls):
    entries = []
    for url in urls:
        try:
            data = json.loads(fetch(url))
            items = data["info"] if isinstance(data, dict) else data
            if not isinstance(items, list):
                raise ValueError("expected an ISO index array")
            entries.extend(item for item in items if isinstance(item, dict))
            print("loaded index:", url)
        except (OSError, ValueError, KeyError, TypeError) as error:
            print("index: skip", url, error)
    return entries


def indexed_versions(distro, entries):
    policy = distro["referenceUpdate"]
    names = {name.casefold() for name in [distro["id"], distro["name"], *policy.get("names", [])]}
    pattern = re.compile(policy["filePattern"], re.I)
    versions = []
    for entry in entries:
        if entry.get("category") != "os" or str(entry.get("distro", "")).casefold() not in names:
            continue
        items = entry.get("urls", [])
        if not isinstance(items, list):
            continue
        for item in items:
            if not isinstance(item, dict) or not isinstance(item.get("url"), str):
                continue
            if PRERELEASE.search(item["url"] + " " + str(item.get("name", ""))):
                continue
            try:
                filename = unquote(urlsplit(item["url"]).path).rsplit("/", 1)[-1]
            except ValueError:
                continue
            match = pattern.fullmatch(filename)
            if match:
                versions.append(match.group(1))
    return versions


def fallback_versions(distro):
    policy = distro["referenceUpdate"]
    fallback = policy["fallback"]
    body = fetch(distro["origin"])
    source_type = fallback["type"]
    if source_type == "json":
        data = json.loads(body)
        items = data[fallback["items"]] if "items" in fallback else data
        if not isinstance(items, list):
            raise ValueError("expected a releases array")
        return [
            entry["version"] for entry in items
            if isinstance(entry, dict) and entry.get(fallback["artifactField"])
            and isinstance(entry.get("version"), str) and NUMBER.fullmatch(entry["version"])
            and not PRERELEASE.search(str(entry[fallback["artifactField"]]))
        ]
    if source_type != "directory":
        raise ValueError("unknown reference source type: " + source_type)
    pattern = re.compile(fallback["pattern"])
    versions = [
        match.group(1) for link in listing_links(body) if link.endswith("/")
        if (match := pattern.fullmatch(link.rstrip("/")))
    ]
    versions = drop_bare_aliases(sort_desc(versions))
    verified = []
    for version in versions:
        url = urljoin(distro["origin"], fallback["imagePath"].format(version=version))
        try:
            links = listing_links(fetch(url))
            if any(urlsplit(link).path.lower().endswith(".iso") for link in links):
                verified.append(version)
        except OSError:
            continue
        if len(verified) == policy["limit"]:
            break
    return verified


def select_versions(distro, versions, partial=False):
    policy = distro["referenceUpdate"]
    prefix = policy.get("versionPrefix", "")
    if partial:
        # Shared indexes often contain only the latest ISO. Do not erase or
        # downgrade newer references when a mirror's index lags behind.
        versions = versions + [
            version.removeprefix(prefix) for version in distro["referenceVersions"]
            if NUMBER.fullmatch(version.removeprefix(prefix))
        ]
    selected = drop_bare_aliases(sort_desc(versions))[:policy["limit"]]
    return (
        policy.get("prepend", [])
        + [prefix + version for version in selected]
        + policy.get("append", [])
    )


def refresh(doc):
    entries = load_indexes(doc["referenceSources"])
    refreshed = {}
    for distro in doc["distros"]:
        versions = indexed_versions(distro, entries)
        partial = bool(versions)
        if not versions:
            try:
                versions = fallback_versions(distro)
            except (OSError, ValueError, KeyError, TypeError) as error:
                print(distro["id"] + ": skip", error)
        if versions:
            refreshed[distro["id"]] = select_versions(distro, versions, partial)
        else:
            print(distro["id"] + ": keeping existing references")
    return refreshed


def render_updates(text, updates):
    """Replace only reference arrays, preserving unrelated JSON formatting."""
    for distro_id, versions in updates.items():
        pattern = (
            r'("id"\s*:\s*' + re.escape(json.dumps(distro_id))
            + r'.*?"referenceVersions"\s*:\s*)\[[^\]]*\]'
        )
        text, count = re.subn(
            pattern,
            lambda match: match.group(1) + json.dumps(versions, ensure_ascii=False),
            text, count=1, flags=re.S,
        )
        if count != 1:
            raise ValueError("missing referenceVersions for " + distro_id)
    return text


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true", help="print changes without writing")
    args = parser.parse_args(argv)
    text = DATA_PATH.read_text(encoding="utf-8")
    doc = json.loads(text)
    refreshed = refresh(doc)
    if not refreshed:
        print("nothing refreshed; aborting")
        return 1
    updates = {
        distro["id"]: refreshed[distro["id"]] for distro in doc["distros"]
        if distro["id"] in refreshed and refreshed[distro["id"]] != distro["referenceVersions"]
    }
    for distro_id, versions in updates.items():
        print(("would update" if args.dry_run else "updated"), distro_id, "->", versions)
    if updates and not args.dry_run:
        DATA_PATH.write_text(render_updates(text, updates), encoding="utf-8")
    print("changed:", ", ".join(updates) or "(none)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
