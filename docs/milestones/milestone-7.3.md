# Milestone 7.3. Translate PlusCal in Go

Build a native translator for both PlusCal syntaxes and keep existing TLA+ projects usable. The [first change](../../experiments/milestone-7.3/README.md#formatter-fix-on-2026-12-21) protects legacy markers. Replacing a saved translation body requires explicit consent.

## Approach summary

Today the checker reads saved TLA+ and the formatter protects recognized translation regions. A shared scanner will identify those regions for both commands and the translator. Both PlusCal syntaxes will produce one tree with source locations. A separate compiler will turn labeled steps into TLA+ actions, preserving names that existing configurations reference.

Only `translate` will generate a candidate module. Java will provide independent examples and behavior checks during development. Matching Java's metadata costs extra work, but it lets existing tools inspect files that gotla writes. A checksum alone cannot establish that a translation preserves fairness.

## Out of scope

Keep simulation, PlusCal pretty printing, Toolbox integration and automatic configuration edits outside this milestone. Leave the checker algorithms and the TLA+ formatting style unchanged. Never run Java in the product or silently regenerate a model before checking it.

## Plan

### 1. Protect the source first

Fix the three [confirmed formatter regressions](../../experiments/milestone-7.3/README.md#marker-regression) in a separate PR. Extend `internal/scan` and `internal/verify` to agree on marker boundaries. Recognize single and repeated stars in line comments and test whitespace against Java. Reject uncertain, overlapping or unpaired markers before editing. Keep marker-like strings and nested comments inert.

Expose byte ranges for the algorithm comment, option directives, marker lines and body. Limit edits to one algorithm in the primary module. Preserve companions, preamble, suffix, line endings and the final newline. Verify protected bytes against independently specified spans in `testdata/format`. Rerun the full formatting survey before enabling translation.

### 2. Build the reference harness and test metadata compatibility

The [development survey](../development.md#test-pluscal-reference-data) now covers the Java reference. The [tree experiment](../../experiments/milestone-7.3/README.md#trace-the-tree-that-java-checksums) reproduced all 43 positive Java checksums. Step 3 adds a native comparison before code generation.

Use `cmd/reference translate` for the baseline. Stage the [35 inputs](../../experiments/milestone-7.3/survey.csv) twice, with and without saved translations. Run pinned `pcal.trans -nocfg` in isolation with timeouts, closed input and bounded output. Record options, tool digests, original hashes, diagnostics and fresh definitions. Keep external captures outside the repository.

Start `testdata/pluscal` with reviewed pairs for both syntaxes and negative cases. Include algorithms with procedures, recursive calls, macros, repeated names, fairness modifiers and default initialization. Compare the Java tree spelling, CRC32 values and generated names on small examples before expanding the grammar. Run SANY on Go output and check its warnings separately from exit status. Include deliberate edits to prove the validator ran. If compatibility fails, stop publication of writable output and report the first difference.

Use Java's translator for options and marker behavior. It [searches beyond module boundaries](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/trans.java#L614-L631) for options. Preserve preamble directives and test their effects. The [validator](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/Validator.java#L56-L97) skips preambles and expects a single star. Report its checksum result as inconclusive for external directives or repeated stars. Compare any enabled values directly with Java's fresh metadata and the saved body calculation.

### 3. Parse both syntaxes into one tree

Add `internal/pluscal` with separate parsing, binding and translation operations. Pass a context and immutable source spans. Return typed diagnostics with the original file, line and column. Keep file access and CLI flags outside the engine.

Use one statement grammar with syntax-specific delimiters for braces and Pascal keywords. Preserve TLA+ expression tokens, grouping, list columns and binder scopes. Expose a bounded expression parser in `internal/parser` for embedded expressions. Test stopping at PlusCal delimiters inside and outside nested expressions. Parse `define` blocks as TLA+ definitions. Record option precedence and reject unsupported semantic options explicitly.

Resolve variables, process locals, procedure parameters, labels and macro arguments before generating actions. Track renaming, expansion sites and declaration spans. Match Java's label insertion rules and collision handling. Test name capture under quantifiers and `LET`. Limit recursion, expansion and output size with diagnostics and cancellation.

The [native front end](../../experiments/milestone-7.3/README.md#native-front-end) matched the selected Java observations on all 47 inputs. The parser and binder run independently of the CLI. The binder leaves external TLA+ names for resolution in the enclosing module.

### 4. Compile labeled steps and emit TLA+

Lower the tree into transitions with guards, updates, continuations and source spans. Implement each row behind the reference tests before adding the next.

| Stage | Behavior to preserve |
| --- | --- |
| Sequential | Initial choices, simultaneous assignment, reads after writes, branches, loops, `skip`, `goto`, `await`, `either`, `with`, assertions and printing |
| Control flow | Macro expansion, calls, local storage, stack restoration, return and recursion |
| Concurrency | Process sets, `self`, local functions, atomic labels, interleavings, termination and stuttering |
| Fairness | Algorithm and process fairness, label overrides, option effects, weak and strong fairness, and termination properties |

Emit stable names for variables, labels, `vars`, `Init`, `Next`, `Spec` and `Termination` where Java provides them. Preserve [`defaultInitValue`](../../experiments/milestone-7.3/README.md#procedure-and-configuration-control) when Java requires it. Test both missing and assigned constants without editing user configurations. Match Java's omission of unnecessary control variables and termination actions.

Map generated ranges back to statements for diagnostics. Keep mappings in memory. Test that an atomic step never exposes an intermediate state.

The [compiler comparison](../../experiments/milestone-7.3/README.md#native-compiler) covers declarations, full module validation, eight complete fixture graphs and twelve fairness scenarios. The compiler emits an in-memory body and source mappings. The CLI still reads saved translations. Checksum generation and verified edits belong to step 5.

### 5. Verify and expose the authoring workflow

Add `internal/app/translate` and inject it through `internal/cli` in `cmd/gotla/main.go`. Reuse `authoring.Request` and `authoring.Result`. Generalize the file adapter in `internal/files/format.go` for both operations. Keep the formatter's whole-tree equality check specific to formatting. Translation intentionally changes the syntax tree.

Insert a missing block after the algorithm or replace only the identified region. Verify the untouched prefix and suffix byte for byte. Reparse the candidate, check the generated definitions against the compiled steps and compute both metadata values. Require a second translation to produce identical bytes. Abort before preview or save on any failed check. Skip unchanged writes.

Check generated names against handwritten declarations before publishing any candidate. Reuse conflict rules from `internal/resolve/project.go:34` and exclude the old generated region. Test a handwritten `Init` collision, label conflicts and separate nested scopes. Report both locations and leave the file untouched. Keep full dependency validation in `validate`.

| Approved command | Contract |
| --- | --- |
| `gotla translate Spec.tla` | Print the complete verified module to stdout. |
| `gotla translate Spec.tla --check` | Return 0 for identical output and 1 for drift, including a missing block. Emit diagnostics on stderr. |
| `gotla translate Spec.tla --write` | Save only the requested module after verification and the overwrite checks below. |

Use 2 for unsupported input, cancellation or a policy refusal. Use 3 for arguments or malformed source. Use 4 for verification, output, symlink, lock, snapshot and replacement failures. Reject conflicting flags. Treat a missing algorithm as an input error. Never create a configuration or backup file.

**Marker compatibility.** Write both checksums on new blocks. For existing blocks, preserve marker spelling, absent fields and disabled fields. Update only enabled checksum values. Reject malformed metadata during translation.

Compare marker policy separately from generated definitions. Check the algorithm value against Java and the body value against the actual emitted lines. Allow different whitespace between Java and Go bodies when the structure and behavior agree.

**Approved overwrite rule.** Allow insertion, unchanged writes and verified metadata updates with `--write`. Require `--write --replace` to change any existing body. Show a preview first in the documented workflow. Even matching checksums can hide [meaningful edits](../../experiments/milestone-7.3/README.md#behavioral-and-overwrite-controls).

Carry replacement consent in a translation-specific request wrapping `authoring.Request`. Reject `--replace` alone or with `--check`. Consent never bypasses verification, file safety or boundary checks. This adds a flag to routine regeneration and allows users to retain legacy edits until they review the preview.

The [translation workflow](../../experiments/milestone-7.3/README.md#translation-workflow) passed 78 CLI trials. Checksum comparison covers all 43 positive reference inputs. The command is available in source builds. Step 6 covers checker diagnostics.

### 6. Report what the checker evaluated

Inspect the exact snapshots read by `check` through an injected observer in `internal/app/load`. Record metadata before parsing because the loader discards the graph on failure. Keep notices local to the request and return them alongside load errors. Preserve the original parse diagnostic and say when no model ran. Keep `validate` on its current path and skip PlusCal processing on plain files.

Associate each algorithm with its innermost module. Before resolution, `internal/app/project` checks the root and reachable imports, including companion and nested units. Follow the import edges in `internal/syntax/graph.go` once per unit. Never block on an unused companion or unrelated nested unit. On failed discovery report identifiable discrepancies with file locations without inferring missing blocks in unvisited modules. Test both referenced and unused cases.

Check the body checksum directly. For an algorithm checksum, reuse parsing, name resolution and lowering to reproduce Java’s final tree. Never emit or evaluate a replacement in this path. If the algorithm uses unsupported syntax, report its metadata as unverifiable. Propagate cancellation instead of treating it as missing metadata.

Treat an active algorithm without its required block as an input error. Test imported modules and distinguish commentary from an active algorithm.

For an existing block, check the recorded algorithm and body independently. Report mismatches and unverifiable metadata while evaluating the saved TLA+. Identify the file and source of the verdict. Avoid claiming freshness when checksums match. Direct users to `translate --check` for option and fairness drift.

Carry notices through `internal/app/check` into `internal/result` and `internal/report`. Extend the check-specific preparation result so notices survive binding, lowering and search failures. Keep notices out of model state and caches. Update JSON consumers, strict decoders, test doubles and text snapshots together. Preserve verdicts, exit codes, traces and model output.

**Step 6 evidence.** [Saved translation checks](../../experiments/milestone-7.3/README.md#saved-translation-checks) matched both fields on every fresh Java translation. The executable tests cover missing required blocks, unused modules, diagnostic precedence, unchanged traces and fairness drift. The Sailfish newline edit demonstrates why the write guard must compare bytes.

### 7. Qualify and document the workflow

Run the paired survey, publish separate counts and explain every discrepancy under `experiments/milestone-7.3`. Require both input forms for all 35 paths to generate verified candidates. Record write refusals separately. Require every eligible deterministic comparison to agree. Leave unresolved cases visible and require review before declaring completion.

Follow the approved CLI decisions in `docs/product.md`. Align `docs/architecture.md`, `docs/development.md`, `docs/acceptance.md`, `README.md` and `AGENTS.md` with each shipped change. Amend the current write restriction before enabling `translate --write`. Record user-visible changes under Unreleased.

**Step 7 evidence.** The [paired qualification](../../experiments/milestone-7.3/qualification.md) found 29 matching passes and one matching violation. Five original configurations exceeded resource limits. The six supplemental wrappers cover source paths outside the exhaustive inventory. Review the unresolved configurations before closing the milestone.

## Assumptions validated

- **Confirmed for Switch.** Equivalent C and P algorithms produced identical Java checksum pairs. [ParseAlgorithm.java](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/ParseAlgorithm.java#L323-L343) selects syntax inside a shared parser. Test more pairs in step 3.
- **Confirmed for the catalog.** Fresh and regenerated bodies agreed on all 35 paths. A difference would invalidate the assumption that the algorithm and options suffice to reproduce the reference body. The [survey](../../experiments/milestone-7.3/README.md) found ten differences from previously saved bodies.
- **Baseline protection fell short.** The scanner at `6823754` missed three legacy marker pairs. Step 1 fixes this before any translator writes.
- **Checksum sufficiency refuted.** The algorithm checksum misses some behavior changes. Adding fairness to Switch left that checksum unchanged. Step 5 compares regenerated output for drift.
- **Partial.** Java hashes its printed tree and joined translation lines. The body calculation matched all 14 regenerated pairs. [Raw tree hashes](../../experiments/milestone-7.3/README.md#which-tree-to-hash) differed on 11 paths. Step 2 must establish compatibility with Java's final tree. Step 6 reuses that computation.
- **Existing boundaries fit.** The sweep at `6823754` found scanner protection, a formatter operation and a snapshot writer. The repository has no native PlusCal parser. `internal/parser/expr.go:69` parses expressions privately. `internal/app/project/project.go:37` shares validation with checking. Steps 3 and 6 isolate those changes.

## Project conventions to follow

- `AGENTS.md:34` and `docs/architecture.md:496` assign CLI wiring and engine responsibilities. Steps 3–6 use injected operations and independent packages.
- `go.mod:3` and `AGENTS.md:54` govern Go, allowed imports and workload registration. Register critical components in `internal/archtest/packages.json` and `internal/testcheck/workloads.json` as each lands.
- `AGENTS.md:56` specifies release checks, formatting, vet, package tests, builds and acceptance. Run them at every implementation step. Use substitute operations as in `internal/cli/format_test.go:17` and real binaries as in `cmd/gotla/format_test.go:52`.
- `internal/files/format.go:16` and `docs/architecture.md:550` govern replacement safety in step 5. Keep the existing lock, snapshot, permission and rename checks.
- `cmd/reference/format.go:246` and `testdata/tools.json:2` guide steps 2 and 7. Use pinned development tools and staged copies. No service, database, migration, port or background job is involved.

## Test plan

- **Unit and benchmarks.** Test each grammar, binding, lowering, metadata and source mapping separately. Benchmark parsing, prepared translation, verification and metadata inspection with allocation counts.
- **Integration.** Compare reviewed transition tables for small finite examples. Check initial states, each reachable edge, enabledness, terminal loops and fairness obligations. A passing invariant alone can hide missing transitions.
- **Translated fairness.** Run all six [TLA-013](../product.md#tla-013-progress-under-fairness-assumptions) service cases in both syntaxes with a weakly fair clock. For no, weak and strong service fairness, expect violation, pass and pass under continuous enabledness. Expect violation, violation and pass under alternating enabledness.
- **End to end.** Run all three modes with Java absent. Exercise read-only previews, missing blocks, stale source, edited output, legacy markers, malformed input, cancellation, concurrent edits, symlinks and failed writes. Verify bytes, statuses, diagnostics and file identity. Repeat saved-translation safety and liveness tests with unchanged configurations. Include the Switch fairness edit and Sailfish newline edit as mandatory regressions.
- **Independent qualification.** Parse both outputs with SANY. Run TLC on Java and Go outputs with identical finite configurations. Compare named outcomes, state counts and replay witnesses independently. Run gotla on both to isolate checker gaps. Separate timeouts, missing dependencies and unsupported cases. Require positive and negative examples for each stage even when catalog cases lack runnable configurations.
- **Manual.** Review a preview diff, save it, run the Java validator and retranslate twice in disposable directories. Inspect fairness changes and error locations. Repeat the formatter survey and offline acceptance suite.

## Risks and mitigations

Benchmark the extra work on checks with and without metadata.

A Java upgrade may change metadata or names. Pin the version and review differences before changing references. A shared parser defect can fool the runtime verifier. Keep Java comparisons independent. The final filesystem comparison still leaves a race with unrelated editors. Recommend preview during concurrent editing.

## Counterfactual

**Confirmed with gaps.** Steps 1 and 5 cover TLA-001, TLA-019 and TLA-020. Steps 2–4 and 7 cover TLA-004, TLA-005 and TLA-013. Steps 5–7 cover TLA-008, TLA-009, TLA-016 and TLA-017. Step 7 reruns TLA-018.

All 43 positive Java tree checks passed. Five exhaustive configurations remain inconclusive.

## Decisions approved on 2026-12-21

1. Compare exact output bytes in `translate --check`, including metadata and whitespace.
2. Require `--write --replace` to change any existing body, even with a matching Java checksum.
3. Check saved TLA+ with visible text and JSON notices for mismatches or unverifiable metadata. Reject missing required blocks.
