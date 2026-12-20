# Skip repeated successors in quantified actions

Let the optimizer prove when different witnesses of an existential action produce the same transitions.
Generate those successors once while evaluating every guard that could reveal an error.

## Approach summary

In Dispatch, any authorized worker can finish any job.
If the action records only the job, every authorized worker produces the same list of successors.
The optimizer can discover this separation through the existing dependency visitor.
The evaluator generates the list at the first successful guard and checks later guards in order.

Checking each source once saves guard work even if every guard fails.
Multiple successes also save repeated successor lists.
Separate changes reuse fairness results across module instances and simplify checked identity lookups.
The CLI, input language, search algorithm and completed verdicts stay unchanged.

## Out of scope

Keep native compilation, parallel search, cross-worker caches and new CLI options outside this work.
Defer nested quantifiers, arbitrary joins, reordering binders and deduplication across different actions.
Keep the current cancellation frequency and all approved product requirements.

## Plan

1. **Establish an independent baseline.** Add CLI cases in `cmd/gotla/quantified_actions_test.go` from the [public fixtures](../../experiments/milestone-6.5/quantified-actions/README.md).
   Establish expected outcomes by hand and compare the ordinary and planned workers.
   Dispatch has eleven jobs that can finish independently, so it reaches 2,048 states.
   Bad must fail when the guard reads key two, even after the first witness succeeds.
   Freeze exit status, property lists, state counts, error location and trace expectations before enabling any optimization.

2. **Separate dependency collection from eligibility.** Extend `internal/optimize/dependencies.go` with a bounded query for action operands.
   Reuse `dependencies.visit`, lexical binding rules and the six input slots of `program.Projection`.
   Keep the cost threshold in `internal/optimize/projections.go` specific to caching.
   Return either complete inputs or unknown. Discard partial results.
   Admit only literals, current slots, the two bound locals, direct unprimed saved arguments and pure scalar operations with known operands.
   Check every conditional arm. Follow each saved argument to its local within the action reset range.
   Prove the shared domain separately. Initially accept finite integer ranges with literal endpoints or checked constant addition and subtraction.
   Follow each `Fixed` operand through its defining expression in field A, including nested constants.
   Reject hidden reads, effects, cycles and exhausted budgets. Leave evaluation and errors at the original domain site.

   For a single key `Update`, visit the base, key and replacement separately.
   Reject references to the previous value through `@`, hidden reads, nested updates and unrecognized instructions.
   Keep existing cache policies unchanged. The visitor decides dependencies and the caller decides which reads are legal.

3. **Prove independence at each action.** Add `internal/optimize/quantified_actions.go` after jump threading in `internal/optimize/plan.go`.
   Store optional entries by `Each` instruction offset in `internal/program/program.go` on `Plan`.
   Each entry identifies the first assignment. The existing bound supplies the domain and ordered slots.
   Follow top-level alternatives from `Next` only. Require a unique entry with no earlier assignments or outer choices within the arm.
   Accept two scalar locals from one finite bound, an optional argument reset, consecutive guards and complete straight-line assignments.
   Require each state slot exactly once, followed by emission directly or through a forward jump.
   Reject conflicting plans, cycles, shared interior entry points, additional branches, composition and action changes inside the arm.

   | Expression | Allowed reads |
   |---|---|
   | Shared domain | Pure finite values independent of both locals, evaluated in the ordinary order |
   | Guards | Current state and first local only |
   | Assignment values | Current state and second local only |
   | Any unknown read | Reject the entire site |

   Exclude effects, sampling, register access, depth observations, primed arguments, constraints, action properties, symmetry, views and generated fairness observations.
   Reject any feature that can observe duplicate counts or individual bindings.
   Bound work separately using the existing site cap, 512 visits per candidate and 64 visits per program expression across candidates.
   Charge flow scans too. Poll cancellation during scans and return cancellation through `Analyze`.
   Exhausting a budget leaves unproved sites on the ordinary path.

4. **Generate one ordered list per eligible invocation.** Add `internal/eval/quantified_actions.go` beside `subset_actions.go`.
   Preserve the public behavior of `Worker.Next` for callers that count emissions.
   Give `cmd/gotla/main.go` an evaluator adapter implementing `search.Steps` only for ordinary full exploration with eligible plans.
   Keep the original worker for initialization, nested probes, fairness, composition and progress trials.
   Restrict the shortcut to the outer search invocation. Restore the mode on every exit.

   For each first local, run resets and guards in order, including after a successful witness.
   At the first success, immediately iterate the second local in its original order.
   Reset action arguments for each target and enter `walk` at the first assignment.
   Preserve the action ID, rollback depth, scratch lifetime and immediate context checks.

   Stop immediately on any callback error, state limit or cancellation.
   Never scan later guards before the first list finishes.
   For an empty domain or no successful guard, emit nothing.
   Keep the success flag local to this invocation. No table of seen successors is necessary.

   The first successful list preserves every distinct transition and its discovery order.
   Later successful lists repeat the same source, destination and action.
   The temporal graph can omit these repetitions because state predicates and occurrence labels then have identical inputs.
   Preserve duplicates inside the first list and across actions.

   Test the label budget against retained edges under `internal/temporal/graph.go:181-204`.
   A smaller graph may fit a resource limit that previously stopped exploration. Never reinterpret an interrupted run as complete.
   Document this limited change to graph multiplicity in `docs/architecture.md` before enabling it.

5. **Reuse projected fairness work independently.** In `internal/eval/enabled.go`, reuse worker buffers for projected rows, assignments and presence flags.
   Restore borrowed frames and clear references on success, cancellation, failure and early witness exit.
   In `internal/eval/labels.go`, extend caching only to direct permutations of all current slots.
   Validate width, uniqueness and bounds. Keep existing size, effect and graph exclusions.
   Save the caller’s read mask before building the projected row.
   Clear the construction reads immediately before the enabledness probe.

   Track only probe reads in projected coordinates and map them back before caching.
   Merge them with the saved mask on every exit. Never cache an error.
   Preserve conservative read masks and destination bits. Keep occurrence checks in their original coordinates.

   Reject computed projections, aliases between slots and uncertain dependencies.
   Keep the existing worker cache and expanded action columns.

6. **Specialize checked identity lookups independently.** Recognize a single scalar binder whose body reads exactly that local.
   Record eligible indexed functions in the immutable plan. Exclude recursion, local functions and prepared tables.
   In `internal/eval/indexed.go`, prepare the domain before evaluating the key, then use the existing membership check.
   Return the original key only after success. Preserve errors and cancellation.
   Keep the ordinary worker as the reference.
   Neither this structural test nor the runtime fairness read mask needs a second expression visitor.

7. **Measure and integrate each stage.** Compare reduction, projected scratch reuse, label caching and identity lookup separately and together.
   Keep each change independently removable. Publish public trials under `experiments/milestone-6.5/quantified-actions/`.
   Update the architecture, development guidance and Unreleased notes with the behavior that ships.

## Assumptions validated

- **Verified, dependency separation.** The visitor follows saved operands and checks lazy branches in `internal/optimize/dependencies.go:24-121`.
  It lacked a rule for updates. The [probe](../../experiments/milestone-6.5/quantified-actions/README.md) checked each operand separately.
  The hypothesis fails if changing the variable count breaks eligibility or either forbidden dependency survives.
  The compiler stores the definition in `Fixed.A` at `internal/compile/expr.go:114`.
  Tape inspection found named ranges in Dispatch and Bad and a subtraction in Sync’s upper bound.

  Cases 2 and 5 qualified. Cases 3 and 4 declined. All six matched baseline JSON and exit status.
- **Refuted, stopping at the first witness.** Bad returned a false pass with that shortcut.
  The revised probe continued checking sources and reproduced the original evaluation error.
  The evaluator iterates the first slot outermost in `internal/eval/functions.go:14-86`.
- **Verified, limited observability.** Search checks actions even on known states and records admitted edges in `internal/search/search.go:72-136`.
  The CLI wires these callbacks in `cmd/gotla/main.go:138-175`.
  The restrictions in steps 3 and 4 preserve the first occurrence and exclude observers of individual bindings.
- **Verified, prototype gains only.** The [measurements](../../experiments/milestone-6.5/quantified-actions/README.md) support separate choices for each optimization.
  The early Chang screen isolated scratch and cache costs. Step 7 must repeat both measurements with the final restrictions.
  Keep the existing visitor, label cache and indexed evaluator as separate owners.
- **Repository sweep.** Master `5ec849e` already reuses filters and invariants. Commit `a674724` supplies generated fairness observations.
  No open pull request overlapped this work at review time.
  Existing action analysis in `internal/optimize/actions.go:12` handles single-slot bindings.
  The optional plan entries leave other consumers and the search interface intact.

## Project conventions to follow

- **`AGENTS.md:11-18,54-62`** Use the pinned Go toolchain and the repository build, formatting, vet, package and acceptance commands in steps 1 and 7.
- **`AGENTS.md:25-35,51-52`** Keep worker state local, use real fixtures and register independent benchmarks in steps 1 through 7.
  Follow `internal/optimize/subset_actions_test.go:18,55` for Go tests and benchmarks.
- **`AGENTS.md:68-72`** Use pinned references and keep private evidence outside the repository in step 7.
- **`AGENTS.md:109-112`** Use the documentation exemption for this proposal and update the changelog for implementation in step 7.
- **`docs/README.md:9-16`** Update the owning guides in steps 4 and 7.
  No dependency, service, port, background job, database migration or release change is involved.

## Test plan

| Level | Scenarios and required evidence |
|---|---|
| Optimizer units, steps 2 and 3 | Vary state width, slot order, shadowing, hidden lazy reads, resets, missing assignments, multiple sites and exhausted budgets. Assert exact selected offsets and fallback. |
| Evaluator units, steps 4 through 6 | Compare full ordinary emissions with the expected first list per arm. Exercise zero, one and many witnesses, empty domains, early errors, cancellation, rollback and repeated worker use. |
| Integration, steps 3 through 6 | Compare roots, reachable rows, first parents, ordered distinct labeled edges, enabledness, occurrence labels and replayed loops. Use a local permutation fixture. Assert insertion and a hit after an irrelevant input changes, then a miss after a relevant change. |
| CLI, steps 1 and 7 | Run pass, violation, deadlock, invalid key, state limit and late guard error cases. Verify JSON, exit status, source locations, pending checks and traces. |
| Fallback, steps 3 through 6 | Exercise output, sampling, constraints, known-state action violations, generated fairness, views, symmetry, computed projections, invalid identity keys and recursive functions. |
| Benchmarks, step 7 | Register independent optimizer and evaluator tests and benchmarks in `internal/testcheck/workloads.json`. Record plan cost, allocations, guards and emissions. Measure eligible and ineligible actions. |

Keep package tests self-contained under `docs/development.md:13`.
For the separate external comparison, copy MCChangRoberts and set N to 4 in its configuration.
Test all 24 orders of its four state variables against ordinary evaluation.
The default N of 3 produces only 137 states, below the 256 required by `internal/eval/labels.go:94-101`.

Manually replay the first failing transition and the closing edge of a fair loop.
Run package checks and full acceptance against each rebuilt candidate.
On the same Mac, rotate master, candidate and pinned Manyan with identical checks and one worker.
Repeat Sync, Dispatch and Chang at multiple sizes, the public controls and both private workloads.

Report median CPU, wall time and peak RSS separately.
Require reproducible CPU savings on the intended workloads and both TLA-006 limits on every release control.
Repeat noisy regressions before deciding. Withhold any stage that changes a completed verdict or produces a sustained slowdown elsewhere.

## Risks and mitigations

An omitted dependency could silently turn an error into a pass. Reject uncertain sites and retain the late-error regression.
An observer might later expose transition counts. Require a new eligibility review whenever search adds a callback.

Large models could consume excessive analysis time. Bound every scan and avoid per-state allocation for reduction.
A stale projection could reuse an unrelated verdict. Test cache hits after changing each input and after worker reuse.

## Counterfactual

**Confirmed for planning.** Steps 1 through 4 protect TLA-001 through TLA-004 and TLA-008 through TLA-012.
Steps 4 and 5 preserve fairness and trace replay under TLA-013 through TLA-015.
Steps 1, 6 and 7 check diagnostics, CI outcomes and existing translated inputs under TLA-009 and TLA-016 through TLA-018.

Steps 2 through 6 keep the optimizations independent. Step 7 checks TLA-006.
Without a dependency proof, retain ordinary enumeration. Without measured savings, omit the corresponding optimization.

## Implementation status

The approved search adapter omits repeated successor lists only at proven sites.
The [implementation measurements](../../experiments/milestone-6.5/quantified-actions/implementation.md) separate the four optimizations and their combined effect.
No product requirement changed.
