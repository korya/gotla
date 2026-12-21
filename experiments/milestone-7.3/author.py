"""Exercise the native CLI on disposable copies of all positive survey inputs."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile
import zlib


BLOCK = re.compile(rb"(?ms)^([ \t]*\\\*+\s*BEGIN\s*TRANSLATION[^\n]*\n)(.*?)^[ \t]*\\\*+\s*END\s*TRANSLATION[^\n]*\n")
PAIR = re.compile(rb'chksum\(pcal\) = "(.*?)" /\\ chksum\(tla\) = "(.*?)"')


def exercise(binary, path, original, expected, algorithm):
    def invoke(status, *args):
        result = subprocess.run([binary, "translate", path.name, *args], cwd=path.parent,
                                capture_output=True, timeout=20, stdin=subprocess.DEVNULL,
                                env={"PATH": "/nonexistent"})
        if result.returncode != status or (args and result.stdout):
            raise ValueError((path.name, args, result.returncode, result.stderr))
        return result.stdout

    path.write_bytes(original)
    preview = invoke(0)
    marker, = BLOCK.finditer(preview)
    header, body = marker.groups()
    if body.replace(b"\r\n", b"\n") != expected:
        raise ValueError(f"unexpected generated body for {path.name}")
    pair = PAIR.search(header)
    old = BLOCK.search(original)
    if pair:
        checksum = zlib.crc32(body.replace(b"\n", b"").replace(b"\r", b""))
        if pair.groups() != (algorithm.encode(), f"{checksum:x}".encode()):
            raise ValueError(f"checksum mismatch for {path.name}")
    elif not old or old[1] != header:
        raise ValueError(f"missing metadata or modified legacy marker for {path.name}")
    invoke(int(preview != original), "--check")
    if old and old[2] != body:
        invoke(2, "--write")
    if path.read_bytes() != original:
        raise ValueError(f"source changed before write for {path.name}")
    if old:
        invoke(0, "--write", "--replace")
    else:
        invoke(0, "--write")
    invoke(0, "--check")
    if path.read_bytes() != preview or invoke(0) != preview:
        raise ValueError(f"unstable result for {path.name}")
    return bool(old and old[2] != body)


def newline_edit(binary, path, fresh):
    # Removing the newline comments out VARIABLES without changing Java's CRC.
    edited = fresh.replace(b"changed to l0_\nVARIABLES", b"changed to l0_VARIABLES", 1)
    if edited == fresh:
        raise ValueError("Sailfish label comment changed")
    for data in (fresh, edited):
        body = BLOCK.search(data)[2]
        if zlib.crc32(body.replace(b"\n", b"")) != 0x734D137A:
            raise ValueError("unexpected Sailfish checksum")
    path.write_bytes(edited)
    for flag, status in (("--check", 1), ("--write", 2)):
        result = subprocess.run([binary, "translate", path.name, flag], cwd=path.parent,
                                capture_output=True, timeout=20, env={"PATH": "/nonexistent"})
        if result.returncode != status or path.read_bytes() != edited:
            raise ValueError((flag, result.returncode, result.stderr))


def main(run, examples, binary):
    cases = json.loads((run / "results.json").read_text())["Cases"]
    count = refusals = 0
    for idx, case in enumerate(cases):
        if case["Failure"] or case["Directory"] != f"{idx:03d}":
            raise ValueError(f"incomplete run at {idx}")
        if case["Rejection"]:
            continue
        source = Path(case["Path"])
        if case["Path"].startswith("specifications/"):
            source = examples / source
        data = source.read_bytes()
        if hashlib.sha256(data).hexdigest() != case["SourceSHA256"]:
            raise ValueError(f"input changed at {idx}")
        body = (run / case["Directory"] / "native-body.tla").read_bytes()
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / source.name.replace(".input.tla", ".tla")
            if path.name == "Sailfish.tla":
                newline_edit(binary, path, (run / case["Directory"] / "fresh" / path.name).read_bytes())
            refusals += exercise(binary, path, data, body, case["Algorithm"])
            count += 1
            if source.name.endswith(".input.tla"):
                continue
            stripped, n = BLOCK.subn(b"", data)
            if n != 1:
                raise ValueError(f"unexpected marker count at {idx}")
            exercise(binary, path, stripped, body, case["Algorithm"])
            count += 1
    if count != 78:
        raise ValueError(f"expected 78 trials, saw {count}")
    print(count, "translation workflows passed,", refusals, "existing bodies required --replace")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run", type=Path)
    parser.add_argument("examples", type=Path)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    main(args.run, args.examples, args.binary.resolve())
