# Milestone 6.5. Check fairness for each member of a finite set

Support universally quantified weak and strong fairness in specifications and checked properties. Compile the action once and let each worker bind its participants before exploration. A transition counts for each participant whose action it satisfies and whose subscript changes.

## Approach summary

Before this change, `gotla check` stopped at quantified fairness on [28 public model pairs](../../experiments/milestone-6.5/quantified-fairness.md#public-models) across 20 root modules. TLC completed 21 of those pairs across 17 roots and timed out on seven. The binder will recognize a bounded universal quantifier around a fairness clause. The compiler will preserve the domain expressions, local slots and the two tests for each action.

A worker can enumerate finite, state-independent domains once, after configuration and instance substitution. It will create one independent obligation per binding and reuse the compiled action for each. The existing monitor can then distinguish continuous from recurring enabledness, even along a loop that starves one participant. Graph labeling grows with the number of bindings, so expansion and label allocation need explicit limits. The CLI, result format and safety search remain unchanged.

```tla
\A p \in {1, 2} : WF_vars(Step(p))
```

```mermaid
flowchart LR
  Q["One compiled action"] --> A["p = 1"]
  Q --> B["p = 2"]
  A --> F["Enabled 1 and taken 1"]
  B --> G["Enabled 2 and taken 2"]
  F --> M["Check every obligation on the same loop"]
  G --> M
```

## Out of scope

- Existential fairness, state-dependent or infinite domains, arbitrary quantified temporal formulas and new fairness subscript forms remain unsupported.
- Keep the current restrictions on projections, actions, effects and variable tuples. Defer general `ENABLED`, the `\union` alias and new temporal operators to separate changes.
- Keep the existing CLI, evidence schema, release population and performance limits. This work adds no Java dependency to the product.

## Plan

### 1. Lock down the verdicts and recognize the supported shape

Use the [four-state probe](../../experiments/milestone-6.5/quantified-fairness.md) as a regression fixture. Establish the expected results with pinned TLC and explicit conjunctions before changing the checker. Keep the negative controls that distinguish aggregate fairness from individual fairness.

In `internal/bind/bind.go:206–269`, recognize a chain of bounded `\A` nodes ending in a direct `WF_` or `SF_`. Accept parentheses and preserve existing outer aliases, conjunction splitting and instance environments. Store the entire quantified expression as a distinct obligation kind in behavior or property order. Retain the original request, source location and single configured name. Update `internal/conformance/frontend/check.go:39–44,156–159` to recognize the new role without changing the existing facts.

Support one bound group per quantifier, including shared variables and tuple destructuring. Nested quantifiers may depend on outer variables. For this first change, reject multiple domain groups within one quantifier, including sibling-dependent bounds. The [scope probes](../../experiments/milestone-6.5/quantified-fairness.md#boundary-probes) distinguish sibling scope from nesting.

Keep the existing parser and resolver. Recognize the quantifier chain iteratively and defer new depth and width checks to compilation. Binding failures lack the pending list available after binding (`internal/app/check/check.go:28–35`). Require constant-level domains after substitution and reject effects, unbounded binders and unsupported bodies before exploration. Preserve the current diagnostics for other temporal formulas.

### 2. Compile one reusable action per clause

Extract the slot setup and restoration from `internal/compile/bindings.go:222–294`. Both ordinary quantifiers and fair actions must use the same machinery. Compile each domain before introducing its own slots. Retain outer scope for inner domains. Restore bindings on exit and preserve the existing tuple, collection and depth checks.

Check the domain instructions after resolving overrides and instance substitutions (`internal/compile/bindings.go:67–88`). Adapt the dependency check in `internal/compile/expr.go:80–94`. Inspect all branches before optimization, including lazy arguments. Accept pure constants, domain-local slots and enclosing quantifier slots. Reject state reads (`Current`, `After`, `Candidate`), output and dependencies the compiler cannot prove independent of state. The resolver records levels before overrides (`internal/resolve/project.go:365–379`).

Test a state-dependent definition replaced by a constant set and a state read hidden in a dead branch. The [override probes](../../experiments/milestone-6.5/quantified-fairness.md#boundary-probes) show TLC accepts both. This initial fragment conservatively returns `incomplete` for the hidden read.

In `internal/compile/lower.go:287–317,344–346` route both positions into the temporal compiler. In `internal/compile/temporal.go:14–101` compile the leaf once under the bound slots. Keep the occurrence expression, enabledness entry, changed slots and projection together. Check effects across domain evaluation as well as the action. Never wrap the enabledness entry in an existential search over participants.

Extend `internal/program/temporal.go` with ordered references to `program.Bound` groups on a fair action. Use `internal/program/program.go:106–141` for a separate list of domain groups requiring validation when there are no temporal goals. Keep the compiled program free of syntax pointers, worker values and mutable caches. Leave ordinary actions on the existing path. Set `Program.Composite` as in `internal/compile/bindings.go:226` so the worker has a value pool. Preserve Init and Next step IDs.

### 3. Bind concrete values before any model output

Add a worker method in `internal/eval` to prepare a run from the compiled templates. Call it in `cmd/gotla/main.go:52–75` after setting context and before `predicates.Before`.

Factor out the iteration in `internal/eval/functions.go:11–69`. Keep `Worker.each` for ordinary callers. The fairness path needs no state row or temporary tuple for shared variables. Charge each partial assignment before descending. The current visitor runs too late for that check.

Walk nested groups in order. Capture every slot at a complete binding. Check cancellation during enumeration, including empty inner domains.

Store concrete slot values only in a worker-owned copy of the temporal data. Promote temporary composites with `Pool.Keep` before resetting scratch. Limit scratch lifetime per domain and iteration without invalidating live outer values. Rebuild the dense action indices and every assumption and goal that refers to them, including ordinary actions interleaved with quantified ones. Preserve goal order, names, source locations and strength.

Use a shallow copy of `program.Program` with this worker's temporal data for graph labeling, search and completion. Leave the optimizer's program and the shared plan untouched. Skip copying when no template needs expansion. With safety checks alone, validate domains and discard each binding immediately. Keep `Program.Temporal` nil and allocate no graph.

An empty assumption adds no constraint. A domain is empty only if no complete binding exists across all nested groups. Remove empty components and check any remaining temporal goals. If expansion removes every requested temporal goal, return `incomplete` before exploration with a source location, no completed checks and all requests pending.

For `P == Fair /\ <>done` with empty `Fair`, check `<>done` under the name `P`. A pass or violation resolves `P` once. If `Fair` and `Goal` are separate requests and `Goal` is the only surviving component, a verdict on `Goal` completes both names with neither pending. An empty component cannot resolve a name with another outstanding component.

### 4. Label transitions and check the original property

Install the binding before projection and enabledness in `internal/eval/enabled.go:15–52`. Add a worker occurrence method that installs the same binding before calling `Pair`. Restore prior locals and any affected saved values on every return, including cancellation or failure. Preserve `Pair` for ordinary safety checks.

Change the temporal callback in `internal/temporal/graph.go:74–79,114–145` to take the concrete fair action instead of just its expression ID. Wire it in `cmd/gotla/main.go:88–105`, `cmd/gotla/temporal_test.go:247` and `internal/temporal/graph_test.go`. Preserve the copied source row, synthetic stutters and the existing subscript change test. Evaluate every bound action independently. A single step can satisfy several overlapping actions (`docs/milestones/milestone-5.md:67`).

Every assumption restricts the same repeating walk. Check each expanded property component separately under all assumptions. Reuse `internal/temporal/monitor.go:219–288`, `internal/temporal/witness.go:97–159` and `internal/app/check/temporal.go:10–41`. One failing binding violates the original property. A pass requires every binding. Never synthesize property names from values.

### 5. Bound the cost and protect existing behavior

Use the existing cancellation and `incomplete` paths in `internal/app/check/check.go:40–88`. Reject unsupported shapes before side effects. Report detected limits with a location and pending checks. Never truncate a domain, drop fairness or return a partial pass.

The initial guardrails apply only to quantified expansion. The release limits apply separately.

- Cap additional concrete actions at 65,535 per run. Allow 1,048,576 units of expansion work per run. Charge one per group visit, intermediate assignment, copied slot and composite item traversed before promotion. Check each charge before doing the work. Bound nesting and tuple width before recursion.
- Before calling `Pool.Keep`, walk temporary children with the same budget and cancellation checks. Count repeated visits conservatively. Test `i \in 1..65535` with inner `S \in {1..i}`. Two slots per binding can retain 2,147,450,880 set elements, about 16 GiB, if left unchecked (`internal/value/pool.go:223–268`). Existing limits on evaluating a single domain still apply.
- In `internal/temporal/graph.go:83–93` check arithmetic before allocating label slices. Cap the extra dense labels for quantified actions at 256 MiB. Count enabled and taken entries, including recorded stutters, and the shared empty row. This cap does not cover the graph or process as a whole.
- Keep small injectable budgets for boundary tests. Measure memory at increasing widths before finalizing these defaults. Preserve the existing unquantified path.

### 6. Measure the effect and publish the limits

Run all 188 unchanged pairs against the same reference receipt using `docs/development.md:159–193`. Compare by module and configuration. Retain the three verified matches and investigate every lost agreement, contradictory verdict or illegal trace. Track models reaching a new blocker separately.

Require at least one unchanged pair to move from rejection to a matching completed result. Investigate `2PCwithBTM` first. A new agreement needs independent review before it earns verified credit.

Publish the comparison under `experiments/milestone-6.5/`. Update the supported fragment in `docs/development.md`, the worker boundary in `docs/architecture.md`, and `CHANGELOG.md` under Unreleased. For each of the four established workloads, alternate master and candidate for five matched rounds on the same quiet Mac. Run fresh one-worker processes with identical inputs and checks. Verify outcomes before comparing medians.

The standard runner records elapsed time and peak RSS (`internal/conformance/runner/run.go:71–82`). For a separate local comparison, capture `ProcessState.UserTime() + ProcessState.SystemTime()` per child at that same point. Report median CPU time and peak RSS for both builds, with absolute and relative changes. Keep the separate TLA-006 wall-time and memory checks against Manyan. Keep private models and raw evidence local.

For TLA-004, run the same passing and failing controls locally and in macOS CI. Use a clean Mac and a dedicated CI guest without Java or Docker. Follow `docs/development.md:289–291` for the same packaged binary on both hosts. Record the checks as pending until both runs succeed. This release check is separate from local package tests.

## Assumptions validated

| Initial assumption | Result and evidence |
| --- | --- |
| Risky. A finite conjunction preserves the requested semantics. | Confirmed for the [controls](../../experiments/milestone-6.5/quantified-fairness.md). The falsifier was a different TLC verdict after expansion or a conflicting gotla verdict on the explicit clauses. Neither occurred in the paired nonempty universal controls. Aggregate fairness did change the verdict. |
| Plausible. The existing monitor can represent independent obligations. | Confirmed. TLC and gotla passed the [65-member control](../../experiments/milestone-6.5/quantified-fairness.md#the-last-participant) with explicit clauses. Removing only the last clause changed both to a violation. The monitor tracks a mark per assumption in `internal/temporal/monitor.go:222–275`. |
| Risky. An expression ID and borrowed local values identify a binding. | Refuted. All bindings share code. `internal/eval/eval.go:275–285` resets scratch, and `internal/temporal/graph.go:143–145` loses binding identity. Steps 3–4 retain values and pass the action. |
| Plausible. Every first blocker removed implies a compatible model. | Refuted by [six public controls](../../experiments/milestone-6.5/quantified-fairness.md#public-models). Four exposed `\union`, one exposed `ENABLED`, and the expanded safety model matched 1,245 states. |

The sweep at `1f5f221` found no open PR covering this change. The earlier temporal engine landed in `45ce85e`. The later binder diagnostic and its two rejection tests landed in `1e46e11`. Reuse those seams and update the tests alongside the behavior.

## Project conventions to follow

- `docs/architecture.md:141–149` and `internal/archtest/packages.json` keep compilation independent of evaluation. Steps 2–4 pass program data and inject callbacks at the composition root.
- `go.mod:1–3` and `docs/development.md:5–19,28–35` specify Go, package tests, formatting, vet, benchmark workloads and the CI driver. Steps 1–5 register tests and benchmarks in `internal/testcheck/workloads.json`.
- `docs/milestones/milestone-5.md:47–53` requires validation before output and a graph-free safety path. Steps 2–4 preserve both invariants.
- `docs/development.md:94–99,159–193,251–255` and `docs/acceptance.md:35–41` supply the integration, survey and measurement commands for step 6. [AGENTS.md](../../AGENTS.md#changelog-for-every-pull-request) governs changelog updates.
- This is a local checker change. It adds no service, port, migration, background job, dependency, CLI flag or public schema.

## Test plan

| Level | Scenarios and expected result |
| --- | --- |
| Unit | Test both binder positions, aliases, grouping, tuple slots, outer references, scoping, substitutions, effect rejection and stable source spans. Check that adding participants leaves the compiled action count unchanged. |
| Worker | Run plain and optimized workers over the same immutable program. Alternate participants on the same row, including composite values after scratch resets. Test cancellation, ranges, malformed tuples, equal values, empty domains and each budget boundary. |
| Graph and witness | Check enabledness independent of admitted successors. Exercise overlapping actions, stutters, mixed strengths, the decisive 65th binding, repeated goals, projected instances and borrowed rows. Reject a mutated closing edge or a loop starving one required participant. |
| CLI | Replace the two rejection expectations in `cmd/reference/proof_test.go:27–32`. Add real CLI controls beside `cmd/reference/safety_test.go:23,217`. Reuse `cmd/gotla/temporal_test.go:22–134` for worker parity. Exercise all six TLA-013 cases, a failing quantified property, one failing member, empty and invalid domains, and safety violations. Verify exits, coverage, traces and unchanged inputs. |
| Independent replay | Extend `internal/conformance/replay` with the small actor transition system. Verify initial state, each move, the closing edge, per-member enabledness, occurrence and the failed property without using product labels. |
| Benchmarks | Isolate lowering, worker expansion, labeling and monitor cost at 1, 8 and 65 bindings. Hold the graph fixed, include the ordinary path and record allocations. Compare repeated runs using `docs/development.md:28–35`. |
| Manual and integration | Recheck pinned TLC and explicit controls. Run `gofmt -l .`, `go vet ./...`, `go run ./cmd/checkci`, temporal CLI tests, public acceptance and the frozen survey. Review every changed row and sample legal witnesses. |

## Risks and mitigations

The dense label cost grows with participants times vertices plus edges. At 100,000 vertices and 900,000 stored edges, 65 bound actions add about 62 MiB before other storage. The guard must run before allocation. An action may also require an expensive enabledness search on every state. Benchmark that separately from graph construction.

A stale local can quietly turn starvation into a pass. Compare both worker modes with explicit clauses and independently replay loops. A temporal assumption must never suppress a finite safety violation. The [other blockers](../../experiments/milestone-6.5/quantified-fairness.md#public-models) limit the expected survey gain.

## Counterfactual

**Confirmed with gaps.** Steps 1–4 cover individual fairness and preserve inputs, configured names, verdicts and witnesses under TLA-001, 002, 013–017. Steps 3–5 cover incomplete results, invalid inputs, output, deadlock and safety precedence under TLA-003 and 008–012. Step 6 checks native execution and performance under TLA-004, 006 and 018.

The independent controls and original survey must both pass their respective checks. The result cannot establish general temporal equivalence. The policies below cover empty properties and resource limits.

## Approved decisions

- **Empty quantified property.** Return `incomplete` with the configured name pending. Apply this only when all temporal goals disappear. Pinned TLC reported a tautology with exit 77 in that case and checked remaining goals in mixed cases. A mathematical pass would need an explicit compatibility decision. Empty assumptions remain unconstrained.
- **Resource policy.** Apply the internal limits in step 5. See the [implementation results](../../experiments/milestone-6.5/fairness/results.md). No user-facing options or release limits change.
