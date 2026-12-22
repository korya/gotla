"""Compare independent optimizer builds on macOS. Write one CSV row per launch."""

import argparse
import csv
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import time

STATES = {"echo4": 3415, "nested": 5000, "echo5": 1080435}
TOOLS = ("master", "indexed-only", "nested-only", "candidate", "manyan")


def prepare(root, examples, model):
    if model == "nested":
        (root / "MCEcho.tla").write_text(r"""---- MODULE MCEcho ----
EXTENDS Naturals
VARIABLE x
RECURSIVE Id(_), Sum(_)
Id(k) == IF k = 0 THEN 0 ELSE 1 + Id(k-1)
Sum(k) == IF k = 0 THEN 0 ELSE k + Sum(k-1)
Init == x = 0
Next == x' = (x+1) % 5000
Check == \A i \in 1..12 : Sum(Id(i)) + x = (i*(i+1)) \div 2 + x
====
""")
        (root / "MCEcho.cfg").write_text("INIT Init\nNEXT Next\nINVARIANT Check\n")
        return
    for name in ("Echo.tla", "MCEcho.tla", "Relation.tla", "MCEcho.cfg"):
        shutil.copyfile(examples / "specifications" / "echo" / name, root / name)
    path = root / "MCEcho.tla"
    source = path.read_text()
    original = 'N1 == {"a", "b", "c"}'
    if source.count(original) != 1:
        raise ValueError("Check the pinned Examples revision")
    nodes = ", ".join(map(json.dumps, "abcde"[:int(model[-1])]))
    path.write_text(source.replace(original, "N1 == {" + nodes + "}"))


def trial(root, tool, binary, count):
    args = (["-workers", "1", "-config", "MCEcho.cfg", "MCEcho"]
            if tool == "manyan" else ["check", "MCEcho.tla", "--config", "MCEcho.cfg", "--json"])
    with tempfile.TemporaryFile() as log:
        start = time.monotonic_ns()
        with subprocess.Popen([binary, *args], cwd=root, stdout=log, stderr=subprocess.STDOUT) as proc:
            _, status, usage = os.wait4(proc.pid, 0)
            elapsed = time.monotonic_ns() - start
            proc.returncode = os.waitstatus_to_exitcode(status)
        log.seek(0)
        text = log.read().decode()
    result = None
    if tool == "manyan":
        match = re.search(r"([\d,]+) distinct states found, 0 states left on queue", text)
        valid = (match and int(match[1].replace(",", "")) == count
                 and "No error has been found" in text)
    else:
        result = json.loads(text)
        valid = result["exhaustive"] and result["outcome"] == "pass" and result["count"] == count
    if proc.returncode or not valid:
        raise ValueError(f"{tool} failed verification: {text[-500:]}")
    return result, (usage.ru_utime + usage.ru_stime) * 1000, elapsed / 1e6, usage.ru_maxrss / 2**20


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("examples", type=Path)
    for tool in TOOLS:
        parser.add_argument(tool, type=Path)
    parser.add_argument("--model", choices=STATES)
    args = parser.parse_args()
    if sys.platform != "darwin":
        parser.error("The RSS conversion assumes macOS")
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["model", "variant", "run", "cpu_ms", "wall_ms", "rss_mib"])
    for model in ([args.model] if args.model else STATES):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            prepare(root, args.examples, model)
            expected = None
            for i in range(5):
                for tool in TOOLS[i:] + TOOLS[:i]:
                    result, *metrics = trial(root, tool, vars(args)[tool].resolve(), STATES[model])
                    if result is not None:
                        if expected is not None and result != expected:
                            raise ValueError(f"{model} output changed with {tool}")
                        expected = result
                    writer.writerow([model, tool, i + 1, *metrics])


if __name__ == "__main__":
    main()
