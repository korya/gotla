# Milestone 4.5. Reduce repeated evaluation before liveness

Reuse equivalent function values during a single predicate check. Also test small explicit sets directly when the caller only needs membership. A [temporary prototype](../../experiments/milestone-4.5/evaluator-probes.md) cut median Paxos time from 1,426 to 338 ms, with the same result.

## Approach summary

The compiler can emit the same function at several instruction positions. An independent pass will identify equivalent computations and describe them in an immutable plan. The worker will compute a value on first use and forget it when the predicate returns. Keeping predecessor and successor reads distinct is essential to detecting a violation.

Each worker pays for its own slots, and the pass adds preparation time. The external profiles favor a separate shortcut for membership that still evaluates every element in order. The existing interpreter remains the control for both changes.

## Expanded scope after profiling

The first prototype still spent over a third of private expression visits on argument handling. Peak memory exceeded the private budgets before search began. The expanded implementation keeps the original safety gates and adds the following work.

| Order | Change | Rejection test |
| --- | --- | --- |
| 1 | Forward stable argument references and skip unused scope resets. | Recursive calls, primed formals and changed bindings must still see their own values. |
| 2 | Specialize literal fields on bound values. | Change the mapping shape, move a key and remove it. Require the original error location. |
| 3 | Grow both compiler arrays together once a model expands. | Compare small and large programs. Validate instruction and location alignment across growth boundaries. |
| 4 | Cache successful pure operator calls independently of function reuse. | Reject external reads and effects. Never evaluate an argument just to form a key. Test saturation and scratch reuse. |
| 5 | Use local buffers for small collection results. | Spill beyond the buffer. Check order, duplicates, errors and output. |
| 6 | Collect fresh profiles and compare the combined build with the baseline, a membership control and Manyan. | Report partial gains and regressions separately. Keep release limits unchanged. |

The membership control disables only direct set membership. This keeps the other optimizations identical on both sides. The [results](../../experiments/milestone-4.5/evaluator-results.md) record the implementation decisions. All source line references in the original plan refer to `e7dc436`.

## Out of scope

- Keep the CLI, input files, output protocol and public behavior unchanged. Leave parsing, formatting, state identity, search order and storage alone.
- Defer cross-state caches, arbitrary lazy functions, code generation, parallelism and general algebraic rewrites. Deferring a function element can hide an error or a print.
- Milestone 5 adds temporal behavior. Milestone 6 still requires both [release limits](../product.md#tla-006-performance) on all four workloads.

## Plan

### 1. Freeze the comparison

Build `e7dc436` as the process baseline. Retain `eval.New(code)` as the reference path in the new tree. In `cmd/gotla/finite_test.go` run prepared cases through both workers. Reuse the compiled model helper from `cmd/gotla/counter_test.go:27–43`. Keep independent expected answers so a shared bug fails both paths.

Extend the prepared comparison beyond successful runs and violations. The helper in `cmd/gotla/finite_test.go:59–70` currently excludes faults and requests with flags. Run each execution path through `check.Operations.Run` with the same prepared program and limits. Inject the model and program via its binding and lowering callbacks. This exercises the real diagnostic conversion in `internal/app/check/check.go:40–51`, including pending names and prior events.

Record demand counts, actual constructions, evaluation counts and allocation profiles separately from timing. Use isolated test instrumentation or a temporary diagnostic build as in [the experiments](../../experiments/milestone-4.5/evaluator-probes.md#method). Run one control with counters disabled. Keep measurements out of the CLI result.

### 2. Analyze the compiled program

Add `internal/optimize` as a critical package. Its proposed `Analyze(ctx, code)` returns an execution plan and an error. Define the plan in `internal/program/program.go` alongside the instruction formats. Pair it with the original program so callers cannot apply slot assignments to a different instruction stream. Preserve instruction IDs, operand order, source locations and the original code.

```mermaid
flowchart LR
    C["compile.Lower"] --> P["Immutable program"]
    P --> B["eval.New · control"]
    P --> O["optimize.Analyze"]
    O --> M["Program and optional slot assignments"]
    M --> W["eval.NewPlanned · worker-owned slots"]
    B --> T["Same safety checks and search"]
    W --> T
```

Analyze each `Function` candidate from its own root. Include sites inside loops even if only one instruction references the function. Keep a separate eligibility decision for direct set membership.

| Operand | Decision |
| --- | --- |
| Literal or previously validated `Fixed` | Include the tagged word or the fixed slot identity. Keep the existing first-demand evaluation. |
| `Current` or `After` | Encode the instruction kind and state slot. The two directions must differ. |
| Locals introduced inside the function | Visit each domain before adding that group's bindings. Encode the group size and tuple flag. Number slots in binding order and restore the outer environment on exit. |
| Free local, formal argument, `Save`, `Scope`, recursive frame or `EXCEPT` update | Decline reuse. A different binding can change the answer within one predicate. |
| `Candidate`, `Print`, any effectful descendant or unknown opcode | Decline reuse. Never speculate about a partially assigned row or skip an effect. |

Start with the operations exercised by the probe. Support `Function`, `Filter` and `Image` with ordered domains and body. Support ordered `And`, `Or`, `Tuple` and `Set` operands. Support binary `Equal`, `Apply`, `Range`, `Add` and `Less`. Treat all other forms conservatively.

Check both the effect flags and the reachable operands. Treat `Fixed` as a trusted constant only under the existing compiler contract in `internal/compile/expr.go:69–101`.

Group candidates by exact structural equality. Include operand boundaries and lengths. A hash can narrow the lookup, but a collision must never establish equality. Share a slot across equivalent sites while evaluating misses at the original site. This preserves the location of a demanded error. Use no source names, coordinates or fixture identities as keys.

Bound the work per candidate and across the program. Start with the probe's limit of 256 instruction visits per candidate and a total budget proportional to program size. Count operand and binding visits too.

Decline further optimization on exhaustion and keep the interpreter available. Propagate cancellation. Drop temporary keys after grouping and omit unused metadata.

### 3. Limit reuse to one predicate

Wire the pass in `cmd/gotla/main.go:42–64` before checking assumptions. Keep the application and search interfaces unchanged. Add `eval.NewPlanned` alongside `eval.New`. Share worker initialization and the original function constructor across both paths.

In `internal/eval/frame.go:49–61` open an empty cache for each `Predicate` call. `Pair` supplies the successor for the same lifetime. Enable reuse only inside this scope. An outer generation call can invoke a predicate synchronously. Restore the disabled state before generation resumes.

In `internal/eval/functions.go:70–129` check a slot only for an eligible function. Bypass it when `w.post` changes the meaning of `Current`. Cache a successful demanded value only. Never cache failures or precompute an unused branch. Preserve cancellation checks on hits.

Invalidate borrowed handles on every return, including faults and cancellation, before resetting scratch storage. Keep mutable slots on the worker. Never promote a value just to cache it. Test successive successful predicates on one worker and separate workers sharing one plan. Measure clearing costs against the number of slots actually used.

Discard the worker when evaluation returns an error or cancellation, as the current search does. Faults can bypass normal cleanup of primed arguments and recursive frames in `internal/eval/eval.go:96–107` and `internal/eval/frame.go:91–114`. Verify that cache references are cleared even on those exits. Retry with a fresh worker sharing the same immutable plan.

### 4. Avoid constructing small sets for membership

In `internal/eval/sets.go:49–99` use the direct path only when the right operand is an explicit `Set` within the selected size bound. Evaluate the left operand once. Evaluate each element once in source order and use `Pool.Equal`. Remember any match and continue through the last element. A later element can print or fail.

Keep the existing constructor for sets passed around as values. Retain the existing handling of ranges, powersets and function spaces. Start with eight elements, benchmark the boundary and keep this change independently reversible. Drop it if the full workloads fail to reproduce a benefit or any observable result changes.

### 5. Protect the boundaries and compare full runs

Update `internal/archtest/packages.json` and `internal/archtest/imports_test.go`. Allow the optimizer to reach the program and its existing dependencies. Only the composition root needs the new package. Test that neither evaluator nor optimizer imports the other. Prohibit the optimizer from reaching the parser, CLI, store, search or conformance harness.

Register isolated tests and benchmarks in `internal/testcheck/workloads.json`. Cover analysis, eligible hits, misses, rejected expressions, slot reset and direct membership. Run the safety and front-end comparisons below before interpreting performance.

Use the existing development comparison pattern from `experiments/milestone-4/results.md:52–65`. Keep the shipped Counter probe and release commands unchanged. Reuse `session.one`, `analyze` and `compare.Summarize` in a local driver. Document the setup and exact commands for reproducing the development series in [the evaluator results](../../experiments/milestone-4.5/evaluator-results.md) during implementation.

Give each native build a separate session, run record, binary digest and capture directory. Each session registers one executable as `gotla`. Interleave launches across sessions and keep rounds unique within each series. This preserves the identity checks in `cmd/reference/main.go:320–333,373–382` and `internal/conformance/compare/compare.go:65–79`.

Run three comparisons on each complete safety workload. Use five alternating pairs per comparison, uninstrumented binaries, one worker, identical checks and fresh processes on the same Mac.

| Pair | Decision |
| --- | --- |
| Candidate without direct membership vs. complete candidate | Isolate membership. Keep it if a full external model improves reproducibly without a repeatable slowdown on the others. Otherwise ship reuse alone. |
| Merged baseline vs. selected candidate | Verify reduced Paxos time and inspect regressions on both external models. |
| Selected candidate vs. pinned Manyan | Record the remaining time and memory gaps for all three models. |

Verify identities, expected verdicts, completed checks, outputs and state counts before computing separate wall and peak RSS medians. Missing or invalid samples leave a gap. Keep external captures local.

The full Paxos check must execute fewer expressions and construct fewer functions than the baseline. It must also finish faster by median wall time. Record costs for the other workloads, including regressions, and investigate them before merging. Recheck scalar Counter for startup and per-transition costs. Update the architecture and development guides with the final boundaries and measured trade-offs.

## Assumptions validated

| Assumption at the start | Evidence and verdict |
| --- | --- |
| Risky. General keys recover the model-specific gain | **Confirmed on Paxos.** [Grouping by structure](../../experiments/milestone-4.5/evaluator-probes.md#can-compiled-expressions-identify-the-same-work) reduced constructions from 662,359 to 50,898. Per-instruction reuse alone left 181,285. |
| Risky. One value per source definition is safe | **Refuted.** A [negative control](../../experiments/milestone-4.5/evaluator-probes.md#does-reuse-change-the-answer) turned a violation into a pass. The design distinguishes state direction and excludes dynamic bindings. |
| Risky. Borrowed results survive one predicate | **Confirmed for the proposed scope.** `internal/eval/frame.go:49–61` resets scratch on exit. `internal/eval/eval.go:96–156,236–243` explains the post-state bypass and separate generator lifetime. |
| Plausible. All three workloads benefit from function reuse | **Refuted in the sampled runs.** The [external profiles](../../experiments/milestone-4.5/evaluator-probes.md#what-helps-the-other-workloads) had zero hits. Direct membership helped both samples. Full-run repeatability remains a gate for that change. |

The approach would fail if the speedup required model-specific information, skipped checks or changed observable results. The [combined probe](../../experiments/milestone-4.5/evaluator-probes.md#does-the-gain-survive-a-fresh-process) passed that test on the cases examined. It still needs the implementation gates below.

The sweep found the evaluator and reference work in `647b96a` and `24c849a`. The existing `Fixed` and `Save` caches have different lifetimes. Reuse them unchanged. `cmd/gotla/main.go:43` and `cmd/gotla/counter_test.go:75` construct workers directly. `internal/safety/safety.go:25–73` calls predicates through supplied functions. The current CLI fixtures check behavior but lack a comparison between optimization modes.

## Project conventions to follow

- **`go.mod:1–3` and `docs/development.md:3–14`.** Steps 1–5 use Go 1.27, `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci`. Keep the native CLI dependency-free.
- **`docs/architecture.md:21–51,171–201`.** Steps 2–4 inject operations from the composition root. Keep prepared instructions, effect order and cancellation across both execution modes.
- **`docs/architecture.md:205–217,396–411` and `docs/development.md:16–37`.** Steps 2–5 preserve exact equality and borrowed values. Use package-local tests with prepared inputs and doubles. Register critical workloads and run five benchmark samples with allocation reports.
- **`docs/acceptance.md:3–41` and `docs/development.md:39–67,89–98,140–162`.** Steps 1 and 5 use the existing candidate commands, tool pins and external evidence rules. `cmd/reference/main.go:105–108` reserves the shipped probe for Counter.
- **`docs/architecture.md:392`.** All steps run in the existing local processes. No database, migration, new URL, port or background service applies.

## Test plan

| Layer | Required evidence |
| --- | --- |
| Unit | Build program fragments directly. Rename locals, swap nested references, change a domain, vary tuple destructuring and compare current with successor reads. Test forced collisions if hashing, rejected opcodes, oversized candidates and cancellation. |
| Evaluator | Count constructions under both modes. Change a free binding and a primed formal, reset scratch, backtrack after a false guard and cancel during evaluation. Exercise empty sets, duplicates, nested keys, early matches followed by output or errors, and sizes around the cutoff. |
| Integration | Add the [false-pass example](../../experiments/milestone-4.5/evaluator-probes.md#does-reuse-change-the-answer) and its passing unchanged variant. Check two equivalent failing expressions at distinct locations. Compare exact event order, lazy errors and repeated prepared runs in `cmd/gotla/finite_test.go`. |
| End to end | Run `TestSafetyCLI`, `TestFiniteCLI` and both binaries through the candidate suites. Compare exit, stdout, stderr, file contents, unchanged inputs, traces, counts and pending names. Normalize only the random filename digits for the write failure. Keep independent replay and compare raw events before normalization. |
| Manual | Trace the failing edge from zero to one. Inspect all three workload identities, sample counts, process arguments and memory peaks. Confirm the public report contains no external model details. |

| Gate | Required outcome |
| --- | --- |
| Focused safety and existing CLI scenarios | All 58 safety trials and all 33 existing finite CLI scenarios pass, plus new regressions |
| Front end | Zero gaps across 68 local, 78 public and 88 full trials |
| Unfiltered release | Preserve 58/82 local, 60/86 public and 64/90 full with exactly the [known deferrals](milestone-4.md#completion-gates) |
| Performance | Full Paxos passes on 3,921 states with fewer evaluations, fewer constructions and lower median time. Publish all three comparisons and separate allocation profiles. |

## Risks and mitigations

- A wrong cache hit can silently prove a false property. Default to the original execution path for any uncertain dependency. Require the negative controls to fail when the safeguards are removed.
- A plan can cost more than it saves on small models. Measure preparation, misses and retained slot memory independently. Avoid work for scalar programs.
- An early membership match can hide later effects. Exercise both prints and failing operands. Compare ordered events even on limited runs.
- A timed signal can stop different builds after different numbers of events. Cancel from the same event callback in both evaluator tests, following `internal/eval/eval_test.go:167–176`. Compare the complete prefix and pending names. Keep the nonprinting SIGINT case in `cmd/reference/accept.go:91–108` for process delivery.
- A noisy sample can suggest a gain. Separate instrumentation from elapsed measurements. Repeat inconsistent pairs on an idle Mac and retain the original evidence.

## Counterfactual

**Confirmed for this milestone.** Each criterion has a falsifiable check. The [product requirements](../product.md#acceptance-criteria) continue to govern release.

| Criterion | What would fail |
| --- | --- |
| Identical inputs and behavior, TLA-001, 002, 008, 011, 012, 014, 017 safety subset and 018 | Steps 1, 3 and 5 catch changed verdicts, missed edges, modified files, lost locations and invalid traces. |
| Limits, output and exits, TLA-003, 009, 010 and 016 | Steps 1, 3–5 catch hidden errors, lost events, incorrect counts or premature success on deferred checks. |
| Native use and modularity, TLA-004 and the architecture contract | Steps 2–5 catch forbidden imports and missing benchmarks. Restricted PATH checks ordinary lookups. Verify on a clean Mac at release as required by `docs/acceptance.md:53`. |
| Reduced work and TLA-006 preparation | Steps 1, 4 and 5 reject a speedup from omitted checks or missing samples. Milestone 6 still requires both limits on every model. |

## Decision

Include both optimizations in the comparison. Retain direct membership only if the full measurements support it. The expanded work preserves the public contract and requires no migration.
