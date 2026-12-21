"""Check intermediate trees in a completed local reference translate run."""

import argparse
import hashlib
import json
import os
from collections import Counter
from pathlib import Path
import subprocess
import tempfile
import zlib


def checksum(data):
    return f"{zlib.crc32(data):x}"


def stages(run, compiler):
    report = json.loads((run / "results.json").read_text())
    pins = json.loads(Path("testdata/tools.json").read_text())
    digests = {tool["Name"]: tool["SHA256"] for tool in pins}
    java, jar = (Path(report[key]["Path"]) for key in ("Java", "Jar"))
    for name, path in (("java", java), ("tlc", jar)):
        if hashlib.sha256(path.read_bytes()).hexdigest() != digests[name]:
            raise ValueError(f"unexpected {name} digest")

    counts = Counter()
    source = Path(__file__).with_name("TreeStages.java").resolve()
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run([compiler, "--release", "21", "-cp", jar, "-d", tmp, source],
                       check=True, timeout=60)
        for idx, case in enumerate(report["Cases"]):
            if case["Failure"] or case["Directory"] != f"{idx:03d}":
                raise ValueError(f"incomplete run at {idx}")
            if case["Rejection"]:
                continue
            # The Java translator backs up its translation-free input here.
            original, = (run / case["Directory"] / "fresh").glob("*.old")
            out = Path(tmp, str(idx))
            out.mkdir()
            subprocess.run([java, "-cp", str(jar) + os.pathsep + tmp,
                            "pcal.TreeStages", original, out],
                           check=True, timeout=30, stdin=subprocess.DEVNULL)
            parsed, resolved, final = [(out / phase).read_bytes()
                                       for phase in ("parsed", "resolved", "translated")]
            if checksum(parsed) != case["RawTree"] or checksum(final) != case["Algorithm"]:
                raise ValueError(f"tree checksum mismatch for {case['Path']}")
            subset = "fixtures" if case["Path"].startswith("testdata/") else "catalog"
            changes = []
            if parsed != resolved:
                changes.append("rename")
            if resolved != final:
                changes.append("translate")
            counts[subset, "+".join(changes) or "unchanged"] += 1
    for (subset, change), n in sorted(counts.items()):
        print(subset, change, n)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run", type=Path)
    parser.add_argument("--javac", default="javac")
    args = parser.parse_args()
    stages(args.run, args.javac)
