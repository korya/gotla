"""Build one native archive per runner and publish the complete release set."""

import argparse
from datetime import date
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile

TARGETS = ("darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64", "windows_arm64")
TAG = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")


def version(tag):
    match = TAG.fullmatch(tag)
    if not match:
        raise ValueError("expected an exact vX.Y.Z tag without leading zeroes")
    return tuple(map(int, match.groups()))


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def archive_name(tag, target):
    return f"gotla_{tag[1:]}_{target}.zip"


def executable(target):
    return "gotla.exe" if target.startswith("windows_") else "gotla"


def smoke(binary):
    models = Path("testdata/models")
    for model, config, count, kind, prop, loop in (
        ("Counter", "Bounded", 3, None, None, None),
        ("Counter", "BelowTwo", None, "invariant", "BelowTwo", 0),
        ("Progress", "WeakFALSE", None, "temporal", "ProgressMade", 1),
        ("Progress", "StrongFALSE", 4, None, None, None),
    ):
        run = subprocess.run(
            [binary, "check", models / (model + ".tla"), "--config",
             models / (config + ".cfg"), "--json"],
            stdout=subprocess.PIPE, timeout=30, check=False,
        )
        result = json.loads(run.stdout)
        if kind is None:
            valid = (run.returncode == 0 and result["outcome"] == "pass"
                     and result["exhaustive"] and result["count"] == count)
        else:
            valid = (run.returncode == 1 and result["outcome"] == "violation"
                     and result["kind"] == kind and result["property"] == prop
                     and result["trace"]["loop"] == loop)
        if not valid:
            raise ValueError(f"unexpected {config} result with exit {run.returncode}: {result}")


def build(dist, tag, target, revision):
    version(tag)
    host = "_".join(output("go", "env", "GOHOSTOS", "GOHOSTARCH").splitlines())
    if target not in TARGETS or host != target:
        raise ValueError(f"expected native {target}, found {host}")
    dist.mkdir(parents=True, exist_ok=True)
    name = executable(target)
    with TemporaryDirectory() as tmp:
        binary = Path(tmp) / name
        subprocess.run(
            ["go", "build", "-trimpath", "-buildvcs=true", "-o", binary, "./cmd/gotla"],
            env=dict(os.environ, CGO_ENABLED="0"), check=True,
        )
        metadata = output("go", "version", "-m", binary).split()
        system, arch = target.split("_")
        for pin in ("vcs.revision=" + revision, "vcs.modified=false", "GOOS=" + system, "GOARCH=" + arch):
            if pin not in metadata:
                raise ValueError(f"build metadata missing {pin}")
        archive = dist / archive_name(tag, target)
        with ZipFile(archive, "x", compression=ZIP_DEFLATED) as bundle:
            bundle.write(binary, name)
        with ZipFile(archive) as bundle:
            extracted = Path(bundle.extract(name, Path(tmp) / "extracted CLI"))
        extracted.chmod(0o755)
        if extracted.read_bytes() != binary.read_bytes():
            raise ValueError("packaging changed the executable")
        smoke(extracted)
        if system == "darwin":
            subprocess.run(["codesign", "--verify", "--strict", extracted], check=True)
            subprocess.run(["go", "run", "./cmd/reference", "accept", "-suite", "local",
                            "-cache", str(Path(tmp) / "cache"), "-candidate", extracted], check=True)


def checksum(data, name):
    return f"{hashlib.sha256(data).hexdigest()}  {name}\n"


def assets(dist, tag):
    version(tag)
    archives = [dist / archive_name(tag, target) for target in TARGETS]
    if set(dist.glob("*.zip")) != set(archives):
        raise ValueError("expected exactly the five release archives")
    checks = []
    for target, path in zip(TARGETS, archives):
        name = executable(target)
        with ZipFile(path) as bundle:
            if bundle.namelist() != [name] or not bundle.getinfo(name).file_size:
                raise ValueError(f"invalid contents of {path.name}")
            if not target.startswith("windows_") and not (bundle.getinfo(name).external_attr >> 16 & 0o111):
                raise ValueError(f"missing execute permission in {path.name}")
            binary = bundle.read(name)  # also verifies the CRC
        checks.append(checksum(path.read_bytes(), path.name))
        if target == "darwin_arm64":
            mac = checks[-1] + checksum(binary, name)
    # Keep the original Apple Silicon verification instructions working.
    (dist / "SHA256SUMS").write_text(mac, encoding="ascii")
    (dist / "SHA256SUMS-archives").write_text("".join(checks), encoding="ascii")
    return archives + [dist / "SHA256SUMS", dist / "SHA256SUMS-archives"]


CHANGELOG = Path("CHANGELOG.md")
UNRELEASED = "## Unreleased"


def has_notes(body):
    visible = re.sub(r"<!--.*?-->", "", body, flags=re.DOTALL)
    return any(line.strip(" \t-*#") and not line.lstrip().startswith("#")
               for line in visible.splitlines())


def sections(text):
    """Level-two headings delimit entries. Preserve the Markdown within each one."""
    headings = list(re.finditer(r"^##[ \t]+(.*)$", text, re.MULTILINE))
    if not headings or headings[0].group() != UNRELEASED:
        raise ValueError("CHANGELOG.md must start its entries with ## Unreleased")
    entries = {}
    for i, heading in enumerate(headings):
        key = "Unreleased"
        if i:
            match = re.fullmatch(r"\[([^\]]+)\] - ([0-9]{4}-[0-9]{2}-[0-9]{2})", heading[1])
            if not match:
                raise ValueError(f"expected ## [X.Y.Z] - YYYY-MM-DD, found {heading[0]}")
            key = "v" + match[1]
            version(key)
            date.fromisoformat(match[2])
        if key in entries:
            raise ValueError(f"duplicate changelog entry for {key}")
        end = headings[i + 1].start() if i + 1 < len(headings) else len(text)
        body = text[heading.end():end].strip("\n")
        if i and not has_notes(body):
            raise ValueError(f"empty changelog entry for {key}")
        entries[key] = body
    return entries


def release_notes(tag, path=CHANGELOG):
    version(tag)
    entries = sections(path.read_text(encoding="utf-8"))
    if tag not in entries:
        raise ValueError(f"missing changelog entry for {tag}")
    return entries[tag]


def prepare(number, path=CHANGELOG):
    if not number:
        raise ValueError("usage: make release VERSION=X.Y.Z")
    tag = "v" + number
    version(tag)
    text = path.read_text(encoding="utf-8")
    entries = sections(text)
    if tag in entries:
        raise ValueError(f"changelog already contains {tag}")
    if not has_notes(entries["Unreleased"]):
        raise ValueError("add release notes under ## Unreleased first")
    heading = f"## [{number}] - {date.today().isoformat()}"
    updated = re.sub(r"^## Unreleased$", UNRELEASED + "\n\n" + heading, text, count=1, flags=re.MULTILINE)
    if sections(updated).get(tag) != entries["Unreleased"]:
        raise ValueError("could not preserve the Unreleased section")
    path.write_text(updated, encoding="utf-8")


def publish(dist, tag, revision, repo, path=CHANGELOG):
    notes = release_notes(tag, path)
    files = assets(dist, tag)
    published = output("gh", "api", "--paginate", f"repos/{repo}/releases?per_page=100",
                       "--jq", ".[].tag_name").splitlines()
    if tag in published:
        raise ValueError(f"a release or draft already exists for {tag}")
    ref = "refs/tags/" + tag
    if (output("git", "rev-parse", ref + "^{commit}") != revision or
            output("gh", "api", f"repos/{repo}/commits/{tag}", "--jq", ".sha") != revision):
        raise ValueError("the requested tag no longer points to the tested commit")
    subprocess.run(["gh", "release", "create", tag, "--repo", repo, "--verify-tag",
                    "--title", "gotla " + tag, "--notes-file", "-", *files],
                   input=notes, encoding="utf-8", check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("check")
    commands.add_parser("prepare").add_argument("version")
    for command in ("notes", "build", "publish"):
        sub = commands.add_parser(command)
        sub.add_argument("tag")
        if command == "build":
            sub.add_argument("target", choices=TARGETS)
    args = parser.parse_args()
    if args.command == "check":
        sections(CHANGELOG.read_text(encoding="utf-8"))
    elif args.command == "prepare":
        prepare(args.version)
        print(f"Prepared {CHANGELOG} for v{args.version}. Review the diff before committing.")
    elif args.command == "notes":
        print(release_notes(args.tag))
    else:
        directory = Path(os.environ["RUNNER_TEMP"]) / "dist"
        commit = os.environ["GITHUB_SHA"]
        if args.command == "build":
            if os.environ.get("GITHUB_EVENT_NAME") == "push":
                release_notes(args.tag)
            build(directory, args.tag, args.target, commit)
        else:
            publish(directory, args.tag, commit, os.environ["GITHUB_REPOSITORY"])


if __name__ == "__main__":
    try:
        main()
    except ValueError as exc:
        sys.exit(str(exc))
