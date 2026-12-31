"""Compare 1,600 individual membership results against pinned TLC 2.19."""

import argparse
import hashlib
import json
from pathlib import Path
import random
import subprocess
from tempfile import TemporaryDirectory


HEADERS = [
    "Integers, Sequences, FiniteSets, TLC",
    "TLC",
    "Naturals, TLC",
    "TLC, Sequences",
    "Integers, TLC",
]
VOCABULARIES = [
    "ab aa ba bb b a".split() + [""]
    + ("z q s n x j t h e i d T S F o r v y 1 0 n g abz bc zz az zy ok Init TLC "
       "Audit Check Next TRUE Int Nat SubSeq IF THEN Len UNION STRING IN EXCEPT "
       "VARIABLE MODULE CONSTANT EXTENDS Seq PrintT LAMBDA ASSUME Print ToString "
       "out bq yy m p w u k").split(),
    list("abcdefghijklmnopqrstuvwxyz")
    + "abc ab aa ba zz foo bar cat dog bc bb xy xyz xz az za abx ac cab apple abz qz ox rx zy ok out val seq cc ee dd".split(),
]


def module(randomizer, vocabulary, imports):
    words = list(dict.fromkeys(vocabulary))
    randomizer.shuffle(words)
    lines = ["---- MODULE Audit ----", f"EXTENDS {imports}", "VARIABLE s"]
    probes = []
    for i in range(160):
        items = randomizer.sample(words, randomizer.randint(2, 10))
        characters = ",".join(map(json.dumps, randomizer.choice(items)))
        lines.append(f"C{i} == {{" + ",".join(map(json.dumps, items)) + "}")
        probes.append(rf"    /\ PrintT(<<{i}, <<{characters}>> \in C{i}>>)")
    lines.extend(["Init == s = 1", "Next == s'=s", "Check ==", *probes, "===="])
    return "\n".join(lines)


def run(directory, *args):
    return subprocess.run(args, cwd=directory, capture_output=True, text=True,
                          check=True, timeout=90).stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for tool in ("java", "tlc", "candidate"):
        parser.add_argument("--" + tool, required=True, type=Path)
    args = parser.parse_args()
    pins = Path(__file__).resolve().parents[2] / "testdata/tools.json"
    pinned = next(t for t in json.loads(pins.read_text()) if t["Name"] == "tlc")
    if hashlib.sha256(args.tlc.read_bytes()).hexdigest() != pinned["SHA256"]:
        parser.error("TLC jar does not match testdata/tools.json")
    count = 0
    for group, words in enumerate(VOCABULARIES):
        rng = random.Random(42)
        for imports in HEADERS:
            with TemporaryDirectory() as tmp:
                root = Path(tmp)
                src = module(rng, words, imports)
                (root / "Audit.tla").write_text(src)
                (root / "Audit.cfg").write_text("INIT Init\nNEXT Next\nINVARIANT Check\n")
                config = ["-config", "Audit.cfg", "Audit"]
                log = run(root, args.java.resolve(), f"-Djava.io.tmpdir={tmp}", "-cp",
                          args.tlc.resolve(), "tlc2.TLC", "-workers", "1", *config)
                ref = [s.strip() for s in log.splitlines() if s.startswith("<<")]
                result = run(root, args.candidate.resolve(), "check", "Audit.tla",
                             "--config", "Audit.cfg", "--workers", "1", "--json")
                actual = json.loads(result)["values"]
                if len(ref) != 160 or len(actual) != len(ref):
                    raise SystemExit(f"Unexpected counts {len(ref)} and {len(actual)}")
                for i, (left, right) in enumerate(zip(ref, actual)):
                    if left != right:
                        raise SystemExit(f"Group {group}, {imports}, C{i}: TLC {left}, gotla {right}")
                count += len(ref)
    print(f"{count} printed results matched TLC")


if __name__ == "__main__":
    main()
