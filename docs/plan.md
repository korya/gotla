# Implementation plan

The first release culminates in Milestone 6 with a native macOS checker for existing TLA+ projects. The remaining milestones extend platform support and cover the broader Java CLI workflows. The [product requirements](product.md#acceptance-criteria) define acceptance for each release.

The [illustrated architecture discussion](../go-tla-architecture.pdf) shows candidate designs. The [approved decisions](architecture.md#approved-decisions) govern the front end, formatting style, and executable name.

## Milestone status

Milestones 1 through 5 are complete for the [supported fragment](development.md#compatibility-limits). [Milestone 6](#6-meet-the-performance-limits-and-release-on-macos) covers the four-tool comparison and macOS release.

| Milestone | Status | Evidence or remaining work |
| --- | --- | --- |
| [1. Reference suite](milestones/milestone-1.md) | Complete | [Reference probes](../experiments/milestone-1/probes.md) and isolated package checks |
| [2. Front end](milestones/milestone-2.md) | Complete | [Parser and binding checks](../experiments/milestone-2/probes.md) |
| [3. Safety exploration](milestones/milestone-3.md) | Complete | [Counterexamples and initial benchmarks](../experiments/milestone-3/results.md) |
| [4. Finite models and action checks](milestones/milestone-4.md) | Complete | [All 58 focused safety trials](../experiments/milestone-4/results.md#acceptance) |
| [4.5. Interpreter optimization](milestones/milestone-4.5.md) | Complete | [Three safety workloads](../experiments/milestone-4.5/interpreter-results.md) meet the timing criterion. All three exceeded the memory limit in effect at that time. |
| [5. Liveness and fairness](milestones/milestone-5.md) | Complete | [All public trials](../experiments/milestone-5/results.md) match expectations, including EWD840. |
| [6. macOS release](milestones/milestone-6.md) | In progress | Complete qualification of the [v0.1.0 prerelease](../experiments/milestone-6/results.md). |
| [6.5. TLC compatibility](milestones/milestone-6.5.md) | Complete | [Extended survey](../experiments/milestone-6.5/extended/README.md) records 111/111 matching verdicts, 110 independently verified. [Separate retries](../experiments/milestone-6.5/recheck-33/refresh.md) match 46/47 by default and 47/47 with the projected VIEW check. Another 30 pairs lack a conclusive comparison. |
| [7.1. Manual Linux checks](development.md#manual-linux-checks) | Complete | Tested the v0.4.0 Linux AMD64 and ARM64 binaries in Docker on macOS. |
| [7.2. TLA+ formatting](milestones/milestone-7.2.md) | Implemented | [Qualification and limits](../experiments/milestone-7.2/results.md) |
| [7.3. PlusCal](milestones/milestone-7.3.md) | Implemented | [Qualification](../experiments/milestone-7.3/qualification.md) found 30 agreements and five inconclusive configurations. |
| [8–10. Further workflows](#subsequent-releases) | Planned | Add the remaining Java CLI workflows. |

## Completion criteria for every milestone

Each milestone must satisfy the [module boundaries](architecture.md#module-boundaries) and [component testing requirements](architecture.md#component-tests-and-benchmarks) in addition to its own acceptance criteria.

- Check allowed dependencies in CI. Changes behind a stable contract must leave unrelated production code and its tests untouched.
- Run the same contract suite against each interchangeable implementation. Demonstrate replacement with a test double when only one implementation exists.
- Include independent tests and benchmarks for every critical component as it ships. Record the workload, timing, and allocations. Exercise the integrated CLI separately.
- Compare changes against a recorded baseline when one exists. Investigate regressions and retain the whole-process acceptance limits in TLA-006.

## First release

### 1. Establish reference results and benchmarks

The [Milestone 1 blueprint](milestones/milestone-1.md) details the five steps, test corpus, CI checks, and measurement rules.

Set up the dependency checks, shared contract tests, and package benchmark conventions. Build a repeatable comparison with TLC using the pinned models and configurations. Record expected verdicts, violated properties, and examples of valid counterexamples. Keep reference results separate from the output of the checker under test.

Record tool versions, checks, worker counts, and machine details. Measure wall time and peak resident memory for Manyan, everystate, and TLC. Keep the reference tools separate from the native CLI.

Define the [first-release acceptance suite](acceptance.md) before implementing the checker. Run it against a test double to validate the driver. Keep native verdicts and performance pending until a real executable can supply them.

Test the dependency rule with a fixture that introduces an indirect forbidden import. Verify that CI reports the full path.

**Done when** a second run reproduces the expected verdicts and the benchmark report identifies any missing or incomparable results. The suite covers the models in [TLA-006](product.md#tla-006-performance) and the correctness scenarios in TLA-010 through TLA-015 and TLA-017.

### 2. Load existing projects

The [Milestone 2 blueprint](milestones/milestone-2.md) covers project loading, source fidelity, configuration binding and independent verification.

Read TLA+ modules and configurations, resolve imports and names, and check substitutions and operator bindings. Build the parser and semantic analyzer in Go. Use SANY to check nested instances, shadowing, proof syntax, comments, and source locations during development. Check that a developer can select a configuration explicitly or use the matching file beside the root module.

Expose both commands in this milestone. `gotla validate` resolves the project without a configuration. `gotla check` also binds the selected configuration and reports `incomplete` after successful binding until exploration is available.

Benchmark parsing, resolution, and binding separately. Verify source round trips before the formatter ships.

**Done when** the original project files load without edits and invalid inputs yield diagnostics at the expected locations. Exercise TLA-001, TLA-008, and the configuration selection in TLA-018.

### 3. Check safety and measure the first working model

The [Milestone 3 blueprint](milestones/milestone-3.md) covers the safety checker and the [experiments](../experiments/milestone-3/probes.md) behind the design. The [results](../experiments/milestone-3/results.md) include the first complete comparison with Manyan on Counter.

Start with a finite model and a single worker. Support both `INIT` with `NEXT` and the basic `SPECIFICATION` form. Evaluate initial states and transitions, identify repeated states, check invariants and deadlocks, and produce replayable traces. Report the five outcomes in TLA-016.

Measure the first working model against Manyan before expanding language coverage. Profile value allocation, state comparisons, and the memory retained for search and traces. Compare compact state representations on identical checks.

Run search against scripted successors and an alternate store. Benchmark compiled evaluation, safety checks, state storage, and graph traversal independently.

**Done when** passing, failing, and deadlock examples agree with TLC and their traces replay independently. Record the first runtime and memory comparison, including any gap to TLA-006. This milestone exercises TLA-002, TLA-003, TLA-009, TLA-012, TLA-014, TLA-016, and TLA-018.

### 4. Check model output and action properties

The [Milestone 4 blueprint](milestones/milestone-4.md) defines the safety gates. The [experiments](../experiments/milestone-4/probes.md) cover transition order, output and state identity. The [results](../experiments/milestone-4/results.md) include the three completed safety workloads and the remaining performance gaps.

Expand support for finite sets, sequences, records, functions, standard modules, substitutions, and constraints. Check action properties as well as invariants. Preserve model output from `PrintT` and report distinct state counts.

**Done when** existing projects run without changes and agree with TLC on the safety checks. Verify the counter's output and state count in [TLA-010](product.md#tla-010-model-output-and-distinct-states). Confirm that TLA-011 catches the action violation even when the transition returns to a known state.

### 4.5. Reduce repeated evaluation before liveness

The [Milestone 4.5 blueprint](milestones/milestone-4.5.md) defines the optimization and comparison gates. The [experiments](../experiments/milestone-4.5/evaluator-probes.md) test when reuse is safe and where it helps.

The [filter and invariant blueprint](milestones/projection-reuse.md) describes how to reuse results across states with matching inputs.

Use the [Milestone 4 measurements](../experiments/milestone-4/results.md#development-comparisons) as the baseline. The [Paxos experiment](../experiments/milestone-4/results.md#repeated-evaluation-in-paxos) shows how much work one repeated substitution can cause. Profile the other two safety workloads independently.

1. Count expression evaluations, collection constructions and allocations. Keep the original evaluator available as a comparison in tests.
2. Add an independently testable optimization pass over the compiled program. Identify which expressions depend on constants, the current state, the successor, bound arguments or observable effects.
3. Reuse pure results only while all their dependencies remain valid. Exercise changed bindings, backtracking, primed expressions, scratch reuse, lazy errors and ordered `PrintT` events. Keep the rules independent of model names and source locations.
4. Forward stable arguments, specialize literal field reads and test direct membership on small sets. Preserve source locations, error order and recursive bindings.
5. Measure compiler memory before search. Reduce repeated growth of instructions and locations without reserving large buffers for small programs.
6. Reuse bounded, pure operator results only with already available scalar keys. Test unused arguments that would fail or print if evaluated.
7. Reduce temporary allocations in quantified expressions and set construction. Profile again and compare each completed safety workload with Manyan. See the [implementation measurements](../experiments/milestone-4.5/README.md).

**Done when** the optimized and baseline evaluators agree on verdicts, counts, traces, diagnostics and raw events across the safety suite. Show fewer repeated evaluations and lower median wall time on MCPaxosTiny with the full checks enabled. Record five alternating one-worker runs against Manyan on each completed safety workload, including peak RSS, allocation counts from separate profiles and any regressions. Keep the [four-workload release limits](product.md#tla-006-performance) in Milestone 6.

### 5. Check liveness and fairness

The [Milestone 5 blueprint](milestones/milestone-5.md) covers temporal properties, fair cycles and replay. The [experiments](../experiments/milestone-5/probes.md) explain how the checker must handle fairness in an imported specification.

Check temporal properties over reachable behaviors, including transitions back to known states and indefinite stuttering. Distinguish weak and strong fairness. Show how a failing behavior reaches a loop and which part repeats.

Use prepared graphs to test and benchmark temporal analysis without running the parser or generating states.

The [fairness reuse blueprint](milestones/fairness-reuse.md) describes when generated transitions can replace repeated action checks.

**Done when** all six service scenarios in TLA-013 agree with TLC and each failing trace satisfies TLA-015. Check the saved PlusCal translation from TLA-017 without regenerating it. Verify its three properties independently, including the violation where the initial state repeats forever.

### 6. Meet the performance limits and release on macOS

The [Milestone 6 blueprint](milestones/milestone-6.md) uses the [recalculated memory budgets](../experiments/milestone-6/probes.md#interim-memory-limit). Prioritize release verification and investigate regressions if fresh measurements miss a limit. Repeat the conformance suite after each optimization. Run all four [benchmarks](product.md#tla-006-performance) five times per tool with one worker on the same Mac.

**Done when** every model meets both [TLA-006 limits](product.md#tla-006-performance) relative to Manyan and every first-release criterion passes. Check the native binary locally and in CI without Java or Docker. Keep Intel CI checks. Publish the Apple Silicon ZIP on GitHub Releases with checksums, measured results and supported workflows.

## Subsequent releases

### 6.5. Measure and improve TLC compatibility

Use the [Milestone 6.5 blueprint](milestones/milestone-6.5.md) to compare unmodified public model configurations against pinned SANY and TLC. Measure verified agreement and reference coverage separately. Preserve the existing acceptance contracts and Milestone 6 release checks.

**Done when** each exhaustive pair has a recorded outcome and a reviewed compatibility report ranks the gaps. Fix at least one confirmed blocker with regression tests. Preserve verified matches and resolve every observed false pass.

The [INSTANCE override implementation](milestones/instance-overrides.md) corrects safety and liveness verdicts for configured exports. The [comparison](../experiments/milestone-6.5/instance-overrides.md#implementation-results) records recovered cases and remaining limits.

The [string and tuple implementation](milestones/tuple-comparisons.md) recovers the eight missed violations in [#93](https://github.com/korya/gotla/issues/93). The [results](../experiments/milestone-6.5/tuple-comparisons.md#implementation-results) cover assignment order, set construction and the remaining limits.

The [SortSeq blueprint](milestones/sort-seq.md) covers the last conclusive tuple trial. The [implementation](../experiments/milestone-6.5/tuple-comparisons.md#sortseq-results) matches all 182 conclusive trials in both execution modes.

The [checker PR checklist](compatibility.md#compare-a-checker-pr) tracks targeted TLC agreement separately from the completed survey. The [score blueprint](milestones/compatibility-score.md) describes automated comparisons and the [expanded matrix](compatibility.md#expanded-matrix). The [remaining audit findings](compatibility.md#what-the-score-measures) concern constraints, membership and rendering.

The [latest recheck](../experiments/milestone-6.5/recheck-33/refresh.md) confirmed CoffeeCan1000Beans, MCLeastCircularSubstringMedium and `bosco`. The [finite-space follow-up](milestones/finite-spaces.md) also completes CoffeeCan3000Beans and CarTalkPuzzle unchanged. Both still lack repeatable TLC verdicts.

The [remaining comparisons](../experiments/milestone-6.5/recheck-33/refresh.md#what-remains-open) need different follow-ups. Profile BPConProof at equal state counts to investigate its memory limit. For unfinished TLC checks, preserve the original trials and [record retries separately](development.md#recheck-unresolved-configurations).

The [symmetry store](milestones/packed-representatives.md) packs concrete representatives into blocks to reduce memory use. The [measurements](../experiments/milestone-6.5/symmetry/packed.md#production-results) leave compatibility counts unchanged.

The [value pool](milestones/value-entry-blocks.md) stores metadata in blocks to reduce memory spikes when retaining millions of distinct sets and functions. The [measurements](../experiments/milestone-6.5/retention/entry-blocks.md#production-results) compare equal state limits separately from exhaustive runs.

The [trace table](milestones/hybrid-blocks.md) stores parent links in batches of fixed pages to reduce peak memory during large searches. The [comparison](../experiments/milestone-6.5/retention/hybrid-blocks/README.md#production-results) covers exhaustive searches, a state limit and long counterexamples.

The [compact table](milestones/compact-tables.md) now handles block growth for retained value metadata and the temporal graph. Trace parents keep stable addresses in their own table. See the [comparison](../experiments/milestone-6.5/retention/compact-tables/production.md).

The [compact store](milestones/compact-rows.md) packs eligible composite states into one word. See the [additional model comparisons](../experiments/milestone-6.5/compact-rows/validation.md) for memory savings and regressions.

The [powerset optimization](milestones/powerset-actions.md) skips impossible subsets when a successor action starts with an independent subset guard. The [measurements](../experiments/milestone-6.5/cpu-gap/production.md) cover `bosco` and the release workloads.

The [quantified action optimizer](milestones/quantified-actions.md) skips duplicate successor lists when the guard and update use independent bindings. See the [public trials](../experiments/milestone-6.5/quantified-actions/implementation.md).

### 7. Support Linux, formatting, and PlusCal translation

1. **7.1 Manual Linux checks.** Repeat the [manual checks](development.md#manual-linux-checks) as needed. Revisit dedicated Linux CI if users request it.
2. **[7.2 Formatting](milestones/milestone-7.2.md).** Build the [structural verifier and permanent formatting harness](architecture.md#7-format-source-and-translate-pluscal) first. Then implement the document renderer, formatting rules and CLI. Verify structure and second-pass byte equality on every preview, CI check and write. Preserve comments, annotations, embedded algorithms and generated translations.
3. **[7.3 PlusCal](milestones/milestone-7.3.md).** Protect legacy markers first. Translate both PlusCal syntaxes and detect missing or stale translations. Compare the results with the [Java baseline](../experiments/milestone-7.3/README.md).

Track the [five inconclusive comparisons](../experiments/milestone-7.3/qualification.md#resource-and-reference-limits) separately when investigating checker scalability.

Test CLI flags with a substitute formatting operation. Benchmark layout from a prepared tree and verify candidates independently of file access.

**Done when** the manual Linux results are recorded and the authoring workflows satisfy TLA-005, TLA-019 and [TLA-020](product.md#tla-020-deterministic-and-safe-formatting). Verify that formatting and translation preview by default and write only on explicit request. A second formatting pass produces identical bytes. Compare the behavior of models translated by Go and Java.

### 8. Support long and repeatable runs

Add seeded simulation, trace export and replay, and checkpoint recovery. Keep simulation results distinct from exhaustive model verdicts.

**Done when** saved traces replay, seeded simulations reproduce their results, and resumed checks agree with uninterrupted checks. Exercise the corresponding workflows in [TLA-007](product.md#tla-007-command-line-workflow-coverage).

### 9. Complete the Java CLI workflow inventory

Identify the reference Java tools release and list each remaining workflow, required format, and downstream consumer. Cover interactive evaluation, SANY XML, TLA2TeX, and distributed checking. Test compatibility with existing artifacts wherever a workflow depends on them.

**Done when** each workflow has an end-to-end example and its consumer accepts the resulting artifacts under TLA-007.

### 10. Verify the full replacement

Run the complete workflow inventory on supported platforms in clean environments. Migrate representative projects by changing local and CI commands while keeping their source inputs intact. Require Windows runtime tests before promoting the experimental builds to supported releases.

**Done when** every product criterion passes and the compatibility matrix links each workflow to reproducible evidence.
