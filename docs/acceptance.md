# First-release acceptance suite

The local suite covers 34 model cases and seven CLI scenarios. The [safety suite](milestones/milestone-4.md#completion-gates) and [temporal suite](milestones/milestone-5.md) run each twice. The [front-end suite](development.md#test-the-native-front-end) separately checks binding facts, verdicts and incomplete results.

Run `go test -count=1 ./cmd/gotla -run TestRendering` separately from the counted trials. The [rendering tests](../cmd/gotla/rendering_test.go) compare 144 [pinned inputs](../experiments/milestone-6.5/rendering.tsv) with TLC observations. Check ordered events including duplicates, passing state counts, the failing property and exit status. Two effectful views must stay incomplete. One false constant must remain an input error. For [#94](https://github.com/korya/gotla/issues/94), require two states with `x = 1..3` and `ok` changing from `TRUE` to `FALSE`. Replacing the interval with the equal set must produce a one-state pass. Verify action failures on known targets, fair self-loops, unavailable order evidence and alias fallback. See [replay and packing checks](../experiments/milestone-6.5/rendering.md#implementation-results) for TLA-003 and TLA-010 through TLA-015.

The [finite CLI cases](../cmd/gotla/finite_test.go) also cover projected safety searches, bracketed next actions, action overrides, filtered function spaces, nested sequence membership and calls to the original operator from configuration replacements. The [temporal cases](../cmd/gotla/temporal_test.go) exercise qualified and quantified fairness, recurring state or action alternatives, responses and stabilization after a trigger. Run these separately from the counted acceptance trials with `go test -count=1 -run 'TestFiniteCLI|TestTemporalScenarios|TestTemporalViewCLI' ./cmd/gotla`.

Run `go test -count=1 -run 'TestInstanceOverrides|TestOverride|TestCompetingReexports|TestFiniteCLI/scoped' ./cmd/gotla` for the [scoped override cases](../cmd/gotla/overrides_test.go). Check both orders of conflicting assignments, sibling isolation, callback arguments and authoring round trips. The safety trace visits 0 → 1 → 2. The action property fails on the edge back to zero. Weak and strong fairness each produce a one-state loop or a three-state exhaustive pass when the branches are reversed. An unresolved scope must leave checks pending with exit 2. See TLA-003 and TLA-011 through TLA-015.

Run `go test -count=1 -run 'TestFiniteCLI/subset_guard' ./cmd/gotla` to compare [powerset actions](milestones/powerset-actions.md) with ordinary enumeration. The cases cover nested choices, message sets, effects and dependent bounds. A state limit or violation on the empty choice must precede a later error. The suite also checks the printed prefix before a failing singleton, the original size limit and an action violation returning to a known state.

The [long safety cases](milestones/hybrid-blocks.md) check every value, incoming action and source location across multiple parent batches. The invariant fails at `x = 4097`. The `NoWrap` violation returns to zero after 4,097 or 32,769 distinct states. A limit of 4,097 still reports the offending return edge on the smaller ring. Stopping at 3,840 states instead leaves the invariant and deadlock checks pending with exit 2. See [TLA-003](product.md#tla-003-incomplete-runs) and [TLA-014](product.md#tla-014-safety-traces).

The [retained value case](milestones/value-entry-blocks.md) crosses two entry boundaries with nested tuples and sets. An exhaustive run reaches 1,025 states and completes `Valid` and `deadlock`. At 1,000 states both checks remain pending with exit 2 and `state-limit`. The `NoReturn` action check fails on the return to the initial state. Require exit 1 and the exact path `<<0, {0}>> → <<1024, {0, 1024}>> → <<0, {0}>>` with steps `Init, Next, Next` ([TLA-011](product.md#tla-011-state-and-action-violations)).

The [shared storage cases](milestones/compact-tables.md#test-plan) add temporal checks to the same retained value fixture. They run in `TestFiniteCLI`, separately from the counted acceptance trials.

| Property and limit | Exit | Required result |
| --- | ---: | --- |
| `Live`, unrestricted | 0 | 1,025 states. `Valid`, `Live` and `deadlock` complete. |
| `Live`, 1,024 states | 2 | `state-limit` with all three checks pending and none complete. |
| `Below`, unrestricted | 1 | `Valid`, `Below` and `deadlock` complete. Report a temporal violation of `Below` along `<<0, {0}>> → <<1024, {0, 1024}>>` with `Init, Next` and `loop = 2`. |

The final state can stutter forever. Its first component never drops below 1,024 on that loop, so the recurrence property fails ([TLA-015](product.md#tla-015-liveness-traces)).

The finite CLI symmetry cases check a subset and a total function over the same three clients. A complete search finds four orbits. A limit of three leaves the checks pending. A failing invariant must show the same clients removed from the set and updated in the function along the concrete trace ([TLA-014](product.md#tla-014-safety-traces)).

The [packed storage](milestones/packed-representatives.md) case follows a single owner across two block boundaries. The invariant fails at phase 50. All 51 states keep owner `a`, even when the canonical key would switch owners. The initial step is `Init` and the next 50 steps are `Next`. With a 49-state limit the CLI exits 2 with `state-limit` and leaves both checks pending ([TLA-003](product.md#tla-003-incomplete-runs)).

For [large filtered sets](milestones/finite-spaces.md), the finite CLI cases compare both workers and check unchanged input files. They exercise initial state caps, safety and fair loop traces, named membership, ordered output and eager errors. The reduced CarTalkPuzzle case checks 478 partitions and the exact singleton solution printed by TLC. It exceeds the ordinary product limit.

Run the [three original configurations](../experiments/milestone-6.5/finite-spaces/results.md) separately. Require two exhaustive, byte-identical JSON results per input. Keep these runs separate from both the counted local trials and the frozen TLC comparisons.

Run both focused suites and reproduce the two located input errors from the repository root.

```sh
go test -count=1 -run TestSafetyCLI ./cmd/reference
go test -count=1 -run TestTemporalCLI ./cmd/reference
go build -o bin/gotla ./cmd/gotla
GOTLA="$PWD/bin/gotla"
go run ./cmd/reference accept -candidate "$GOTLA" -case Syntax-Bounded
go run ./cmd/reference accept -candidate "$GOTLA" -case Counter-Wrong
```

## Run a candidate

Run the whole local suite after each change. For a release candidate, [test the packaged executable](development.md#verify-a-packaged-mac-build) and [replay the full evidence](development.md#replay-full-comparison-evidence). Each case runs twice in fresh directories. The driver requires a final verdict for every supported temporal case.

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
| TLA-006 | On each workload, require median wall time at most `M + min(M / 4, 2 s)`, where `M` is Manyan's median wall time. Require median peak RSS at most 2.5 times Manyan's median. Missing evidence blocks the comparison. |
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

Formatting and translation have separate executable tests. The suite covers the listed scenarios. Add a small regression case for each new semantic distinction or bug.

## Recursive operator parameters

Run `go test -count=1 ./cmd/gotla -run 'Test(Commands|FiniteCLI)/recursive'`.
The offline scenarios check the same definitions before and after formatting.
They cover valid calls, invalid arities, unsupported recursion, model output, action violations and fair loops.
The PlusCal workflow verifies that a stale translation keeps its original verdict until explicit replacement.

The [nested sum](../testdata/models/Fold.tla) visits five states. For each outer index i, the inner sum is `2*i + 3 + 2*x`.
Adding the three rows gives `21 + 6*x`. An exhaustive check must complete both `Inv` and deadlock detection.

## String sequences

Run `go test -count=1 ./cmd/gotla -run 'Test(Commands|FiniteCLI)/text'` for the [string scenarios](../cmd/gotla/string_test.go).
The [TextCycle model](../testdata/models/TextCycle.tla) visits `"a"`, `"ab"` and `"abb"` in order.
Require three output events with the prefix `state `, an exhaustive pass and completion of both invariants and deadlock detection.

The finite CLI tests compare ordinary and optimized evaluation. They check output order, source locations, state identity and traces.
The [PlusCal example](../testdata/pluscal/workflows/BuildText.tla) consumes characters in a loop.
Changing its suffix leaves the saved verdict intact until regeneration reveals the violation.
Run `go test -count=1 ./cmd/gotla -run 'TestCommands/formatting/Text'` to check formatting previews, drift, writes and idempotence.

### Tuple comparison checks

Run `go test -count=1 ./cmd/gotla -run 'TestTuple|TestNormalizedTupleSearch|TestTextProductProbes|TestRenderingUncertain|TestSortSeq|TestFiniteCLI/sort_|TestCommands/(sort_sequence|tuple_comparisons|text_translation)'`. The [CLI scenarios](../cmd/gotla/tuple_comparisons_test.go) read pinned TLC outcomes from the [trial table](../experiments/milestone-6.5/tuple-comparisons.tsv). Exercise all 182 conclusive cases in ordinary and planned execution. Compare JSON, the named invariant, trace values, action labels and output events. Keep TLC errors outside the verdict count.

The [sorting scenarios](../cmd/gotla/sort_test.go) check comparator arguments, duplicate events, captured variables, recursion, configured operators and mixed string comparisons.
Check the exact events before an error and the entire prefix that fits the 8 MiB output limit (TLA-010).
Verify both state variables, each step location and `ALIAS` output on the failing invariant.
The action check must catch the return from 2 to 0 even though the checker already visited 0 (TLA-011, TLA-014).
Validate and check the same module before and after formatting.
The [worker test](../internal/eval/sequence_test.go) interrupts a sort and reuses the same worker and input.

The [ordering and product cases](../cmd/gotla/tuple_lookup_test.go) check unused images, reserved names, configured and unknown orders, helper calls, shared probes, effects and deferred errors. Compare verdicts with and without printing and check the exact output sequence. A check that lacks evidence for a choice must stop before it prints or chooses a witness. The [generated comparison](../experiments/milestone-6.5/tuple-comparisons.md#integrated-lookup-results) replays 1,600 individual answers against pinned TLC outside the frozen scores.

Require the same verdict after formatting and when checking a saved translation. An unsupported display expression must preserve the violation and fall back to the concrete row with `_ALIASEvalError`. An uncertain comparison in the property itself must leave it pending and report the source location with exit 2. Keep distinct state counts separate from language equality, especially in `UNCHANGED` and `ENABLED`.

## Formatting

Run `go test -count=1 -run TestCommands/formatting ./cmd/gotla` to exercise the executable with no Java on PATH. These scenarios run separately from the 82 local checker trials. See [TLA-019](product.md#tla-019-formatting-style-and-source-previews) and [TLA-020](product.md#tla-020-deterministic-and-safe-formatting).

| Invocation or condition | Exit | Output and file behavior |
| --- | ---: | --- |
| `gotla fmt M.tla` | 0 | Print the complete verified module to stdout. |
| `gotla fmt M.tla --check` | 0 or 1 | Stay silent for clean input. Report drift on stderr with exit 1. |
| `gotla fmt M.tla --write` | 0 | Save preview bytes. Leave unchanged files in place. |
| Unsupported boundaries or cancellation | 2 | Stop without publishing a candidate. |
| Invalid syntax, missing input or incorrect arguments | 3 | Report the input or usage error on stderr. |
| Verification, I/O or replacement failure | 4 | Report the failure on stderr. A failing output stream may have accepted part of a verified preview. |

Write mode refuses links and nonregular targets. It stages a sibling file with the original permission bits and checks identity, mode and content before rename. A cooperating writer holds `M.tla.gotla.lock` during this check and rename. After a crash, confirm no writer is active before removing a stale lock. Another editor can still save between the final comparison and rename.

## PlusCal translation

For [TLA-005](product.md#tla-005-authoring-workflows), `check` evaluates the saved TLA+ even when its metadata disagrees. The optional JSON `translations` array gives `file`, `line`, `column`, `algorithm`, `body`, `source` and a `hint` per observation.

- Each checksum reports `match`, `mismatch` or `unverifiable`. Matching checksums can miss fairness changes and newline edits. Use `translate --check` to compare the complete preview.
- A required algorithm without a translation reports `body: "missing"`, `kind: "missing-translation"` and exit 3. Unused nested and companion modules do not require translations.
- `source` is `saved-tla` when search starts or `not-run` when preparation fails. A failed load preserves the original diagnostic and any identifiable discrepancies. `validate` skips inspection.

Run `go test -count=1 -run 'TestCommands/(translat|saved_translation)' ./cmd/gotla` without a Java dependency. The [reference experiments](../experiments/milestone-7.3/README.md#translation-workflow) compare the native implementation with pinned Java outputs for [TLA-005](product.md#tla-005-authoring-workflows).

The offline executable suite covers the following scenarios. Each native behavioral case saves the preview through the CLI and verifies a second translation before running the checker.

| Test group | What to preserve |
| --- | --- |
| [Translated models](../cmd/gotla/pluscal_test.go) | Use both syntaxes. Check Java fixtures and native output against the same expectations for state counts, procedure stacks, renamed locals, concurrent updates and termination. Exercise continuous and intermittent service under no, weak and strong fairness. |
| [Rejections](../cmd/gotla/translation_cases_test.go) | Try malformed input, binding errors, unsafe marker boundaries and name collisions in preview, drift check and both write modes. Require the diagnostic, exit code, empty stdout and unchanged project files. |
| [Lifecycle](../cmd/gotla/translation_cases_test.go) | Round-trip legacy and partially enabled checksums through translation and formatting. Exercise option drift, dependency validation, assertions and printed values. |
| [Traces](../cmd/gotla/translation_cases_test.go) | Force a violation on completion. Compare every program counter, action and selected value after assignments, macros, branches, loops and jumps. Check blocked guards with deadlock checking enabled and disabled. |
| [Write safeguards](../cmd/gotla/translate_test.go) | Check insertion, refusal, explicit replacement, unchanged file identity, line endings, symlinks, locks, flag conflicts and tail calls. |
| [Saved translations](../cmd/gotla/saved_test.go) | Distinguish source edits from body edits. Check metadata, verdicts, trace preservation, failed loads and required versus unused imports. |

| Invocation or condition | Exit | Result |
| --- | ---: | --- |
| `gotla translate M.tla` | 0 | Print the verified module on stdout. |
| `--check` | 0 or 1 | Report missing or changed translation bytes on stderr with exit 1. |
| `--write` | 0 | Insert a translation, refresh enabled metadata or leave an unchanged file in place. |
| `--write --replace` | 0 | Also allow a changed body after all verification checks pass. |
| Changed body without replacement consent in write mode, unsupported input, unsafe boundaries or cancellation | 2 | Stop without saving. |
| Missing input or algorithm, malformed metadata, conflicting declarations, syntax or usage errors | 3 | Report the problem on stderr. |
| Verification, I/O or replacement failure | 4 | Report the failure on stderr. |

The same [file safeguards](#formatting) apply to both authoring commands. Existing marker spelling and disabled or absent checksum fields survive regeneration. New blocks receive both checksums. Even a change in whitespace inside the body requires explicit replacement consent. The translator checks local declarations and does not load imports, create backups or update configuration files.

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
{"version":1,"outcome":"pass","pending":[],"completed":["Bounded","deadlock"],"exhaustive":true,"count":3}
```

With `Report.cfg` the version 1 result includes the model output.

```json
{"version":1,"outcome":"pass","pending":[],"completed":["Report","deadlock"],"exhaustive":true,"count":3,"values":["0","1","2"]}
```

Each `values` entry is a TLA+ spelling. Preserve order and duplicates. Omit the array if no event occurred. In text mode the `Model output:` section goes to stdout, even when the diagnostic goes to stderr. A requested output file receives both sections. If that write fails the CLI reports only the write error.

Both modes limit the encoded JSON array to 8 MiB, including quotes, escapes, commas and brackets. The first event that would exceed this limit stops the check with `output-limit`. Early stops preserve all prior complete events. `TestSafetyCLI` checks the raw event sequence before the normalized TLA-010 comparison can obscure duplicates.

A safety trace contains ordered `states`, aligned `steps` and `loop` set to zero. Each step has an `action`, `file`, `line` and `column`. Use index zero for the initial predicate. Strings retain their TLA+ quotes inside the JSON value. Only the built-in check changes to `@deadlock` on a name collision.

For a concrete temporal violation, `loop` gives the one-based destination of the transition from the last state. The trace omits a duplicate closing state. A target equal to the last index means the final state repeats forever. The `steps` array still has one entry per state.

With [`--temporal-view`](development.md#temporal-checks-with-view), a verdict after distinct states merge includes `"scope":"view"`. A witness that crosses a merge uses `trace.loop = 0` and a one-based `trace.viewLoop`. For each position `i`, the transition starts at `states[i]` and ends at `successors[i]`. Its destination shares a view with the next representative or, on the closing edge, the representative at `viewLoop`. `closingStep` identifies the final action. These witnesses require separate review before claiming concrete replay under [TLA-015](product.md#tla-015-liveness-traces).

With `ALIAS`, `trace.aliases` contains one display map per state. Keys are record fields and values are TLA+ spellings. The text report prints each projection below its concrete state. The last state's successor is itself for a finite trace and the loop target for a concrete temporal trace. A projected trace uses the actual successor at every position. A non-record result falls back to the concrete state. An evaluation error, unsupported display operation, effect or projection exceeding 8 MiB of field names and values for one state adds `_ALIASEvalError` to that fallback. Concrete replay uses only `states`, `steps` and `loop`. Without `ALIAS` the extra field is absent.

The checker resolves each requested name when all its components pass or one fails. A violation leaves later unresolved names in `pending`. A partial exploration cannot establish a temporal pass.

A check accepts `--max-states N` with a positive 32-bit unsigned decimal limit. A new `--output FILE` receives the same result as the normal stream. Existing paths fail with cause `write` and exit 4. JSON errors then go to stdout and text errors to stderr.

## Evidence available today

The [v0.1.0 archive](../experiments/milestone-6/results.md) reproduced these outcomes. Milestone 5 resolved all 26 previously missing public verdicts. The [implementation results](../experiments/milestone-5/results.md) include the controls, component benchmarks and safety comparisons.

| Suite | Matched expectations | Scope |
| --- | ---: | --- |
| Focused safety | 58/58 | 22 model cases and seven CLI scenarios |
| Focused temporal | 24/24 | Mixed, Progress, Quiet and Switch |
| Local acceptance | 82/82 | Both focused suites |
| Public acceptance | 86/86 | Adds MCPaxosTiny and EWD840 |
| Full acceptance | 90/90 | Adds two private workloads |

Six trials expect exit 2 for interruption, a state limit or unsupported enumeration. These count as matches. The suites overlap, so their totals do not add up to separate runs of distinct scenarios.

[Additional CLI tests](../cmd/gotla/temporal_test.go) exercise 40 scenarios with small models. They cover delayed responses, projected actions, constraints, branching, fair subcycles, mixed obligations and unsupported expressions. Delivery tests check both loop markers, output files and the exact state limit.

[Two EWD840 controls](../cmd/reference/ewd_test.go) remove System fairness in temporary copies. Each must violate a different property. The tests replay the prefix and closing edge independently. See [how to run these checks](development.md#test-liveness-and-fairness).

`go run ./cmd/checkci` also exercises the reference driver with a test double. Negative tests inject missing checks, malformed output, invalid traces, input mutations and timeouts. Synthetic measurements exercise both sides of the performance threshold.
