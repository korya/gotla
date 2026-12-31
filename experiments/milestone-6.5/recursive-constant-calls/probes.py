"""Compare the optimized checker with the original on synthetic recursion cases."""

import json
import subprocess
import sys
import tempfile
from pathlib import Path

base = r"""---- MODULE Probe ----
EXTENDS Integers, TLC, Sequences, FiniteSets
VARIABLE x
Init == x=0
Next == x'=(x+1)%4
RECURSIVE Cost(_)
Cost(z) == IF z=0 THEN 0 ELSE 1+Cost(z-1)
"""
cases = []


def register(name, defs, expr, expect=0, cfg="INVARIANT Check"):
    cases.append(
        (
            name,
            base + defs + "\nCheck == " + expr + "\n====\n",
            "INIT Init\nNEXT Next\n" + cfg + "\n",
            expect,
        )
    )


def walk(
    name,
    condition,
    limit="9",
    end="TRUE",
    defs="",
    expect=0,
    expr=None,
    cfg="INVARIANT Check",
):
    register(
        name,
        defs
        + "\nRECURSIVE Walk(_)\nWalk(k) == IF k=0 THEN ("
        + end
        + ") ELSE ("
        + condition
        + r") /\ Walk(k-1)",
        expr or f"Walk({limit})",
        expect,
        cfg,
    )


for N in (1, 2, 4, 10, 30):
    for extra in (-1, 0, 1, 2):
        k = 257 - N + extra
        if k > 256:
            continue
        for end, rc in [
            ("TRUE", 0),
            ("x # 2", 1),
            ("1 \\div 0 = 0", 3),
            ("PrintT(x)", 0),
        ]:
            walk(f"limit-{N}-{k}-{rc}-{end[0]}", f"Cost({N})={N}", k, end, expect=rc)
for arg, ans in [
    ("x", "x"),
    ("k", "k"),
    ("3", "3"),
    ("T[x]", "x+1"),
    ("Cost(x)", "x"),
    ("Cost(3)", "3"),
    ("x+1", "x+1"),
    ("T[k%4]", "(k%4)+1"),
]:
    for form, fmt in [
        ("plain", "Cost(@) = (#)"),
        ("set", "F(@)={#}"),
        ("pair", "Pair(@,2)=(#)+2"),
        ("nested", "Cost(Cost(@))=(#)"),
        ("ignore", "Skip(@)"),
        ("fail", "(Cost(@)=(#)) /\\ (x /= 3)"),
        ("log", "PrintT(Cost(@))"),
    ]:
        walk(
            f"{form}-{arg}",
            fmt.replace("@", arg).replace("#", ans),
            defs=r"""T == [i \in 0..3 |-> i+1]
F(z) == {i \in 0..10 : i=z}
Pair(u,v) == (CHOOSE i \in {u} : TRUE) + v
Skip(u) == \A i \in {1} : TRUE""",
            expect=1 if form == "fail" else 0,
        )
walk("lazy", "Skip(1 \\div 0)", defs="Skip(u) == \\A i \\in {1} : TRUE")
walk("lazy-output", "Skip(PrintT(x))", defs="Skip(u) == \\A i \\in {1} : TRUE")
walk("effect-arg", "Cost(Print(x,2))=2")
walk("effect-body", "Show(2)", defs=r"Show(u) == \A i \in {u} : PrintT(u)")
walk("late-error", "Cost(4)=4 /\\ (IF k=1 THEN (1 \\div 0)=0 ELSE TRUE)", 255, expect=3)
walk("late-violation", "Cost(4)=4 /\\ (k#1 \\/ x#2)", 255, expect=1)
walk("cold", "k # 1 \\/ Cost(4)=4", 255, expect=2)
walk("nonterminating", "Cost(2)=2", 257, expect=2)
walk("bad-key", r"Cost(T[x])=x", defs=r"T == [i \in 0..2 |-> i]", expect=3)
walk("capture", r"LET L(u) == {i \in 0..10 : i=k+u} IN L(1)={k+1}")
walk("read", r"LET L(u) == {i \in 0..10 : i=x+u} IN L(1)={x+1}")
walk("choice", "C(2)=2", defs=r"C(z) == CHOOSE i \in 1..4 : i=z")
walk("flat", r"F(x)=0..x", defs=r"F(z)=={i \in 0..4 : i<=z}")
walk("primed", r"Cost(x)=x", expr=r"[][Walk(8) /\ Walk(8)']_x", cfg="PROPERTY Check")
walk("changing-key", r"Cost(x) # 3", expect=1)
walk("mixed", r"Cost(x)=x /\ PrintT(k) /\ Cost(k)=k")
walk("deep-output", r"Cost(4)=4 /\ (k>2 \/ PrintT(k))", 255)
walk(
    "mutual",
    r"M(3)=3",
    defs=r"""RECURSIVE M(_), B(_)
M(n) == IF n=0 THEN 0 ELSE 1+B(n-1)
B(n) == IF n=0 THEN 0 ELSE 1+M(n-1)""",
)
walk("text", r'F("a")="aa"', defs=r"F(z)==CHOOSE i \in {z \o z} : TRUE")
walk(
    "higher",
    "Cost(4)=4",
    defs=r"""RECURSIVE Fold(_,_)
Fold(F(_),n)== IF n=0 THEN TRUE ELSE F(4)=4 /\ Fold(F,n-1)""",
    expr="Fold(Cost,255)",
    expect=2,
)  # Direct callback still reaches the depth limit.
walk("infinite", "Cost(4)=4", -1, expect=2)
walk(
    "callback",
    "Cost(4)=4",
    defs=r"""RECURSIVE Fold(_,_)
Fold(F(_),n)== IF n=0 THEN TRUE ELSE F(4)=4 /\ Fold(F,n-1)
Helper(a)==Cost(a)""",
    expr="Fold(Helper,255)",
)
walk(
    "recursive-output",
    "Verbose(1)=1",
    defs=r"""RECURSIVE Verbose(_)
Verbose(n)==IF n=0 THEN 0 ELSE Print(n,1+Verbose(n-1))""",
)
walk("after-hit-fails", "Cost(4)=4", 255, "x<2", expect=1)
walk("cold-then-fails", "k # 1 \\/ Cost(4)=4", 255, "x<2", expect=2)
walk("output-then-fail", "Cost(4)=4", 255, "PrintT(x) /\\ x<2", expect=1)
walk(
    "late-bad-key",
    "Cost(4)=4",
    255,
    "T[x]=x",
    defs=r"T == [i \in 0..1 |-> i]",
    expect=3,
)
walk("effect-same-value", "Cost(Print(k,4))=4", 8)
walk("flat-result", "F(x)=0..x", 120, defs=r"F(a)=={i \in 0..12 : i<=a}")
walk("at-limit", "Cost(4)=4", 256, "x<3", expect=1)


def check(binary, root):
    run = subprocess.run(
        [
            binary,
            "check",
            "Probe.tla",
            "--config",
            "Probe.cfg",
            "--workers",
            "1",
            "--json",
        ],
        cwd=root,
        capture_output=True,
        check=False,
        timeout=10,
    )
    result = json.loads(run.stdout)
    # Older builds rejected every nonpositive divisor. These probes divide
    # only by zero. Keep the source location and all other fields comparable.
    if run.returncode == 3 and result.get("kind") == "evaluation":
        result["message"] = result["message"].replace(
            "expected positive divisor", "division by zero"
        )
    return run.returncode, result


def verify_completion(name, code, result):
    # These models start at zero and advance x by one modulo four.
    values = []
    if name.endswith("-P"):
        values = ["0", "1", "2", "3"]
    elif name == "deep-output":
        values = ["2", "1"]
    elif name == "output-then-fail":
        values = ["0", "1", "2"]
    valid = result.get("values", []) == values
    if code == 0:
        valid = (
            valid
            and result["outcome"] == "pass"
            and result["exhaustive"]
            and result["count"] == 4
        )
    elif code == 1:
        last = 3 if name == "at-limit" else 2
        valid = (
            valid and result["outcome"] == "violation" and result["property"] == "Check"
        )
        valid = valid and result["trace"]["states"] == [
            {"x": str(i)} for i in range(last + 1)
        ]
    elif code == 3:
        cause = (
            "outside function domain" if name == "late-bad-key" else "division by zero"
        )
        valid = (
            valid and result["outcome"] == "input-error" and cause in result["message"]
        )
    if not valid:
        raise ValueError((name, result))


def main(master, candidate):
    resolved = 0
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        for name, module, config, expected in cases:
            (root / "Probe.tla").write_text(module)
            (root / "Probe.cfg").write_text(config)
            before = check(master, root)
            after = check(candidate, root)
            if after[0] != expected or (before[0] != 2 and before != after):
                raise ValueError((name, expected, before, after))
            if before[0] == 2:
                if before[1].get("cause") != "unsupported:recursion depth":
                    raise ValueError((name, before))
                if after[0] == 2:
                    # A warm Cost now leaves the depth guard to Walk itself.
                    if name in ("infinite", "nonterminating"):
                        old = before[1].copy()
                        for field in ("line", "column", "message"):
                            old[field] = after[1][field]
                        if old != after[1] or after[1]["line"] != 10:
                            raise ValueError((name, before, after))
                    elif before != after:
                        raise ValueError((name, before, after))
                else:
                    verify_completion(name, *after)
                    resolved += 1
    print(f"{len(cases)} checked, {resolved} newly resolved")


if __name__ == "__main__":
    main(*(Path(arg).resolve() for arg in sys.argv[1:]))
