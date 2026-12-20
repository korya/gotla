# Reuse generated transitions for fairness checks

Record which action and argument generated each changing transition. Reuse those facts only when the compiler can prove that ordinary fairness checks would agree, including diagnostics.

## Approach summary

Today the checker probes enabledness at states and tests actions again on outgoing edges. A complete branch of Next can supply both answers when it enumerates exactly the fair action. The compiler identifies matching branches and the optimizer checks eligibility. Each worker maps concrete arguments to expanded fairness columns.

The temporal graph combines all matching columns for each source and destination, preserving the original trace edges. The extra storage buys fewer evaluations on models with several fair actions. Keep existing labeling for any graph without a complete proof.

## Out of scope

Keep the CLI, model files, search order, monitors, public output and release thresholds unchanged. Defer partial column reuse, projected graphs, filtered searches, new compilation modes and lazy component evaluation. Never encode model names, source positions or fixed instruction numbers in the optimization.

## Plan


### 1. Establish the reference

Fix the instance discrepancy below in a separate correctness change before enabling reuse. Require the reference violation, even with reuse off. Extend `cmd/gotla/temporal_test.go:654` and `internal/temporal/graph_test.go` with the probes below. Provide a test-only way to clear the new plan while retaining all current optimizations. Compare every label, exit, output stream and replayed witness. Preserve TLA-001 through TLA-003 and TLA-008 through TLA-016.

### 2. Prove branch coverage

Collect immutable candidates in `internal/compile/lower.go:272` and `internal/compile/bindings.go:471` before operator expansion loses identity. Match them in `internal/compile/temporal.go:282`. Give `internal/program/temporal.go` optional template IDs independent of trace action IDs. Start with whole named alternatives and single finite existential binders over the same closed domain as the universal fairness binder. Compare resolved declaration identities, module environments and actual arguments under binder renaming.

Exclude transitive INSTANCE substitutions and projected environments, including wrappers. Reject overrides except root constants replaced by closed, parameterless literal definitions. Require identical resolution to the same literal or literal set in all modes. Reject chained replacements and captures.

Match every occurrence of a repeated branch. Unrelated alternatives can carry zero bits. Extend to a disjunction under one binder only after proving the whole disjunction or each complete alternative. Reject extra conjuncts, shadowed parameters, conditional domains and partial subscripts.

### 3. Prove equivalent evaluations

Require pure, exhaustive paths with one binding per variable, including UNCHANGED. Allow only source guards and source-only right sides with identical evaluation in generation, enabledness and pair modes. Require identical resolved assignment target slots across generation, enabledness and pair comparison, including direct aliases. Each successful path must assign every variable. Reject conflicting assignments, primed dependencies, implication shortcuts, composition, action arguments, effects and unknown forms.

Check transitive calls, including LET bodies. Admit nested ENABLED only after proving identical closed probe bodies and captures across all three modes.

Start with the conservative kind check in `internal/compile/fullnext.go:8`. For composite models, add a run-local alternative. Observe each variable’s top-level type tag across all initial and generated rows before labeling. Require a single tag per variable.

This works only for paths where every evaluated assignment reaches an emission. Require all potentially failing guards before assignments and no later rejection for this alternative. Otherwise keep the static proof or fall back. Do not generalize from successful probes alone.

### 4. Select and bind

Store an optional immutable plan in `internal/program/program.go:248`. In `internal/optimize/plan.go:13`, check both return paths. Decline when dispatch or jump threading could bypass a recording point. Retain the existing FullNext path. Exclude constraints, VIEW, symmetry, projection, suffix actions, special occurrence forms and guarded domains.

After `internal/eval/fairness.go:40` expands templates, require every action to match. Initially try 2 through 32 expanded columns in a uint32.

Keep ordinary expansion limits. Map each template and exact value tuple to all its bits using worker-local equality. Never keep temporary words. Distinguish an unmapped binding from an unrelated branch. Any ambiguity disables the whole optimization.

### 5. Carry evidence through enumeration

In `internal/eval/eval.go:322`, scope branch identity to the current path. Save and restore it with choices, recursive walks and nested probes. Capture the bound argument while live. Publish a mask only during a real Next emission and clear it on every return. Keep it separate from ActionID.

Wire a synchronous recorder in `cmd/gotla/main.go:145` that reads the mask during the existing Record callback. Preserve `internal/search/search.go:72` and its safety checks for known states. Record initial rows for type validation only. A missed binding, mixed tag or storage limit invalidates all evidence before labeling. Keep the normal graph available.

### 6. Derive labels in linear time

Add an optional parallel block table to `internal/temporal/graph.go:89` keyed by physical edge index. Leave the common transition unchanged. Align synthetic entries created during recording with zero bits. Freeze the optional table before labeling. For empty adjacency lists, retain ordinary synthetic stuttering with no enabled bits and no table append or lookup.

After exhaustive completion, OR masks by destination for each source, ignoring self-loops. Copy each union to every parallel edge and OR the changing masks into enabledness. Clear only touched destinations. Keep stuttering, original order, trace IDs and monitor inputs intact.

Preflight the usual label limits at `internal/temporal/graph.go:205`. Bound extra storage with checked arithmetic and a separate proposed 32 MiB budget for blocks and destination scratch. Charge allocated capacities including the block directory, first-page growth, full pages and the destination array. Clear touched entries by revisiting edges without allocating another list. Drop evidence on overflow and use ordinary labeling. Poll cancellation during every long pass.

### 7. Preserve predicate evaluation

Give `internal/eval/labels.go:128` a predicate-only entry point that shares the current cache. On the proven path, use it only if PrepareLabels succeeds and the batch supports the new method. Otherwise evaluate predicates directly through Evaluator.Predicate in order while using proven masks for actions.

On unproven graphs call the existing state and edge evaluators in order. Keep state lookup errors and cancellation observable. Leave the existing batch interface and mocks intact by making the new capability optional. No changes to SCC search or witness reconstruction.

### 8. Qualify before enabling

Measure discovery of eligible branches separately from speed. Require automatic coverage on Elevator Large, ReadersWriters and SingleLaneBridge before enabling by default. Target at least 20% lower median CPU on each against the same master build. Reject the fast path on any semantic mismatch.

Check controls for repeatable regressions. Document eligibility in `docs/architecture.md` and results under `experiments/`. Update Unreleased for a shipped speedup. Apply TLA-006 separately to the release suite.

## Assumptions validated

- **Confirmed for selected mappings.** The [experiment report](../../experiments/milestone-6.5/fairness-reuse/README.md) covers seven models. Elevator Large saved 53.9% CPU. ReadersWriters saved 49.1% and SingleLaneBridge saved 58.4%. The diagnostic outputs matched master. The [implementation report](../../experiments/milestone-6.5/generated-fairness/README.md) measures automatic matching separately.
- **Refuted for trace IDs alone.** `internal/compile/lower.go:272` marks named references only. Elevator’s compiled steps contained only Init and Next for 20 fairness columns. Quantifier expansion copies each template with its values at `internal/eval/fairness.go:53`.
- **Confirmed for discovery only.** A compiler probe collected resolved symbols before action expansion and compared fairness references against that set. All eight Elevator Medium templates, four ReadersWriters templates and three SingleLaneBridge templates had matches. DiningPhilosophers used a disjunction. Symbol identity alone cannot certify branch coverage or argument identity.
- **Confirmed for constant replacements.** ReadersWriters replaces NumActors with a definition of 3. SingleLaneBridge uses four definitions of literal sets. Check the binding at `internal/bind/bind.go:130` and follow replacement resolution at `internal/compile/bindings.go:120`. Test both accepted literal forms and rejected state-dependent replacements.
- **Confirmed for observed tags only.** A diagnostic worker compared every emitted slot with its first tag using `internal/value/value.go:40`. No tag changed across 230,899 emissions on Elevator Large, 59,674 on ReadersWriters or 20,181 on SingleLaneBridge. This cannot certify expressions on paths that never emit.
- **Refuted for arbitrary actions.** On master 6d89cc5, use initial x = 0, Next = B or A, weak fairness on A over x and eventual x = 1. With both actions assigning 1, the model passed with two states. With B assigning 0 and a constraint retaining only zero, it passed with one state. Inferring disabledness from admitted edges would allow a spurious stuttering failure. With B assigning TRUE, the checker exited 3 with incompatible equality operands. With identical actions and a one-state limit it exited 2. Adding strong fairness on A yielded the same four outcomes with two action columns. Preserve [earlier diagnostic counterexamples](fairness-guards.md) too.
- **Refuted for instance wrappers.** A base action assigns x to zero and y to one. A wrapper swaps both variables through INSTANCE. Starting at (1,0), the wrapped step stutters. With weak and strong fairness on that step, master passed eventual x = 0 with one state. See `internal/compile/bindings.go:131–141` for the differing resolution order. Pinned TLC 2.19 and Manyan 0.23.0 both reported a stuttering violation. This existing false pass conflicts with TLA-002 and TLA-015. See the reproduction below.
- **Confirmed for timing and ownership.** Search records every admitted transition synchronously at `internal/search/search.go:128`. Graph labeling starts after exhaustion at `cmd/gotla/main.go:152`. The worker can expose an ephemeral mask without changing search contracts.
- **Falsifier.** If matching labels require reinterpreting every action on each edge, the design loses its advantage. The hand-mapped runs refute that for selected models. If the proof cannot cover the targets safely, stop after shadow validation and reconsider the design.

### Reproduce the probes

Use the public modules and configurations from the report. In a diagnostic build, collect non-nil resolved symbols for transition references and call heads before resolution in `internal/compile/lower.go:177`. Ignore enabling probes. At `internal/compile/temporal.go:282`, check the fairness call head or reference against that set before expansion. Count templates once each.

To check tags, copy the first complete row before emission at `internal/eval/eval.go:443`. Count every ordinary Emit outside enabling probes and compare each slot with the first row using SameType.

For the four scalar probes use this module with the same configuration directives as Swap. Replace the body of B with each expression in turn. For the filtered case append CONSTRAINT Keep. For the limit case keep the original B and use `--max-states 1`. Repeat with the strong clause removed.

```tla
---- MODULE Probe ----
VARIABLE x
A == x'=1
B == x'=1
Keep == x=0
Next == B \/ A
Spec == x=0 /\ [][Next]_x /\ WF_x(A) /\ SF_x(A)
Goal == <> (x=1)
====
```

### Reference discrepancy on master

Save these modules separately as Base.tla and Swap.tla. Use SPECIFICATION Spec and PROPERTY Goal on separate lines in Swap.cfg.

```tla
---- MODULE Base ----
VARIABLES x,y
A == x'=0 /\ y'=1
====
```

```tla
---- MODULE Swap ----
EXTENDS Base
I == INSTANCE Base WITH x <- y, y <- x
Step == I!A
v == <<x,y>>
Spec == /\ x=1 /\ y=0
        /\ [][Step]_v
        /\ WF_v(Step)
        /\ SF_v(Step)
Goal == <> (x=0)
====
```

The substituted step preserves (1,0). Neither fairness clause requires progress because the action cannot change that state. Stuttering forever violates Goal. The results below hold for weak fairness alone, strong fairness alone and both together. Only the fairness operand changes across rows.

| Operand | gotla 6d89cc5 | TLC 2.19 | Manyan 0.23.0 |
| --- | --- | --- | --- |
| Step | Pass | Violation | Violation |
| I!A | Pass | Violation | Violation |
| `(y'=0 /\ x'=1)` | Violation | Violation | Violation |

## Project conventions to follow

- `AGENTS.md:11–16,51–64` and `go.mod:1–3` govern Go, formatting, vet, builds, package checks and local acceptance in steps 1 and 8.
- `AGENTS.md:32–35,52` and `docs/architecture.md:19–21` place mutable state in workers and graphs. Steps 2–7 retain package boundaries, small interfaces and contract tests.
- `AGENTS.md:71,108–111` governs comparisons and release notes in step 8. Existing FullNext tests and the recent label cache at 082aee4 remain regression controls.
- The change is synchronous and local. It needs no dependencies, service ports, migrations, external APIs or background jobs.

## Test plan

- **Unit.** Test resolved identity, nested shadowing, domain mismatches, multiple arguments, duplicate templates, scalar and composite bindings, collisions and cancellation. Cover 1, 2, 32 and 33 columns. Verify independent workers and unchanged plans.
- **Integration.** Run shadow labeling first. Compare every fact and edge against ordinary evaluation, including the first error. Test empty adjacency lists at the memory boundary, repeated destinations, known states, overlapping actions, backtracking, self-loops, no changing steps, late invalidation, scratch exhaustion and fallback. Test both successful and declined cache preparation, including small and single-variable graphs. Assert the optimized path actually ran on eligible cases.
- **End to end.** Extend `cmd/gotla/temporal_test.go:25,654,717`. Repeat all four probes with weak and strong fairness on the same action. Assert overlap reuse, constraint rejection, type rejection or invalidation, and no labeling at the state limit. Verify the swapped instance falls back and reports the reference violation after the separate fix. Exercise the weak and strong fairness matrix, passing and failing liveness, trace replay, safety, deadlock, filtered targets, VIEW, symmetry, invalid inputs and incomplete searches. Check unchanged inputs, exit codes, JSON, text and diagnostics. Use pinned verdicts independently of differential tests.
- **Performance.** Register independent tests and benchmarks in `internal/testcheck/workloads.json`. Repeat the report’s rotating process comparisons against master and Manyan with identical inputs and workers. Include tiny models, Sync-11, YoYo, safety-only workloads and the four release controls. Report CPU, elapsed time and peak RSS. Keep private evidence outside the repository.

## Risks and mitigations

The highest risk is suppressing an error on a different branch. Require the proof in step 3 and keep unmatched models on ordinary evaluation. Extra storage and matching work can erase savings on small graphs. Use the cap and measure fallback overhead. The linear merge needs two edge passes plus clearing touched slots. Materializing dense columns still costs time proportional to output size.

## Counterfactual

**Confirmed with gaps.** Steps 1–7 address semantic equivalence, independent testing and bounded fallback. Step 8 tests automatic coverage, CPU savings and unchanged release limits. The experiments establish potential savings only. Failure of either the proof or performance gate keeps the feature off.

## Implementation decisions

The approved implementation uses a complete assignment tail. Every successful path writes variable slot zero once after its final choice. The worker can therefore identify the branch by that instruction when it emits a row. There is no branch stack to unwind. Recursive probes run in a separate worker. The compiler declines paths that cannot prove this property, including paths with more than 64 variables.

The checker uses the run-local type check and requires 2 through 32 expanded actions. It bounds the mask storage and destination table together at 32 MiB. The [automatic comparison](../../experiments/milestone-6.5/generated-fairness/README.md) covers the three required models and additional controls.
