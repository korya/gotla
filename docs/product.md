# Checking existing TLA+ projects with Go

Engineers can check existing TLA+ projects locally and in CI with a native Go CLI. They can keep their models and configurations, reproduce failures, and run checks without installing Java or Docker.

**Approved on December 14, 2026.**

## The problem

Engineers use TLA+ to find design errors in concurrent and distributed systems. A safety check asks whether a bad state or transition can occur. A liveness check asks whether required progress eventually occurs under the model's fairness assumptions.

Running Java TLC locally requires access to a Java runtime. In the motivating workflow, the developer runs TLC in Docker to avoid installing Java. Slow checks and high memory use interrupt repeated design work.

Changing a model to switch tools makes it harder to tell whether both tools checked the same design. Teams also depend on the results in CI. A false pass can hide a design error, and a failure without a trace can be hard to reproduce.

## Goals

- Replace Java TLA+ command-line workflows while preserving existing project inputs. A developer can change the command and adapt scripts that read its output.
- Make routine checks a single command that needs only the root module when a matching configuration exists.
- Match TLC's model verdicts and give engineers enough information to reproduce each violation.
- Let CI distinguish a successful check, a design error, an incomplete run, and a failure to run.
- Match the speed and memory efficiency of native checkers on representative projects. Manyan is the primary benchmark and everystate is the second comparison.

## First release

The first release supports safety, liveness, weak fairness and strong fairness on Apple Silicon Macs. Intel Macs remain in CI for package testing. The v0.1.0 prerelease also offers experimental Linux and Windows binaries for x86-64 and ARM64. Full platform qualification follows separately.

Distribute the native executable through GitHub Releases with SHA-256 checksums. For v0, use the Go build as produced. Defer Developer ID signing and Apple notarization. Disclose this in the release notes.

The migration suite runs existing projects alongside small examples with known outcomes. It covers passing checks, deliberately failing properties, and model output that other tools consume. Use the same pinned TLC version for all reference verdicts. The Go CLI runs independently of this reference.

### Non-goals

- The CLI need not reproduce Java command names, flags, console text, or TLC's choice among valid counterexamples.
- A successful model check makes no claim about configurations or system sizes outside the run.
- The first release does not require formatting, PlusCal translation, or the other authoring and toolchain workflows in TLA-005 and TLA-007. Existing TLA+ translations remain valid inputs.
- The first release need not load custom Java operators or resume Java checkpoints.

## Rules for every check

A pass requires exhaustive coverage of the configured model for every requested check. A simulation or a search cut short by a limit cannot establish a pass. The CLI never silently drops a property, constraint, or fairness assumption. A violation needs a valid counterexample, even when the checker finds it before exploring the whole model.

Checking a project leaves its inputs unchanged, including on failure or cancellation. Only an explicit request to write output can replace a source file or generated fixture.

## Acceptance criteria

**Prefix** TLA

The first release requires TLA-001 through TLA-004, TLA-006, and TLA-008 through TLA-018. TLA-005, TLA-007, TLA-019 and TLA-020 describe the longer-term toolchain.

### TLA-001 Existing project inputs

Run each migration check with the original modules, imports, configurations, and any existing PlusCal source and translation. The CLI accepts these inputs without edits. Compare the files before and after a pass, a violation, an input error, and a cancellation. Their contents stay identical.

### TLA-002 Property verdicts and counterexamples

Run the migration suite with the Go CLI and the pinned TLC reference. The CLI identifies the checks it performed and agrees with TLC on each expected verdict. For each violation, it identifies the failing check and provides a trace that satisfies TLA-014 or TLA-015.

### TLA-003 Incomplete runs

Cancel a check before it reaches a verdict, or stop it at a resource limit it can detect. The CLI reports an incomplete check and its cause. A valid model that requires an unsupported feature also yields an incomplete check that names the feature.

With `--max-states N`, count distinct states including initial states. Repeated visits at capacity are legal. Stop before admitting the next fresh state and report `state-limit`.

### TLA-004 Native use

Run the same passing and failing checks locally and in CI on macOS without Java or Docker available. Both environments produce the same verdicts and identify the same failing properties.

### TLA-005 Authoring workflows

Validate and format a module with comments, annotations, and an embedded PlusCal algorithm. The formatted module preserves model behavior, comments, annotations, and embedded and generated PlusCal content. Translating the algorithm produces TLA+ with the same behavior as the source algorithm.

A missing required PlusCal translation is an input error. When a saved translation exists, check that TLA+ without regenerating it. Report mismatched or unverifiable metadata in text and JSON and identify the saved source. Preserve the verdict and exit status for that source. A matching checksum alone does not establish freshness.

### TLA-006 Performance

Run each tool five times per configuration with one worker on the same Mac. Pin the versions of the Go CLI, Manyan, everystate, and TLC before measuring. Use identical inputs and checks across tools. Record elapsed wall time and peak resident memory for every run.

The release suite combines two representative project configurations with the two public examples below. Pin the exact inputs for all four configurations before comparing tools.

| Public model | Configuration | Coverage |
| --- | --- | --- |
| [Paxos](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/PaxosHowToWinATuringAward) | `MCPaxosTiny.cfg` | Consensus |
| [EWD840](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/ewd840) | `EWD840.cfg` | Termination detection and liveness |

The public examples use modules from the [TLAPS library](https://github.com/tlaplus/tlapm/tree/3d9a552eaa963ed13473bdbe2313bc5dfdb31833/library). Paxos also needs `Functions` and `Folds` from the [consensus examples](https://github.com/tlaplus/tlapm/tree/3d9a552eaa963ed13473bdbe2313bc5dfdb31833/test/fast/regression/consensus) at that revision.

The Go CLI must meet both limits on each of the four configurations. A faster run cannot offset excess memory, and a better result on one model cannot offset a miss on another.

| Metric | Maximum for the Go CLI on each model |
| --- | --- |
| Median wall time from launch to exit | Manyan's median wall time plus the smaller of 25% of that median and 2 seconds |
| Median peak resident memory | 2.5 times Manyan's median peak resident memory for that workload (interim limit) |

For a Manyan median of `M`, the wall-time limit is `M + min(M / 4, 2 s)`. A 4-second reference permits 5 seconds, an 8-second reference permits 10 seconds, and a 60-second reference permits 62 seconds. Apply both limits to the unrounded medians. Equality passes.

For example, a Manyan median peak of 6 MiB permits gotla to use up to 15 MiB. Compare the medians in bytes. If the ceiling falls between two bytes, use the lower whole byte.

Compare only equivalent completed checks with matching verdicts. The release fails this criterion if the suite is empty or any required Go or Manyan comparison is missing or invalid. Record gaps for everystate and TLC separately. Neither sets a performance limit.

### TLA-007 Command-line workflow coverage

The workflow inventory identifies the reference Java tools release and which artifact formats must remain interchangeable. For each Java CLI workflow, it lists an example, the expected result, and a consumer for each required artifact. Run the task with the Go CLI and check the result with that consumer. Coverage includes simulation, trace export and replay, checkpoint recovery, SANY XML export, and TLA2TeX.

### TLA-008 Invalid inputs

Run a model with a malformed expression, then a valid model with an invalid configuration. Each run reports an input error and identifies the affected file. The diagnostic points to the offending declaration or expression when one exists.

### TLA-009 Execution errors

Start a valid check with a required output destination that rejects writes. If the write fails, the CLI reports an execution error and identifies the failed operation.

The `--output FILE` option creates a new result file in the selected format. Never overwrite an existing destination or input alias. Report a failed file write on standard output in JSON mode or standard error in text mode. Use exit 4.

### TLA-010 Model output and distinct states

Use a counter that starts at zero and advances by one modulo three. Check the invariant `Report == PrintT(n)`, where `n` is the counter. The check passes and reports three distinct states.

Collect the values emitted by the model separately from the checker's diagnostics. After sorting and removing duplicates, the output must contain exactly `0`, `1`, and `2`. Repeating the check produces the same set of values.

Preserve every `PrintT` event in evaluation order, including duplicates. Version 1 JSON carries TLA+ spellings as strings in `values`. Omit the field for an empty sequence. Text labels the model output separately from the verdict.

Limit the encoded JSON array to 8 MiB, including delimiters and escaping, in both modes. Stop before the first excess event with exit 2 and cause `output-limit`. Early stops keep the complete prefix. If a requested file cannot be written, report only the write error.

### TLA-011 State and action violations

Run each check below separately on the counter from TLA-010. Each failure must identify the named property and the offending state or transition. The final transition returns to a known state, so checking only transitions to new states would miss the violation.

| Check | Definition | Expected result |
| --- | --- | --- |
| Invariant | `Bounded == n <= 2` | Pass |
| Invariant | `BelowTwo == n < 2` | Violation at `n = 2` |
| Action property | `NoWrap == [][n' >= n]_n` | Violation on the transition from `2` to `0` |

### TLA-012 Deadlock policy

Check a model whose only transition changes a Boolean from false to true and then leaves no enabled action. With deadlock checking enabled, the CLI reports a deadlock in the second state. With it disabled, the check passes when the only invariant requires a Boolean value.

### TLA-013 Progress under fairness assumptions

Check whether a pending request eventually receives service. A clock toggles between two turns and must keep ticking under weak fairness. Only service can complete the request. Vary when service is enabled and which fairness assumption applies to service.

| Service while the request waits | No fairness on service | Weak fairness on service | Strong fairness on service |
| --- | --- | --- | --- |
| Enabled on every turn | Violation | Pass | Pass |
| Enabled on alternating turns | Violation | Violation | Pass |

### TLA-014 Safety traces

Replay a reported safety trace from a valid initial state under the configured model. Every step follows the model. The trace ends at the offending state, the transition that violates the action property, or the deadlock.

Version 1 JSON aligns `trace.steps` with `trace.states` by position. Each entry identifies the initial predicate or incoming action and its source location. State maps contain only variable names and their TLA+ values.

### TLA-015 Liveness traces

Replay a reported liveness trace from a valid initial state. The trace identifies the repeating part, including a final state that repeats forever when applicable. Repeating that part yields a legal behavior that satisfies the configured fairness assumptions and violates the named property.

### TLA-016 CI outcomes

Run a passing check, a failing check, and the scenarios in TLA-003, TLA-008, and TLA-009. A CI script can classify each result without parsing human-readable diagnostics. The five outcomes are pass, violation, incomplete check, input error, and execution error.

Preserve the configured property names. When a named check uses `deadlock` and deadlock detection is enabled, label the built-in check `@deadlock` to distinguish the two.

### TLA-017 Existing PlusCal translation and stuttering

Use a module containing a PlusCal algorithm and its saved TLA+ translation without fairness assumptions. Its single step sets an initially false flag to true and terminates. Run each check separately against the existing translation without regenerating it.

| Check | Expected result |
| --- | --- |
| The flag stays Boolean | Pass |
| The flag stays false | Violation after the assignment |
| The algorithm eventually terminates | Violation with a trace that repeats the initial state forever |

### TLA-018 Routine invocation

Put the passing configuration from TLA-017 beside the root module with the same base name. Running `gotla check` with only the module path finds that configuration and passes. Explicitly selecting the configuration that requires the flag to stay false reports the expected violation.

### TLA-019 Formatting style and source previews

Run `gotla fmt` on a module with nested expressions and an embedded PlusCal algorithm. The preview uses four spaces per indentation level and targets 80 columns. It may exceed that width to preserve meaning, comments, protected text, or indivisible tokens.

Accept one explicit path. Keep short definitions inline and separate adjacent multiline definitions with a blank line. Start nested lists on a new line, break at branches and space record fields without padding. Reflow supported proofs while retaining step labels and references.

Use `--check` to report clean files with status 0 and drift with status 1. Use 2 for unsupported or cancelled runs, 3 for input or argument errors and 4 for execution or verification failures. Reject conflicting modes.

Run `gotla translate` on the original module. Both commands print their results and leave the input unchanged by default. An authorized write saves the same bytes as the preview for the same input.

For translation, `--check` returns 0 for identical output and 1 for any drift, including missing output, metadata or whitespace changes. Allow `--write` to insert a missing translation or update metadata. Require `--write --replace` to change an existing body, even when its checksum matches. Refuse an unauthorized replacement with status 2. Reject `--replace` without `--write` as an argument error. Replacement consent never bypasses verification or file safety.

### TLA-020 Deterministic and safe formatting

For a given gotla version, formatting the same supported file produces identical bytes across runs, worker schedules and supported environments. Files that differ only in editable whitespace converge to the same output when syntax, token spelling, comment attachment, protected content and file conventions are identical.

Every preview, formatting check and write verifies that the candidate preserves syntax structure, token order and spelling, comment text and attachment, annotations and protected bytes. Formatting the candidate again must reproduce it byte for byte. A failed verification reports a diagnostic, emits no candidate and leaves the original unchanged.

Keep comments on their original side of adjacent tokens and comments. Preserve the preamble and the entire suffix after the primary module, including companions. Use the first editable line ending or LF when none exists. Preserve the final newline state.

Demonstrate both guarantees on reviewed fixtures and real modules. Report unsupported files, verification failures and inconclusive independent checks separately from successful comparisons.
