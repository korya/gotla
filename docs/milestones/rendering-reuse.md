# Reuse closed calls when a model observes TLC spelling

Restore call caching for models that depend on `ToString`. Keep ordinary evaluation for anything that can change the observed spelling, order, failure or trace.

## Approach summary

[PR #99](https://github.com/korya/gotla/pull/99) preserves the difference between an interval and an equal set. At `1273591`, the compiler requests tracking for the entire program, even when only one check needs it. The planner then skips every optimization. An unrelated predicate can repeat its entire search on every state.

Let the planner prove which helpers depend only on their arguments and fixed inputs. Workers reuse successful calls with scalar arguments at the same compiled site. They return scalars directly and reconstruct eligible sets on each hit. Keep ordinary evaluation for ordering, constructors, temporal edges and every uncertain call. This recovers repeated work without changing any inputs, commands or verdict rules. It leaves some performance on the table for filters that build collections of records.

```text
                       compiled program
                              |
            +-----------------+-----------------+
            |                                   |
       no tracking                       tracking requested
      existing plan                     prove closed calls
                                                |
                                   can read scalar keys safely?
                                      /                   \
                                    no                    yes
                              original call        exact key lookup
                                                     /           \
                                                    hit          miss
                                                poll, replay  evaluate once
                                                                   |
                                                       safe result to store?
                                                         /               \
                                                        no               yes
                                                  return as built   save a private copy
```

## Out of scope

Keep the rendering analysis, equality, visited keys, witness storage and unsupported language cases unchanged. Keep the existing CLI, formatter, translation, dependencies and release thresholds. This proposal covers the first optimization in the [rendering plan](rendering.md#7-make-reuse-safe-before-enabling-the-feature).

Leave filter caching, nested composite replay, fast record construction and broader optimization passes off for tracked programs. Each needs separate evidence before activation. Matching Manyan across all generators remains a performance goal.

## Plan

### 1. Capture the failure and the independent safety control

Add the following public fixtures to `cmd/gotla/rendering_test.go` beside `TestRenderingFreshRecordGuard`. Use `EXTENDS Integers, TLC`, `INIT Init`, `NEXT Next` and `INVARIANT Check`. Retain the guard against a false pass from #94.

The ring visits 1,000 states. Its only conversion happens at state `n = 1`. The same twelve arguments reach the closed helper in every state.

```tla
VARIABLES n, v
Has(i) == \E j \in 1..400 : j = 400 + i
Init == n = 0 /\ v = {1, 2}
Next == n' = (n + 1) % 1000 /\ v' = v
Check == /\ IF n = 1 THEN ToString(v) = "{1, 2}" ELSE TRUE
         /\ \A k \in 1..12 : ~Has(k)
```

The second fixture exposes a false violation when worker initialization also enables fast iteration. A full filter returns a set even when its domain is an interval. Include the helper so a planner that enables only eligible calls still exercises this boundary.

```tla
VARIABLE n
Has(i) == \E j \in 1..400 : j = 400 + i
R == 1..3
Init == n = 1
Next == n' = n
Check == n = 0 \/ (~Has(n) /\ PrintT(ToString({i \in R : TRUE}))
                         /\ ToString({i \in R : TRUE}) = "{1, 2, 3}")
```

Check these two fixtures with pinned TLC. Require an exhaustive pass with 1,000 states and no events for the ring. The filter must pass with one state and emit exactly one quoted set string. Add a package test that verifies actual hits independently of timing.

The third fixture distinguishes equal results from separate calls. Use the second fixture's variable, initial predicate and next action. The image evaluates one compiled call twice. Replace the helper and check with these definitions.

```tla
F(k) == {t \in {"a", "b"} : k = 1}
Check == n = 0 \/ (ToString(CHOOSE t \in {<<F(n),j>> : j \in 0..1} : TRUE) # "")
```

TLC passes this model. The current checker lacks evidence to order those nested sets. Require exit 2 and `unsupported:rendering evidence` until the comparator independently supports them. Sharing a handle must never bypass that check.

The fourth fixture guards against sharing a result between two sites with different tuple evidence. Both arguments evaluate to zero. The compiler can prove the tuple origin for the first call. The second cannot prove it.

```tla
VARIABLE x
Init == x = <<0>>
Next == x' = x
F(k) == \A z \in 1..1 : (IF z = 1 THEN <<"a">> ELSE k) = "a"
Check == ToString(x) # "" /\ F(0) /\ F(x[1])
```

Require exit 2 with `unsupported:unproven tuple origin` in both call orders. TLC passes. Sharing by definition allowed the first successful call to hide the second site's missing evidence.

### 2. Separate call eligibility from other optimizations

In `internal/optimize/plan.go:13–52`, replace the early return for tracked programs with a plan containing only `Program` and eligible `Calls`. Start with zero defaults, including `DirectSets == false`. Apply the same restriction for either rendering flag or both. Keep the normal path unchanged.

Reuse `analysis.calls`, `closedLoop`, `closedLookup` and copy-on-write `replace` at lines 103–111 and 177–279. Preserve the existing analysis budget and cancellation checks. Reject effects, hidden state reads, external frames, unsupported instructions and unproved recursion. Only approved sites may change from `Scope` to `CachedCall`. Preserve instruction numbers, original locations, lazy argument bindings and the original program for control runs.

Do not enable static evaluation, record layouts, filters, object slots, equality shortcuts, action pruning or temporal shortcuts. Assert the complete plan shape against an allowlist in `internal/optimize/constant_calls_test.go`. A new populated field should fail this test until someone reviews it.

### 3. Isolate the worker before activating any calls

In `internal/eval/plan.go:36–76`, extract the existing call table initialization. Tracked plans without sites return the plain worker. Tracked plans with sites install only the execution record, plan and call tables. Return before `planStatic`, `planDomains` or other setup. Keep ordinary workers on their existing path.

Guard both callers of `simpleBounds` by declining tracked programs inside `internal/eval/quantifiers.go:11`. This keeps `expression.go:145–157` and `functions.go:96–110` on the ordinary iterator. It preserves `Pool.Enumeration`, function form and fresh filter construction. The full-domain return in `quantifiers.go:111–117` would otherwise return the interval itself.

In `internal/eval/lookup.go:273–325`, bypass `textMember` for tracked calls. It writes directly to the shared call map. Keep the existing ordered lookup through `prepare`, which already unwraps both call instructions. Preserve the same handling in `internal/eval/filter.go:26–66`.

Land these guards and step 4 before switching on step 2 in a runnable build. Keep `cmd/gotla/main.go:56–74` on direct temporal checks. Preserve the shared worker context for composition and enabledness and the separate alias pool.

### 4. Apply one rule to every cache writer

Extend `Worker.cacheable` in `internal/eval/calls.go:29–44`. Keep the existing limits and argument checks. Apply this rule to both primary tables, the fallback map and recursive overflow. Reuse `fillCall` and `remember` in `internal/eval/calls.go:115–125,171–188`. Apply the same rule in `internal/eval/overflow.go:28–56` for `overflowCall`.

| Decision | Tracked call policy |
| --- | --- |
| Key | Use the compiled call site and all tagged scalar arguments. Compare full keys after hashing. Never share tracked entries by definition. |
| Argument demand | Use `available` and `peek` only on materialized inputs. Never force a lazy expression, inspect a cold nested call by evaluating it or bypass a lookup failure. |
| Scalar result | Admit a successful scalar. Preserve the existing checks on effects, demand and dependencies. |
| Set result | Require a temporary `value.Set`, `Plain` form, known evidence, at most `maxCallWords` items and only scalar members. Check the original result before any promotion. |
| Everything else | Return the original value untouched. Decline retained sets, intervals, mappings, nested sets, uncertain forms and failures. Do not normalize to gain eligibility. |
| Boundaries | Preserve post-state fallback, polling on hits, recursion limits, complete collision checks and per-worker ownership. |

Use `call.Site + 1` as the tracked unary identity. Reserve zero for vacancies. Carry that identity through primary lookup, the negative fallback key and warm probes. Multi-argument and recursive tables already isolate sites. Leave untracked keys unchanged.

The compiler attaches comparison evidence to instructions in `internal/compile/comparison.go:284–322`. The evaluator requires it in `internal/eval/comparison.go:65–68`.

Two equal fresh sets can require independent comparisons. In `internal/value/order.go:44–92`, identical handles bypass the check for missing nested ordering evidence. Reusing a canonical handle as the result can turn an incomplete run into a pass.

- **Miss.** Return the original occurrence. Store only a private reference to its flat payload using `Pool.Keep` after eligibility checks. The copy must never replace the first result. `internal/value/pool.go:336–373` leaves the borrowed payload usable.
- **Hit.** Return a scalar directly. For a tracked set, allocate fresh scratch with `Pool.Alloc` and copy the scalar members. Apply this to ordinary unary, recursive and fallback hits. Overflow already copies flat contents. Share the reconstruction rule. Reject fixed or previously retained outputs on all paths, including overflow.
- **Nested argument probe.** A warm unary entry may supply only a scalar to `peek` for tracked calls. Decline a cached set without returning the storage handle. Do not force a miss. Keep ordered membership through `prepare`. Saved uses of one argument must continue to share that argument.
- **Lifetime.** Keep the cache in one worker and one pool. Cache only completed entries. No handle may survive rollback of its payload. Check pool identity and revision before tracked cache access, including nested probes. Clear affected entries on change. Follow `internal/eval/projections.go:31–39` and `internal/value/pool.go:97–103`. Benchmark this guard separately.

### 5. Qualify each increment and document what remains disabled

First measure scalar results alone. Then include eligible flat sets. Compare each with the unmodified PR, current master and Manyan. Prioritize CPU while reporting elapsed time and peak memory separately. Keep the protection against both missed and spurious violations throughout.

Refresh `docs/architecture.md`, `docs/development.md` and the implementation notes in `docs/milestones/rendering.md`. Describe the supported reuse and remaining costs. Update the existing Unreleased note and README comparison. Publish only reviewed public measurements under `experiments/`. Keep original historical results intact.

## Assumptions validated

I tested temporary Go overlays against `1273591` on December 29, 2026. The final overlay isolated compiled sites and copied fresh set results on hits. It disabled both fast iteration paths and the text membership shortcut. It kept the compiler's rendering flags. It checked the pool revision and rejected nested set keys. See the [measurement record](../../experiments/milestone-6.5/rendering-reuse.md).

| Assumption before testing | Evidence and result |
| --- | --- |
| Verified. The planner can isolate calls. | `internal/optimize/plan.go:103–111,177–279` clones instructions on first replacement. Closed-call analysis does not require the other passes. Confirmed. |
| Risky. An empty execution record leaves semantics unchanged. | Refuted. The second fixture passed in TLC and the PR. A worker with fast iteration printed `1..3` and reported a violation. This also happened with no cache entries. Step 3 closes that path. |
| Risky. Useful gains survive isolation. | Confirmed on the ring. See the nine alternating pairs below. The [filter experiment](../../experiments/milestone-6.5/rendering-reuse.md#filter-experiment) gave no reason to enable filters yet. |
| Risky. A shared definition suffices for scalar inputs. | Refuted by the fourth fixture. Restricting reuse to one compiled site preserved both diagnostics. |
| Risky. Flat results can share canonical handles. | Refuted by the nested example. Reconstructing fresh sets preserved the incomplete result. The final variant matched the PR's exit codes and JSON bytes on all 144 rendering cases. This is evidence for the tested inputs only. |

**Falsifier.** Reject the approach if ordinary iteration removes the gain or if restricted reuse changes the focused outcomes. The final variant passed the first two fixtures and preserved the expected incomplete results on the other two. It also preserved the interval spelling of a helper that returns `1..3` and the violation from a fresh record guard.

| Ring, one worker, median of nine runs per binary | CPU ms | Wall ms | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| PR #99 | 113.36 | 114.85 | 6.58 |
| Isolated calls | 4.19 | 5.02 | 6.59 |

The final build retained 349/353 on score-v1 and 401/405 on score-v2. Neither comparison changed a case status, outcome or exit. Both scores reported zero missed violations. The unsafe iteration experiment also matched all 144 original controls. The new filter fixture caught its failure.

## Project conventions to follow

- **`AGENTS.md:51–68` and `.github/workflows/ci.yml:23–35`.** Steps 1–5 use Go 1.27.5, Go tests, gofmt, vet and the repository checks. No dependency changes.
- **`docs/architecture.md:153–154,204–206,319–325`.** Steps 2–4 keep plans immutable, caches local and the plain interpreter available for comparison.
- **`docs/milestones/rendering.md:126–136`.** Steps 2–5 require differential tests and measurements before enabling each shortcut. Revisit callers when adding another use of the execution record.
- **`internal/eval/constant_calls_test.go:20–120` and `cmd/gotla/rendering_test.go:15–44`.** Steps 1 and 4 use actual plans, fixtures and the existing command harness. No new mocks.
- **`AGENTS.md:70–78,124–130` and `docs/compatibility.md:28–50`.** Step 5 compares both builds, reports every changed case and updates documentation in the checker PR.
- **No migrations, ports, endpoints or background jobs.** The change stays inside the synchronous checker. No new platform or service configuration applies.

## Test plan

| Layer | Scenarios and required observations |
| --- | --- |
| Planner | No sites, one site, multiple sites, either flag, both flags and no tracking. Reject captured locals, effects in lazy branches and exhausted analysis budgets. Verify cancellation and immutable inputs. |
| Worker | Cold and warm unary calls, multi-argument keys, collisions, recursive overflow, eviction, limits, nested lazy arguments, unused errors and stale scratch. Check the exact stored form and original first result. |
| Values | Equal interval and set in both orders, empty range, plain scalar sets at and above the limit, unknown evidence, nested records, tuples and functions. Compare direct, stored and repeated rendering. |
| Integration | Run the original program with `eval.New` and the same model through `eval.NewPlanned`. Compare the full outcome, ordered events, state counts, errors, locations and witnesses when both finish. Apply the resource rules below. Exercise two workers sharing one plan. |
| CLI | Run step 1, #94, the fresh record guard and all 144 controls. Include CHOOSE, images, function enumeration, full filters, mixed lookup, silent and effectful calls, duplicates and output limits. |
| Search | Verify known-state actions, VIEW, aliases, enabledness, composition, fairness, explicit and synthetic loops, unsupported evidence, cancellation and state limits. Preserve unsupported evidence failures and trace replay. Test resource limits separately. |

**Recursion and resource limits.** Follow [recursive call qualification](recursive-constant-calls.md). Add `TLC` to `testdata/models/RecursiveCalls.tla` in a temporary copy. Use `Check == ToString({x}) # "" /\ Walk(255)`. The plain worker stops at recursion depth. The replay overlay reused `Cost(4)` and reported the violation at two.

Require exit 1 and trace zero, one, two for that warm run. Verify against direct arithmetic and the [TLC stack control](../../experiments/milestone-6.5/rendering-reuse.md#recursion-depth). A cold first call at the depth limit and unbounded recursion must still stop incomplete. Compare cancellation and budget causes when the corresponding limit actually fires. Require identical failures for missing rendering evidence.

Extend `internal/eval/overflow_test.go` and `internal/eval/constant_calls_test.go`. Register independent planner and evaluator tests and benchmarks in `internal/testcheck/workloads.json:169–198`. Use deterministic cache assertions in tests. Keep timing comparisons outside pass assertions.

Run the package and acceptance commands in `AGENTS.md:60–65`. Use `docs/compatibility.md:7–50` for both suites. Compare with the PR for regressions and with remote master for publication. Report newly missed violations first, followed by improvements, regressions and other changes.

For manual qualification, run five rotating trials per configuration on one Mac with one worker. Use identical checks and validated outputs. Measure all seven generators, the ring with and without the conversion, and the four standard workloads. Verify raw event order against the PR before checking consumer output.

Require lower median CPU on the ring and lower total generator CPU across the seven medians versus the PR. Investigate any repeatable per-model slowdown before accepting the change. Report the remaining gaps to master and Manyan per workload. Apply [TLA-006](../product.md#tla-006-performance) separately to the four standard models. Keep the pinned TLC and everystate comparisons and disclose missing or failing checks.

## Risks and mitigations

- A future optimization could depend only on the presence of execution state. Test the worker with a deliberately empty execution record and with eligible calls. Keep the full-filter control.
- Untracked calls can already exhibit the fourth fixture’s order dependence after removing `ToString`. Investigate that pre-existing behavior separately. This proposal preserves the ordinary path.
- A cache hit could suppress a failure or normalization. Require complete scalar keys, proven closed bodies and a safe result. Treat any uncertain case as a miss.
- Optional storage could increase memory or hide cancellation. Preserve the existing bounded tables, polling and sticky rendering errors. Introduce no per-state storage.
- Broader reuse could silently change verdicts. For filters, first prove safety of lazy saves and every projection key. Composite replay must preserve child form, field order and normalization across scratch resets. Require independent tests and measured gains before enabling either.
- To roll back, stop emitting tracked call sites and restore plain execution for tracked programs. Preserve the spelling fix and regression tests.

## Counterfactual

**Confirmed for the proposed scope.** Each criterion has a verification step. The prototype demonstrates feasibility. Production qualification remains part of implementation.

| Criterion | Steps |
| --- | --- |
| Original inputs, native CLI and unchanged invocation (TLA-001, TLA-004, TLA-018) | 1 and 5 |
| Correct verdicts, ordered events, action checks, deadlocks, fairness and replay (TLA-002, TLA-010 through TLA-015) | 1–5 |
| Incomplete runs, input and execution errors, CI outcomes (TLA-003, TLA-008, TLA-009, TLA-016) | 3–5 |
| Avoid repeated work and check standard performance limits (TLA-006) | 2–5 |

## Implementation status

This first stage enabled only closed calls. The code references above describe the starting revision `1273591`. The [implementation results](../../experiments/milestone-6.5/rendering-reuse.md#implementation-results) cover the production changes and remaining costs. The [next stage](rendering-projections.md) adds selected product filters and scalar helpers. General replay of nested values remains out of scope.
