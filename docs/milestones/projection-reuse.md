# Reuse filtered sets and invariant results

Cache a pure expression only when the worker can identify every input that affects its result.
Repeated states can differ in unrelated variables, so the checker can save work even when search discovers a new state.

## Approach summary

The optimizer describes the inputs of each eligible expression in an immutable plan.
The evaluator compares their exact values in a bounded table that belongs to one worker.
A filter can reuse its complete set, while a successor invariant can reuse a previous pass.
Search still checks every action property on every required transition, including transitions to known states.
The extra tables cost memory, so workers allocate them only for eligible sites on first use.
An uncertain dependency or an exhausted budget sends evaluation down the ordinary path.

## Out of scope

Keep the CLI, source files, configuration, search order, graph, state identity and reporting contracts unchanged.
Leave native compilation, compiler training, shared caches and new temporal shortcuts for separate work.
No new product requirement or dependency is necessary.

## Plan

1. **Establish the control.** Add small models to `cmd/gotla/invariants_test.go` before enabling reuse.
   Run the original program through `eval.New` and compare it with `eval.NewPlanned` on the same rows.
   Keep independent expected outcomes and exercise violations first.

2. **Describe dependencies once.** Extend the visitor in `internal/optimize/dependencies.go` with a separate policy for ordinary filters and invariant clauses.
   Add a bounded input description to `internal/program/paths.go` and optional plan data to `internal/program/program.go`.
   Keep the existing three-input `ObjectInputs` and its callers intact.
   The new description holds up to six distinct inputs in first-read order.
   Each input includes its kind and slot.
   Use the existing invariant mask for parent comparisons.

   Follow the domain, body, nested bindings and every lazy branch.
   Exclude only locals bound inside the expression.
   Allow a scoped argument only when analysis reaches its origin without hidden reads.
   Accept a primed saved argument only for a proven unchanged local value.
   Reject unresolved calls, recursion, effects, candidate reads, unsupported priming and unknown instructions.

   Respect the existing exclusions for invariant inheritance.
   Keep existing powerset handling separate.
   Give the extension its own finite program budget so it cannot starve existing optimizations.
   Charge every visit and bound variable, poll cancellation and discard incomplete proofs.

3. **Reuse ordinary filters.** Extend `internal/eval/objects.go` and `internal/eval/plan.go` with a separate optional table.
   Dispatch eligible sites by expression ID in `internal/eval/eval.go:133-137` before ordinary filter evaluation.
   Select pure single-binder filters with substantial predicate work.
   Models that emit output can reuse a filter when its entire dependency walk succeeds.
   Reject effects in the domain, predicate and indirect arguments, including untaken branches.
   Evaluate surrounding output operations on every demand to preserve event order and duplicates (TLA-010).
   Keep the model-wide output restriction for invariant reuse.
   Start with the existing object threshold and require at least one external input.
   Use the expression ID and ordered input values as the key.
   Keep local, source and destination inputs distinct.
   Read through the worker helpers so temporal analysis observes dependencies even on hits.

   Never force a lazy argument to construct a key.
   Bypass reuse under post evaluation, active recursion, missing bindings or uncertain scope.
   Cache only complete successful sets, including empty results.

   Use a shared helper for stable keys and exact comparison.
   A hash selects a bucket. Compare the full key and a valid entry before returning a result.
   Reject temporary locals. Use bounded promotion for temporary state inputs and filter results.

   Limit both new paths to composite programs. Fall back before accessing a missing pool.
   Extract the bounded promotion logic from `internal/eval/objects.go:92` with an explicit budget parameter.

   Charge temporary keys for both new caches and completed filter results against one new worker budget.
   Eviction never refunds charges. Preserve the separate powerset budget.
   Reject any key or result that still borrows scratch after promotion.

   Invalidate both new tables when the pool identity or revision changes.
   Check cancellation on hits and preserve the original error path on misses.

4. **Reuse successor invariants independently.** Extend `internal/optimize/invariants.go` to collect complete masks for expensive multi-input invariants.
   Preserve the split of top-level conjunctions in `internal/optimize/invariants.go:19-39`.
   Only cache a whole invariant when the clause expression equals the rule expression.
   Split clauses retain parent inheritance and their original evaluation order.
   Keep the single-input bitset and changed-pair checks first.

   Count a qualifying wide mask toward the planner's usefulness test even when no narrow site qualifies.
   Publish the complete ordered clause list, including unknown dependencies, so `internal/safety/invariants.go:16-39` installs the callback.
   Add a worker method in `internal/eval/invariants.go` for eligible whole invariants.
   In `cmd/gotla/main.go:96-128`, copy the safety checks and substitute this method only when constructing the successor callback.

   Keep initial states, pairs, constraints and temporal predicates on their original paths.
   Index eligible sites sparsely by expression ID.
   After parent inheritance fails, look up the current values of the proven inputs.
   Store only successful true answers. On a miss call the existing predicate and preserve the rule, order and diagnostic.

5. **Measure and restrict activation.** Compare each stage independently, then combine them.
   Start with these experimental ceilings and measure smaller tables before selecting defaults.

   | Resource | Initial ceiling |
   |---|---:|
   | New sites per program | 4,096 |
   | Visits per filter / invariant | 512 / 4,096 |
   | Additional visits per program | 64 times the instruction count |
   | Filter / invariant buckets per worker | 16,384 / 2,048 |
   | Temporary input / result words per tree | 96 / 512 |
   | New cumulative promotion budget per worker | 65,536 words |

   Benchmark planning, cold misses, repeated hits and workloads with no eligible sites.
   Record retained bytes as well as entries.
   Disable an optimization for shapes with repeatable losses until profiling explains the cost.
   Document final limits in `docs/architecture.md`, register tests and benchmarks in `internal/testcheck/workloads.json` and describe the user benefit in `CHANGELOG.md`.

## Assumptions validated

| Assumption and initial risk | Evidence and verdict |
|---|---|
| Repeated inputs can dominate CPU time. Risky. | Local experiments on master `2220a0b` confirmed this on two workloads. Keep private receipts outside the repository. |
| Widening all object keys is safe. Risky. | Refuted. After adapting array literals, the prototype failed `TestPowerDependencies` and `TestObjectDependencies`. They reject extra reads in `internal/optimize/choices_test.go:91` and `internal/optimize/paths_test.go:68`. |
| A general predicate lookup is harmless. Risky. | Refuted. The dense prototype panicked when `internal/eval/choices_test.go:46-50` extended the code after worker creation. Use the successor callback instead. |
| Narrower eligibility preserves the opportunity. Plausible. | A diagnostic overlay restricted the wider analysis and isolated the successor callback. Optimizer, evaluator and safety tests passed with adapted array fixtures. Both private runs preserved baseline JSON. The separate table still needs measurement. |
| Retained identities survive rollback. Risky. | Refuted by `internal/value/pool.go:96-101` and `internal/value/pool.go:385`. Follow the invalidation pattern in `internal/eval/invariant.go:16-31`. |

The design fails if matching keys yield different answers or if safe eligibility removes the CPU benefit.
The original prototype passed the full acceptance suite.
These local results need independent reproduction during implementation.

A separate filter probe changed an unrelated counter before changing a relevant variable.
The baseline and restricted prototype produced identical JSON for both invariant and action violations.
A pass, a violation on a known destination and a late evaluation error also matched.
These probes support the design on the tested paths. They cannot prove correctness for all models.

## Project conventions to follow

- `AGENTS.md:50-64` guides steps 1 through 5. Use the repository Go toolchain, package checks, fresh build and acceptance commands.
- `docs/architecture.md:152-153,201` guides steps 1 through 4. Share immutable plans and give each worker independent mutable storage.
- `docs/architecture.md:237-242` guides steps 2 through 4. Preserve existing cache contracts. The sweep found overlapping choice, powerset, temporal and invariant caches.
- `cmd/gotla/invariants_test.go:1-44` guides step 1. Use Go tests, real CLI processes and staged models. No new mocking framework is necessary.
- `AGENTS.md:68-72` guides step 5. Pin references and keep private evidence local.
- `AGENTS.md:106-114` guides step 5. Use a documentation exemption for the blueprint and update Unreleased for implementation.
- The change uses no service, port, migration, background job or external API. Existing build and dependency rules apply.

## Test plan

- **Unit tests, steps 2 through 4.** Exercise nested binders, shadowing, saved arguments, replacements through `INSTANCE`, unsupported instructions and budget boundaries.
  Verify each changed input forces a miss. Test collisions, eviction, zero values, empty sets, pool rollback, worker isolation and temporary handle reuse.
  Test scalar workers without pools, separate promotion budgets and a lone wide invariant that activates successor checks.
  Force cancellation on hits and misses. Confirm every rejected site follows the ordinary path.
- **Integration tests, steps 1 through 4.** Generate small finite domains and enumerate all source, destination and binding combinations.
  Compare optimized results with the original evaluator, including errors and ordered output.
  Add test-only hit counters and recompute every hit with independent scratch storage.
  Require actual hits and misses. Check destination reads during temporal labeling and reject effects even in untaken branches.
- **End-to-end tests, steps 1 and 5.** Check a passing model and a late failure after repeated hits.
  Change only the last key, then only the bound argument, then only the destination.
  Cover a failing edge to a known state, a constrained successor, a lazy division error, ordered output and an interrupted search.
  Include symmetry, VIEW and a fair loop. Compare verdict, exit status, completed and pending checks, location, trace and loop as applicable.
- **Manual verification, step 5.** Run `AGENTS.md:55-64` and the full acceptance suite from `docs/acceptance.md`.
  Use `docs/acceptance.md:60-69` for the full measurements. Record the Go revisions. Pin reference versions from `testdata/tools.json`.
  Rotate five rounds on the same Mac with one worker across all four required configurations.
  Repeat the frozen compatibility comparison against the same TLC capture.

  Compare master, each variant and Manyan with identical inputs, checks and worker count.
  Record CPU, elapsed time and peak RSS separately. Apply both TLA-006 limits per required workload.
  Repeat suspicious differences in rotating order under lower load. Investigate any stable slowdown or memory increase before enabling that path.

## Risks and mitigations

A missing dependency can turn a violation into a false pass.
Stop on any mismatch, retain the failing model and disable the affected path.
Keep eligibility independent of model names, variable names and instruction addresses.
Recheck models with little reuse because larger tables and extra analysis can slow them down.
Keep each optimization independently removable without changing accepted inputs or output.

## Counterfactual

**Confirmed for planning.** Steps 1 through 4 preserve existing inputs, verdicts, diagnostics and output under TLA-001, TLA-002 and TLA-008 through TLA-011.
Steps 3 through 5 test cancellation, deadlocks, fairness, traces and CLI outcomes under TLA-003 and TLA-012 through TLA-016.
Steps 2 through 4 provide reusable dependency analysis and worker storage.
Step 5 requires lower median CPU on both target workloads and checks TLA-006 separately.
A reproducible regression blocks the affected optimization.

## Open questions

No product or architecture decision remains open.
Approval authorizes the staged implementation and its regression checks.
