"""Measure the pressure controls on macOS, verifying each launched process."""

import argparse
import csv
import json
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def trial(root, binary, manyan, model, count):
    args = (
        ["-workers", "1", "-config", "Probe.cfg", "Probe"]
        if manyan
        else ["check", "Probe.tla", "--config", "Probe.cfg", "--json", "--workers", "1"]
    )
    with tempfile.TemporaryFile() as log:
        start = time.monotonic_ns()
        with subprocess.Popen(
            [binary, *args], cwd=root, stdout=log, stderr=subprocess.STDOUT
        ) as process:
            _, status, usage = os.wait4(process.pid, 0)
            elapsed = time.monotonic_ns() - start
            process.returncode = os.waitstatus_to_exitcode(status)
        log.seek(0)
        text = log.read().decode()
    failed = model == "pressureFail"
    expected = (12 if manyan else 1) if failed else 0
    if process.returncode != expected:
        raise ValueError(text[-500:])
    result = None
    if manyan:
        valid = f"{count} distinct states found" in text.replace(",", "")
        if failed:
            valid = (
                valid
                and "Invariant Check is violated" in text
                and re.findall(r"^x = (\d+)$", text, re.MULTILINE)
                == list(map(str, range(count)))
            )
        else:
            valid = valid and "No error has been found" in text
    else:
        result = json.loads(text)
        if failed:
            valid = (
                result["outcome"] == "violation"
                and result["property"] == "Check"
                and result["trace"]["states"] == [{"x": str(i)} for i in range(count)]
            )
        else:
            valid = (
                result["outcome"] == "pass"
                and result["exhaustive"]
                and result["count"] == count
            )
    if not valid:
        raise ValueError(text[:500])
    return (
        result,
        round(1000 * (usage.ru_utime + usage.ru_stime), 3),
        elapsed / 1e6,
        usage.ru_maxrss,
    )


def controls(overflow):
    for model, count in [("crowd", 2600), ("pressure", 8000), ("pressureFail", 3001)]:
        source = Path(__file__).with_name(model + ".tla.in").read_text()
        rounds = (
            {"pressure": 25, "crowd": 25, "pressureFail": 15}[model] if overflow else 5
        )
        yield model, count, source, rounds
    if not overflow:
        return
    pressure = Path(__file__).with_name("pressure.tla.in").read_text()
    large = pressure.replace("%8000", "%80000")
    yield "large", 80000, large, 7
    yield "single", 80000, large.replace("Walk(5)", "Walk(2)"), 7
    prefix = pressure.split("RECURSIVE Walk", 1)[0].replace("%8000", "%12000")
    for group in (2, 4, 8, 16):
        for stride in (1, 2, 4, 8):
            start = group * stride
            model = f"group{group}-stride{stride}"
            # The first call uses the ordinary cache. The remaining sixteen
            # cycle through the same set of keys at positive depth.
            source = (
                prefix
                + rf"""RECURSIVE Walk(_,_)
Walk(k,u) == IF k=0 THEN TRUE
             ELSE (F(u)={{u,u+1}}) /\ Walk(k-1,x*{start}+{stride}*((k-1)%{group}))
Check == Walk(17,x*{start})
====
"""
            )
            yield model, 12000, source, 7


def main(master, candidate, manyan, *, overflow=False):
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["model", "round", "tool", "cpu_ms", "wall_ms", "rss_bytes"])
    tools = [("master", master), ("candidate", candidate), ("manyan", manyan)]
    for model, count, source, rounds in controls(overflow):
        reference = None
        for i in range(rounds):
            for j in range(len(tools)):
                name, binary = tools[(i + j) % len(tools)]
                with tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    (root / "Probe.tla").write_text(source)
                    (root / "Probe.cfg").write_text(
                        "INIT Init\nNEXT Next\nINVARIANT Check\n"
                    )
                    result, *metrics = trial(
                        root, binary, name == "manyan", model, count
                    )
                    if result is not None:
                        reference = reference or result
                        if result != reference:
                            raise ValueError(f"{model} results differ")
                    writer.writerow([model, i + 1, name, *metrics])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--overflow",
        action="store_true",
        help="include large and alternating inputs, with additional repetitions",
    )
    for name in ("master", "candidate", "manyan"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    main(
        args.master.resolve(),
        args.candidate.resolve(),
        args.manyan.resolve(),
        overflow=args.overflow,
    )
