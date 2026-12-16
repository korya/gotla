"""Exercise tag selection, artifact validation and publication without network access."""

from datetime import date
from hashlib import sha256
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
from zipfile import BadZipFile, ZipFile, ZipInfo

import release


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dist = Path(tmp.name) / "dist"
        self.dist.mkdir()
        self.changelog = Path(tmp.name) / "CHANGELOG.md"
        self.body = "### Fixed\n\n- Preserve `x` in traces.\n- Check a → b."
        self.old = "## [0.1.0] - 2026-12-15\n\nInitial release.\n"
        self.pending = f"# Changelog\n\n## Unreleased\n\n{self.body}\n\n{self.old}"
        self.changelog.write_text(self.pending, encoding="utf-8")
        self.tag = "v0.2.0"
        for target in release.TARGETS:
            self.package(target, release.executable(target))

    def package(self, target, name, mode=0o755):
        path = self.dist / release.archive_name(self.tag, target)
        with ZipFile(path, "w") as bundle:
            info = ZipInfo(name)
            info.external_attr = mode << 16
            bundle.writestr(info, target)
        return path

    def test_tags(self):
        self.assertEqual(release.version("v10.0.100"), (10, 0, 100))
        for tag in ("", "1.2.3", "v1.2", "v1a2b3", "v1.2.3-rc1", "v1.2.3+build",
                    "v1.2.3.4", "v01.0.0", "v1.00.3", "v1.0.03", "v1.2.3/other"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                release.version(tag)

    def test_prepare_preserves_body_and_history(self):
        release.prepare("0.2.0", self.changelog)
        heading = f"## [0.2.0] - {date.today().isoformat()}"
        text = self.changelog.read_text(encoding="utf-8")
        self.assertEqual(text, self.pending.replace("## Unreleased", "## Unreleased\n\n" + heading))
        self.assertEqual(release.sections(text)["Unreleased"], "")
        self.assertEqual(release.release_notes(self.tag, self.changelog), self.body)
        self.assertEqual(release.release_notes("v0.1.0", self.changelog), "Initial release.")
        with self.assertRaisesRegex(ValueError, "Unreleased"):
            release.prepare("0.2.1", self.changelog)
        self.assertEqual(self.changelog.read_text(encoding="utf-8"), text)

    def test_prepare_rejects_bad_input_without_writing(self):
        for number in ("", "0.1.0", "v0.2.0", "0.2", "1.2.3-rc1"):
            with self.subTest(number=number), self.assertRaises(ValueError):
                release.prepare(number, self.changelog)
            self.assertEqual(self.changelog.read_text(encoding="utf-8"), self.pending)

    def test_validate_headings_and_nonempty_releases(self):
        for text in (self.old, self.pending + self.old, self.pending + "## Unreleased\n",
                     self.pending.replace("2026-12-15", "2026-02-31"),
                     self.pending.replace("[0.1.0]", "0.1.0"),
                     self.pending.replace("Initial release.", ""),
                     self.pending.replace("Initial release.", "### Fixed\n<!-- todo -->")):
            with self.subTest(text=text), self.assertRaises(ValueError):
                release.sections(text)

    def test_checksums(self):
        files = release.assets(self.dist, self.tag)
        self.assertEqual(len(files), 7)
        checks = (self.dist / "SHA256SUMS-archives").read_text().splitlines()
        self.assertEqual(len(checks), 5)
        for line in checks:
            digest, name = line.split("  ")
            self.assertEqual(sha256((self.dist / name).read_bytes()).hexdigest(), digest)
        self.assertEqual((self.dist / "SHA256SUMS").read_text().splitlines(),
                         [checks[0], sha256(b"darwin_arm64").hexdigest() + "  gotla"])

    def test_incomplete_or_damaged_set(self):
        extra = self.dist / "extra.zip"
        extra.touch()
        with self.assertRaises(ValueError):
            release.assets(self.dist, self.tag)
        extra.unlink()
        target = "linux_arm64"
        archive = self.dist / release.archive_name(self.tag, target)
        archive.unlink()
        with self.assertRaises(ValueError):
            release.assets(self.dist, self.tag)
        archive.write_bytes(b"corrupt")
        with self.assertRaises(BadZipFile):
            release.assets(self.dist, self.tag)
        self.package(target, "gotla.exe")
        with self.assertRaises(ValueError):
            release.assets(self.dist, self.tag)
        self.package(target, "gotla", 0o644)
        with self.assertRaises(ValueError):
            release.assets(self.dist, self.tag)

    @patch("release.subprocess.run")
    @patch("release.output")
    def test_regular_release_uses_only_matching_notes(self, output, run):
        release.prepare("0.2.0", self.changelog)
        text = self.changelog.read_text(encoding="utf-8")
        self.changelog.write_text(text.replace("## Unreleased", "## Unreleased\n\n- Later work."),
                                  encoding="utf-8")
        output.side_effect = ["v0.1.0", "abc", "abc"]
        release.publish(self.dist, self.tag, "abc", "owner/repo", self.changelog)
        run.assert_called_once()
        args = run.call_args.args[0]
        self.assertEqual(args[:4], ["gh", "release", "create", self.tag])
        self.assertNotIn("--prerelease", args)
        self.assertIn("--verify-tag", args)
        self.assertNotIn("--generate-notes", args)
        self.assertEqual(args[args.index("--notes-file") + 1], "-")
        self.assertEqual(run.call_args.kwargs["input"], self.body)
        self.assertEqual(set(args[-7:]), set(self.dist.iterdir()))

    @patch("release.subprocess.run")
    def test_missing_or_invalid_section_never_contacts_github(self, run):
        for text in (self.pending, self.pending + self.old,
                     self.pending + "## [0.2.0] - 2026-12-16\n\n### Added\n"):
            self.changelog.write_text(text, encoding="utf-8")
            with self.assertRaises(ValueError):
                release.publish(self.dist, self.tag, "abc", "owner/repo", self.changelog)
        run.assert_not_called()

    @patch("release.subprocess.run")
    @patch("release.output")
    def test_existing_release_and_moved_tag(self, output, run):
        release.prepare("0.2.0", self.changelog)
        for responses in ([self.tag], ["", "other"], ["", "abc", "other"]):
            output.side_effect = responses
            with self.assertRaises(ValueError):
                release.publish(self.dist, self.tag, "abc", "owner/repo", self.changelog)
        run.assert_not_called()
