# Why a failed fairness guard cannot replace an edge check

**Do not implement this shortcut.** All three versions can suppress input errors. The last prototype reported a pass on a model that ordinary gotla rejected.

## Approach

Elevator is the next CPU priority after the [bosco improvement](../../experiments/milestone-6.5/cpu-gap/production.md). The [comparison](../../experiments/milestone-6.5/cpu-gap/README.md) found a larger relative CPU gap on Elevator than DijkstraMutex. The DijkstraMutex prototype mainly reduced memory.

The checker asks whether an action can change the state, then tests whether it occurred on each outgoing transition. A leading condition like `doorsOpen` can fail before the action inspects any successor. We tried using that failure to skip repeated checks of the action on outgoing edges. This requires the enabledness probe and the edge check to interpret the same expression identically. They can compile action arguments differently, even without module instances.

## Out of scope

Keep ordinary graph labeling and all public behavior unchanged. These experiments do not establish how TLC handles the diagnostic examples.

## Plan

1. Keep the existing `Enabled` and `Occurs` calls in `internal/temporal/graph.go:232,270`. Retain the examples below as regression cases for future work.
2. Investigate reuse inside `Worker.Occurs` in `internal/eval/fairness.go:211`. Start with the first actual edge and preserve its normal evaluation order. Check whether the existing dependency analysis in `internal/optimize/dependencies.go:20` can identify pure predicates that only read the source and binding. Evaluate whether `internal/eval/predicates.go` can reuse their results across remaining edges from that source.
3. Measure eligible calls before designing a cache. Reject this direction if coverage is low, diagnostics differ, or overhead erases the gain. This alternative has no measured speedup yet.

## Assumptions validated

**Refuted.** Disabled actions can still raise errors on real edges. Use `SPECIFICATION Spec` and `PROPERTY Live` with this module.

```tla
---- MODULE Probe ----
EXTENDS Naturals
VARIABLE x,y
Init == x = 0 /\ y = 0
Next == x' = "oops" /\ y' = 1 - y
A == x' = 0 /\ FALSE
Spec == Init /\ [][Next]_<<x,y>> /\ WF_x(A)
Live == []<>(y = 0)
====
```

The assignment precedes the false guard. Master and the narrower prototype report incompatible equality operands at line 6, column 9. The broad shortcut reports a temporal violation instead.

**Refuted.** An empty action projection cannot establish that both evaluations read the same variables. Run these modules with the same configuration as above.

```tla
---- MODULE Base ----
VARIABLE x
A == x /\ x' = FALSE
====
```

```tla
---- MODULE Root ----
EXTENDS Base
VARIABLE y
R == INSTANCE Base WITH x <- y
Init == x = FALSE /\ y = TRUE
Next == x' = FALSE /\ y' = "oops"
Spec == Init /\ [][Next]_<<x,y>> /\ WF_y(R!A)
Live == []<>(x = FALSE)
====
```

The initial guard prototype incorrectly passed this model. Enabledness uses the existing slot for `x` at `internal/compile/bindings.go:131–141`. The edge check substitutes `y` and reaches the invalid equality. The root fairness expression has no projection at `internal/compile/temporal.go:289`.

The revised prototype restored master's input error at `Base.tla:3:14`. Both builds also reported it with `Wrapped == R!A` and `WF_y(Wrapped)`. The resolver registers modules at `internal/resolve/project.go:180`. Rejecting any instance also excludes unrelated instances, which can cost speed but preserves the ordinary checks.

**Refuted again.** Even a project without instances can hide an error. Use the same configuration with `Lazy.tla`.

```tla
---- MODULE Lazy ----
EXTENDS Naturals
VARIABLE x
Step == x' = 1 - x
Check(a) == ENABLED a /\ FALSE /\ Step
Spec == x = 0 /\ [][Step]_x /\ WF_x(Check(Step))
Live == []<>(x = x)
====
```

Master reports `Lazy.tla:4:9: no successor` and exits with status 3. The revised prototype passes with two states and exits with status 0. With `Live == []<>(x = 0)` it reports a violation instead. Both results lose the diagnostic.

The compiler handles action arguments specially during transition lowering at `internal/compile/bindings.go:274`. The nested probe can generate a successor during enabledness. The edge expression instead demands a successor value inside a probe that lacks one. Rechecking the skipped call exposed the error.

**Confirmed only for Elevator.** `internal/compile/lower.go:268` preserves conjunction order and `internal/compile/enabled.go:11` jumps over nested probes. The evaluator rejects unassigned reads at `internal/eval/eval.go:185–207`. The independent edge test evaluates the action before the change test at `internal/compile/temporal.go:275`. A separate run evaluated every skipped call on ElevatorLivenessLarge. All 2,981,990 returned false without error.

**The narrower prototype saved 24.7% CPU on ElevatorLivenessLarge.** These [trials](../../experiments/milestone-6.5/cpu-gap/fairness-guards.csv) used one worker on the same Apple Silicon Mac on 2026-12-19. Each row shows medians from five fresh processes with identical inputs and checks. All runs passed with 50,653 states.

The prototype used a temporary callback and scanned the prefix after a failure. It rejected projects containing instances and allowed jumps over nested enabledness probes.

| Build | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Master `92332c7` | 1.946 | 1.948 | 35.156 |
| Guard prototype | 1.465 | 1.465 | 35.266 |
| Manyan 0.23.0 | 0.569 | 0.571 | 31.516 |

### Check evaluation order

The prototype matched master on 200 generated configurations. I compared exit status, JSON bytes and standard error in fresh processes with one worker. The comparison checks for regressions against master. It cannot establish independent TLC agreement.

| Outcome | Cases |
| --- | ---: |
| Pass | 84 |
| Temporal violation | 80 |
| Input error | 36 |

A separate audit rechecked 128 skipped calls. Each returned false without error. The shortcut fired in 22 weak and 22 strong fairness cases with the guard first. It never fired when the assignment came first.

To reproduce, extend `Naturals` and declare `VARIABLE x`. Use `SPECIFICATION Spec` and `PROPERTY Live` with these definitions.

```tla
Step == x' = 1 - x
A(i) == (Guard(i)) /\ Assignment(i)
Spec == x = 0 /\ [][Step]_x /\ (\A i \in {0,1}: WF_x(A(i)))
Live == []<>(x = 1)
```

Substitute each guard and assignment directly into `A(i)`. Test both conjunct orders and both `WF_x` and `SF_x` for every combination.

- Guards use `FALSE`, `x = i`, `x # i`, `x < 2`, `ENABLED Step` and `~ENABLED Step`.
- Also use `LET b == x = i IN b`, `\E j \in {0,1}: j = i /\ x = j`, `IF x = i THEN FALSE ELSE TRUE` and `x = 0 \/ x = i`.
- Assignments use `x' = 1 - x`, `x' = x`, `x' = i`, `x' = 1 \div x` and `x' \in {0,1}`.

### Repeat the audit

Use the [measurement procedure](../../experiments/milestone-6.5/cpu-gap/README.md#how-to-repeat-the-measurements) for Elevator only. Override the linked baseline with `92332c7`. Start with Manyan, the revised prototype and master. Reverse the order each round. Use Examples revision `e49bb98b42b19f73a9b9f449e6b6563a44156406` with `ElevatorLivenessLarge.cfg`.

The temporary Go 1.27.5 overlay on `92332c7` produced executable SHA-256 `0b121e756ebca7b80fb2cbf04e9a6591a2cb4ad7c4b9b14e7903254a4a0f249b`. The repository records the algorithm and timings without retaining the prototype.

In a separate build, count each exclusion inside the outgoing edge loop. Call the ordinary `Occurs` there with the same action, source and concrete target. Stop on any true result or error. Require an exhaustive pass with no pending properties and the original completed checks. Compare the counter with the audit total above.

**The falsifier fired.** A skipped call raised an error on the nested action argument. The prototype passed the compiler, evaluator, temporal and CLI package tests. The revised prototype passed all 82 local acceptance trials. This diagnostic model remains slower than Manyan and falls outside the release suite.

## Project conventions to follow

- `AGENTS.md:11,51–64` sets Go 1.27, formatting, vet, package checks and local acceptance for steps 1 and 3.
- `docs/architecture.md:19–28` keeps worker state local and graph labeling separate in step 2. Use function callbacks like `internal/temporal/graph.go:152` for test doubles.
- `AGENTS.md:71,105` covers comparison and release notes in step 3. Keep private evidence local. No dependency, migration, network port, service or background job changes.

## Test plan

- Unit tests cover each allowed instruction, early rejection, nested probes, errors, cancellation and worker reuse. Benchmark enabled and disabled actions separately.
- Graph tests compare every enabled and occurrence bit with ordinary labeling. Count calls across changing sources, overlapping bindings, full-next actions, explicit disjuncts, synthetic stutters and concrete VIEW targets. Exercise label limits with and without reuse.
- CLI tests compare JSON, status, diagnostics, counts and replayable loops for weak and strong fairness. Include constraints, nested ENABLED, projected instances, effects, incomplete runs and all three counterexamples above.
- Manually repeat the skipped-call audit. Compare master, candidate and Manyan on ElevatorLivenessLarge and the four release workloads. Record five single-worker trials per build and workload. Require lower median CPU and wall time on Elevator and preserve the [release limits](../product.md#tla-006-performance) on each release workload.

## Risks and mitigations

A stale binding can invalidate a cached result. Check lifetime, effects and all target reads before proposing reuse. Keep the ordinary callback available for differential tests. Investigate any repeated slowdown in safety checks before shipping.

## Counterfactual

**Unconfirmed.** The proposed shortcut fails TLA-008 and TLA-016 and cannot guarantee TLA-002. Step 1 preserves current behavior. Steps 2 and 3 must check TLA-003, TLA-010, TLA-013 and TLA-015 before any performance decision under TLA-006.

## Open questions

The [edge cache investigation](../../experiments/milestone-6.5/cpu-gap/edge-cache.md) tested reuse inside the evaluator. The [replacement design](edge-cache.md) keeps enabledness separate.
