"""Protect the TLC score from candidate failures and changes to its denominator."""

import json
import subprocess
import unittest
from contextlib import redirect_stderr, redirect_stdout
from io import StringIO
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

import compatibility as score


def status(case, code, result):
    return score.classify(case, code, result)[0]


def case(outcome):
    return {
        "name": "example",
        "group": "test",
        "Audit.cfg": "INVARIANT Check\n",
        "Audit.tla": "example",
        "tlc": {"outcome": outcome, "states": 1},
    }


PASS = {
    "version": 1,
    "outcome": "pass",
    "completed": ["Check", "deadlock"],
    "exhaustive": True,
    "pending": [],
    "count": 1,
}


def violation(kind):
    name = "deadlock" if kind == "deadlock" else "Check"
    return {
        "version": 1,
        "outcome": "violation",
        "kind": kind,
        "property": name,
        "completed": [name],
        "pending": ["Check" if name == "deadlock" else "deadlock"],
        "trace": {
            "states": [{"x": "0"}, {"x": "1"}],
            "steps": [
                {"action": a, "file": "Audit.tla", "line": i, "column": 1}
                for i, a in enumerate(("Init", "Next"), 1)
            ],
            "loop": int(kind == "temporal"),
        },
    }


class ScoreTests(unittest.TestCase):
    def test_frozen_inputs(self):
        cases = score.load_cases()
        self.assertEqual(len(cases), 446)
        self.assertEqual(len({c["name"] for c in cases}), len(cases))
        self.assertEqual(
            len({(c["Audit.tla"], c["Audit.cfg"], c.get("Support.tla")) for c in cases}), len(cases)
        )
        self.assertEqual(sum(c["tlc"]["outcome"] != "unscored" for c in cases), 353)
        with TemporaryDirectory() as tmp, self.assertRaisesRegex(ValueError, "changed"):
            score.load_cases(Path(tmp))

    def test_requires_complete_pass(self):
        self.assertEqual(status(case("pass"), 0, PASS), "match")
        for update in (
            {"exhaustive": False},
            {"pending": ["Check"]},
            {"count": 2},
            {"count": True},
            {"completed": ["deadlock"]},
            {"completed": ["Check", "Check", "deadlock"]},
            {"completed": "Check"},
            {"version": 2},
        ):
            with self.subTest(update=update):
                self.assertNotEqual(status(case("pass"), 0, {**PASS, **update}), "match")
        self.assertNotEqual(status(case("pass"), 2, PASS), "match")

    def test_checks_failure_type_name_and_trace(self):
        for kind in ("action", "invariant", "deadlock", "temporal"):
            with self.subTest(kind=kind):
                v = violation(kind)
                self.assertEqual(status(case(kind), 1, v), "match")
                self.assertEqual(status(case(kind), 0, PASS), "missed-violation")
                self.assertEqual(status(case("pass"), 1, v), "extra-violation")
                for change in (
                    {"kind": "unknown"},
                    {"property": "Other"},
                    {"completed": []},
                    {"trace": {}},
                    {"trace": {**v["trace"], "steps": []}},
                    {"trace": {**v["trace"], "loop": 3}},
                    {"trace": {**v["trace"], "loop": int(kind != "temporal")}},
                ):
                    self.assertNotEqual(status(case(kind), 1, {**v, **change}), "match")

    def test_candidate_failures_stay_in_denominator(self):
        cases = [case("pass") for _ in range(5)] + [case("unscored")]
        with patch.object(
            score,
            "run_case",
            side_effect=[
                (PASS, 0),
                ({"outcome": "incomplete"}, 2),
                ({"outcome": "input-error"}, 3),
                ({"outcome": "timeout"}, None),
                ({"outcome": "invalid-output"}, -1),
                (PASS, 0),
            ],
        ):
            report = score.measure(cases, Path(__file__))
        self.assertEqual((report["matched"], report["scored"], report["percent"]), (1, 5, 20))
        self.assertEqual(report["totals"]["unscored"], 1)

    def test_timeout_and_bad_json(self):
        with patch(
            "subprocess.run",
            side_effect=[
                subprocess.TimeoutExpired("gotla", 20),
                subprocess.CompletedProcess([], 0, b"broken", b""),
            ],
        ):
            for reason in ("timeout", "invalid-output"):
                result, _ = score.run_case(case("pass"), "gotla")
                self.assertEqual(result["outcome"], reason)

    def test_cli_outputs_and_strict_gate(self):
        for args in ([], ["--strict"], ["--json"], ["--details"]):
            output, errors = StringIO(), StringIO()
            with (
                patch("sys.argv", ["score", "--candidate", __file__, *args]),
                patch.object(score, "load_cases", return_value=[case("pass"), case("invariant")]),
                patch.object(score, "run_case", return_value=(PASS, 0)),
                redirect_stdout(output),
                redirect_stderr(errors),
            ):
                code = score.main()
            self.assertEqual(code, int("--strict" in args))
            if "--json" in args:
                self.assertEqual(json.loads(output.getvalue())["totals"]["missed-violation"], 1)
            elif "--details" in args:
                self.assertIn("missed-violation", output.getvalue())
            else:
                self.assertEqual(output.getvalue(), "50.00%\n")
                self.assertIn("missed TLC violations = 1", errors.getvalue())


class EvidenceTests(unittest.TestCase):
    def test_shared_go_contract(self):
        samples = json.loads((score.SUITE.parent / "score-contract.json").read_text())
        self.assertTrue(samples)
        for example in samples:
            with self.subTest(example=example["name"]):
                result = score.parse_output(example["stdout"].encode(), example["stderr"].encode())
                error = score.evidence_error(case("pass"), example["exit"], result)
                self.assertEqual(error is None, example["valid"])

    def test_errors_before_scoring(self):
        for raw in (b"", b"\xff", b"null", b"[]", b'{"x":NaN}', b'{"x":1e999}', b'{"x":1,"X":1}'):
            self.assertEqual(score.parse_output(raw, b"")["outcome"], "invalid-output")
        for result, exit_code in (
            (PASS, 4),
            ({**PASS, "count": None}, 0),
            ({**PASS, "completed": ["Check"]}, 0),
            (violation("temporal"), 0),
        ):
            for expected in ("invariant", "pass"):
                outcome, error = score.classify(case(expected), exit_code, result)
                self.assertTrue(error)
                self.assertNotIn(outcome, ("match", "missed-violation", "extra-violation"))
        self.assertEqual(score.classify(case("unscored"), 3, PASS), ("unscored", "invalid-result"))

    def test_trace_validation(self):
        v = violation("action")
        for key, value in (("column", True), ("line", 0), ("action", True), ("file", "")):
            with self.subTest(field=key):
                w = violation("action")
                w["trace"]["steps"][0][key] = value
                self.assertEqual(status(case("action"), 1, w), "invalid-trace")
        for name in ("states", "steps"):
            v["trace"][name].pop()
        self.assertEqual(status(case("action"), 1, v), "invalid-trace")

    def test_matrix_coverage_and_membership(self):
        first = score.load_cases()
        expanded = score.load_cases(suite="score-v2")
        self.assertEqual(first, expanded[:446])
        self.assertEqual(len(expanded), 506)
        self.assertEqual(sum(c["tlc"]["outcome"] != "unscored" for c in expanded), 405)
        self.assertEqual(
            len(
                {
                    tuple(c.get(k) for k in ("Audit.tla", "Support.tla", "Audit.cfg"))
                    for c in expanded
                }
            ),
            506,
        )
        self.assertEqual(
            {c["name"] for c in expanded[446:]},
            {
                f"matrix-{topic}-{variant}-{route}-{use}"
                for topic in ("arithmetic", "sequences", "typed-values", "overrides", "rendering")
                for variant in ("positive", "negative", "boundary")
                for route in ("helper", "direct")
                for use in ("guard", "invariant")
            },
        )

    def test_postcondition_discovery(self):
        cases = [c for c in score.load_cases() if "POSTCONDITION" in c["Audit.cfg"]]
        self.assertEqual(len(cases), 6)
        for c in cases:
            want = (
                ["Check", "Post"]
                if c["name"].startswith("post-")
                else ["Use" if "-Use-" in c["name"] else "F"]
            ) + ["deadlock"]
            self.assertEqual(score.checks(c), want)
            result = {**PASS, "completed": want}
            self.assertEqual(score.classify(c, 0, result), ("unscored", None))
            self.assertEqual(score.classify(c, 0, PASS), ("unscored", "missing-check"))

    def test_reference_replay_rejects_drift(self):
        c = case("pass")
        with TemporaryDirectory() as tmp:
            jar = Path(tmp) / "tlc.jar"
            jar.write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "pinned"):
                score.verify_reference([c], jar, "java")
            with (
                patch.object(score, "TLC_SHA256", score.sha256(jar.read_bytes()).hexdigest()),
                patch(
                    "subprocess.run",
                    return_value=subprocess.CompletedProcess(
                        [], 0, b"No error has been found. 2 distinct states found"
                    ),
                ),
                self.assertRaisesRegex(ValueError, "drift"),
            ):
                score.verify_reference([c], jar, "java")


class ComparisonTests(unittest.TestCase):
    def report(self, results):
        cases = [dict(case(expected), name=name) for name, expected, _, _ in results]
        with patch.object(score, "run_case", side_effect=[(r, code) for _, _, r, code in results]):
            return score.measure(cases, Path(__file__))

    def test_swap_with_unchanged_totals(self):
        failed = violation("invariant")
        base = self.report([("old", "invariant", PASS, 0), ("new", "invariant", failed, 1)])
        current = self.report([("new", "invariant", PASS, 0), ("old", "invariant", failed, 1)])
        self.assertEqual(base["totals"], current["totals"])
        diff = score.compare(base, current)
        self.assertEqual(
            [x["case"] for changes in diff["changes"].values() for x in changes], ["new", "old"]
        )
        self.assertEqual(diff["changes"]["Newly missed violations"][0]["case"], "new")
        self.assertEqual(diff["changes"]["Recovered matches"][0]["case"], "old")
        self.assertFalse(diff["changes"]["Other lost matches"])

    def test_compare_profile_and_order(self):
        base = self.report([("a", "pass", PASS, 0), ("b", "pass", PASS, 0)])
        current = {**base, "cases": base["cases"][::-1], "candidate_sha256": "another"}
        self.assertFalse(any(score.compare(base, current)["changes"].values()))
        for field in (
            "suite",
            "scorer_sha256",
            "corpus_sha256",
            "tlc_version",
            "tlc_sha256",
            "workers",
            "timeout_seconds",
            "max_states",
            "scored",
        ):
            with self.subTest(field=field), self.assertRaises(ValueError):
                score.compare(base, {**current, field: "other"})
        first, second = base["cases"]
        for bad in ([first], [first, first], [first, {**second, "tlc": {"outcome": "action"}}]):
            with self.assertRaises(ValueError):
                score.compare(base, {**current, "cases": bad})

    def test_incomplete_extra_and_unscored(self):
        incomplete = {
            "version": 1,
            "completed": [],
            "pending": [],
            "outcome": "incomplete",
            "cause": "limit",
        }
        timeout = {"outcome": "timeout"}
        base = self.report(
            [
                ("a", "invariant", incomplete, 2),
                ("b", "invariant", PASS, 0),
                ("c", "pass", PASS, 0),
                ("d", "unscored", PASS, 0),
                ("e", "pass", incomplete, 2),
            ]
        )
        new = self.report(
            [
                ("a", "invariant", PASS, 0),
                ("b", "invariant", incomplete, 2),
                ("c", "pass", violation("invariant"), 1),
                ("d", "unscored", violation("invariant"), 1),
                ("e", "pass", timeout, None),
            ]
        )
        diff = score.compare(base, new)
        self.assertEqual(new["scored"], 4)
        self.assertEqual([len(v) for v in diff["changes"].values()], [1, 0, 1, 2, 1])
        self.assertEqual(diff["changes"]["Other scored changes"][1]["after"]["outcome"], "timeout")
        self.assertEqual(score.summary(new)["No gotla verdict"], 2)

    def test_cli_comparison(self):
        for args in ([], ["--json"], ["--strict"]):
            with (
                patch(
                    "sys.argv",
                    ["score", "--candidate", __file__, "--base-candidate", __file__, *args],
                ),
                patch.object(score, "load_cases", return_value=[case("invariant")]),
                patch.object(
                    score, "run_case", side_effect=[(violation("invariant"), 1), (PASS, 0)]
                ),
                redirect_stdout(StringIO()) as out,
            ):
                code = score.main()
            self.assertEqual(code, int("--strict" in args))
            if "--json" in args:
                report = json.loads(out.getvalue())
                self.assertEqual(report["base"]["percent"], 100)
                self.assertEqual(report["candidate"]["percent"], 0)
                self.assertEqual(report["changes"]["Newly missed violations"][0]["case"], "example")
            else:
                self.assertIn("Newly missed violations (1)", out.getvalue())
                self.assertIn("**0/1**", out.getvalue())

    def test_malformed_pass_and_no_changes(self):
        report = self.report([("bad", "invariant", PASS, 4), ("excluded", "unscored", PASS, 4)])
        self.assertEqual((report["scored"], report["matched"]), (1, 0))
        self.assertTrue(report["cases"][1]["evidence_error"])
        with redirect_stdout(StringIO()) as output:
            score.markdown(score.compare(report, report))
        self.assertIn("No status, outcome or exit changes.", output.getvalue())
        self.assertIn("malformed passes", output.getvalue())
        self.assertIn("bad, excluded", output.getvalue())

    def test_invalid_cli_options(self):
        for args in (
            ["--base-candidate", __file__, "--details"],
            ["--base-candidate", "nonexistent-file"],
        ):
            with (
                patch("sys.argv", ["score", *args]),
                redirect_stderr(StringIO()),
                redirect_stdout(StringIO()) as output,
                self.assertRaises(SystemExit) as stop,
            ):
                score.main()
            self.assertEqual(stop.exception.code, 2)
            self.assertFalse(output.getvalue())


if __name__ == "__main__":
    unittest.main()
