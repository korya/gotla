# Apply configured predicates before exploring states

Gotla now resolves each configured predicate before opening its definition. This fixes the five false passes from [#92](https://github.com/korya/gotla/issues/92) and keeps configuration decisions outside the search loop. The [implementation results](../../experiments/milestone-6.5/configured-predicates.md#implementation-results) cover all 12 scored configuration gaps on [ce7174b](https://github.com/korya/gotla/tree/ce7174b).

## Approach summary

The previous binder followed operator replacements and then read the selected definition's body. It could discard a literal assignment at that last step. With `C == FALSE` and `CONSTANT C = TRUE`, the discarded value hid a violation at `x = 2`.

Keep the original request and record how the binder resolved it. A literal can satisfy the request or invalidate the configuration. An operator replacement can still require a state check even when its body is constant. The compiler uses that distinction to select when to check the predicate.

Keep the evaluator, search, trace format and CLI unchanged. A bounded inspection of property syntax adds work during binding and avoids running arbitrary expressions early.

## Out of scope

- Keep behavior selection, fairness, postconditions, aliases, symmetry and views on their existing paths. Guard against accidentally enabling them through a newly accepted assignment.
- Leave general constant evaluation, new operator signatures, duplicate assignment policy and additional TLCGet support for separate work.
- Preserve the frozen suites. Track the remaining rendering failures in [#94](https://github.com/korya/gotla/issues/94).

## Plan

1. **Reproduce the verdicts before editing the checker.** Add `cmd/gotla/configured_predicates_test.go` using `stage`, `testbinary.Candidate` and the existing CLI runner. Copy the minimal model from #92 into a temporary project. Assert the results below with both directive orders. Keep the original modules and configurations unchanged.

   Use `Init == x = 0`, `Next == x' = (x + 1) % 3`, `Check == x <= 1` and `Deny == FALSE`. Include `INVARIANT Check` in the constraint rows. Use `C` alone as the requested check in the other rows.

   | Directive | Assignment or definition | Expected gotla result |
   | --- | --- | --- |
   | Either constraint | `C == FALSE`, `C = TRUE` or `C <- Allow` with `Allow == TRUE` | Exit 1, `Check`, path 0 → 1 → 2 |
   | Either constraint | `UseC == C`, request `UseC` with `C = TRUE` | Same violation and path |
   | State constraint | `C <- Deny` or `C == x = 1` without an assignment | Exit 0, exhaustive, zero states |
   | Action constraint | `C <- Deny` | Exit 0, exhaustive, one state |
   | Invariant or property | `C = TRUE` overriding a false body | Exit 0, three states, `C` completed |
   | All four directives | `C = FALSE` overriding a true body, or a non-Boolean literal | Exit 3, configuration diagnostic, no trace |
   | Invariant | `C <- Deny` | Exit 1, invariant `C` at 0 |
   | Property | `C <- Deny` | Exit 3, trivially false property |
   | Property | `C <- D` with `D == 1 = 2` | Exit 1, initial property `C` at 0 |

2. **Bind assignments once in `internal/bind/assignments.go`.** Keep the immutable index from `internal/model/overrides.go` and the existing checks for signatures, cycles, duplicate settings and instance arguments. Reuse `find` and `Overrides.Lookup`. Preserve the full reference, including its path and substitution environment.

   Index the four predicate directives by resolved declaration at the first assignment that requires an exception. Limit the new level exception to Boolean literals on directly requested, unqualified, parameterless root definitions. Keep module settings, parameterized instances and unrelated targets under their existing checks. Avoid rescanning the configuration for every assignment.

   Apply an accepted assignment consistently to other uses through the same index. Reject a literal in a position that requires an operator, such as a shared `INIT` root. Test indirect uses in `Next` and in another invariant. Defer unsupported valid combinations before exploration if a consumer cannot honor the assignment.

3. **Resolve the directive in `internal/bind/bind.go` and a focused `internal/bind/predicates.go` helper.** Handle `CONSTRAINT`, `ACTION_CONSTRAINT`, `INVARIANT` and `PROPERTY` after duplicate and argument checks. Inspect the terminal assignment before requiring a definition body. Accept assigned constant declarations as well as definitions.

   Distinguish `TRUE` from `"TRUE"`, model values, numbers and sets using `settings.Literal`. Accept only Boolean true as a satisfied direct literal. Report other literal values with the original request name and the offending configuration span. Distinguish `C <- D` followed by `D = TRUE` from two consecutive operator replacements. Reject the latter for unqualified predicate roots, as TLC does.

   Keep a valid declaration location for satisfied requests. Add a small origin field to `model.Obligation` in `internal/model/model.go`. Use the zero value for ordinary expressions, with separate values for satisfied literals and operator replacements. Preserve `Request`, `Kind` and `Expr`. Give satisfied properties the initial role and satisfied invariants the invariant role. Keep constraints and named checks in source order, including the built-in deadlock check.

   TLC accepts `C(i) == FALSE` with `C = TRUE` for these four directives. Record this unsupported signature locally while continuing to build the assignment index. Keep the request pending and skip its unavailable body. Avoid returning early from `bindAssignments`. A missing index would bypass later validation at `internal/bind/bind.go:52–54`.

   Finish validating assignments, directives, instance arguments and missing constants before publishing the new deferred error. An independent configuration error takes precedence in either order. Preserve earlier deferred errors. Otherwise set `Model.Deferred` to an `unsupported` diagnostic naming the feature and request. The compiler stops before exploration.

4. **Keep static inspection separate from evaluation.** Run this inspection after `bind.Model` determines whether the model has behavior. Skip it for `ConstantsOnly`. Without behavior, preserve the existing `constant invariant is false` diagnostic for `K == FALSE` with `PROPERTY K`. Direct configuration assignments still follow step 3.

   In `internal/bind/predicates.go`, recognize literal Boolean leaves and configured literals through groups and unambiguous parameterless references. Follow the same binding decisions as the compiler. For ordinary constraints, reject a proven bare false value through such an alias. Preserve a replaced constraint as an executable filter.

   For initial properties, inspect top-level conjunctions and their parameterless aliases recursively. Reject an exposed literal false or a configured non-Boolean value, including inside a replaced property. Report the configured name and offending location. Stop at disjunctions, negations, calls with arguments, conditional expressions and temporal operators. Preserve the original expression and evaluation order. Leave arithmetic, effects and general Boolean evaluation to the existing engine.

   Keep the walk local to one binding. Track active references and reuse completed results only for equivalent contexts. Check cancellation on every visit. Never guess the value of a substituted reference. Preserve existing handling outside the supported shapes.

   Bound the work even when inspection emits no obligation. Follow `internal/compile/bindings.go:103–124` and `internal/compile/lower.go:659` with a separate budget of `1 << 18` visits per binding. Charge each node, reference hop and qualification segment. Cap nesting at 256 as in `internal/bind/bind.go:235`. Defer an explicit unsupported diagnostic on exhaustion.

5. **Lower obligations according to their origin.** In `internal/compile/lower.go`, skip satisfied obligations in the constraint, constant-only and ordinary check loops. Retain every request in the bound model. Keep named checks in `Program.Checks`. Never compile a shadowed body. Keep the constant-only workflow for models without behavior.

   With behavior present, emit a replaced invariant as a state rule even when its body has constant level. Keep replaced constraints in their original state or action lists. Pass executable properties through the existing `split` path. Retain initial predicates in `Program.Initial`. Leave ordinary constant invariants and temporal goals on their current paths.

   `internal/conformance/frontend/check.go:127–136,177–196` verifies every request. `survey.go:46–93` records source locations. Test both consumers with a satisfied literal. The experimental shortcut that omitted the obligation would lose this evidence.

6. **Qualify and document the implementation.** Run the checks and comparisons below. Update `docs/development.md`, `CHANGELOG.md` and the README with measured support and remaining limits. Include both comparisons and the checker PR link in that PR. Keep case-level evidence separate from verdict percentages.

## Assumptions validated

**The binding error explains the false passes.** [The reference walker](../../internal/bind/assignments.go#L38-L46) stops when a literal has no replacement target. [The binder](../../internal/bind/bind.go#L55-L69) then selects the body. The wrapper control already reads the override through expression compilation. The direct cases fail in both configuration orders.

**The compiler needs the origin of a predicate.** [Lowering](../../internal/compile/lower.go#L617-L625) currently moves a constant invariant into the checks that run before exploration. [Safety checks](../../internal/safety/safety.go#L16-L44) reject it there. Preserving the replacement recovered the two missing initial invariant violations.

**The frozen comparison supports a change confined to binding and compilation.** The [reproduction and measurements](../../experiments/milestone-6.5/configured-predicates.md) cover cumulative Go overlays on the same base. They establish targets for implementation. The production design still needs its own measurements.

| Experiment | Configuration matches | Default agreement | Expanded agreement |
| --- | ---: | ---: | ---: |
| Base | 31/43 | 328/353 | 372/405 |
| Resolve literal constraints | 36/43 | 333/353 | 377/405 |
| Include literal invariants and properties | 41/43 | 338/353 | 382/405 |
| Preserve replaced invariants | 43/43 | 340/353 | 384/405 |

The third overlay recovered five misses, two extra violations and five missing verdicts. No scored match regressed. All five misses produced the expected three states. The default and expanded suites overlap.

**An eager check of all constant expressions is unsafe.** The [TLC 2.19 property processor](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/SpecProcessor.java#L1299-L1396) inspects references and conjunctions separately. The broader sixth overlay earned the same frozen scores. Further live probes exposed six regressions for `PROPERTY C` with `C <- D`.

| Definition of D | TLC 2.19 | Third overlay | Sixth overlay |
| --- | --- | --- | --- |
| `1 = 2`, `IF TRUE THEN FALSE ELSE TRUE`, `~TRUE` | Initial violation | Initial violation | Input error |
| `FALSE \/ FALSE`, `~Allow`, `PrintT(42) /\ 1 = 2` | Initial violation | Initial violation | Input error |
| `FALSE`, `TRUE /\ FALSE`, `Deny` | Reject | Violation | Reject |

The third overlay also accepts the wrong outcome for nested false conjuncts. With `D = FALSE`, `E == x = 0 /\ D` and `C == E /\ x >= 0`, TLC rejects `PROPERTY C`. It accepts `C == E \/ x >= 0`. The distinction determines where step 4 stops. One boxed control reported the same state under different names. Preserve the configured name under TLA-016.

**An exposed reference can also hold a non-Boolean value.** With `CONSTANT D = 1`, TLC rejected `PROPERTY C` for `C == x > 0 /\ D` in either conjunct order. It also rejected the alias `E == D` in that position. It accepted `C == x = 0 \/ D`. Strings, sets and model values produced the same distinction.

**Falsifier.** Abandon the approach if recovering the five paths requires changing admission, or if ordinary initial checks must run before exploration. The third overlay recovered every path with unchanged admission and preserved the six initial failures. The broader approach failed the second test. No overlay implements the entire proposed combination.

## Project conventions to follow

- **`go.mod:1–3` and `docs/development.md:3–15`.** Use the existing Go module and Go 1.27. Step 6 runs formatting, vet and the uncached package checks.
- **`AGENTS.md:52–68` and `cmd/gotla/overrides_test.go:14–30`.** Use Go tests and the staged executable in steps 1 and 6. Keep tests independent of Java. Register benchmarks in `internal/testcheck/workloads.json`.
- **`docs/architecture.md:18–25,43`.** Steps 2 through 5 keep selection in binding and rule emission in compilation. No new dependency, CLI option, worker cache or search callback is needed.
- **`docs/development.md:189,233–245`.** Steps 2 and 5 preserve variable-free models and scoped selection from commit `d1c4172`. Reuse the index at `internal/model/overrides.go:89–118`. Keep the temporal caller at `internal/bind/bind.go:247–265` separate.
- **`AGENTS.md:70–78,124–129` and `docs/compatibility.md:28–52`.** Step 6 compares actual revisions, reports individual changes and updates Unreleased. Keep private measurements outside the repository.
- **`docs/architecture.md:11–25`.** This work has no migration, port, URL, service or asynchronous job. It changes an in-process model.

## Test plan

| Layer | Required checks |
| --- | --- |
| Binding | Extend `internal/bind/bind_test.go` with both orders, declared constants, direct overrides, terminal literals, invalid types, missing arguments, duplicate assignments and cycles. Check sibling instances, exact and module settings, shadowed names, cancellation and bounds. |
| Compilation | Test `internal/compile/lower_test.go` with and without behavior. Verify origin, rule lists, names and locations. Check that an overridden `PrintT` or division by zero never executes. |
| Validation order | Combine an unsupported assigned signature with a duplicate, invalid replacement, missing constant, unknown request or missing instance argument in both orders. Require exit 3. Keep exit 2 for the unsupported case alone. |
| Static inspection | Exercise a wide conjunction, a deep alias chain and repeated shared aliases. Check both sides of each limit and cancellation. Cover non-Boolean assignments in both conjunct orders, through an alias and behind disjunction. |
| Integration | Exercise `internal/conformance/frontend` with bindings, settings and survey facts. Keep assumptions, a second constraint, an independent failing check, deadlocks and a fair temporal property active. Check pending names after a state limit. |
| CLI | Run every row of step 1 in JSON and representative text cases. Assert exit status, exhaustion, counts, requested names, diagnostics and locations. Replay state values and incoming actions. Check one-state failures and a liveness loop. |
| Evaluation order | At zero, use `x > 0 /\ Assert(FALSE, "stop")` and `x > 0 /\ (1 \div 0 = 1)`. Both must report the first conjunct's failure. Test both orders of a bare false reference, the six replacement expressions above and nested aliases. Check emitted values separately. |
| Adjacent workflows | Exercise validation and formatting with the same module. Recheck a formatted copy with the original configuration. Preserve original bytes, comments and saved translation notices. |
| Unscored controls | Check both `root-POSTCONDITION-F-TRUE` and `root-POSTCONDITION-F-FALSE` plus their `Use` wrappers. Require exit 2 and the existing missing run observation diagnostic. Keep the variable-free test at `cmd/gotla/finite_test.go:2848,2861–2868`. |
| Reference | Replay the targeted cases with pinned TLC on one worker. Separate rejected inputs from completed verdicts. Check four direct parameterized cases for explicit incomplete results. Keep the frozen expectations unchanged. |

Run the full [package and local acceptance checks](../../AGENTS.md#check-a-change). Repeat the [base comparison](../compatibility.md#compare-a-checker-pr) with the default suite and `--suite score-v2`. Report new misses first, then recovered cases, regressions and changes without a TLC verdict. Reconcile any difference from the targets before submission.

Benchmark binding and lowering independently, including many directives and repeated aliases. Compare base, candidate, Manyan, everystate and TLC on the four [TLA-006 workloads](../product.md#tla-006-performance). Use five runs per configuration on the same Mac with one worker. Report median CPU, wall time and peak RSS per workload. Exclude differing verdicts and apply each existing limit independently.

## Risks and mitigations

- **A false pass hides a counterexample.** Require the path and verdict in each case. Never reject every empty search.
- **An alias resolves in the wrong instance.** Preserve the environment and path. Restrict static inspection to proven bindings. Retest the existing instance suite and temporal overrides.
- **Inspection changes effects.** Keep general expressions in their original order. Compare `PrintT` events independently. TLC can also print during preprocessing. Matching the verdict alone does not establish output parity.
- **An unsupported model looks invalid.** Use `Model.Deferred` and `internal/compile/lower.go:639–642` to retain pending checks. Check exit 2 separately from exit 3.
- **Large inputs multiply setup costs.** Bound syntax traversal, avoid repeated scans and measure allocations. The plan adds no new file access or external inputs.

## Counterfactual

**Confirmed for the planned scope.** Each acceptance criterion has an implementation step and a test. The mapping below describes coverage. The [measurements](../../experiments/milestone-6.5/configured-predicates.md#implementation-results) distinguish correctness from release qualification.

| Success criterion | Steps | [Product requirements](../product.md#acceptance-criteria) |
| --- | --- | --- |
| Preserve files and authoring workflows | 1, 6 | TLA-001, TLA-004, TLA-005 |
| Recover the five paths in either order, keep true empty searches and preserve remaining checks | 1–5 | TLA-002, TLA-011, TLA-012, TLA-014 |
| Distinguish violations, invalid inputs and incomplete runs under the requested name | 1–5 | TLA-003, TLA-008, TLA-016 |
| Preserve output order, fairness and liveness traces | 4–6 | TLA-010, TLA-013, TLA-015 |
| Match all 43 scored configuration cases without losing a prior match or the six initial failures | 1–6 | TLA-002, TLA-014 |
| Measure runtime and memory independently of correctness | 6 | TLA-006 |

## Decisions

The approved design keeps the current acceptance criteria. The checker records predicate origins during binding and preserves the evaluation order of executable checks.
