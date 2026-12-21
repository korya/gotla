"""Summarize paired captures without counting incomplete checks as agreements."""

import argparse
import csv
import json
from pathlib import Path
import re
import sys


def outcome(engine, log, code):
    if code == "timeout":
        return "timeout", ""
    if engine == "tlc":
        if code == 12 and "Error: Invariant NoSolutions is violated." in log:
            return "NoSolutions", ""
        match = re.search(r"(?m)^\d+ states generated, (\d+) distinct states found, 0 states left on queue\.", log)
        if code == 0 and "No error has been found" in log and match:
            return match[1], ""
        raise ValueError(log[-1000:])
    result = json.loads(log)
    if result["version"] != 1:
        raise ValueError(result)
    if code == 0 and result["outcome"] == "pass" and result["exhaustive"] and not result["pending"]:
        return str(result["count"]), " ".join(sorted(result["completed"]))
    if code == 1 and result["outcome"] == "violation" and result["property"] == "NoSolutions":
        return "NoSolutions", "NoSolutions"
    if code == 2 and result["outcome"] == "incomplete":
        return result.get("kind", result["cause"]), ""
    raise ValueError(result)


def score(directories, index, supplemental=False):
    prefix = f"{index:02}"
    captures = {}
    key = None
    for directory in directories:
        path = directory / f"{prefix}.json"
        if not path.exists():
            continue
        data = json.loads(path.read_text())
        if data.get("single_ballot", False) != supplemental:
            raise ValueError(f"wrong configuration profile at {path}")
        identity = (data["key"], data["dependencies"])
        if key and key != identity:
            raise ValueError(f"changed model at {path}")
        key = identity
        for label, code in data["exits"].items():
            captures[label] = (directory, code)
    if len(captures) != 4:
        raise ValueError(f"incomplete captures at {prefix}")
    row = [data["key"].split("|")[1].removeprefix("specifications/"),
           " ".join(Path(p).stem for p in data["dependencies"])]
    for engine in ("tlc", "gotla"):
        results = []
        for translator in ("java", "go"):
            label = f"{engine}-{translator}"
            directory, code = captures[label]
            log = (directory / f"{prefix}-{label}.log").read_text()
            results.append(outcome(engine, log, code))
        if results[0] != results[1]:
            raise ValueError((data["key"], engine, results))
        row.append(results[0][0])
    if row[2] != row[3] and all(x.isdecimal() or x == "NoSolutions" for x in row[2:]):
        raise ValueError(row)
    return row + [results[0][1]]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directories", type=Path, nargs="+", help="original run followed by retries")
    parser.add_argument("--single-ballot", action="store_true")
    args = parser.parse_args()
    indices = (20, 22) if args.single_ballot else range(35)
    rows = [score(args.directories, i, args.single_ballot) for i in indices]
    if len({row[0] for row in rows}) != len(rows):
        raise ValueError("duplicate models")
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["configuration", "translated", "TLC both", "gotla both", "gotla completed checks"])
    writer.writerows(rows)


if __name__ == "__main__":
    main()
