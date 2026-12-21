"""Run both checkers on fresh translations of catalog models in disposable directories."""

import argparse
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

from author import BLOCK


def verified(path, expected):
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f"changed input {path}")
    return data


def pinned_tools(report):
    tools = {"java": report["Java"]["Path"], "tlc": report["Jar"]["Path"]}
    for pin in json.loads(Path("testdata/tools.json").read_text()):
        if pin["Name"] in tools:
            verified(Path(tools[pin["Name"]]), pin["SHA256"])
    return tools


def inventory(reference, modules, catalog):
    survey = json.loads((reference / "survey.json").read_text())
    receipt = json.loads((reference / "receipt.json").read_text())
    if survey["Side"] != "reference" or catalog not in survey["Profile"].split():
        raise ValueError("wrong catalog or survey")
    streams = {x["Trial"]: x["Stdout"] for x in receipt["Streams"]}
    pairs = {}
    for trial in survey["Trials"]:
        if trial["Stage"] != "sany":
            continue
        name = trial["Name"]
        out = verified(reference / name / "stdout", streams[name]).decode()
        deps = sorted(modules.intersection(re.findall(r"/tree/(specifications/.*?\.tla)", out)))
        if pairs.setdefault(trial["Key"], deps) != deps:
            raise ValueError(f"inconsistent dependencies for {name}")
    if len(pairs) != 188 or sum(t["Stage"] == "sany" for t in survey["Trials"]) != 376:
        raise ValueError("incomplete reference")
    return [(key, deps) for key, deps in sorted(pairs.items()) if deps]


def reduced_proof(p, data):
    original = b"Ballot = {0, 1, 2}"
    if p.stem not in {"BPConProof", "PConProof"} or data.count(original) != 1:
        raise ValueError("expected a three-ballot proof configuration")
    data = data.replace(original, b"Ballot = {0}")
    if p.stem == "BPConProof":
        data = data.replace(b"Value = {v1, v2}", b"Value = {v1}")
        data = data.replace(b"Acceptor = {a1, a2, a3}", b"Acceptor = {a1}")
        for quorum in (b"ByzQuorum", b"WeakQuorum"):
            data = re.sub(quorum + b" = .*", quorum + b" = {{a1}, {a1, fa1}}", data)
    return data


def run_case(args, tools, files, translations, item):
    index, (key, deps) = item
    module, config = map(Path, key.split("|"))
    if module.parent != config.parent or any(Path(p).parent != module.parent for p in deps):
        raise ValueError(key)
    results = {}
    for side in ([args.side] if args.side else ("java", "go")):
        for engine in ("tlc", "gotla"):
            with tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                for path, sha in files.items():
                    p = Path(path)
                    if p.parent == module.parent and p.suffix in {".cfg", ".tla"}:
                        data = verified(args.examples / p, sha)
                        if args.single_ballot and p == config:
                            data = reduced_proof(p, data)
                        if path in deps:
                            data = translations[path][side]
                        (root / p.name).write_bytes(data)
                for folder in args.libraries:
                    for p in folder.glob("*.tla"):
                        if not (root / p.name).exists():
                            (root / p.name).write_bytes(p.read_bytes())
                if engine == "tlc":
                    heap = ["-Xmx2g", "-XX:+UseParallelGC"] if args.large else ["-Xmx512m"]
                    fingerprint = ["-fp", "7"] if args.large else []
                    cmd = [tools["java"], *heap, "-Djava.io.tmpdir=" + tmp, "-cp", tools["tlc"],
                           "tlc2.TLC", "-workers", "1", "-seed", "1", *fingerprint,
                           "-config", config.name, module.stem]
                else:
                    cmd = [args.binary, "check", module.name, "--config", config.name,
                           "--json", "--workers", "1", "--max-states",
                           "35000000" if args.large else "1000000"]
                label = f"{engine}-{side}"
                try:
                    trial = subprocess.run(cmd, cwd=root, stdin=subprocess.DEVNULL,
                                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                           timeout=args.seconds, env=dict(os.environ, GOMEMLIMIT="4GiB" if args.large else "512MiB"))
                    code, log = trial.returncode, trial.stdout
                except subprocess.TimeoutExpired as error:
                    code, log = "timeout", error.stdout or b""
                (args.output / f"{index:02}-{label}.log").write_bytes(log)
                results[label] = code
    row = dict(key=key, dependencies=deps, exits=results, single_ballot=args.single_ballot,
               seconds=args.seconds, large=args.large, alternate=bool(args.alternate_jar))
    (args.output / f"{index:02}.json").write_text(json.dumps(row, indent=2))
    print(index, config.stem, list(results.values()), flush=True)


def main(args):
    args.binary = args.binary.resolve()
    args.output.mkdir()
    report = json.loads((args.run / "results.json").read_text())
    tools = pinned_tools(report)
    if args.alternate_jar:
        verified(args.alternate_jar, "b6cd3c359d6b9f5ee8af6699fb8e0e87606cbbff644954fbe79fd8f4b68da6f7")
        tools["tlc"] = args.alternate_jar.resolve()
    catalog = Path("testdata/compatibility/catalog.json").read_bytes()
    files = json.loads(catalog)["Files"]
    translations = {}
    for case in report["Cases"]:
        path = case["Path"]
        if not path.startswith("specifications/"):
            continue
        src = verified(args.examples / path, files[path])
        work = args.run / case["Directory"]
        fresh = (work / "fresh" / Path(path).name).read_bytes()
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / Path(path).name
            p.write_bytes(BLOCK.sub(b"", src))
            native = subprocess.check_output([args.binary, "translate", p], timeout=20)
        if case["Failure"] or BLOCK.search(native)[2].replace(b"\r\n", b"\n") != verified(
                work / "native-body.tla", case["Native"]["BodySHA256"]):
            raise ValueError(path)
        translations[path] = dict(java=fresh, go=native)
    pairs = inventory(args.reference, set(translations), hashlib.sha256(catalog).hexdigest())
    if len(translations) != 35 or len(pairs) != 35:
        raise ValueError("unexpected survey size")
    selected = [(i, pair) for i, pair in enumerate(pairs) if not args.only or i in args.only]
    if args.single_ballot and not args.only:
        raise ValueError("select the proof configurations with --only")
    if not selected:
        raise ValueError("empty selection")
    with concurrent.futures.ThreadPoolExecutor(max_workers=4 if args.large else 3) as pool:
        list(pool.map(lambda item: run_case(args, tools, files, translations, item), selected))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("run", "examples", "binary", "reference", "output"):
        parser.add_argument(arg, type=Path)
    parser.add_argument("libraries", type=Path, nargs="+")
    parser.add_argument("--seconds", type=int, default=15)
    parser.add_argument("--only", nargs="+", type=int, help="rerun selected zero-based rows")
    parser.add_argument("--alternate-jar", type=Path, help="TLC from TLA+ 1.8.0 for ALIAS")
    parser.add_argument("--large", action="store_true")
    parser.add_argument("--side", choices=("go", "java"))
    parser.add_argument("--single-ballot", action="store_true", help="supplemental proof probes only")
    main(parser.parse_args())
