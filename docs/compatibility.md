# TLC verdict agreement

Every PR that can change `gotla check` must measure agreement, report the comparison and refresh the [README](../README.md#compatibility-results). Do all three in the same PR, including when the percentage stays flat.

Include changes to shared parsing, resolution, configuration, compilation, optimization, evaluation, search, fairness, traces, reporting, CLI defaults and the score itself. Include refactors and performance work. Documentation and isolated authoring changes can skip measurement if they cannot affect checking.

## Run the score

Run the [script](../scripts/compatibility.py) from the repository root with Python 3. It builds the checkout with Go unless you supply a binary. Routine runs need no Java, Docker, network or external models.

```sh
python3 scripts/compatibility.py
python3 scripts/compatibility.py --details
python3 scripts/compatibility.py --candidate bin/gotla --json
```

| Mode | Output |
| --- | --- |
| Default | One percentage on stdout. Missed violations trigger a warning on stderr. |
| `--base-candidate PATH` | Measure that base binary and the candidate together. Print Markdown for the PR and README. |
| `--suite score-v2` | Include the [expanded matrix](#expanded-matrix). The default remains `score-v1`. |
| `--details` | Group totals, individual gaps and a summary of unscored outcomes. |
| `--json` | Suite, scorer and binary digests, limits, expectations and observations. Comparison mode includes both reports and all changes. |
| `--strict` | Exit 1 on any scored disagreement, including known gaps. |

Exit 0 normally means the measurement finished. Setup or reference failures exit 2. Keep the [package and acceptance checks](development.md#check-a-change) and any performance comparisons.

## Compare a checker PR

Build the actual PR base separately and score both binaries with the same script and fixtures. Use the target branch of a stacked PR in place of `master`. Start with the proposed checker changes in your checkout. Record the base revision and the checker revision you measured.

```sh
git fetch origin master
base=$(git rev-parse FETCH_HEAD)
run=$(mktemp -d)
git worktree add --detach "$run/base" "$base"
(cd "$run/base" && go build -o "$run/before" ./cmd/gotla)
git worktree remove "$run/base"
go build -o "$run/after" ./cmd/gotla
python3 scripts/compatibility.py --base-candidate "$run/before" --candidate "$run/after" > "$run/report.md"
cat "$run/report.md"
```

Stop if a command fails. The Markdown contains a PR table, changed cases and a README paragraph. Keep raw evidence outside the repository. For an existing pair of binaries, use the last comparison command directly.

The scorer measures both binaries with the same frozen expectations. It compares cases by name and reports both outcomes, even when an improvement offsets a regression. Use `--json` for the full reports. Use `--details` only with a single binary.

Repeat after a rebase, a change to either checker or a change to the measurement. Investigate unexpected changes before reporting. A missed violation means TLC found a counterexample and gotla passed.

## Report the result in the same PR

Copy the table and case changes into the PR description. Include the suite version and both measured Git revisions. Binary digests identify the executables separately. The example compares the original score-v1 baseline with an unchanged checker.

| score-v1 | Base | Candidate |
| --- | ---: | ---: |
| Matched / scored | 292/353 | 292/353 |
| Agreement | 82.72% | 82.72% |
| Missed violations | 30 | 30 |
| Extra violations | 11 | 11 |
| No gotla verdict | 20 | 20 |
| Other scored mismatches | 0 | 0 |
| No TLC verdict, excluded | 93 | 93 |

Report each changed case once, using the first applicable row below. Give its name and both observations. Identify improvements and regressions individually, even when the total stays flat.

| Order | Group | What to include |
| --- | --- | --- |
| 1 | Newly missed violations | Gotla now passes a TLC violation, including a case that previously stopped early. |
| 2 | Recovered matches | A scored mismatch now agrees with TLC. |
| 3 | Other lost matches | A prior match now fails another scoring check. |
| 4 | Other scored changes | Both builds disagree with TLC, but the status, outcome or exit changed. Explain the effect. |
| 5 | Unscored changes | TLC gave no verdict. Report the changed observation separately without claiming agreement. |

A change from a missed violation to an incomplete result removes a false pass. It earns no match credit. Explain each regression and link its tracking issue.

If no observations changed, report “No status, outcome or exit changes.” Diagnostic text and causes can still differ.

Use the generated README paragraph from the default suite. Refresh the development result under [Compatibility results](../README.md#compatibility-results) in that PR. Include the suite version, candidate fraction, percentage, missed violations and unscored count. Link the PR once it has a number, even if all counts stayed unchanged. Preserve the dated release evidence and public survey results.

Before merge, the PR author checks both updates against the final local report. Follow the [agent instructions](../AGENTS.md#compare-checker-results). CI does not enforce the README update.

## What the score measures

The [score-v1 corpus](../testdata/compatibility/score-v1/) covers targeted language and checker scenarios. It gives each input with a conclusive TLC verdict equal weight. Divide matches by all such inputs and multiply by 100.

| Frozen reference | Inputs |
| --- | ---: |
| TLC 2.19 passes | 165 |
| TLC 2.19 violations | 188 |
| Scored | 353 |
| TLC gave no ordinary verdict | 93 |
| All distinct inputs | 446 |

Each invocation gets a fresh directory, one worker, a 1,000-state limit and a 20-second deadline. A candidate timeout, error or incomplete run earns zero credit on a scored case.

- A pass requires exit 0, exhaustive completion of every requested check, no pending checks and the TLC distinct-state count.
- A violation requires exit 1, the expected kind and failing check, and one step per trace state. Temporal failures require a loop index.
- The script checks trace structure. Independent replay checks whether the transitions and loops are legal. See [TLA-002](product.md#tla-002-property-verdicts-and-counterexamples) and the [public survey](development.md#survey-tlc-compatibility).

The audit includes multiple variations of [instances](https://github.com/korya/gotla/issues/91), [constraints](https://github.com/korya/gotla/issues/92), [membership](https://github.com/korya/gotla/issues/93) and [rendering](https://github.com/korya/gotla/issues/94). The [scoped override results](../experiments/milestone-6.5/instance-overrides.md#implementation-results) cover the instance fixes in both suites. The [tuple and string results](../experiments/milestone-6.5/tuple-comparisons.md#implementation-results) distinguish recovered matches from uncertain comparison orders. The percentage describes this corpus alone. Report real project coverage, printed values, diagnostic equivalence and workflow compatibility separately.

Malformed output earns no credit. An invalid pass claim triggers a warning. The JSON field `evidence_error` records invalid evidence even on unscored cases. Only TLC determines whether a fixture enters the denominator.

## Expanded matrix

Run `python3 scripts/compatibility.py --suite score-v2 --details` to include [60 additional fixtures](../testdata/compatibility/score-v2/). They exercise overrides, sequences, rendering, typed values and arithmetic. Each feature has positive, negative and boundary inputs. Each input appears directly and through a helper in both a guard and an invariant.

| Corpus | Passes in TLC | Violations in TLC | Unscored | Total |
| --- | ---: | ---: | ---: | ---: |
| score-v1 | 165 | 188 | 93 | 446 |
| score-v2, including score-v1 | 193 | 212 | 101 | 506 |

Use the same version on both sides of a comparison. See the [matrix results](../experiments/milestone-6.5/compatibility-score.md#expanded-matrix) for the cases that changed coverage. Keep the default score in the README until the project adopts a new baseline.

## Check the frozen reference

Each JSON entry holds the module, configuration, optional support module and TLC expectation. The script checks the [suite-specific jar](../scripts/compatibility.py) digest before replaying TLC. It rejects reference drift and never updates expectations from the candidate.

On Apple Silicon, complete the [public reference setup](development.md#run-public-references) first. These commands use the default tool cache. For a custom cache, set `cache` to its absolute `tools` directory.

```sh
python3 - <<'PYTHON'
import json, subprocess, sys
from pathlib import Path
from scripts.compatibility import TLC_SHA256
cache = Path.home() / ".local/share/gotla/tools"
tools = {t["Name"]: cache / t["SHA256"] / t["Path"]
         for t in json.loads(Path("testdata/tools.json").read_text())}
subprocess.run([sys.executable, "scripts/compatibility.py",
                "--suite", "score-v2", "--tlc-jar", cache / TLC_SHA256 / "tla2tools.jar",
                "--java", tools["java"]], check=True)
PYTHON
python3 -m unittest discover -s scripts -p test_compatibility.py
```

The expanded replay also verifies the original cases. Both suites use TLC 2.19. If the default tool changes, keep the historical jar or pass its path directly with `--tlc-jar`.

The script pins a digest of the groups, inputs and expectations. Preserve score-v1 when extending coverage. Give the changed corpus a new version and verify it with TLC. Run both versions on the same build before comparing trends. Compare checker revisions within one version only.
