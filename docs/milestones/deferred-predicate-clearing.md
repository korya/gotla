# Clear the predicate cache on first use

Defer clearing the worker’s predicate cache until a source needs its first eligible lookup. The [architecture guide](../architecture.md) records the approved lifetime rule. The [serial comparison](../../experiments/milestone-6.5/deferred-predicate-clearing/production.md) shows the effect on CPU time, elapsed time and peak memory.

## Approach summary

The baseline evaluator clears every entry when a worker starts a source with a predicate cache. Many sources never read the table. Each successful source start will invalidate every answer immediately, even when the worker reuses the same address. The first eligible lookup will clear the table before reading any answer. Later lookups can reuse successful results until the source ends.

This adds one flag per worker and a branch on eligible lookups. It preserves the existing cache lifetime, predicate keys, edge traversal and CLI behavior.

## Out of scope

Keep the state index, variable binding, predicate eligibility and table size unchanged. Leave the separate bitset for false action occurrences on its current schedule. No new flags, dependencies or product requirements.

## Plan

1. Extend `TestSourcePredicateCache` in `internal/eval/dispatch_test.go:85` and `TestEdgeBatch` in `internal/eval/edges_test.go:13`. Exercise the source sequence below before changing production code. Confirm the eager implementation fails only the timing assertion.
2. Add `pendingClear bool` beside `active` in the worker’s `execution` in `internal/eval/plan.go:27`. In `internal/eval/predicates.go:50`, replace the eager clear with an unconditional assignment of true after the existing guards. Keep setting the source pointer. Keep `endSource` responsible for releasing it, including on error.
3. In `internal/eval/predicates.go:35`, check the flag after both scalar guards and before accessing the table. If set, clear all entries and reset the flag before evaluating any predicate. Preserve cancellation polling on hits and store only successful evaluations. Leave the flag alone on bypasses.
4. Extend `BenchmarkEdgeBatch` in `internal/eval/edges_test.go:116` with one eligible check per fresh batch. Register the case and correct the setup description in `internal/testcheck/workloads.json:130`. Use index 256 to bypass the occurrence bitset. Run `BenchmarkSourcePredicate` at `internal/eval/dispatch_test.go:70` for repeated reads. Run the integration, CLI and performance checks below.
5. Update the source predicate row in `docs/architecture.md:240` to distinguish immediate invalidation from deferred clearing. Record measured user impact under Unreleased in `CHANGELOG.md` and reviewed public results in `experiments/`. Keep the baseline if the validation gates fail.

## Assumptions validated

**The evaluator has a single access point.** Verified at `internal/eval/dispatch.go:85` and `internal/eval/predicates.go:16–45`. The table holds a slot, two scalar words and a Boolean. Skipped clears retain no borrowed object pointers. The worker allocates the table only for planned tests at `internal/eval/plan.go:47`.

**Both callers share one lifetime rule.** Verified at `internal/eval/eval.go:268`, `internal/eval/edges.go:20–30` and `internal/temporal/graph.go:263–266`. Nested evaluators share execution state at `internal/eval/enabled.go:112` and `internal/eval/composition.go:20`. The existing eligibility checks still govern their access. Commit `f538c11` introduced the separate occurrence cache. The sweep found no other production reader of the answer table.

**A stale answer would disprove the design.** A [temporary test](../../experiments/milestone-6.5/deferred-predicate-clearing/README.md) on `ac19465` reused one row across three expansions. It cached true, skipped one expansion’s lookups, changed the row, then evaluated without a target before requesting the same key.

| Build | Probe result |
| --- | --- |
| Master | Cleared before the eligible read |
| Deferred clearing | Preserved the old entry through the bypass and returned false on the eligible read |
| Clear removed entirely | Returned stale true |

**Unused clears cost CPU on representative models.** The [matched trials](../../experiments/milestone-6.5/deferred-predicate-clearing/trials.csv) compare master at `ac19465` with a temporary overlay that only defers clearing. These exploratory runs overlapped other jobs. They support a trial, with no guarantee of a release speedup.

| Workload | Matched trials | CPU change |
| --- | ---: | ---: |
| DijkstraMutex | 3 | −2.14% |
| LeastCircularSubstring Medium | 5 | −6.19% |
| ElevatorLivenessLarge | 5 | −1.14% |
| YoYoAllGraphs | 5 | −1.97% |
| bosco | 1 | −0.58% |

On 2026-12-19, each process used one worker on an M4 Max with Go 1.27.5 and `GOMEMLIMIT=2GiB`. The CSV pairs `base` and `lazy` by model and run. Each percentage compares median user plus system CPU against the matching baseline median. The short models use the second sweep. Dijkstra uses rounds three through five. The single bosco pair gives only a preliminary estimate.

## Project conventions to follow

- **`AGENTS.md:26–33`, `internal/eval/plan.go:9`**. Steps 2 and 3 keep mutable state local to each worker. Shared plans and caller interfaces stay unchanged.
- **`go.mod:3`, `AGENTS.md:52–64`**. Step 4 uses Go 1.27, existing package checks, formatting, vet, native build and acceptance commands.
- **`internal/eval/dispatch_test.go:63`, `docs/development.md:33–34`**. Steps 1 and 4 use real workers, Go tests and repeated benchmarks with allocation counts.
- **`AGENTS.md:68–72,106–109`**. Steps 4 and 5 preserve reference expectations and separate public measurements from private evidence.
- **`docs/README.md:12,29–31`**. This guide has an entry in the agent index. Step 5 keeps measurements under experiments.
- Migrations, ports, URLs and asynchronous work do not apply to this synchronous evaluator change.

## Test plan

- **Unit, steps 1–3.** Reuse one buffer across an eligible source, an unused source and a changed source. Check that a bypass leaves the old entry untouched. Require the first eligible read to replace it. Seed an unrelated slot after that read and confirm a second eligible lookup preserves it. Repeat across temporal batches using an action index outside the bitset. Retain coverage for collisions, cancellation, errors and independent workers.
- **Integration, step 4.** Extend `TestTemporalEdgeLabels` at `cmd/gotla/temporal_test.go:698` with a second guard. Replace `x # i` in that case with `(x + 1 + 1 + 1) # (i + 3)`. Require a nonzero `TestSlot` on the source comparison before checking planned and ordinary labels. The original guard falls below the optimizer minimum at `internal/optimize/dependencies.go:185`. The longer guard caught a stale answer in the broken control. Exercise borrowed rows at line 502, nested enabledness and cleanup after faults. Check that a failed first evaluation leaves no reusable answer.
- **End to end, step 4.** Run the CLI scenarios at `cmd/gotla/temporal_test.go:24,642` and the acceptance suite. Preserve verdicts, exit codes, completed checks, traces, loop positions and diagnostics. Reuse existing scenarios because cache timing has no visible contract.
- **Manual performance check, step 4.** Run master, the cache-only candidate and pinned Manyan serially on the same Mac. Rotate order across five rounds with one worker and identical inputs and checks. Report median CPU, wall time and peak RSS for each workload above. Check allocations and compare per-round results against master.

## Risks and mitigations

**A missed invalidation can silently change fairness verdicts.** Reject any result mismatch or stale read. Keep the flag inside the shared execution object and the reset before recursive evaluation.

**Busy caches may pay for a branch without saving a clear.** Require lower median CPU on DijkstraMutex and LeastCircularSubstring with wins in most paired rounds. Investigate repeatable regressions elsewhere or new allocations before proceeding. Revert steps 2 and 3 together if the gains disappear. Remove timing-specific assertions if retaining eager clearing.

The change adds no external input, unbounded storage or background work.

## Counterfactual

**Confirmed.** Steps 1–3 enforce one clear at most per source and zero for unused sources. Step 4 checks the following criteria from `docs/product.md`.

| Criteria | Evidence required |
| --- | --- |
| TLA-002, TLA-010 through TLA-015 | Identical verdicts, state counts, safety and fairness checks, deadlocks and traces |
| TLA-003, TLA-009, TLA-016 | Preserved incomplete runs, errors and CLI outcomes |
| TLA-006 | Whole-process comparisons for diagnostics. The release suite and thresholds remain separate. |

Step 5 records the result and the approved architecture rule.

## Decision

Approved on 2026-12-19. Invalidate on every source start and clear on first eligible use.
