# Skip impossible subsets in successor actions

Check fewer choices in actions like `bosco` while preserving every observable result. The [experiment](../../experiments/milestone-6.5/cpu-gap/README.md) shows why restricting the domain can help.

## Approach

The optimizer recognizes a bounded choice followed immediately by a subset guard. The evaluator runs the original guard on the empty set and then on each singleton in order. Each successful choice runs its continuation before the next test. For larger choices, it enumerates only combinations of the elements that passed. Testing small choices first preserves the first error, printed values and early stops.

## Out of scope

Leave parsing, configuration, state identity, temporal labeling and CLI flags unchanged. Keep the existing powerset size limit and add no cross-state cache.

## Plan

1. Record eligible `Each` instructions in `internal/program/program.go`. In `internal/optimize/actions.go` require one simple binder over `SUBSET U` and an immediate guard `r ⊆ A` on that binder. Accept current sets, fixed operands and unions only after bounded dependency analysis excludes effects, successor reads and dependence on `r`. Check the entire union, including inline set images such as those in `bosco`.
2. Dispatch ordinary successor calls in `internal/eval/eval.go`. Preserve validation of `U` before pruning. Run each successful continuation with its own choice boundary and restore assignments before the next choice. Extend the ordered generator in `internal/eval/sets.go` to start at size two and stop immediately on a callback error. Keep the ordinary interpreter for initialization, enabledness, post-state evaluation and uncertain plans.
3. Compare both workers through `cmd/gotla/finite_test.go`. Exercise limits, violations, output and input errors. Verify identical JSON and exit status.
4. Register independent tests and benchmarks in `internal/testcheck/workloads.json`. Run package checks, acceptance and whole-process comparisons. Update `docs/acceptance.md` and index this guide in `AGENTS.md`. Document results in `experiments/milestone-6.5/cpu-gap/` and user impact in `CHANGELOG.md`.

## Assumptions validated

- **Confirmed.** The compiler emits a bounded action at `internal/compile/bindings.go:491`. The optimizer already checks free input slots in `internal/optimize/dependencies.go:200`.
- **Refuted.** Testing all elements before the empty choice can change the result. Start at `x = 0` and choose `r` from `SUBSET {1,2,3}`. Test `r ⊆ (x ∪ x)`, then `PrintT(r)`, then `x' = x+1`. With `--max-states 1` the prototype failed before printing `{}`. The interpreter printed it and stopped at one state. The revised algorithm follows the interpreter's demand order.
- **Confirmed.** For a stable set, a subset passes exactly when every singleton passes. Comparing ordered combinations for every allowed set on bases of sizes zero through ten gave 2,047 matches. The generator orders subsets by size and then lexicographically at `internal/eval/sets.go:275`.
- **Falsifier.** Any changed result or lost speedup rules out shipping this path. The exploratory run preserved 29,223,200 generated candidates on `bosco`. See the [production measurements](../../experiments/milestone-6.5/cpu-gap/production.md) for the revised approach.

## Project conventions to follow

- `docs/architecture.md:201` separates optimization from execution. Steps 1 and 2 share only immutable plan data.
- `AGENTS.md:11` and `AGENTS.md:51–61` define the Go toolchain, scenario tests, package checks and acceptance commands for steps 3 and 4.
- `AGENTS.md:105` requires a changelog entry for the performance change in step 4. No service, port, migration or external dependency changes.

## Test plan

- Unit tests compare ordered choices across allowed sets. Reject tuple binders, dependent or effectful guards and unrelated control flow. Test cancellation, a callback error on the first pair and worker reuse.
- CLI tests compare an ordinary execution and two planned executions. Assert that the planner selects a union with inline set images. Cover nested choices, a later branch, early limits, a lazy error, output order, an action violation on a known state and the original size limit.
- Measure CPU, elapsed time and peak RSS with one worker. Check the original `bosco` configuration against master and Manyan. Verify the four release workloads separately.

## Risks and mitigations

Reject uncertain dependencies even when that leaves useful work on the ordinary path. Check the empty set explicitly because a plain operand can fail even there. Preserve the original membership operation on singletons because a union can defer an error. Keep the accepted elements local to the current binding.

## Counterfactual

**Confirmed.** Steps 1 through 3 protect TLA-002, TLA-003, TLA-010, TLA-011, TLA-014 and TLA-016. Step 4 checks the speedup and the [TLA-006 limits](../product.md#tla-006-performance).

## Open questions

None. The change uses the existing execution plan and preserves the CLI contract.
