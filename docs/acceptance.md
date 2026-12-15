# First-release acceptance suite

The [safety suite](milestones/milestone-4.md#completion-gates) exercises the real binary on 22 model cases and seven CLI scenarios. Each runs twice. The [front-end suite](development.md#test-the-native-front-end) separately checks binding facts, supported verdicts and incomplete results for deferred features.

Run the focused gate and reproduce both located input errors from the repository root.

```sh
go test -count=1 -run TestSafetyCLI ./cmd/reference
go build -o bin/gotla ./cmd/gotla
GOTLA="$PWD/bin/gotla"
go run ./cmd/reference accept -candidate "$GOTLA" -case Syntax-Bounded
go run ./cmd/reference accept -candidate "$GOTLA" -case Counter-Wrong
```

## Run a candidate

The unfiltered release suite still requires deferred features. A failed acceptance run identifies the remaining gaps. Run the whole local suite after each change to see the remaining failures. Each case runs twice in fresh directories.

The first line of output gives the external run directory. Open `acceptance.json` for the candidate digest, filter, invocations, exit codes and failures. Each trial retains separate stdout and stderr.

```sh
go run ./cmd/reference accept -candidate "$GOTLA" -case Counter-Bounded
go run ./cmd/reference accept -candidate "$GOTLA"
```

Set `GOTLA` to the native executable. A missing binary, unknown case or failed trial produces a nonzero exit. A filtered result covers only that case. The default suite needs the checked-in files and Go. The harness launches the candidate with an empty executable search path and checks that the project files stay unchanged.

| Suite | Model cases | CLI scenarios | Trials | Additional inputs |
| --- | ---: | ---: | ---: | --- |
| `local` | 34 | 7 | 82 | None |
| `public` | 36 | 7 | 86 | Pinned EWD840 and Paxos inputs |
| `full` | 38 | 7 | 90 | Public inputs and two external project configurations |

Use the [development guide](development.md#run-public-references) to fetch public inputs and prepare the private manifest. Keep all full-suite evidence local.

```sh
go run ./cmd/reference accept -candidate "$GOTLA" -suite public
go run ./cmd/reference accept -candidate "$GOTLA" -suite full -private "$MANIFEST"
go run ./cmd/reference measure -candidate "$GOTLA" -suite full -private "$MANIFEST"
```

Measure after the candidate agrees with the reference on all four workloads. The command rotates four builds through five rounds on the same Mac. Inspect each median independently. A fast run with a wrong verdict, missing property or partial exploration cannot qualify. A baseline run without `-candidate` leaves the comparison pending.

## What each scenario proves

The [manifest](../testdata/suites/public.json) identifies each input and the [reviewed facts](../testdata/expected/public.json) define expected verdicts. The harness checks those facts against TLC, Manyan and everystate separately. A reviewed difference for a reference tool never changes the expected gotla result.

| [Requirement](product.md) | Scenarios and evidence |
| --- | --- |
| TLA-001 | Compare staged filenames and contents before and after every candidate process, including a violation, invalid input and interruption. UseLimit exercises nested instances, comments, proofs and a configuration override. |
| TLA-002 | Compare checks and verdicts. Exercise values and transitions with records, sequences, functions, `EXCEPT`, sets and nondeterministic choices. Check operator grouping with Inner and Outer. |
| TLA-003 | `interrupt` sends SIGINT during unbounded exploration. `limit` allows one state. `unsupported` requests enumeration of Nat. Require a cause for each. A harness timeout fails the trial. |
| TLA-004 | Run the same passing and failing cases locally and in macOS CI with no Java or Docker available. The restricted search path is a preliminary check. Confirm the actual standalone build in both environments before release. |
| TLA-006 | On each workload, require median wall time at most `M + min(M / 4, 2 s)`, where `M` is Manyan's median wall time. Require median peak RSS at most 110% of Manyan's. Missing evidence blocks the comparison. |
| TLA-008 | Locate malformed syntax in Syntax.tla and an undefined next action in Wrong.cfg. Also check a constant false invariant and an incomplete next-state assignment. |
| TLA-009 | `write-error` requests a file at a directory path. Require an execution error identifying the failed write. |
| TLA-010 | Counter-Report must visit three distinct states and print exactly the set 0, 1, 2 after normalization. |
| TLA-011 | Seeds fails in an initial state. Counter fails at state 2 and on the transition back to 0. Combined checks Bounded and NoWrap together. Clip checks a constrained successor. |
| TLA-012 | Terminal must deadlock with detection enabled and pass with the override. |
| TLA-013 | Progress covers continuous and intermittent enabledness under no fairness, weak fairness and strong fairness. |
| TLA-014 | Replay from the initial state through the offending state, transition or deadlock. Reject a fabricated shortcut even if it ends at the right value. |
| TLA-015 | Replay the closing edge and check the loop against progress and fairness. Mixed, Quiet and Switch exercise stuttering. Alternative legal witnesses are valid. |
| TLA-016 | Match the structured outcome with its process exit code. Reject a pass with omitted, duplicated, unknown or pending checks. |
| TLA-017 | Use the original Switch algorithm and saved translation for an invariant pass, a violation and a stuttering counterexample. |
| TLA-018 | `implicit` and `implicit-violation` change only the adjacent configuration. `explicit` selects a failing configuration alongside a passing default. |

Formatting, translation and other authoring workflows have later milestones. The suite covers the listed scenarios. Add a small regression case for each new semantic distinction or bug.

## Provisional CLI contract

The acceptance driver invokes `gotla check Root.tla --config Model.cfg --json --workers 1` and adds `--no-deadlock` for a command-line override. The plain invocation prints a line beginning with `Pass` or identifies a violated property. The [adapter](../internal/conformance/adapter/native.go) owns the provisional JSON protocol. Product packages must remain independent of this test code.

| Exit | Outcome | Required evidence |
| ---: | --- | --- |
| 0 | `pass` | Exhaustive completion, named checks, distinct state count and any model output |
| 1 | `violation` | Kind, property, completed and pending checks, replayable states and a one-based loop target for temporal violations |
| 2 | `incomplete` | Cause such as `cancelled`, `state-limit`, `output-limit` or `unsupported:Nat enumeration` |
| 3 | `input-error` | Kind, affected file when known and one-based position for source errors |
| 4 | `execution-error` | Failed operation |

For example, the counter pass produces one JSON object on stdout.

```json
{"version":1,"outcome":"pass","exhaustive":true,"count":3,"completed":["Bounded","deadlock"]}
```

With `Report.cfg` the version 1 result includes the model output.

```json
{"version":1,"outcome":"pass","pending":[],"completed":["Report","deadlock"],"exhaustive":true,"count":3,"values":["0","1","2"]}
```

Each `values` entry is a TLA+ spelling. Preserve order and duplicates. Omit the array if no event occurred. In text mode the `Model output:` section goes to stdout, even when the diagnostic goes to stderr. A requested output file receives both sections. If that write fails the CLI reports only the write error.

Both modes limit the encoded JSON array to 8 MiB, including quotes, escapes, commas and brackets. The first event that would exceed this limit stops the check with `output-limit`. Early stops preserve all prior complete events. `TestSafetyCLI` checks the raw event sequence before the normalized TLA-010 comparison can obscure duplicates.

A safety trace contains ordered `states`, aligned `steps` and `loop` set to zero. Each step has an `action`, `file`, `line` and `column`. Use index zero for the initial predicate. Strings retain their TLA+ quotes inside the JSON value. Only the built-in check changes to `@deadlock` on a name collision.

A check accepts `--max-states N` with a positive 32-bit unsigned decimal limit. A new `--output FILE` receives the same result as the normal stream. Existing paths fail with cause `write` and exit 4. JSON errors then go to stdout and text errors to stderr.

## Evidence available today

The Milestone 4.5 checker passes every focused safety trial. The following runs used `456bc69` on macOS arm64 with Go 1.27.5. Each scenario runs twice.

| Suite | Matched expectations | Missing verdicts | What the result covers |
| --- | ---: | ---: | --- |
| Focused safety | 58/58 | 0 | 22 model cases and seven CLI scenarios |
| Local acceptance | 58/82 | 24 | Adds the local scenarios that require temporal analysis |
| Public acceptance | 60/86 | 26 | Adds two passing MCPaxosTiny trials and two incomplete EWD840 trials |
| Full acceptance | 64/90 | 26 | Adds four passing trials on the two private workloads |

Six public trials expect exit 2 for interruption, a state limit or an unsupported input. They count as matches.

The 26 missing public verdicts cover 13 configurations. Each reports exit 2 instead of the expected pass or violation. The acceptance driver exits 1 because it requires the final verdict for each scenario.

| Model | Configurations | Trials | Reported cause |
| --- | ---: | ---: | --- |
| Mixed | 4 | 8 | `unsupported:fairness` |
| Progress | 6 | 12 | `unsupported:fairness` |
| EWD840 | 1 | 2 | `unsupported:fairness` |
| Quiet | 1 | 2 | `unsupported:temporal` |
| Switch | 1 | 2 | `unsupported:temporal` |

The compiler defers the entire request before exploration if it finds either cause. This includes safety obligations in Mixed. [Milestone 5](plan.md#5-check-liveness-and-fairness) covers these gaps. The [safety benchmarks](../experiments/milestone-4.5/interpreter-results.md) exclude EWD840 and cannot establish release performance.

`go run ./cmd/checkci` builds the reference driver and exercises its process boundary with a test double. The double replays canned outcomes. Negative tests inject missing checks, malformed output, invalid traces, input mutations and timeouts. Synthetic measurements exercise both sides of the performance threshold. Separate process tests check real verdicts and replay the supported failures. The [Milestone 4 report](../experiments/milestone-4/results.md#acceptance) records the earlier baseline.
