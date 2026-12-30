# Reduce repeated work in checks that observe TLC spelling

Keep the [closed call implementation](rendering-reuse.md) and qualify three independent changes. Start with scratch lifetime, then reuse filtered sets and finally scalar predicates inside recursion.

## Implementation

The [qualification results](../../experiments/milestone-6.5/rendering-reuse.md#tracked-filter-and-scalar-results) compare the implementation with the closed call baseline. The plan below describes the original sequence and source locations.

The scalar rule covers ordinary callers and active recursive frames. Restricting reuse to active recursion missed repeated work outside those frames. Both paths require the same proof. The planner skips bodies that cost fewer than 22 visits in its dependency walk. Filters retain the existing minimum of 96 visits. The worker requires a complete key from the caller and stores only successful scalar results. A helper that enters recursion fails the proof.

Each worker interns up to 1,024 input signatures. Each signature covers at most 64 constructors and 256 payload words. The canonical value supplies the structure. The signature records how that value was built. The evaluator declines ambiguous record order and comparisons that could depend on handle identity. For product filters it retains a private copy in canonical order and rebuilds each occurrence for TLC enumeration.

### Cache capacity and ownership

The [follow-up comparison](../../experiments/milestone-6.5/rendering-reuse.md#filter-capacity-and-input-reuse) separates three sources of repeated work.

| Table | Capacity per worker | Validity |
| --- | ---: | --- |
| Tracked product filters | 32,768 entries | Compare the whole key. Allocate on the first eligible probe. Scalar results retain their own 8,192 entries. |
| Input signatures by occurrence | 1,024 entries | Match the complete retained word, including its spelling. Clear with the signature dictionary on rollback or pool replacement. |
| Known identifier ranks | 1,024 entries | Match the complete text ID. String interning only appends. Replacing the string table or restarting tracking discards the cache. |

A collision replaces an entry. A missing rank still follows the original error path. The evaluator never forces a lazy argument to improve reuse. The larger filter table trades memory for fewer repeated evaluations without raising the retained word limit.

## Approach summary

The current working tree preserves spelling but repeatedly evaluates expensive filters. Workers can avoid scanning every local by recording which arguments acquired temporary values. The planner can identify the exact inputs to a pure expression, called its projection. The worker can then compare those inputs before repeating a filter or predicate.

Equal values can print differently, so the key also needs constructor and ordering information. Recursive calls must use the current arguments in their frames. Extra memory and narrower eligibility buy confidence that a hit preserves observable behavior. Keep ordinary enumeration and direct temporal checks throughout.

## Out of scope

Leave the CLI, formatter, translator, model files, state identity, temporal reduction and performance thresholds unchanged. Exclude reordered products, general composite replay, shared caches and native compilation.

## Plan

### 1. Freeze the comparison

Start from the working tree with closed calls on top of draft `1273591`. Record the exact build digest. Use this version as the reference for ordered output. Use master separately to measure the whole change. Keep the two counterexamples in `cmd/gotla/rendering_test.go:270–375`.

Use separate commits for steps 2, 4 and 5. Measure each against step 1 alone and in combination. Step 3 supplies shared infrastructure for steps 4 and 5. Keep each optimization independently removable without changing public flags.

### 2. Track saves in the worker

Add a circular history of 32 slot indices to the shared bindings in `internal/eval/eval.go:20–34`. Record temporary writes from both branches of `p.Save` at lines 171–193. Each body snapshots the serial number before evaluation. Nested bodies never drain the history.

In `internal/eval/quantifiers.go:177–218` inspect changed outer slots for both normal and primed references. Keep scratch when any live value borrows it. Fall back to the current full scan on overflow or uncertain history. Preserve the function and recursive cache checks even with no saves.

Audit frame entry, restoration and indexed locals at `internal/eval/frame.go:131–160` and `indexed.go:44`. Prove additional writes cannot escape their scopes. Otherwise record them or force a scan. Compare release decisions against the full scan in tests.

### 3. Prove which inputs can determine a result

Add immutable tracked site descriptions alongside projections in `internal/program/paths.go`. Extend the tracked branch in `internal/optimize/plan.go:19–30`. Reuse the bounded walk in `internal/optimize/dependencies.go:25–177` with explicit modes for filters and scalar results. Keep ordinary projections and invariant keys unchanged.

Walk every branch and reject effects, candidate reads, unresolved calls, cyclic dependencies and missing evidence. Account for binders, captured variables, priming and every saved argument. Decline unknown instructions. Limit work per site and across the program as in `internal/optimize/projections.go:10–43`. Poll cancellation. Never mutate the original tape.

A hit must preserve every comparison, normalization and lazy binding that later code can observe. Start with direct reads and proven pure operations. Reject any site where this proof fails. A successful prior evaluation alone gives no such guarantee.

Extend `internal/eval/projections.go:32–70` with a separate tracked key builder. Read materialized inputs through the existing state accessors. Preserve temporal read tracking. Never evaluate a missing input for a key. Include site, input position and exact tagged values. Use hashes only to select buckets.

For composites, pair canonical content with a bounded description of each nested constructor and normalization state. Follow `internal/value/occurrence.go:80–160`. Distinguish intervals, sets, tuples, functions and records. Reject unknown evidence, unresolved field order, identity-sensitive comparisons and graphs whose sharing could affect results. Use an explicit traversal budget. Excess depth, work or storage causes a cache miss.

Initialize tracked execution in `internal/eval/plan.go:38–45` whenever any approved site exists. A filter or predicate can qualify without a closed call. Leave execution absent when all three site lists are empty.

Keep all mutable storage within one worker. Invalidate both tables and their descriptors on pool replacement or revision change. Never retain scratch handles. Publish only completed results after checking the pool again. Preserve polling and sticky errors.

Use bounded buckets and charge retained payloads against the existing promotion budget. Bound descriptor storage separately and report its size.

### 4. Reuse filters over products

Start with one binder over a binary product of scalar domains. Require the proof in step 3 and the existing filter execution conditions in `internal/eval/eval.go:143–150`. Exclude recursive and post-state evaluation modes. Distinguish explicit destination inputs from evaluation in primed mode.

On a miss run the original filter exactly once. Return the original occurrence. Store only plain sets of known fresh sequences containing two scalars. Save private copies in the canonical order from `Pool.Items`. Preserve duplicate removal and canonical lookup as in `internal/value/pool.go:216–244`.

Consumers request TLC enumeration separately. Rebuild fresh tuples and a fresh set on hits, including the empty result. Leave `internal/value/order.go:11–92` responsible for ordering. Never pre-evaluate a factor before falling back.

### 5. Reuse scalar predicates in recursive calls

Index recursive value slots once from the compiled frames and `p.Recur` operands. Respect operator placeholders in `internal/compile/bindings.go:350–410`. Distinguish a live formal from the expression that supplied the initial call. Read the current saved value of each enclosing recursive formal. Skip unavailable slots without forcing them.

Probe actual arguments in the caller before entering the target scope. Never read the target helper’s own lazy slots for this key. They can hold stale values before reset and become unavailable after reset. Follow `internal/eval/calls.go:137–145,233–243` on misses.

Begin with pure scalar bodies inside a recursive frame. Exclude bodies that enter recursion themselves. Keep frame entry, depth checks, lazy resets and restoration intact. Apply the same proof to `p.Scope` and eligible `p.CachedCall` sites. Preserve the existing closed call path on a miss or an ineligible site. Avoid evaluating any body twice.

### 6. Qualify the combination

Run all eight subsets of the three changes, including the baseline. Record site counts, hits, misses and fallback reasons separately from timed runs. Compare five rotating one-worker trials per workload on the same Mac. Run trials serially and repeat noisy results. Report CPU, elapsed time and peak RSS separately.

Require a repeatable CPU reduction for each retained change and lower total generator CPU than step 1. Investigate each per-model regression. Compare against Manyan and master in the same batch. Apply TLA-006 separately to the four standard workloads. Preserve existing failures in the report. Update the architecture, development guide, README score, Unreleased notes and public evidence with the checker PR.

## Assumptions validated

Private exploratory batches support further trials. Concurrent jobs and separate batches prevent attribution of gains to individual changes. Keep the raw data outside Git. The local investigation report lists per-model medians, process timings and validation results.

To reproduce each total, take the median of five CPU readings per generator and sum the seven medians. Use the following batch names in the private report directory. The report accompanies the review separately.

| Assumption | Evidence | Decision |
| --- | --- | --- |
| Repeated scanning costs CPU | `experiment.log`, stage 92.992 s and log 68.311 s | Confirmed for these workloads |
| Filters justify separate work | `shape.log`, filtershape 23.935 s. `suite.log`, stage 89.400 s | Partial. Recheck with all eligibility restrictions |
| A state key captures recursive arguments | The recursive control returned a false pass. TLC found a violation at the initial state | Refuted. Require live slots |
| Product factors can run before fallback | The empty product printed twice. TLC printed once | Refuted. Keep normal enumeration |
| The combined approach can approach Manyan | `bounded.log`, bounded 18.376 s, many 15.812 s and base 9.062 s | Confirmed for the sample only |

**Falsifier.** Reject a stage if a hit changes a completed outcome, trace, error or event. Drop it if the required safeguards erase its CPU benefit. The final experiment matched the rendering controls and generated records. The [two rejected variants](../../experiments/milestone-6.5/rendering-reuse.md#repeated-helper-calls) show why verdict agreement alone cannot qualify this design.

## Project conventions to follow

- `AGENTS.md:52–68` and `go.mod:3`. All steps use Go, package tests, gofmt, vet, checkci and local acceptance. Register independent tests and benchmarks in `internal/testcheck/workloads.json`.
- `docs/architecture.md:244–267,323`. Steps 2–5 keep the planner immutable and caches local. Keep the invariant caller at `internal/eval/invariants.go:100` on ordinary keys.
- `AGENTS.md:70–78` and `docs/compatibility.md:28–50`. Step 6 compares both scores, reports missed violations first and refreshes the README.
- `cmd/gotla/tuple_comparisons_test.go:15–55`. Steps 1 and 6 exercise actual binaries and compare workers. No mock service, migration, port or background job applies.

## Test plan

- **Planner.** Extend the full plan comparison in `internal/optimize/rendering_test.go:12–54`. Test retention alone, ordering alone, both flags and no tracking. Permit only explicitly approved fields.
- **Activation.** Prove hits in filter-only and predicate-only models without closed calls. Alternate arguments at one helper site. Test stale target slots before reset and unavailable actual arguments.
- **Order.** Choose text identifiers whose TLC ranks reverse canonical order. Verify membership, equality, duplicate removal and exact enumeration after replay.
- **Unit.** Exercise 0, 1, 31, 32 and 33 saves, repeated slots, wraparound, nested scopes, primed reads, ENABLED and cancellation. Test collisions, rollback, eviction, unknown forms, budget exhaustion, identical values with different spellings and equal but distinct handles.
- **Integration.** Compare ordinary and planned workers on the same tape. Force cold and warm paths. Cover captured callbacks, shadowing, unused failing arguments, partial assignments, nested recursion, frame restoration, alias isolation and concurrent workers. Run focused race tests.
- **CLI.** Compare exact events, exit codes, counts, pending checks, diagnostics and witnesses. Exercise duplicate edges, deadlocks, fairness loops, state limits and missing evidence. Include all rendering controls and both new regressions.
- **Manual.** Compare both frozen suites, capped checks and all generator records including headers, order and duplicates. Keep incomplete runs separate. Run local acceptance and the full reference comparison including TLC and everystate.

## Risks and mitigations

An omitted dependency can hide a violation. Require a negative control for each proof rule and disable uncertain sites. A new cache can also disturb untracked models. Allocate tracked tables lazily and test the untracked worker independently. Roll back each stage by removing its planner eligibility or restoring the full scan.

## Counterfactual

**Confirmed for planning.** Steps 1 and 6 preserve inputs, native use and invocation under TLA-001, TLA-004 and TLA-018. Steps 2–6 cover verdicts, output and witnesses under TLA-002 and TLA-010 through TLA-015. Steps 3–6 cover failures and incomplete checks under TLA-003, TLA-008, TLA-009 and TLA-016. Step 6 measures TLA-006. Production safety and timing remain implementation gates.

## Open questions

No product decision is pending. The proposal keeps the existing release criteria.
