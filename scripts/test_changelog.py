"""Exercise changelog decisions without GitHub access."""

import unittest

from check_changelog import check_change


class ChangelogTests(unittest.TestCase):
    heading = "# Changelog\n\n## Unreleased\n\n"
    notes = "### Fixed\n\n- Report counterexamples.\n\n"
    history = "## [0.1.0] - 2026-12-15\n\nFirst release.\n"
    base = heading + notes + history

    def test_initial_changelog_and_user_changes(self):
        check_change(None, self.base, set())
        check_change(self.base, self.base.replace("Report", "Explain"), set())
        check_change(self.base, self.heading + "- New feature.\n" + self.notes + self.history, set())

    def test_label_added_and_removed(self):
        check_change(self.base, self.base, {"skip-changelog", "documentation"})
        for labels in (set(), {"documentation"}, {"skip-changelog-later"}):
            with self.subTest(labels=labels), self.assertRaisesRegex(ValueError, "Unreleased"):
                check_change(self.base, self.base, labels)

    def test_label_does_not_skip_validation(self):
        for text in ("", self.base + self.history, self.base.replace("First release.", "")):
            with self.subTest(text=text), self.assertRaises(ValueError):
                check_change(self.base, text, {"skip-changelog"})

    def test_cosmetic_edits_and_history_do_not_count(self):
        for body in ("\n", "### Added\n", "<!-- reminder -->\n", "[1]: https://example.com\n"):
            with self.subTest(body=body), self.assertRaises(ValueError):
                check_change(self.base, self.heading + body + self.notes + self.history, set())
        for text in (self.base.replace("First", "Original"), self.base.replace("- Report", "-  Report"),
                     self.heading + self.history):
            with self.subTest(text=text), self.assertRaises(ValueError):
                check_change(self.base, text, set())

    def test_release_preparation(self):
        prepared = self.heading + "## [0.2.0] - 2026-12-16\n\n" + self.notes + self.history
        check_change(self.base, prepared, set())
        with self.assertRaises(ValueError):
            check_change(self.heading + self.history, prepared, set())
