# Milestone 5. Check liveness and fairness

**Approved and implemented.** The [results](../../experiments/milestone-5/results.md) cover all 26 previously missing public verdicts. The implementation refines strongly connected components for strong fairness. This replaces the combination search proposed in step 5.

The original plan below records the starting point at `f8fb0df`. Keep the safety checker and add a separate cycle search that explains which fair behavior violates a property.

## Approach summary

The compiler will separate fairness assumptions from properties the user wants to check. Search will record admitted transitions only when a property needs temporal analysis. After safety succeeds, the evaluator will label states and transitions with the facts each property needs.

A generalized Büchi monitor tracks which obligations remain on a path. The temporal engine pairs each model state with the monitor state and looks for a repeating walk that satisfies every fairness assumption. A failure includes the path into that walk and the state where repetition starts. This design spends memory on edges and monitor states while leaving safety runs free of graph storage. It relies on finite action evaluation and on keeping a progress trigger separate from the start of the repeating walk.

## Out of scope

- Defer arbitrary nested temporal formulas, temporal quantification and unrestricted enabledness. Unsupported requests must identify the missing feature and exit 2.
- Keep the current CLI, JSON version, one worker, exact state identity and breadth-first safety order. Leave native code generation and state reductions aside.
- Milestone 6 owns both performance limits across four workloads and the macOS release. Milestone 7 owns formatting and PlusCal translation. Use the saved Switch translation unchanged.

## Plan

### 1. Pin the verdicts and protect existing behavior

Use `f8fb0df` as the baseline for all source references and measurements. Preserve the [reviewed expectations](../../testdata/expected/public.json), [binding facts](../../testdata/frontend/public.json) and [current safety checks](../acceptance.md#evidence-available-today). Start with independent tests for the [negative controls](../../experiments/milestone-5/probes.md) and raw trace validation in `cmd/reference`.

| Case | Required outcome |
| --- | --- |
| Progress, service always enabled | Base fails. Weak and Strong pass. |
| Progress, service available on alternating turns | Base and Weak fail. Strong passes. |
| Mixed | Correct passes under FairSpec. WrongStart and WrongStep fail during safety. NoFair violates Correct by stuttering. |
| Quiet | Stutter forever with no explicit successor and deadlock checks off. |
| Switch | TypeOK passes. NeverSet fails at the assignment. Termination fails by repeating the initial state. |
| EWD840 | Pass all five names over 302 distinct states, including Liveness and every component of TDSpec. |

Keep the compiler guard active until the whole path can produce a verdict. Test each new component directly before enabling it. Add each critical package and workload to both registries as it lands.

### 2. Compile the supported fragment

Keep the existing parser and binder. `internal/bind/bind.go:168-172,206-261` already separates components while retaining names and instance environments. In `internal/program/program.go` add optional temporal data with source locations, expression indices, action entry points, projections and separate assumption and property lists.

Extend `internal/compile/lower.go` and add `internal/compile/temporal.go`. Preserve existing initial, invariant and action rules. Lower conjunctions through the existing split. Keep one configured name across all its components. Compile the following pure forms after resolving aliases and substitutions.

| Source | Compiled meaning |
| --- | --- |
| `<>Q` | Eventually a state satisfies Q. |
| `P ~> Q` | Each state satisfying P requires Q then or later. Both operands are state predicates. |
| `WF_v(A)` and `SF_v(A)` in the behavior | Restrict the behaviors that can refute a temporal property. |
| The same forms in a property | Check fairness itself under the behavior assumptions. |

Validate all components before evaluating assumptions or emitting events. Preserve the existing incomplete result for unsupported forms, including effects inside temporal predicates, fair actions or projections. Support pure temporal checks alongside existing output from ordinary safety evaluation.

Keep Init and Next at step IDs zero and one. Compile their entry points before fair actions and suppress trace labels for enabledness searches. Test a fair action with named alternatives against `internal/compile/lower.go:172-180,348-349` and `internal/eval/eval.go:239-249`.

Validate behavior fairness even when every requested check concerns safety. Such runs need no graph. Fairness never hides a finite safety failure, even when the failing prefix has no fair continuation.

Handle membership in `Nat \ {0}` in `internal/compile/expr.go:234-251` without materializing Nat. Start with a natural number base and a finite literal exclusion set. Evaluate the tested expression once, preserve negated membership and keep unbounded enumeration unsupported.

### 3. Compute enabledness and occurrence independently

First fix [stale primed arguments](../../experiments/milestone-5/probes.md#stale-values-between-choices) in a separate evaluator change. In `internal/eval/eval.go:125-137,252-257,297-306,363`, undo cached candidate values when either a split or a quantified choice backtracks. Preserve valid earlier bindings, lazy evaluation and ordered events.

Require both workers to reach two states in all four safety controls before reusing enumeration. With Next fixed to stuttering, both checked fairness strengths must fail for both branch orders and the membership variant.

Add a worker operation in `internal/eval` for the question “Can A change v from this state?” Reuse finite action control flow, guards, branching, rollback and value equality. Stop at the first successful changing assignment. Exhaust the alternatives before declaring the action disabled. Never restrict this search to Next, retained edges or model constraints.

Compile a separate assignment frame for each fair action. Use slots in its defining module for supported variable or tuple subscripts. Map the current state through the instance bindings, retain constant substitutions and bind the prospective values in that frame. Require sufficient assignments to evaluate the subscript and every guard. Report unsupported forms as incomplete when the evaluator cannot decide them.

For occurrence, evaluate A on the actual state pair and compare the two projected values of v. Reuse `Worker.Pair` and the post-state rules in `internal/compile/expr.go`. A transition can satisfy several actions. An unchanged projection never counts, even if another variable changes.

EWD840 provides the decisive integration test. The imported DetectTermination action sets an abstract flag and preserves active. The caller computes that flag from several variables. Enabledness must consider the abstract assignment even when no immediate concrete step realizes it.

### 4. Capture the model graph only for temporal work

Extend `internal/search/search.go` with an optional recorder in `Checks`. Define its contract at the consumer. Implement a compact adjacency table in `internal/temporal/graph.go`. Wire it in `cmd/gotla/main.go` through callbacks.

1. Keep the current order for constraints, discovery, state predicates and action checks. Count generated successors for deadlock detection before filtering.
2. Register each admitted seed and every fresh vertex. After safety succeeds on a candidate, record each admitted edge with source ID, destination ID and action ID. Include self-loops, parallel actions and edges to known states.
3. Generate implicit stutters in the temporal graph reader for both supported behavior forms. Include isolated vertices. A stutter contributes neither a generated successor nor a distinct state.
4. After exploration, label the graph through injected predicate, pair and enabledness operations. Reuse one table of pure facts across checks. Finish every action enumeration before invoking another on the same worker.

Keep only IDs, offsets and fact bits in the graph. Copy the source row before looking up the destination when storage reuses its decode buffer. Keep the worker's value pool and store alive through trace rendering into owned values.

### 5. Search for a fair repeating walk

Implement `temporal.Check(ctx, graph, monitor)` in `internal/temporal`. Accept a read-only graph of labeled vertices and edges. Return a completed obligation, a witness of IDs and edges, or an error. Tests supply graphs directly. The engine has no dependency on search, storage, evaluation or the CLI.

Build one monitor for the behavior assumptions and the negation of one property component. Evaluate state tests at the source of each step, including the closing edge. The monitor can choose when to start its repeating suffix. Only that suffix earns acceptance marks.

| Condition | Requirement on a counterexample |
| --- | --- |
| Violate `<>Q` | Q stays false from the initial state onward. |
| Violate `P ~> Q` | Choose a state with P and without Q. Remember that trigger and forbid Q forever, including before the suffix. |
| Assume weak fairness | Mark an edge when A is disabled at its source or the edge takes A with a changed subscript. Require that mark infinitely often. |
| Assume strong fairness | Choose either infinitely many changing occurrences or permanent disabling from the suffix onward. |
| Violate weak fairness | Throughout the suffix A stays enabled and no changing occurrence happens. |
| Violate strong fairness | Forbid changing occurrences throughout the suffix and require infinitely many enabled states there. |

A trigger can precede permanent disabling. A two-state example exposes the distinction.

```mermaid
flowchart LR
    A["x is false · request starts · A enabled"] -->|"A changes x"| B["x is true · request still pending · A disabled"]
    B -->|"stutter forever"| B
```

Here `~x ~> FALSE` fails under strong fairness on A. The initial request remains unanswered. The repeating state disables A, so this behavior is fair.

Explore reachable pairs of model ID and monitor state from every initial ID. Keep separate parents for different monitor histories. Process strong fairness choices one combination at a time. A common suffix can start after the last transient enabling among all permanently disabled actions.

Use an iterative search for strongly connected components. Accept only a cyclic component in the suffix with an internal edge for every required mark. A singleton needs a self-loop. A loop with no required marks still needs an edge. Applying the disabling restrictions before component search preserves fair subcycles.

### 6. Reconstruct and check the witness

Follow product parents to the chosen component. Join representative marked edges with paths inside that component and close the walk. Keep the closing edge through validation. A single simple cycle can miss a required mark.

Recheck the projected prefix, every step, the closing edge, all fairness assumptions and the failed property against the graph facts. Use direct loop semantics independent of monitor acceptance. Treat an invalid witness as an execution error. Propagate cancellation and detected limits separately.

Extend `internal/trace/trace.go` to render ordered IDs with their incoming actions. Share row conversion with finite traces. Collapse redundant implicit stutters while preserving the loop entry and recheck the result. Use the existing `internal/result/result.go:29-33` representation.

- Align each state with its initial predicate or incoming step and source location.
- Set `trace.loop` to the one-based destination of the closing edge. Keep zero for finite witnesses. One state with loop 1 means indefinite stuttering.
- In `internal/report/report.go:33-43,112-113`, show the target in text and encode the actual integer in JSON. Keep internal IDs private.

### 7. Make the final verdict depend on every requested check

In `internal/search/search.go:121-151`, call an injected completion operation on exhaustion when the program requires temporal checks. Require the recorder and completion operation together for that path. Missing wiring must fail. Preserve the existing result for safety alone and early safety failures.

Coordinate completion in `internal/app/check` with typed callbacks supplied by `cmd/gotla/main.go`. Run the temporal obligations in configuration order. Reuse existing diagnostics and event handling. Remove the blanket rejection in `internal/compile/lower.go:263-272` only when these paths work together.

| Outcome | Accounting |
| --- | --- |
| Pass | Exhaust the frontier and every monitor. Complete all requested names. Count admitted model states only. |
| Early safety failure | Preserve the current failed name, pending names and finite trace. Skip cycle search. |
| Temporal failure | Report kind `temporal`, the configured name and validated loop. Complete the failed name and fully discharged checks. Leave unresolved names pending. |
| Interrupted, unsupported or limited | Return exit 2 with cause and prior events. Keep the existing conservative pending list on aborted runs. Never publish a partial witness. |

Never count assumptions as requested checks. Preserve the built-in deadlock name collision rule. Keep `exhaustive` true only on a pass. Preserve located input errors, execution errors and write failure precedence.

### 8. Replace deferral expectations and publish results

In `cmd/reference/frontend.go:187-233` route all 13 cases through `compare.Match` and `replay.Check`. Retain unknown-case rejection and `completePending` for interrupted safety checks. Update `cmd/reference/frontend_test.go` to reject stale incomplete answers.

Add a real binary test for the twelve local temporal configurations beside `cmd/reference/safety_test.go`. Keep the focused safety suite. In `cmd/gotla/finite_test.go:90-100,318-325` move the preflight failure to a genuinely unsupported formula. Check the supported version against both execution paths.

Record verified counts, replay examples, component timings, allocations and safety regressions under `experiments/milestone-5/`. Update `README.md` and the acceptance, architecture, development and plan documents after the gates pass. Keep full reports outside the repository.

## Assumptions validated

The first design assumed ordinary successor generation could answer every enabledness question. [The probes](../../experiments/milestone-5/probes.md) ruled that out. The revised design fails if the recorded facts lose a required fair behavior or admit an unfair witness.

| Assumption and initial confidence | Finding |
| --- | --- |
| Verified. Binding separates assumptions and requested checks. | Confirmed in `testdata/frontend/public.json:610-645`. TDSpec contributes initial, action and fairness components. |
| Risky. Existing safety lowering covers EWD840 unchanged. | Refuted at `EWD840.tla:12:29`. A temporary membership change recovered 302 states and 1,809 transitions with original inputs. Step 2 addresses it. |
| Risky. Enumerating concrete successor rows suffices for enabledness. | Refuted by the [abstract variable probe](../../experiments/milestone-5/probes.md#a-variable-defined-by-an-expression). TLC confirmed the projected interpretation for the tested cases. Step 3 limits support to decidable finite frames. |
| Risky. Existing rollback preserves primed arguments across choices. | Refuted for disjunction and membership. A disposable build that invalidated cached values after rollback matched TLC on all four safety controls. |
| Risky. A progress trigger can coincide with permanent disabling. | Refuted by a two-state TLC trace. Separate trigger and suffix positions matched direct enumeration in 1,676 bounded comparisons. |
| Plausible. A labeled graph suffices for the selected fragment. | Confirmed on the six service scenarios and EWD840 with hand-derived facts. Removing System fairness exposed both failures separately. Steps 3 and 6 still need native integration tests. |

The revised design survived those counterexamples. The experiments establish feasibility for these inputs. They leave implementation correctness, trace generation and performance for the tests below.

## Project conventions to follow

- **`go.mod:1-3`, `docs/development.md:3-13`.** Steps 1 through 8 use Go 1.27, standard Go tests and the existing root commands. Run `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci`.
- **`docs/architecture.md:61-67,134-148`.** Steps 2 through 7 keep engine dependencies one-way. The command wires typed operations. Use consumer interfaces and doubles for replacement tests.
- **`docs/development.md:15-36`, `docs/architecture.md:447-464`.** Register new dependencies in `internal/archtest/packages.json`. Extend `TestCheckerIsolation` and register critical tests and benchmarks in `internal/testcheck/workloads.json` throughout steps 1 through 8.
- **`docs/acceptance.md:5-39`, `docs/development.md:38-59,147-158`.** Steps 1 and 8 build the binary and use the documented acceptance, front-end and reference commands. Keep private evidence local.
- **`.github/workflows/ci.yml:12-53`.** Step 8 keeps the Go package job independent of Java and Docker. Public comparisons run separately on master.
- **`docs/architecture.md:316-331`.** Steps 4 through 7 run synchronously inside one CLI process. No database migrations, ports, new services or background jobs apply.

The history through `f8fb0df` includes the interpreter work in `318f7e9` and the measurement change in `300e450`. The branch and caller sweep found no competing temporal implementation. Keep the existing replay rules independent of production code.

The direct callers of `search.Explore` are `cmd/gotla/main.go:86`, `cmd/gotla/counter_test.go:80` and the search tests. Keep their safety call shape. The packed double at `cmd/gotla/counter_test.go:46-72` reuses its lookup buffer. Reuse that double to test graph labeling.

## Test plan

### Unit and contract tests

| Package | Required evidence |
| --- | --- |
| `compile` and `program` | Compile prepared models with aliases, substitutions and separate roles. Check source ownership, incomplete forms, negative integers, zero, positive values and single evaluation of membership. |
| `eval` | Exercise partial assignments, changed projections, overlapping actions, aliasing, false guards, backtracking and cancellation. Compare baseline and planned workers. |
| `search` and `store` | Cover multiple roots, excluded seeds, known and excluded destinations, explicit loops, duplicate edges, zero admitted roots and deadlock before stutter. Check exact limits and missing callbacks. |
| `temporal` | Use prepared graphs and a substitute reader. Cover empty graphs, singleton loops, fair subcycles, separate acceptance cycles, multiple strong assumptions and identical model IDs with different histories. |
| `trace`, `result` and `report` | Check owned values after scratch reuse, noninitial loop targets, repeated vertices, initial stuttering and aligned source locations. Verify both formats. |
| `app/check` | Substitute completion, cancellation and fault callbacks. Check all five outcomes and exact name partitions, including mixed properties and `@deadlock`. |

Repeat the [bounded enumeration](../../experiments/milestone-5/probes.md#independent-checks-of-the-monitor) independently in Go. Compare existence of violations and replay every returned witness. Reject an invalid closing edge, an unfair loop, a missing mark and a witness that satisfies the property. Accept alternate valid witnesses.

### Integration and end-to-end checks

Run both workers on the same compiled models. Compare counts, verdicts, diagnostics, ordered events and valid witnesses. Exercise direct INIT and NEXT, constraints hiding an enabled action, an imported expression and the delayed trigger. Repeat EWD840 without System fairness in disposable copies, checking each property separately.

Add a test-only replay helper for those EWD840 variants in `cmd/reference`. The existing `internal/conformance/replay/replay.go:42-100` covers small fixtures and has no EWD840 rule. Decode the raw states and steps before normalization discards source information. Independently generate the three-node initial states and legal transitions from the pinned definitions, including stutters.

Check every state pair, including the closing edge, and verify the incoming action locations. For Liveness, find a terminated state after which detection stays false. For TDSpec, recompute active and detection on each state. Require continuous enabledness on the loop without a changing detection step. Reject a corrupted projection, edge or source location.

Cancel during labeling, component search and reconstruction. Check state limits at capacity and on a fresh successor. Exercise output limits and write failures. Require no events on unsupported preflight and no duplicate events from analysis or replay.

Use the [acceptance commands](../acceptance.md#run-a-candidate) from the repository root. Rebuild the candidate for the tested revision. Keep the [front-end comparison](../development.md#test-the-native-front-end) separate.

| Gate | Required result |
| --- | --- |
| Focused safety plus local temporal tests | 58 existing trials and 24 additional trials, with raw JSON assertions |
| Local acceptance | 82/82 |
| Public acceptance | 86/86, including both EWD840 trials |
| Full acceptance on the development Mac | 90/90, including both private workloads |
| Front end | No gaps in local, public and full comparisons. Require actual verdicts for every formerly deferred model. |
| Pinned public references | No unexplained differences. Preserve all reviewed expectations. |

Manually inspect the alternating weak service trace and the Switch stutter in text and JSON. Follow the closing step and compare with the pinned TLC behavior. Check unchanged input hashes and verify the passing and failing native examples on macOS without Java or Docker.

### Benchmarks

Build fixtures outside `b.Loop`. Measure compilation, enabledness, pair tests, graph recording, fact evaluation, monitor construction, component search, witness reconstruction and reporting independently. Use prepared sparse and dense graphs for temporal work. Verify processed vertices, edges and marks so an empty run fails.

Follow `docs/development.md:27-36` for five measurements on the same idle Mac. Record time, bytes and allocations per operation. Compare safety runs with `f8fb0df`, including the nil recorder path. Record graph size, product size and peak RSS separately for EWD840. Investigate regressions before merging.

## Risks and mitigations

- **False passes.** Missing edges, skipped assumptions or early completion can hide failures. Use negative controls for both EWD840 properties and refuse incomplete wiring.
- **Exponential time.** Each strong assumption adds a binary choice. Process combinations lazily, poll cancellation throughout and discard each product before the next.
- **Memory growth.** Graph storage scales with admitted transitions and labels. Check sizes before allocation and report detected exhaustion as incomplete. State limits count model states only. The operating system can still terminate the process first.
- **Misleading traces.** A valid model path can have the wrong monitor history. Recheck the actual loop and keep independent acceptance replay.
- **Unexpected effects.** Model output during fact evaluation could depend on traversal order. Reject effectful temporal forms before execution. Keep the existing output path for safety checks.

The checker gains no external execution or network access. The new resource risk comes from model-controlled graph size and fairness choices.

## Counterfactual

**Confirmed for the proposed scope.** Each [Milestone 5 criterion](../plan.md#5-check-liveness-and-fairness) has an implementation step and a rejection test. The baseline at `f8fb0df` failed the temporal gates.

| Requirement | Steps and evidence |
| --- | --- |
| TLA-001, TLA-002 and TLA-004 | Steps 1, 7 and 8 check unchanged projects, reference agreement and native execution. |
| TLA-003, TLA-008, TLA-009 and TLA-016 | Steps 2, 6 and 7 preserve preflight, error locations, cancellation, output failures and named outcomes. |
| TLA-010 through TLA-012 and TLA-014 | Steps 4, 6 and 8 retain counts, events, safety order, deadlock behavior and finite traces. |
| TLA-013 | Steps 3 through 5 distinguish all six service outcomes and the two roles of fairness. |
| TLA-015 | Steps 5, 6 and 8 reconstruct and independently replay every temporal failure. |
| TLA-017 and TLA-018 | Steps 1 and 8 check the three Switch configurations and implicit and explicit invocation. |
| Module isolation and TLA-006 preparation | Steps 1, 4, 5 and 8 protect boundaries and measure separate components. Milestone 6 still must meet both limits on every workload. |

## Approved scope

Milestone 5 supports the pure formulas in step 2. Effects inside temporal expressions remain unsupported to preserve ordered model output. Broader temporal logic and effect ordering need separate reference cases.
