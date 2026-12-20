# Cache repeated checks on outgoing edges

Evaluate each action on a real transition before reusing a false answer. Keep both caches local to one worker and one source state.

## Approach

Many outgoing edges repeat the same guard for the same participant. The [existing predicate cache](../../internal/eval/predicates.go) can reuse pure tests whose inputs exclude the destination. A second cache can skip the entire action after a false answer that never read the destination. A wrapper around the borrowed target records every read, even through a copy. The evaluator owns both caches while the graph retains traversal order. The trade-off is extra bookkeeping on misses and little benefit on graphs with few repeated checks.

## Out of scope

Keep syntax, CLI flags, input files, search, fairness rules, graph storage, witness replay and label limits unchanged. Never infer an occurrence from [failed enabledness](fairness-guards.md). Keep VIEW and effectful programs on ordinary evaluation.

## Plan

1. Add `state.Target` in `internal/state/state.go`. Keep the borrowed view and optional pointer to a read flag private. `Present` checks for a non-nil view. `Read` sets the flag before returning the view. Copies share the flag. The caller owns its lifetime.
2. Replace `Worker.after` with that type in `internal/eval/eval.go`. Route direct reads, post-state expressions, object keys and nested ENABLED through `Read` in that file, `objects.go` and `enabled.go`. Use `Present` for dispatch, predicate eligibility and choice caching. Update `alias.go` and tests that install targets directly. Keep `Pair` and `Occurs` signatures. Delegate through shared private helpers in `frame.go` and `fairness.go` that accept the wrapped target. Save the incoming `post` mode. Restore it and clear the target and pair choices on every return, including caught faults.
3. Add `internal/eval/edges.go`. Share the predicate table setup and teardown with `Worker.Next`. Invalidate all entries on each source start, even when the source address repeats. [Defer clearing](deferred-predicate-clearing.md) until the first eligible lookup. Preserve existing dependency checks and scalar keys. With no table or empty row, bypass predicate caching. Never retain a borrowed row after ending the batch.
4. Store four 64-bit words in the worker's edge batch. Reset them for each source. Bit `k` belongs to expanded action index `k`, including its binding. For indices above 255 use ordinary occurrence evaluation with the predicate cache still available. This bounds extra storage without changing label accounting. On a miss reset the read flag and evaluate the real pair. Set a bit only on success with a false answer and no target read. A hit returns false after checking cancellation.
5. Add an optional interface to `internal/temporal/graph.go`. Use `Begin(source)`, `Check(index, action, target) (bool, error)` and `End()`. Scope it to the outgoing edge loop after source predicates and enabledness. Use a helper with deferred cleanup for every exit. Keep ordinary `Occurs` for absent batches. Preserve explicit self-loops, synthetic stutters, full-next shortcuts, target lookup and edge cancellation checks. In `cmd/gotla/main.go:135` inject the batch only for unprojected, effect-free temporal checks. Leave the progress evaluator at line 194 unchanged.
6. Register only the new evaluator and temporal tests and benchmarks in `internal/testcheck/workloads.json`. Run wrapper tests as ordinary state package tests. Update the cache table in `docs/architecture.md` and the Unreleased section in `CHANGELOG.md`. Run the checks below and record reviewed public results under `experiments/milestone-6.5/cpu-gap/`.

## Assumptions validated

**Existing cleanup is incomplete.** Cancelling a nested `Probe` inside a primed `Save` left `post` true in `pairWorker` from `internal/eval/eval_test.go:130`. The fault bypasses the normal restoration at `internal/eval/eval.go:142–145`. Restoring the incoming mode after `Predicate` returned preserved the cancellation and cleared the flag in a separate overlay. Step 2 includes that fix.

- **Confirmed by inspection.** Target data enters the interpreter at `internal/eval/frame.go:76` and the separate alias worker at `internal/eval/alias.go:18`. The reads at `eval.go:182,186`, `objects.go:60` and `enabled.go:95` all compiled through the wrapper in a temporary Go overlay.
- **Confirmed by inspection.** `internal/eval/eval.go:269` limits the existing table to successor expansion. `internal/temporal/graph.go:186–218` labels after exploration and reuses the row buffer. Resetting by source address alone would leak answers. `internal/eval/dispatch_test.go:85` already tests this lifetime during expansion.
- **Confirmed experimentally.** The [initial study](../../experiments/milestone-6.5/cpu-gap/edge-cache.md) compared both caches separately and together. The revised overlay tested the wrapper, fixed bitset and optional batch against master. All builds passed ElevatorLivenessLarge with 50,653 distinct states.

[Five trials per build](../../experiments/milestone-6.5/cpu-gap/edge-target.csv) used the same Apple Silicon Mac, one worker and Go 1.27.5 on 2026-12-19. Follow the [measurement procedure](../../experiments/milestone-6.5/cpu-gap/README.md#how-to-repeat-the-measurements) for Elevator only. Use master `92332c7`. Start with Manyan, the overlay and master, reversing each round. The table shows process medians.

| Build | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Master | 1.884 | 1.883 | 35.188 |
| Centralized reads | 1.514 | 1.518 | 35.438 |
| Manyan 0.23.0 | 0.553 | 0.556 | 37.125 |

The central executable had SHA-256 `a8bf34b5be532d0ebbdc75d008ff803f0849bb35866a102d386810ffc54d144e`. The audit executable had SHA-256 `b50eee18d88b25400103082b5f8ca87b48136df583d92204cef85ceea023340f`. Both used temporary overlays outside the repository.

For the audit, increment a counter on every occurrence hit. Temporarily clear `execution.source` and call ordinary `Occurs` with the same action, binding, source and destination. Restore the source pointer before continuing. Stop on any true result or error. Verify the completed checks, state count and counter at exit.

**The prototype saved 19.6% CPU.** An audit disabled the source predicate cache while replaying each of 2,317,278 skipped calls. Every call returned false without error.

The overlay matched master on 400 generated cases and the earlier diagnostic examples. It passed 82 local acceptance trials. The evaluator, temporal and CLI tests passed with temporary adaptations for the wrapped field. These results cover a temporary executable and do not qualify a release.

**Falsifier.** Reject any variant that changes a label, diagnostic, trace or outcome. Reject the combined design if repeated trials lose its CPU and wall benefit on Elevator Large. Neither failure appeared in the tests above. The production gates below remain open.

## Project conventions to follow

- `AGENTS.md:11,51–64` covers Go 1.27, scenario tests, formatting, vet, package checks and local acceptance in step 6.
- `internal/archtest/packages.json:96–105` permits both engines to use state. Steps 1–5 preserve the dependency direction and use function callbacks or a consumer interface for test doubles.
- `docs/architecture.md:240–245` requires complete keys and lazy evaluation. Steps 3–4 preserve both. `AGENTS.md:71–72,105` governs comparisons, private evidence and release notes in step 6.
- `internal/testcheck/check.go:34–38` excludes noncritical packages from the registry in step 6. No migration, new dependency, network port, service or background work is involved.

## Test plan

- Unit tests cover wrapper copies, nil and empty targets, nested probes, lazy arguments, object hits, predicate collisions, action indices 0, 63, 64, 255 and 256. Exercise errors, cancellation, reuse after a cancelled primed argument and two independent workers sharing a plan.
- Compare every graph label with ordinary evaluation. Reuse one source buffer across changing values and test overlapping bindings, stuttering, projected targets, full-next actions and the existing memory limit. Check cleanup on lookup errors and cancellation.
- Extend `cmd/gotla/temporal_test.go` with the linked counterexamples and a second successor that raises an error after a false first comparison. Compare JSON, stderr, status and replayable loops for weak and strong fairness, constraints, VIEW, effects and limits. Repeat the generated matrix.
- Benchmark hits, misses and setup separately. Replay skipped calls independently. Compare master, candidate and Manyan on both Elevator sizes, YoYoAllGraphs and all four release workloads. Record five single-worker CPU, wall and peak RSS samples per build and workload. Investigate reproducible regressions and require the [TLA-006 limits](../product.md#tla-006-performance) on each release workload. Keep private evidence local.

## Risks and mitigations

A future shortcut could access a destination outside the wrapper. Keep raw targets outside the internal pair interpreter and test that every destination access marks the shared flag. Do not cache errors, true results or answers across sources. Preserve ordinary evaluation as a differential oracle.

## Counterfactual

**Confirmed for planning.** Steps 1–5 preserve TLA-002, TLA-003, TLA-008, TLA-010, TLA-011, TLA-013, TLA-015 and TLA-016 through the differential tests in step 6. Step 6 measures performance under TLA-006.

## Decision

Use the fixed 32-byte bitset and ordinary occurrence evaluation above its capacity. No product or public interface change is required.
