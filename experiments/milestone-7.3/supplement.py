"""Finite probes for public PlusCal paths outside the exhaustive inventory."""

import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from author import BLOCK
from paired import pinned_tools, verified
from score import outcome


# Each tuple gives definitions in a wrapper, followed by the model settings.
MODELS = {
    "dijkstra-mutex/DijkstraMutex": ("", """SPECIFICATION Spec
CONSTANT Proc = {p1, p2}
CONSTANT defaultInitValue = Default
INVARIANT MutualExclusion"""),
    "LearnProofs/AddTwo": ("Bound == x <= 8", """SPECIFICATION Spec
CONSTRAINT Bound
INVARIANT TypeOK"""),
    "LoopInvariance/SumSequence": ("FiniteInt == 0..6\nSmall(S) == UNION {[1..k -> Values] : k \\in 0..3}", """SPECIFICATION Spec
CONSTANT Values = {1, 2}
CONSTANT Seq <- Small
CONSTANT Int <- FiniteInt
INVARIANT Inv
PROPERTY Termination"""),
    "N-Queens/QueensPluscal": ("", """SPECIFICATION LiveSpec
CONSTANT N = 4
INVARIANT TypeInvariant Invariant
PROPERTY Termination"""),
    "ewd687a/EWD687aPlusCal": ("", """SPECIFICATION Spec
CONSTANT Node = {a, b}
CONSTANT initiator = a
CONSTANT maxMsg = 1
CONSTANT none = None
CONSTRAINT StateConstraint
INVARIANT TypeOK TerminationDetection
CHECK_DEADLOCK FALSE"""),
    "TLC/TLCMC": (r"""Tiny == [states |-> {1, 2}, initials |-> {1}, actions |-> [vertex \in 1..2 |-> {2}]]
Levels == 0..4
Keep(s, l) == TRUE""", """SPECIFICATION Spec
CONSTANT StateGraph <- Tiny
CONSTANT Nat <- Levels
CONSTANT ViolationStates = {}
CONSTANT null = Null
CONSTANT K = 1
CONSTANT Constraint <- Keep
CONSTANT Counterexamples = {}
PROPERTY Termination"""),
}


def main(args):
    args.output.mkdir()
    report = json.loads((args.run / "results.json").read_text())
    tools = pinned_tools(report)
    files = json.loads(Path("testdata/compatibility/catalog.json").read_text())["Files"]
    binary = args.binary.resolve()
    for name, (defs, cfg) in MODELS.items():
        path = f"specifications/{name}.tla"
        case, = (c for c in report["Cases"] if c["Path"] == path)
        module = Path(path)
        src = verified(args.examples / module, files[path])
        fresh = (args.run / case["Directory"] / "fresh" / module.name).read_bytes()
        results = []
        for side in ("java", "go"):
            with tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                for path_in_repo, digest in files.items():
                    dep = Path(path_in_repo)
                    if dep.parent == module.parent and dep.suffix == ".tla":
                        (root / dep.name).write_bytes(verified(args.examples / dep, digest))
                for folder in args.libraries:
                    for p in folder.glob("*.tla"):
                        if not (root / p.name).exists():
                            (root / p.name).write_bytes(p.read_bytes())
                staged = root / module.name
                staged.write_bytes(BLOCK.sub(b"", src))
                native = subprocess.check_output([binary, "translate", staged], timeout=20)
                staged.write_bytes(fresh if side == "java" else native)
                (root / "Probe.tla").write_text(
                    f"---- MODULE Probe ----\nEXTENDS {module.stem}\n{defs}\n====\n")
                (root / "Probe.cfg").write_text(cfg + "\n")
                for engine, cmd in [
                    ("tlc", [tools["java"], "-Xmx512m", "-Djava.io.tmpdir=" + tmp, "-cp",
                             tools["tlc"], "tlc2.TLC", "-workers", "1", "Probe"]),
                    ("gotla", [binary, "check", "Probe.tla", "--json", "--max-states", "100000"])]:
                    proc = subprocess.run(cmd, cwd=root, stdin=subprocess.DEVNULL, timeout=30,
                                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
                    (args.output / f"{module.stem}-{engine}-{side}.log").write_text(proc.stdout)
                    results.append(outcome(engine, proc.stdout, proc.returncode))
        counts = {count for count, _ in results}
        if len(counts) != 1 or not results[0][0].isdecimal() or results[1] != results[3]:
            raise ValueError((name, results))
        print(name, results[0][0], results[1][1], flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("run", "examples", "binary", "output"):
        parser.add_argument(arg, type=Path)
    parser.add_argument("libraries", type=Path, nargs="+")
    main(parser.parse_args())
