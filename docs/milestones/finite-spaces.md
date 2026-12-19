# Check large filtered record and function sets

**Approved and implemented.** See the [results](../../experiments/milestone-6.5/finite-spaces/results.md). Run both large CoffeeCan configurations and CarTalkPuzzle Model_3 unchanged. Stream initial records, test a supplied value directly and prune function prefixes that cannot satisfy a proven constraint.

The [follow-up comparison](../../experiments/milestone-6.5/recheck-33/refresh.md#repeatable-comparisons) confirmed CoffeeCan1000Beans twice in TLC at 501,500 states. [CoffeeCan3000Beans and CarTalkPuzzle](../../experiments/milestone-6.5/recheck-33/refresh.md#ten-gotla-passes-without-a-tlc-verdict) passed twice in gotla. TLC exhausted its heap while checking liveness on CoffeeCan3000Beans. It timed out before initialization on CarTalkPuzzle.

## Approach summary

The consumer determines how much of a finite set must exist in memory. CoffeeCan needs one initial state at a time. A Boolean membership expression already supplies the candidate. CarTalkPuzzle needs a concrete set for a second filter and prints the result without exploring any states.

The compiler will describe a small set of proven filters in the existing program representation. Both evaluator modes will use that description and preserve the original instructions for fallback. The cost is a deliberately narrow recognizer with its own correctness tests. Search, temporal analysis, the CLI and the public result format stay unchanged.

```mermaid
flowchart LR
    F["Resolved filter"] --> P{"Can we prove the domain and predicate safe?"}
    P -->|No| E["Existing evaluator and limits"]
    P -->|Yes| C{"Consumer"}
    C -->|Initial assignment| I["Stream records through Each and Bind"]
    C -->|Membership| M["Check the supplied value and predicate"]
    C -->|Function set| G["Prune prefixes and collect accepted mappings"]
    I --> S["Existing admission, limits and temporal graph"]
    G --> A["Existing outer filter and model output"]
```

## Out of scope

- General constraint solving, arbitrary recursive sums, infinite enumeration and native code generation.
- Changes to state identity, traversal order, fairness, output limits or the global collection limit.
- Streaming through arbitrary quantifiers, nested actions, composition or a public lazy value type. An initializer `x = v /\ x \in Filter` and a next-state assignment `x' = v /\ x' \in Filter` still enumerate through `Each`. Unprimed membership in a next-state guard is a Boolean expression (`internal/compile/lower.go:291–334`).
- New compatibility credit without repeatable TLC evidence. Track the [original 33 open comparisons](../../experiments/milestone-6.5/reassessment/README.md) separately from implementation progress.

## Plan

### 1. Establish the control cases

Add reduced models to `cmd/gotla/finite_test.go` and independent expectations from the [feasibility checks](../../experiments/milestone-6.5/finite-spaces/README.md). Reproduce each current stop before changing evaluation. Compare ordinary and planned workers with the same inputs.

| Unchanged target | Required outcome |
| --- | --- |
| CoffeeCan1000Beans | Exhaustive pass, 501,500 states and all six checks complete |
| CoffeeCan3000Beans | Exhaustive pass, 4,504,500 states and all six checks complete |
| CarTalkPuzzle Toolbox Model_3 | Exhaustive pass, zero states and exactly one `PrintT` event equal to `<<"$!@$!@$!@$!@$!", {<<1, 3, 9, 27, 81>>}>>` |

Every pass requires exit 0, unchanged files and no pending checks. Record current CPU, elapsed time, peak RSS and exit status. An unsupported exit cannot serve as a speed baseline for a pass.

### 2. Recognize safe filters once

Add an optional immutable description keyed by filter instruction ID to `internal/program/program.go`. In `internal/compile/bindings.go`, capture the binding before restoring scope. Put the matcher in `internal/compile/finite.go`. Follow the structural recognition pattern in `internal/compile/path.go:10`. Keep the original expression, location, bound slot, domain and predicate IDs.

Accept a single scalar binder over closed, finite integer ranges. Inspect already lowered instructions and the existing binding identities. A bounded read-only walk can follow direct aliases and closed definitions. Treat the verified `Recur` in step 5 as a terminal reference to its own frame. On any other cycle, an unknown wrapper or a traversal limit, return no description. Never spend the shared lowering budget on speculative calls to `resolve` (`internal/compile/bindings.go:99–106`).

Record the underlying domain and range IDs through chains of pure `Fixed` wrappers. Keep the wrapper IDs for cache checks. A streaming visit must never mark the complete set as cached. Reuse any complete cached set through the ordinary path.

Initially recognize only these total predicates. Each slice adds its own recognition and negative tests.

| Shape | Required proof |
| --- | --- |
| Two record fields with a sum in an interval | The record space has exactly two distinct keys. The sum reads both keys once. Both ranges are bounded and endpoint arithmetic fits gotla integers. |
| Function entry equal to an integer | The key range has at most 256 elements, the index belongs to it and the selected value is an integer. |
| Ordered function with fixed sum | Prove the exact reduction and ordering in step 5, including every index and recursion bound. |

Reject unresolved substitutions, outer captures, ambiguous bindings, effects, partial operations and unknown forms. Check the entire skipped expression even when `Effect` is false. Decline before changing slots, consuming a budget or emitting anything. Keep the standard evaluator responsible for diagnostics. Never retry a partially executed enumeration.

### 3. Stream CoffeeCan initial states

In `internal/eval/eval.go:337`, select the record iterator only for a direct initial `Each → Bind → Emit` sequence. Require the matching bound slot, an unassigned variable and no enclosing choice or active argument frame. Keep the ordinary continuation, rollback and error propagation. Leave other `iterate` callers unchanged.

Implement the enumerator in `internal/eval/finite.go`. Visit fields in the pool's canonical key order and values in increasing order, last field fastest. Return immediately on an empty input interval.

For sum bounds `L..U` and second field `bMin..bMax`, intersect the first range with `(L-bMax)..(U-bMin)`. For each first value `a`, intersect the second range with `(L-a)..(U-a)`. Prove all endpoint differences safe before entering the iterator. Poll cancellation on entry, each row and each candidate, including rows with no matches. Run the original predicate on each surviving record.

Allocate a fresh mapping handle for each candidate. Save a scratch mark before allocation. Keep the mapping alive through the synchronous callback. Defer assignment rollback and restoration of both the filter and assignment locals on every exit, including errors and panics.

Only then release scratch after checking saved arguments and cache references as in `internal/eval/quantifiers.go:180–212`. Stop immediately on cancellation, a callback error or a state limit. Never mutate a published handle.

Keep a scan-only control in tests. It streams the whole rectangle and tests every candidate. Compare it with the narrowed iterator to isolate the benefit of pruning. Neither path constructs the full set. Search still owns constraints, admission, duplicate handling, trace storage and every temporal root.

### 4. Extend filtered membership

At `internal/eval/sets.go:97`, dispatch Boolean `Contains` through the proven filter and domain IDs. Reuse the structural key and value checks in `member`. Pass the unwrapped range IDs to these checks, including for each field and the function key domain. Follow `internal/eval/sequence.go:22–33` for named ranges. An unproven wrapper anywhere in the chain keeps the ordinary path.

Check the function key count from the endpoints before calling `member`. It materializes the key range (`internal/eval/sets.go:135–148`). Only use this shortcut for at most 256 keys, matching the width guard in `internal/eval/filter.go`. Poll before this bounded check. Larger key ranges follow the original path.

For a valid candidate, bind the local, evaluate the original predicate once and restore the prior slot on every return. Support both inline and named filters in `internal/compile/expr.go:332`. Preserve negation for `\notin`.

Limit the initial extension to the first two proven forms in step 2. Match existing eager behavior for incompatible types. Fall back if a mismatched value would change an evaluation error into a Boolean. Leave the existing powerset, sequence and infinite-domain paths intact.

### 5. Prune ordered functions before construction

Recognize the resolved shape in `internal/compile/finite.go`. The domain must be `[1..P -> 1..N]` for positive integer constants. The guard must require a sum of `N` over exactly those indices and nondecreasing values for every pair `i < j`.

Match the recursive definition by structure and binding identity, including its local `LET`. Its empty case returns zero. Otherwise it chooses one member, adds the corresponding value and recurses on the same function with exactly that member removed. Require the choice predicate to be `TRUE`. Verify the actual recursive target, arguments, base test and both quantified ranges. Names and model dimensions alone prove nothing.

Check `P × N` against the integer range without overflowing. Keep the existing range construction limits and the 256-key guard. The initial `Scope` or `CachedCall` enters the body without increasing depth. Only the `P` removals charge frames (`internal/eval/frame.go:114–137`). Require `P <= 256 - w.depth` at entry.

Decline pruning during primed argument evaluation (`w.post`) or for a primed save in the reduction. Recursive calls install ordinary slots while primed reads use a separate cache (`internal/eval/eval.go:139–162`). If any proof fails, keep the current `internal/eval/filter.go:12` behavior.

For the proven filter, extend the existing scratch mapping path. At a prefix with `k` entries left and remaining sum `R`, visit the following inclusive interval.

```text
lower = max(previous value or 1, R - (k - 1) × N)
upper = min(N, floor(R / k))
```

The remaining entries cannot exceed `N`, which gives the lower bound. Each must be at least the chosen value, which gives the upper bound. These conditions exclude no feasible completion. At `k = 1` they force the last value. At `k = 0` accept only zero remainder.

Keep the original path for products within its work limit. For oversized products poll cancellation and charge one unit of `maxElements` per visited prefix, including the empty root and each leaf. Independently charge `P` per retained mapping against a second `maxElements` allowance. Allow equality.

Exceeding work reports `unsupported:function space size` at the space. Exceeding retention reports `unsupported:collection size` at the filter. Both stop incomplete with exit 2 before any partial result can enter the cache or reach the outer print.

Build a mapping only at a feasible leaf. Recheck the original predicate, retain accepted values and use the existing canonical set constructor. Leave `IsSolution`, `ASSUME` and `PrintT` untouched. The surrounding output effect must still execute exactly once.

### 6. Measure and document the result

Register independent compiler and evaluator tests and benchmarks in `internal/testcheck/workloads.json`. Compare the control, each change in isolation and the combined build. Keep the reduced checks in regular CI and run the three large originals separately on Apple Silicon. Publish reviewed observations under `experiments/milestone-6.5/finite-spaces/`.

Update `docs/architecture.md` with the internal description and ownership rules when implemented. Document supported forms and fallback in `docs/development.md`. Update `docs/acceptance.md` for new acceptance scenarios and `CHANGELOG.md` under Unreleased for each user-visible PR.

## Assumptions validated

**Hypothesis.** Consumer-specific enumeration can remove the three size failures without changing search or introducing lazy values. A second unsupported operation, a changed result or an unmanageable intermediate collection would refute this approach.

| Assumption before investigation | Evidence and verdict |
| --- | --- |
| Risky. CoffeeCan also needs new invariant semantics. | **Refuted.** Direct membership already works at `internal/eval/sets.go:135–160`. Changing only the initial generator let all six checks finish at both large bounds. |
| Risky. CarTalk can keep the ordinary outer evaluator. | **Confirmed for this model.** A temporary generator reduced 25,937,424,601 assignments to 80,631 leaves. The unchanged outer calculation returned the independently derived solution in 60.161 seconds. |
| Plausible. A named filter needs special handling. | **Confirmed.** Both plain membership probes passed. Named and inline filters failed in both domains. See `internal/compile/expr.go:93–117` and `internal/eval/sets.go:118–132`. |
| Verified. Callbacks borrow each candidate until they return. | `internal/state/state.go:13` bounds the callback lifetime. `internal/store/composite.go:17–29` retains admitted values. `internal/value/pool.go:300–308` caches promoted identities. |

The [probes and independent calculation](../../experiments/milestone-6.5/finite-spaces/README.md) support the revised approach. They used a rewritten initial predicate and a temporary generator respectively. They establish feasibility only. The recognizer, production scratch lifetime and unchanged-input runs remain implementation gates.

The source sweep at `cfe2e34` found no open PR for this work. Existing filter scanning retains every accepted mapping and checks the full product first. The shared iterator also serves value-producing quantifiers. Extending it globally could release values their callers retain. Keep the new streaming path at the initial assignment boundary.

## Project conventions to follow

- `AGENTS.md:32–35` and `docs/architecture.md:195–215` keep steps 2–5 inside compilation, shared program data and worker-local evaluation. Preserve instruction IDs through optimization.
- `go.mod:3` and `AGENTS.md:48–64` govern steps 1 and 6. Use the pinned Go toolchain, formatting, vet, release check, `cmd/checkci` and local acceptance from the repository root.
- `docs/plan.md:25–30` and `cmd/gotla/finite_test.go:35–103` require shared contracts, independent benchmarks and real CLI scenarios. Steps 1–6 reuse the existing test double and both workers.
- `AGENTS.md:66–72` and `docs/development.md:268–280` govern step 6. Keep private inputs and receipts outside the repository. Use the same checks and worker count across comparable tools.
- `AGENTS.md:99–102` governs the step 6 changelog. No migration, network port, background job, service, new dependency or public API applies to these in-process changes.

## Test plan

| Layer | Required evidence |
| --- | --- |
| Compiler | Positive and renamed forms, hidden constants, reversed fields, shadowing, changed base case, wrong recursive argument, missing index, unsafe arithmetic, effects and an extra conjunct. Check unchanged lowering near the expansion budget. Reject every unproven shortcut. |
| Evaluator | Call the new generators directly on small domains and compare exact sequences with eager enumeration (`internal/eval/filter_test.go:27–37`). Include empty intervals, ties, singletons, no solutions, wrong keys, incompatible values, nested saved arguments and cancellation before any leaf. |
| Record boundaries | Add a third field `c : 0..1` to two singleton zero fields with sum zero. Require ordinary enumeration of both three-field records. Test a trillion-wide first range with a singleton match at its upper end. |
| Membership | Exercise inline and named filters, domains and ranges together. Include warm and cold caches, valid and invalid candidates, negation, already assigned action variables and a trillion-key domain that must bypass the shortcut. |
| Ordered functions | Exercise the production branch in CI at `(N,P) = (40,4)`. The raw product is 2,560,000. Expect 1,034 prefixes, 478 leaves and one solution. Compare both workers and the full CLI event. |
| Limits | With small injected budgets, independently test one below, exactly at and one above each charge. Assert the cause, source span and no outer event on exhaustion. Neither the filter nor an enclosing result may become ready. Previously cached dependencies must remain valid. |
| Recursive context | Test widths 255–257. At `P = N = 256`, require 256 ones at depth zero and fallback at depth one. Check fallback when a primed lazy argument first demands the filter. Reject cycles outside the verified recursive call. |
| Ownership | Retain more than 256 distinct records, revisit duplicates at capacity and reuse scratch. Read back every admitted record. Compare planned and ordinary workers, including errors and ordered events. |
| Search and CLI | Check cap below, at and above the expected count. Verify exit 2 and pending checks on a limit. Verify exit 1 and replay a safety path and a fair loop on failing variants. |
| Effects and failures | Put a failing later candidate behind an earlier match. Preserve eager errors, `PrintT` order, duplicates, unreachable branches and source spans. Verify input preservation and existing exit codes. |
| References | Compare reduced CoffeeCan and CarTalk runs against pinned TLC and the independent calculation. Run each unchanged original twice and compare complete JSON, properties and output. Treat a TLC timeout as inconclusive. |
| Performance | Measure work, allocations and time separately for recognition, emission, membership and prefix generation. Check bounded live scratch, 166,755 CarTalk prefixes including 80,631 leaves and 403,155 retained key charges. |

For the unchanged targets use the [previous survey procedure](../../experiments/milestone-6.5/reassessment/README.md#reproduction). Record timeouts and peak RSS even when a tool cannot finish. For development, compare the base, candidate and Manyan on all four release workloads over five rotated launches each. Use identical inputs and checks with one worker on the same Mac. Report CPU, elapsed time and peak RSS. For release qualification pin all tools, include everystate and TLC trials or record their gaps, and apply [TLA-006](../product.md#tla-006-performance) per workload.

## Risks and mitigations

- A false match can silently remove a behavior. Test structural near misses and compare every small result with exhaustive enumeration. Rechecking leaves alone cannot detect a missing branch.
- Streaming does not bound retained graph memory. The largest CoffeeCan probe peaked at 1,824.58 MiB. Measure the graph separately before claiming memory savings.
- The large function set still costs time to consume. Profile the unchanged outer evaluator if it dominates. Keep any further shortcut in a separate proposal.

## Counterfactual

**Confirmed with gaps.** Raising the collection limit still leaves billions of CarTalk assignments. Streaming only the rejected values still leaves 4,504,500 accepted records to materialize at the larger CoffeeCan bound.

| Success criterion | Steps |
| --- | --- |
| Three unchanged inputs, complete verdicts, correct counts and output (TLA-001, TLA-002, TLA-010) | 1, 3, 5, 6 |
| Filtered membership, safe pruning, preserved failures, cancellation and CLI outcomes (TLA-003, TLA-008, TLA-009, TLA-016) | 2–5 |
| No lost actions, deadlocks, fairness or replayable traces (TLA-011 through TLA-015) | 1, 3, 6 |
| Native execution, modular tests and release limits (TLA-004, TLA-006) | 1–6 |

## Decision

The three stages were approved in order. They preserve the product requirements, CLI and public result format.
