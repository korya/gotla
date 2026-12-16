"""Exercise tag selection, artifact validation and publication without network access."""

from datetime import date
from hashlib import sha256
import os
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
from zipfile import BadZipFile, ZipFile, ZipInfo

import archives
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
        for target in archives.TARGETS:
            self.package(target, archives.executable(target))
        self.expected = self.write_manifests()

    def write_manifests(self):
        checks = archives.manifests(self.dist, self.tag)
        for name, data in checks.items():
            (self.dist / name).write_bytes(data)
        return sha256(checks[archives.MANIFEST]).hexdigest()

    def verify(self):
        return archives.verify_set(self.dist, self.tag, self.expected)

    def package(self, target, name, mode=0o755):
        path = self.dist / archives.archive_name(self.tag, target)
        with ZipFile(path, "w") as bundle:
            info = ZipInfo(name)
            info.external_attr = (0o100000 | mode) << 16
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
        files = self.verify()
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
            self.verify()
        extra.unlink()
        target = "linux_arm64"
        archive = self.dist / archives.archive_name(self.tag, target)
        archive.unlink()
        with self.assertRaises(ValueError):
            self.verify()
        archive.write_bytes(b"corrupt")
        with self.assertRaises(BadZipFile):
            self.verify()
        self.package(target, "gotla.exe")
        with self.assertRaises(ValueError):
            self.verify()
        self.package(target, "gotla", 0o644)
        with self.assertRaises(ValueError):
            self.verify()

    def test_repeated_pack_is_identical(self):
        for name in ("gotla", "gotla.exe"):
            first, second = self.dist / "one", self.dist / "two"
            archives.pack(first, name, b"binary")
            archives.pack(second, name, b"binary")
            self.assertEqual(first.read_bytes(), second.read_bytes())
            with ZipFile(first) as z:
                info = z.getinfo(name)
                self.assertEqual(info.date_time, (1980, 1, 1, 0, 0, 0))
                self.assertEqual(info.external_attr >> 16, 0o100755)
            first.unlink()
            second.unlink()

    @patch("archives.subprocess.check_output")
    def test_wrong_build_fails_before_packaging(self, output):
        pins = ["github.com/korya/gotla/cmd/gotla", "GOOS=windows", "GOARCH=arm64",
                "CGO_ENABLED=0", "vcs.revision=abc", "vcs.modified=false"]
        output.return_value = " ".join(pins)
        archives.verify_binary("test", "windows_arm64", "abc")
        for missing in pins:
            output.return_value = " ".join(p for p in pins if p != missing)
            with self.subTest(missing=missing), self.assertRaisesRegex(ValueError, "metadata"):
                archives.verify_binary("test", "windows_arm64", "abc")

    @patch("archives.build_all", return_value="digest")
    @patch("release.subprocess.run")
    @patch("release.release_notes")
    def test_only_manual_rehearsal_creates_a_local_tag(self, notes, run, build):
        output = self.dist.parent / "output"
        for event in ("pull_request", "workflow_dispatch", "push"):
            output.write_text("")
            with self.subTest(event=event), patch.dict(os.environ, {
                "GITHUB_EVENT_NAME": event, "GITHUB_SHA": "abc",
                "RUNNER_TEMP": str(self.dist.parent), "GITHUB_OUTPUT": str(output)
            }), patch("sys.argv", ["release.py", "build", self.tag]):
                release.main()
                if event == "workflow_dispatch":
                    run.assert_called_once_with(["git", "tag", self.tag, "abc"], check=True)
                else:
                    run.assert_not_called()
                if event == "pull_request":
                    notes.assert_not_called()
                else:
                    notes.assert_called_once_with(self.tag)
                build.assert_called_once_with(self.dist, self.tag, "abc")
                self.assertEqual(output.read_text(), "manifest=digest\n")
            for mock in (notes, run, build):
                mock.reset_mock()

    @patch("archives.verify_binary")
    @patch("archives.subprocess.run")
    def test_one_host_builds_all_targets_without_executing_them(self, run, verify):
        targets = []

        def compile_cli(args, env, check):
            self.assertEqual(args[:2], ["go", "build"])
            self.assertEqual(env["CGO_ENABLED"], "0")
            target = env["GOOS"] + "_" + env["GOARCH"]
            targets.append(target)
            Path(args[args.index("-o") + 1]).write_bytes(target.encode())

        run.side_effect = compile_cli
        dest = self.dist.parent / "new"
        manifest = archives.build_all(dest, self.tag, "abc")
        self.assertEqual(targets, ["darwin_arm64", "linux_amd64", "linux_arm64",
                                   "windows_amd64", "windows_arm64"])
        self.assertEqual([call.args[1:] for call in verify.call_args_list],
                         [(t, "abc") for t in targets])
        self.assertEqual(len(archives.verify_set(dest, self.tag, manifest)), 7)
        with self.assertRaisesRegex(ValueError, "empty"):
            archives.build_all(dest, self.tag, "abc")

    @patch("release.output")
    def test_replaced_archives_cannot_be_published_even_with_new_checksums(self, output):
        release.prepare("0.2.0", self.changelog)
        mac = self.dist / archives.archive_name(self.tag, "darwin_arm64")
        linux = self.dist / archives.archive_name(self.tag, "linux_arm64")
        mac.write_bytes(linux.read_bytes())
        self.write_manifests()
        with self.assertRaisesRegex(ValueError, "differs"):
            release.publish(self.dist, self.tag, "abc", "owner/repo", self.expected, self.changelog)
        output.assert_not_called()

    def test_checksum_files_cannot_be_changed(self):
        for name in ("SHA256SUMS", archives.MANIFEST):
            (self.dist / name).write_bytes(b"changed")
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, name):
                self.verify()
            self.write_manifests()

    @patch("release.smoke")
    @patch("release.output", return_value="linux\namd64")
    def test_native_test_rejects_wrong_host_or_changed_files(self, host, smoke):
        with self.assertRaisesRegex(ValueError, "expected native"):
            release.test_native(self.dist, self.tag, "darwin_arm64", "abc", self.expected)
        with self.assertRaisesRegex(ValueError, "differs"):
            release.test_native(self.dist, self.tag, "linux_amd64", "abc", "wrong")
        smoke.assert_not_called()

    @patch("release.subprocess.run")
    @patch("archives.verify_binary")
    @patch("release.smoke")
    @patch("release.output")
    def test_native_uses_transferred_binary_without_rebuilding(self, host, smoke, verify, run):
        for target in archives.TARGETS:
            host.return_value = target.replace("_", "\n")
            smoke.side_effect = lambda path: self.assertEqual(path.read_text(), target)
            release.test_native(self.dist, self.tag, target, "abc", self.expected)
            binary = smoke.call_args.args[0]
            self.assertEqual(binary.name, archives.executable(target))
            verify.assert_called_once_with(binary, target, "abc")
            commands = [c.args[0] for c in run.call_args_list]
            if target == "darwin_arm64":
                self.assertEqual(commands.pop(0), ["codesign", "--verify", "--strict", binary])
            if target in ("darwin_arm64", "linux_amd64"):
                command = commands.pop(0)
                self.assertEqual(command[:4], ["go", "run", "./cmd/reference", "accept"])
                self.assertEqual(command[-2:], ["-candidate", binary])
            self.assertFalse(commands)
            verify.reset_mock()
            run.reset_mock()

    @patch("release.subprocess.run")
    @patch("release.output")
    def test_regular_release_uses_only_matching_notes(self, output, run):
        release.prepare("0.2.0", self.changelog)
        text = self.changelog.read_text(encoding="utf-8")
        self.changelog.write_text(text.replace("## Unreleased", "## Unreleased\n\n- Later work."),
                                  encoding="utf-8")
        output.side_effect = ["v0.1.0", "abc", "abc"]
        release.publish(self.dist, self.tag, "abc", "owner/repo", self.expected, self.changelog)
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
                release.publish(self.dist, self.tag, "abc", "owner/repo", self.expected, self.changelog)
        run.assert_not_called()

    @patch("release.subprocess.run")
    @patch("release.output")
    def test_existing_release_and_moved_tag(self, output, run):
        release.prepare("0.2.0", self.changelog)
        for responses in ([self.tag], ["", "other"], ["", "abc", "other"]):
            output.side_effect = responses
            with self.assertRaises(ValueError):
                release.publish(self.dist, self.tag, "abc", "owner/repo", self.expected, self.changelog)
        run.assert_not_called()
