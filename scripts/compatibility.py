#!/usr/bin/env python3
"""Measure gotla against a fixed set of TLC results without installing Java."""

import argparse
import json
import re
import subprocess
import sys
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from hashlib import sha256
from pathlib import Path
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
SCORER_SHA256 = sha256(Path(__file__).read_bytes()).hexdigest()
VERSION = "score-v1"
SUITE = ROOT / "testdata" / "compatibility" / VERSION
DIGEST = "a1865915526fa5d6949e1b9754897c590beaa5852a3c0e18bfb5b8853345f4ca"
# The historical reference belongs to these suites, independent of the current tool manifest.
TLC_VERSION = "2.19"
TLC_SHA256 = "936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88"
CORPORA = {
    VERSION: DIGEST,
    "score-v2": "adb7624977dc50ef71ef010fdb1e8ab8dc8cee96161b6380f511ee0364093db7",
}
WORKERS = 1
MAX_STATES = 1000
TIMEOUT = 20


def load_cases(folder=SUITE, suite=VERSION):
    """V2 extends V1. Verify the original files independently before adding cases."""
    groups = {}
    versions = [VERSION] if suite == VERSION else [VERSION, suite]
    for version in versions:
        directory = folder if version == VERSION else folder.parent / version
        for path in sorted(directory.glob("*.json")):
            if path.stem in groups:
                raise ValueError(f"Duplicate group {path.stem}")
            groups[path.stem] = json.loads(path.read_text(encoding="utf-8"))
        if sha256(json.dumps(groups, sort_keys=True).encode()).hexdigest() != CORPORA[version]:
            raise ValueError(f"{version} inputs or TLC expectations changed")
    cases = [dict(case, group=group) for group, cases in groups.items() for case in cases]
    index_cases(cases, "name")
    return cases


def index_cases(rows, key):
    index = {row[key]: row for row in rows}
    if len(index) != len(rows):
        raise ValueError("Duplicate case name")
    return index


def stage(case, directory):
    for name in ("Audit.tla", "Audit.cfg", "Support.tla"):
        if name in case:
            (directory / name).write_bytes(case[name].encode())


def verify_reference(cases, jar, java):
    """Check pinned expectations against TLC. Never update them from the candidate."""
    if sha256(jar.read_bytes()).hexdigest() != TLC_SHA256:
        raise ValueError(f"TLC jar differs from pinned TLC {TLC_VERSION}")

    def verify(case):
        with TemporaryDirectory() as tmp:
            stage(case, Path(tmp))
            p = subprocess.run(
                [
                    java,
                    "-Djava.io.tmpdir=" + tmp,
                    "-XX:+UseParallelGC",
                    "-Xmx384m",
                    "-cp",
                    str(jar),
                    "tlc2.TLC",
                    "-workers",
                    str(WORKERS),
                    "-config",
                    "Audit.cfg",
                    "Audit",
                ],
                cwd=tmp,
                check=False,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                timeout=TIMEOUT,
            )
        expected = case["tlc"]
        kind = expected["outcome"]
        log = p.stdout.decode(errors="replace")
        if kind == "unscored":
            return p.returncode == expected["exit"]
        if kind == "pass":
            count = re.search(r"([\d,]+) distinct states found", log)
            return (
                p.returncode == 0
                and "No error has been found" in log
                and count
                and int(count[1].replace(",", "")) == expected["states"]
            )
        code, message = {
            "invariant": (12, "Invariant Check is violated"),
            "action": (13, "Action property Check is violated"),
            "temporal": (13, "Temporal properties were violated"),
            "deadlock": (11, "Deadlock reached"),
        }[kind]
        return p.returncode == code and message in log

    with ThreadPoolExecutor(3) as pool:
        failed = [case["name"] for case, ok in zip(cases, pool.map(verify, cases)) if not ok]
    if failed:
        raise ValueError("TLC reference drift in " + ", ".join(failed))
    print(f"Verified {len(cases)} pinned TLC results", file=sys.stderr)


# The frozen modules have no PlusCal blocks or projected verdicts. Use only the
# version 1 fields relevant to them. Keep the shared Go contract tests in sync.
TEXT_FIELDS = {"outcome", "kind", "property", "cause", "file", "message", "scope"}
FIELDS = TEXT_FIELDS | {
    "version",
    "completed",
    "pending",
    "values",
    "exhaustive",
    "count",
    "line",
    "column",
    "trace",
}
VIOLATIONS = {"invariant", "initial", "action", "temporal", "deadlock"}


def checks(case):
    # Only the syntax in this pinned corpus. Every case enables deadlock checks.
    names = re.findall(
        r"^(?:INVARIANT|PROPERTY|POSTCONDITION) (\w+)$", case["Audit.cfg"], re.MULTILINE
    )
    return [*names, "deadlock"]


def strings(value):
    return isinstance(value, list) and all(isinstance(item, str) for item in value)


def located(obj):
    return (
        isinstance(obj.get("file"), str)
        and bool(obj["file"])
        and all(type(obj.get(k)) is int and obj[k] > 0 for k in ("line", "column"))
    )


def valid_trace(trace, kind):
    if not isinstance(trace, dict) or trace.keys() != {"states", "steps", "loop"}:
        return False
    states, steps, loop = trace["states"], trace["steps"], trace["loop"]
    if not isinstance(states, list) or not 0 < len(states) <= 65536:
        return False
    if not isinstance(steps, list) or len(steps) != len(states):
        return False
    if type(loop) is not int or not 0 <= loop <= len(states) or (kind == "temporal") != (loop > 0):
        return False
    if kind == "action" and len(states) < 2:
        return False
    for state, step in zip(states, steps):
        if not isinstance(state, dict) or any(
            not k or not isinstance(v, str) for k, v in state.items()
        ):
            return False
        if not isinstance(step, dict) or step.keys() != {"action", "file", "line", "column"}:
            return False
        if not isinstance(step["action"], str) or not step["action"] or not located(step):
            return False
    return True


def evidence_error(case, code, result):
    """Validate the CLI contract independently of the reference verdict."""
    if (
        result.keys() - FIELDS
        or type(result.get("version")) is not int
        or result["version"] != 1
        or any(not isinstance(result[k], str) for k in TEXT_FIELDS & result.keys())
        or any(type(result[k]) is not int for k in ("line", "column", "count") if k in result)
        or not isinstance(result.get("exhaustive", False), bool)
        or result.get("scope")
        or not strings(result.get("values", []))
    ):
        return "invalid-result"
    completed, pending = result.get("completed"), result.get("pending")
    if not strings(completed) or not strings(pending):
        return "invalid-result"
    names = completed + pending
    if "" in names or len(set(names)) != len(names):
        return "invalid-checks"
    outcome = result.get("outcome")
    if outcome not in ("pass", "violation"):
        # A parse or configuration failure may precede check discovery.
        if result.get("exhaustive") or "trace" in result or "count" in result:
            return "invalid-result"
        if outcome == "incomplete" and code == 2 and result.get("cause", "").strip():
            return None
        if (
            outcome == "input-error"
            and code == 3
            and result.get("kind")
            and result.get("message")
            and located(result)
        ):
            return None
        if (
            outcome == "execution-error"
            and code == 4
            and result.get("cause") in ("read", "write", "explore")
        ):
            return None
        return "invalid-result"
    if set(names) != set(checks(case)):
        return "missing-check"
    if result.get("cause") or result.get("message"):
        return "invalid-result"
    if outcome == "pass":
        if (
            code != 0
            or not result.get("exhaustive")
            or pending
            or result.get("count", -1) < 0
            or "trace" in result
            or any(result.get(k) for k in ("kind", "property", "file", "line", "column"))
        ):
            return "invalid-result"
        return None
    kind = result.get("kind")
    if (
        code != 1
        or result.get("exhaustive")
        or "count" in result
        or kind not in VIOLATIONS
        or result.get("property") not in completed
    ):
        return "invalid-result"
    if not valid_trace(result.get("trace"), kind):
        return "invalid-trace"
    return None


def classify(case, code, result):
    """Return the comparison status and a separate evidence error, including on excluded cases."""
    error = "timeout" if code is None else evidence_error(case, code, result)
    return score_status(case, result, error), error


def score_status(case, result, error):
    expected = case["tlc"]
    kind = expected["outcome"]
    if kind == "unscored":
        return "unscored"
    if error:
        return "no-verdict" if error == "timeout" else error
    if result["outcome"] == "pass":
        if kind != "pass":
            return "missed-violation"
        return "match" if result["count"] == expected["states"] else "state-count"
    if result["outcome"] != "violation":
        return "no-verdict"
    if kind == "pass":
        return "extra-violation"
    failed = "deadlock" if kind == "deadlock" else checks(case)[0]
    if result["kind"] != kind or result["property"] != failed:
        return "wrong-violation"
    return "match"


def unique_object(pairs):
    # Match the survey's rejection of duplicate JSON keys and nulls.
    if len({k.upper() for k, _ in pairs}) != len(pairs) or any(v is None for _, v in pairs):
        raise ValueError("Ambiguous JSON")
    return dict(pairs)


def run_case(case, candidate):
    with TemporaryDirectory() as tmp:
        stage(case, Path(tmp))
        try:
            p = subprocess.run(
                [
                    candidate,
                    "check",
                    "Audit.tla",
                    "--config",
                    "Audit.cfg",
                    "--workers",
                    str(WORKERS),
                    "--max-states",
                    str(MAX_STATES),
                    "--json",
                ],
                cwd=tmp,
                check=False,
                capture_output=True,
                timeout=TIMEOUT,
            )
        except subprocess.TimeoutExpired:
            return {"outcome": "timeout"}, None
    return parse_output(p.stdout, p.stderr), p.returncode


def invalid_number(value):
    # The CLI schema contains only integers. Reject non-finite JSON extensions too.
    raise ValueError(f"Unexpected number {value}")


def parse_output(stdout, stderr):
    try:
        result = json.loads(
            stdout.decode("utf-8"),
            object_pairs_hook=unique_object,
            parse_float=invalid_number,
            parse_constant=invalid_number,
        )
    except (ValueError, RecursionError):
        return {"outcome": "invalid-output"}
    if not isinstance(result, dict):
        return {"outcome": "invalid-output"}
    if stderr.strip():
        # Never accept a verdict with unexpected output on the diagnostic stream.
        return {"outcome": result.get("outcome"), "unexpected_stderr": True}
    return result


def measure(cases, candidate, suite=VERSION):
    digest = sha256(candidate.read_bytes()).hexdigest()
    rows = []
    for case in cases:
        result, code = run_case(case, candidate)
        status, error = classify(case, code, result)
        rows.append(
            {
                "case": case["name"],
                "group": case["group"],
                "tlc": case["tlc"],
                "status": status,
                "exit": code,
                "gotla": result,
                "evidence_error": error,
            }
        )
    if sha256(candidate.read_bytes()).hexdigest() != digest:
        raise ValueError(f"Binary changed during measurement: {candidate}")
    totals = Counter(r["status"] for r in rows)
    scored = sum(r["tlc"]["outcome"] != "unscored" for r in rows)
    if not scored:
        raise ValueError("No conclusive TLC cases")
    return {
        "suite": suite,
        "corpus_sha256": CORPORA[suite],
        "tlc_version": TLC_VERSION,
        "tlc_sha256": TLC_SHA256,
        "scorer_sha256": SCORER_SHA256,
        "workers": WORKERS,
        "max_states": MAX_STATES,
        "timeout_seconds": TIMEOUT,
        "candidate_sha256": digest,
        "matched": totals["match"],
        "scored": scored,
        "totals": totals,
        "percent": round(100 * totals["match"] / scored, 2),
        "cases": rows,
    }


GROUPS = (
    "Newly missed violations",
    "Recovered matches",
    "Other lost matches",
    "Other scored changes",
    "Unscored changes",
)


def observation(row):
    return {"status": row["status"], "outcome": row["gotla"].get("outcome"), "exit": row["exit"]}


def change_group(old, new):
    if new == "unscored":
        return "Unscored changes"
    if new == "missed-violation" and old != new:
        return "Newly missed violations"
    if new == "match" and old != new:
        return "Recovered matches"
    if old == "match" and new != old:
        return "Other lost matches"
    return "Other scored changes"


def compare(base, candidate):
    """Compare observations under one scoring protocol, independently of row order."""
    for field in (
        "suite",
        "corpus_sha256",
        "tlc_version",
        "tlc_sha256",
        "scorer_sha256",
        "workers",
        "max_states",
        "timeout_seconds",
        "scored",
    ):
        if field not in base or field not in candidate or base[field] != candidate[field]:
            raise ValueError(f"Incompatible reports: {field}")
    before = index_cases(base["cases"], "case")
    after = index_cases(candidate["cases"], "case")
    if before.keys() != after.keys():
        raise ValueError("Different case lists")
    changes = {group: [] for group in GROUPS}
    for name in sorted(before):
        a, b = before[name], after[name]
        if a["tlc"] != b["tlc"] or a["group"] != b["group"]:
            raise ValueError(f"Incompatible reference for {name}")
        old, new = observation(a), observation(b)
        if old != new:
            group = change_group(old["status"], new["status"])
            changes[group].append({"case": name, "before": old, "after": new})
    return {"base": base, "candidate": candidate, "changes": changes}


def summary(report):
    totals = report["totals"]
    missed = totals.get("missed-violation", 0)
    extra = totals.get("extra-violation", 0)
    absent = totals.get("no-verdict", 0)
    return {
        "Matched / scored": f"{report['matched']}/{report['scored']}",
        "Agreement": f"{report['percent']:.2f}%",
        "Missed violations": missed,
        "Extra violations": extra,
        "No gotla verdict": absent,
        "Other scored mismatches": report["scored"] - report["matched"] - missed - extra - absent,
        "No TLC verdict, excluded": totals.get("unscored", 0),
    }


def readme(report):
    data = summary(report)
    unit = "violation" if data["Missed violations"] == 1 else "violations"
    return (
        f"**Development build · [{report['suite']}](docs/compatibility.md)** matched "
        f"**{data['Matched / scored']}** targeted TLC verdicts (**{data['Agreement']}**). "
        f"Gotla missed **{data['Missed violations']} {unit}**. "
        f"TLC gave no verdict on {data['No TLC verdict, excluded']} additional inputs."
    )


def describe(obs):
    # Never interpolate arbitrary process output into Markdown.
    outcome = obs["outcome"]
    if outcome not in (
        "pass",
        "violation",
        "input-error",
        "execution-error",
        "incomplete",
        "timeout",
    ):
        outcome = "invalid-output"
    exit_info = "no exit" if obs["exit"] is None else f"exit {obs['exit']}"
    return f"{obs['status']} ({outcome}, {exit_info})"


def invalid_passes(report):
    return [
        r["case"]
        for r in report["cases"]
        if r["evidence_error"] and r["gotla"].get("outcome") == "pass"
    ]


def markdown(report):
    base, candidate = report["base"], report["candidate"]
    print("## TLC verdict agreement\n")
    for title, data in [("Base", base), ("Candidate", candidate)]:
        bad = invalid_passes(data)
        if bad:
            print(f"**{title} reported malformed passes** " + ", ".join(bad) + "\n")
    print(f"| {candidate['suite']} | Base | Candidate |")
    print("| --- | ---: | ---: |")
    candidate_totals = summary(candidate)
    for label, value in summary(base).items():
        print(f"| {label} | {value} | {candidate_totals[label]} |")
    print(
        f"| Binary SHA-256 prefix | `{base['candidate_sha256'][:12]}` | `{candidate['candidate_sha256'][:12]}` |"
    )
    for title, changes in report["changes"].items():
        if changes:
            print(f"\n### {title} ({len(changes)})\n")
            for change in changes:
                before, after = change["before"], change["after"]
                line = f"- `{change['case']}`  {describe(before)} → {describe(after)}"
                if before["status"] == "missed-violation" and after["status"] == "no-verdict":
                    line += ". The false pass is gone, but the checker still gave no verdict."
                print(line)
    if not any(report["changes"].values()):
        print("\nNo status, outcome or exit changes.")
    print("\nThis comparison excludes changes to diagnostic text and causes alone.")
    print("\n### README update\n")
    print(readme(candidate))


def details(report):
    rows = report["cases"]
    print(f"{report['suite']}  {report['matched']}/{report['scored']} matched")
    for group in sorted({r["group"] for r in rows}):
        counts = Counter(r["status"] for r in rows if r["group"] == group)
        print(
            f"{group:24} {counts['match']:3}/{sum(counts.values()) - counts['unscored']:<3}"
            f"  {counts['missed-violation']:2} missed  {counts['unscored']:2} unscored"
        )
    for status, count in sorted(report["totals"].items()):
        if status in ("match", "unscored"):
            continue
        print(f"\n{status} ({count})")
        for r in rows:
            if r["status"] == status:
                actual = r["gotla"]
                print(
                    f"  {r['case']}  TLC {r['tlc']['outcome']}  gotla {actual.get('outcome')}"
                    f" {actual.get('kind', '')}"
                )
    excluded = Counter(str(r["gotla"].get("outcome")) for r in rows if r["status"] == "unscored")
    print(
        f"\nNo TLC verdict ({sum(excluded.values())})  "
        + ", ".join(f"{n} gotla {k}" for k, n in sorted(excluded.items()))
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--candidate", type=Path, help="use this binary instead of building the checkout"
    )
    parser.add_argument(
        "--base-candidate", type=Path, help="compare with this base executable and print Markdown"
    )
    parser.add_argument(
        "--suite", choices=CORPORA, default=VERSION, help="frozen corpus (default: score-v1)"
    )
    output = parser.add_mutually_exclusive_group()
    output.add_argument("--details", action="store_true", help="show groups and individual gaps")
    output.add_argument("--json", action="store_true", help="include every candidate result")
    parser.add_argument("--strict", action="store_true", help="exit 1 for any scored disagreement")
    parser.add_argument(
        "--tlc-jar", type=Path, help="verify the reference first using the pinned jar"
    )
    parser.add_argument("--java", default="java", help="Java executable for --tlc-jar")
    args = parser.parse_args()
    if args.details and args.base_candidate:
        parser.error("--details is only available for a single binary")
    try:
        base = args.base_candidate.resolve(strict=True) if args.base_candidate else None
        cases = load_cases(suite=args.suite)
        if args.tlc_jar:
            verify_reference(cases, args.tlc_jar.resolve(), args.java)
        with TemporaryDirectory() as tmp:
            if args.candidate:
                candidate = args.candidate.resolve(strict=True)
            else:
                candidate = Path(tmp) / "gotla"
                subprocess.run(
                    ["go", "build", "-o", candidate, "./cmd/gotla"], cwd=ROOT, check=True
                )
            before = measure(cases, base, args.suite) if base else None
            report = measure(cases, candidate, args.suite)
            comparison = compare(before, report) if before else None
    except (OSError, ValueError, subprocess.SubprocessError) as err:
        parser.error(str(err))

    if args.json:
        print(json.dumps(comparison or report, indent=2))
    elif comparison:
        markdown(comparison)
    else:
        print(f"{report['percent']:.2f}%")
        if args.details:
            details(report)
        if invalid_passes(report):
            print(
                "Warning: malformed passes on " + ", ".join(invalid_passes(report)), file=sys.stderr
            )
        missed = report["totals"]["missed-violation"]
        if missed:
            print(
                f"Warning: missed TLC violations = {missed}",
                file=sys.stderr,
            )
    return int(args.strict and report["matched"] != report["scored"])


if __name__ == "__main__":
    sys.exit(main())
