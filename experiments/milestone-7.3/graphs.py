"""Compare complete fixture graphs using the pinned TLC on both outputs."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile


def graph(java, jar, module):
    text = module.read_bytes()
    config = "SPECIFICATION Spec\n"
    if module.stem in {"Calls", "Countdown"}:
        config += "CONSTANT defaultInitValue = 0\n"
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / module.name).write_bytes(text)
        (root / module.with_suffix(".cfg").name).write_text(config)
        check = subprocess.run(
            [java, "-Djava.io.tmpdir=" + tmp, "-cp", jar, "tlc2.TLC",
             "-workers", "1", "-dump", "dot", "graph", module.stem],
            cwd=tmp, timeout=30, stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        summary = re.search(r"(\d+) distinct states found, 0 states left", check.stdout)
        if check.returncode or not summary or "No error has been found" not in check.stdout:
            raise ValueError(check.stdout)
        # Resolve DOT identifiers to state values before comparing graphs.
        states, initial, edges = {}, set(), set()
        for line in (root / "graph.dot").read_text().splitlines():
            node = re.match(r'^(-?\d+) \[label="(.*)"(,style = filled)?\];?$', line)
            edge = re.match(r"^(-?\d+) -> (-?\d+) ", line)
            if node:
                key, value, first = node.groups()
                states[key] = value
                if first:
                    initial.add(value)
            elif edge:
                edges.add(edge.groups())
            elif " -> " in line or "[label=" in line:
                raise ValueError(line)
        values = set(states.values())
        if len(values) != int(summary[1]) or not initial or not edges:
            raise ValueError(f"Incomplete graph for {module}")
        return initial, values, {(states[a], states[b]) for a, b in edges}


def compare(run):
    report = json.loads((run / "results.json").read_text())
    pins = json.loads(Path("testdata/tools.json").read_text())
    digests = {tool["Name"]: tool["SHA256"] for tool in pins}
    java, jar = (Path(report[key]["Path"]) for key in ("Java", "Jar"))
    for name, path in (("java", java), ("tlc", jar)):
        if hashlib.sha256(path.read_bytes()).hexdigest() != digests[name]:
            raise ValueError(f"unexpected {name} digest")
    checked = 0
    for i, case in enumerate(report["Cases"]):
        if case["Failure"] or case["Directory"] != f"{i:03d}":
            raise ValueError(f"incomplete run at {i}")
        if not case["Path"].startswith("testdata/") or case["Rejection"]:
            continue
        work = run / case["Directory"]
        module, = (work / "fresh").glob("*.tla")
        reference = graph(java, jar, module)
        candidate = graph(java, jar, work / "native" / module.name)
        if candidate != reference:
            raise ValueError(f"Graph differs for {module.name}")
        print(module.stem, len(candidate[1]), "states", len(candidate[2]), "edges")
        checked += 1
    if checked != 8:
        raise ValueError(f"Expected eight positive fixtures, saw {checked}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run", type=Path)
    compare(parser.parse_args().run)
