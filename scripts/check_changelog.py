"""Check the changelog on GitHub's pull request merge commit."""

import json
import os
from pathlib import Path
import re
import subprocess
import sys

from release import CHANGELOG, sections


def notes(body):
    body = re.sub(r"<!--.*?-->", "", body, flags=re.DOTALL)
    return {" ".join(line.split()) for line in body.splitlines()
            if line.strip(" \t-*#") and not line.lstrip().startswith("#")
            and not re.match(r"^\s*\[[^]]+\]:", line)}


def check_change(base, current, labels):
    after = sections(current)
    if "skip-changelog" in labels:
        return
    before = sections(base) if base is not None else {"Unreleased": ""}
    old = notes(before["Unreleased"])
    new = notes(after["Unreleased"])
    if new - old:
        return
    # A release PR moves the pending notes to a new dated section.
    if old and not new and any(notes(after[tag]) for tag in after.keys() - before.keys()):
        return
    raise ValueError("Update ## Unreleased in CHANGELOG.md or apply skip-changelog "
                     "for a PR with no user-visible change. See AGENTS.md.")


def run():
    event = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text(encoding="utf-8"))
    labels = {label["name"] for label in event["pull_request"]["labels"]}
    # The first parent is the base of the tested merge, even if master has advanced.
    base = None
    if subprocess.check_output(["git", "ls-tree", "HEAD^1", "--", str(CHANGELOG)]):
        base = subprocess.check_output(["git", "show", f"HEAD^1:{CHANGELOG}"]).decode("utf-8")
    check_change(base, CHANGELOG.read_text(encoding="utf-8"), labels)


if __name__ == "__main__":
    try:
        run()
    except ValueError as exc:
        sys.exit(str(exc))
