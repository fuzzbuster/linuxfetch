import contextlib
import copy
import io
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import update_references as updater


class ReferenceUpdaterTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.text = updater.DATA_PATH.read_text(encoding="utf-8")
        cls.doc = json.loads(cls.text)
        cls.distros = {distro["id"]: distro for distro in cls.doc["distros"]}

    def setUp(self):
        self.output = contextlib.redirect_stdout(io.StringIO())
        self.output.__enter__()
        self.addCleanup(self.output.__exit__, None, None, None)

    def test_index_formats_and_failed_source_are_independent(self):
        entries = [{"distro": "Ubuntu", "category": "os", "urls": []}]
        responses = [OSError("offline"), json.dumps({"info": entries}), json.dumps(entries)]
        with patch.object(updater, "fetch", side_effect=responses) as fetch:
            result = updater.load_indexes(["broken", "mirrorz", "isoinfo"])
        self.assertEqual(result, entries + entries)
        self.assertEqual(fetch.call_count, 3)

    def test_iso_versions_follow_configured_filename_rules(self):
        samples = {
            "ubuntu": ("Ubuntu", "ubuntu-26.10-desktop-amd64.iso", "26.10"),
            "debian": ("debian", "debian-live-13.7.0-amd64-xfce.iso", "13.7.0"),
            "fedora": ("Fedora", "Fedora-Workstation-Live-x86_64-44-1.7.iso", "44"),
            "arch": ("archlinux", "archlinux-2026.11.01-x86_64.iso", "2026.11.01"),
            "opensuse": ("openSUSE", "openSUSE-Leap-16.1-x86_64-DVD.iso", "16.1"),
            "mint": ("linuxmint", "linuxmint-22.3-cinnamon-64bit.iso", "22.3"),
            "kali": ("Kali", "kali-linux-2026.3-installer-amd64.iso", "2026.3"),
            "rocky": ("Rocky Linux", "Rocky-10.2-x86_64-dvd.iso", "10.2"),
            "alma": ("AlmaLinux", "AlmaLinux-10.2-x86_64-dvd.iso", "10.2"),
            "centos": ("CentOS", "CentOS-Stream-10-latest-x86_64-dvd1.iso", "10"),
        }
        for distro_id, (name, filename, version) in samples.items():
            with self.subTest(distro=distro_id):
                entry = {"distro": name, "category": "os", "urls": [{"url": "/iso/" + filename}]}
                self.assertEqual(updater.indexed_versions(self.distros[distro_id], [entry]), [version])

    def test_index_ignores_prereleases_non_isos_and_malformed_groups(self):
        entries = [
            {"distro": "Ubuntu", "category": "os", "urls": [
                {"url": "/iso/ubuntu-27.04-beta-desktop-amd64.iso"},
                {"url": "/iso/ubuntu-27.04-desktop-amd64.iso", "name": "27.04 Beta"},
                {"url": "/iso/ubuntu-26.10-desktop-amd64.iso.sha256"},
                {"url": "/iso/ubuntu-26.10-server-amd64.img.xz"},
                {"url": "/iso/ubuntu-26.10-desktop-amd64.iso?download=1"},
                None, {"url": None}, {"url": "https://["},
            ]},
            {"distro": "Ubuntu", "category": "app", "urls": [
                {"url": "/iso/ubuntu-99.99-desktop-amd64.iso"},
            ]},
            {"distro": "Ubuntu", "category": "os", "urls": None},
        ]
        self.assertEqual(updater.indexed_versions(self.distros["ubuntu"], entries), ["26.10"])

    def test_partial_index_preserves_newer_references_and_aliases(self):
        # Mirror indexes can lag behind and often list only one release.
        self.assertEqual(
            updater.select_versions(self.distros["debian"], ["13.6.0"], partial=True),
            ["current", "13.7.0", "13.6.0"],
        )
        self.assertEqual(
            updater.select_versions(self.distros["arch"], ["2026.11.01"], partial=True),
            ["2026.11.01", "2026.10.01", "latest"],
        )
        self.assertEqual(
            updater.select_versions(self.distros["opensuse"], ["16.1", "15.6"]),
            ["Tumbleweed", "16.1", "15.6"],
        )
        self.assertEqual(
            updater.select_versions(self.distros["kali"], ["2026.3", "2026.2"]),
            ["kali-2026.3", "kali-2026.2"],
        )

    def test_point_releases_displace_only_matching_aliases(self):
        # The old updater treated substring matches as aliases, and retained
        # bare major aliases that displaced Rocky / Alma point releases.
        versions = ["10", "10.2", "9", "9.8", "26.04", "26.04.1", "6.04", "26.04.2"]
        self.assertEqual(
            updater.drop_bare_aliases(updater.sort_desc(versions)),
            ["26.04.2", "26.04.1", "10.2", "9.8", "6.04"],
        )

    def test_directory_shape_contract(self):
        self.assertEqual(updater.listing_links('<a href="26.10/">Download</a>'), [])
        self.assertEqual(updater.listing_links('<a href="/releases/26.10/">Download</a>'), [])
        self.assertEqual(
            updater.listing_links('<a href="assets/">A</a><a href="css/">C</a><a href="js/">J</a>'),
            [],
        )
        self.assertEqual(
            updater.listing_links('<a href="..">Parent</a><a href="/releases/26.10/">26.10</a>'),
            ["26.10/"],
        )
        self.assertEqual(
            updater.listing_links(
                '<title>ubuntu安装包下载-开源镜像站-阿里云</title>'
                '<a href="24.04">A</a><a href="26.04">B</a><a href="26.10">C</a>'
            ),
            ["24.04/", "26.04/", "26.10/"],
        )

    def test_directory_fallback_checks_iso_content_not_http_success(self):
        # HTTP 200 may be a portal page with no downloadable ISO.
        root = '<title>Index of /rocky/</title>' + "".join(
            '<a href="%s/">%s</a>' % (version, version)
            for version in ["10.2", "10", "9.8", "9", "8.10"]
        )
        responses = [
            root,
            '<a href="/download">Download portal</a>',
            '<a href="Rocky-9.8-x86_64-dvd.iso">ISO</a>',
            '<a href="Rocky-8.10-x86_64-dvd.iso">ISO</a>',
        ]
        with patch.object(updater, "fetch", side_effect=responses) as fetch:
            self.assertEqual(updater.fallback_versions(self.distros["rocky"]), ["9.8", "8.10"])
        self.assertEqual(fetch.call_count, 4)

    def test_json_fallback_supports_both_official_shapes(self):
        entries = [
            {"version": "44", "link": "https://example.org/44.iso"},
            {"version": "45 Beta", "link": "https://example.org/beta.iso"},
            {"version": "45", "link": "https://example.org/rawhide/45.iso"},
            {"version": "43", "link": ""},
        ]
        with patch.object(updater, "fetch", return_value=json.dumps(entries)):
            self.assertEqual(updater.fallback_versions(self.distros["fedora"]), ["44"])
        data = {"releases": [
            {"version": "2026.11.01", "iso_url": "https://example.org/arch.iso"},
            {"version": "2026.10.01", "iso_url": None},
        ]}
        with patch.object(updater, "fetch", return_value=json.dumps(data)):
            self.assertEqual(updater.fallback_versions(self.distros["arch"]), ["2026.11.01"])

    def test_shared_index_is_fetched_once_and_official_failure_is_isolated(self):
        doc = copy.deepcopy(self.doc)
        doc["distros"] = [self.distros["ubuntu"], self.distros["rocky"]]
        entry = {"distro": "Ubuntu", "category": "os", "urls": [
            {"url": "/ubuntu-releases/26.10/ubuntu-26.10-desktop-amd64.iso"},
        ]}
        responses = [json.dumps({"info": [entry]}), json.dumps([entry]), OSError("offline")]
        with patch.object(updater, "fetch", side_effect=responses) as fetch:
            refreshed = updater.refresh(doc)
        self.assertEqual(set(refreshed), {"ubuntu"})
        self.assertEqual(
            [call.args[0] for call in fetch.call_args_list],
            doc["referenceSources"] + [self.distros["rocky"]["origin"]],
        )
        self.assertEqual(doc["distros"][1]["referenceVersions"], ["10.2", "9.8", "8.10"])

    def test_render_changes_only_target_reference_arrays(self):
        updates = {"arch": ["2026.11.01", "2026.10.01", "latest"]}
        rendered = updater.render_updates(self.text, updates)
        expected = copy.deepcopy(self.doc)
        for distro in expected["distros"]:
            if distro["id"] in updates:
                distro["referenceVersions"] = updates[distro["id"]]
        self.assertEqual(json.loads(rendered), expected)
        self.assertEqual(rendered, self.text.replace(
            json.dumps(self.distros["arch"]["referenceVersions"]), json.dumps(updates["arch"]),
        ))

    def test_failed_discovery_keeps_file_and_exits_nonzero(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "distros.json"
            path.write_text(self.text, encoding="utf-8")
            with patch.object(updater, "DATA_PATH", path), patch.object(
                updater, "fetch", side_effect=OSError("offline"),
            ):
                self.assertEqual(updater.main([]), 1)
            self.assertEqual(path.read_text(encoding="utf-8"), self.text)

    def test_dry_run_and_unchanged_refresh_do_not_write(self):
        refreshed = {distro["id"]: distro["referenceVersions"] for distro in self.doc["distros"]}
        with patch.object(updater, "refresh", return_value=refreshed), patch.object(
            Path, "write_text",
        ) as write:
            self.assertEqual(updater.main([]), 0)
            refreshed["arch"] = ["2026.11.01", "2026.10.01", "latest"]
            self.assertEqual(updater.main(["--dry-run"]), 0)
            write.assert_not_called()

    def test_successful_refresh_writes_only_changed_references(self):
        refreshed = {"arch": ["2026.11.01", "2026.10.01", "latest"]}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "distros.json"
            path.write_text(self.text, encoding="utf-8")
            with patch.object(updater, "DATA_PATH", path), patch.object(
                updater, "refresh", return_value=refreshed,
            ):
                self.assertEqual(updater.main([]), 0)
            self.assertEqual(
                path.read_text(encoding="utf-8"),
                updater.render_updates(self.text, refreshed),
            )


if __name__ == "__main__":
    unittest.main()
