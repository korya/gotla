# Match TLC when comparing strings and tuples

Recover the missed invariant violations in [#93](https://github.com/korya/gotla/issues/93) while keeping strings and tuples distinct in the state graph. Preserve operand order and how the set was built so the evaluator can choose the comparison TLC uses.

## Follow-up

The [follow-up measurements](../../experiments/milestone-6.5/tuple-comparisons.md#stored-string-sets-and-cartesian-products) extend the original scope below. String probes now work on Cartesian products. Stored string sets use the pinned search order when the compiler has enough evidence. The two original three-string permutations now produce opposite verdicts.

## Approach summary

TLC can compare a tuple with the characters of a string. Reversing that comparison can raise an error. Even the same set can change lookup behavior after TLC sorts it and removes duplicates.

The compiler must preserve the distinctions it currently discards when expanding definitions. The evaluator will share one directional comparison across equality and finite set operations. Both execution modes will read the same immutable facts from the program. When a verdict depends on a mixed comparison we cannot justify, report an incomplete check at that expression. This limits coverage for some aliases but leaves state identity, hashing and trace storage intact.

## Out of scope

- Keep the CLI, configuration, grammar, public result schema and both frozen suites unchanged. Keep the existing Unicode policy for string operations.
- Leave general set equality, nested record equality, Cartesian product membership, symbolic domains and string indexing for separate work. Preserve existing behavior there and test for accidental changes.
- Keep the constraint and rendering investigations separate. No shared mutable metadata, changes to the state format or conversion of all strings into tuples.

## Plan

1. **Capture the failing models.** Add paired scenarios in `cmd/gotla/tuple_comparisons_test.go` beside `string_test.go`. Start with the [reference examples](../../experiments/milestone-6.5/tuple-comparisons.md) and both frozen sequence families. Record the base failure for each. Check the violated property, action, values and exit code against pinned TLC. Keep its evaluation errors separate from conclusive verdicts.

2. **Preserve comparison facts before expansion.** In `internal/compile/expr.go` and `bindings.go`, inspect the original operand before `resolve` replaces its reference. Keep the resolved body for existing structural checks. Record the use site separately from any shared definition. Include configured definitions, operator arguments, local bindings and forwarded expressions.

   Add optional immutable comparison data to `internal/program/program.go`, keyed by instruction index. Use separate keys for expression and action tapes. Record which operands can produce tuples, which can produce other mappings and whether lookup can follow construction order. Distinguish an explicit enumeration, an image, a filter, a union, a normalized source and an unknown source. Keep syntax nodes and symbol pointers in the compiler.

   Finish the analysis after `compiler.build` in `internal/compile/lower.go`. Join every possible writer in Init and Next, including alternative branches and generated choices. Propagate element facts through finite sets, bound variables and identity images. Resolve self-copies from seeded facts. Accept a tuple origin only when every possible mapping producer is a tuple. Allow text alternatives and check actual kinds at runtime.

   Use a bounded worklist with cancellation. Treat unresolved cycles, budget exhaustion and unmodeled writes as unknown. Analyze each projection and tentative assignment frame separately. In `internal/compile/enabled.go` and `internal/eval/enabled.go`, keep `ENABLED` and fairness writers separate from persistent state slots. Include composition stages and candidate reads. Use unknown when a projection cannot be mapped safely.

   Record facts for nested components by position, sharing descriptors for identical shapes. Join at each position independently. Bound the total descriptors and fall back to unknown on overflow. Do not infer inner tuple origin from the outer constructor.

   Analyze `ALIAS` separately. An unsupported display comparison falls back to concrete values and `_ALIASEvalError`. Preserve the verdict and exit status under the [trace contract](../acceptance.md).

   For shared definitions, prove fresh use only when no earlier evaluation could have normalized that set. Allow single-use helpers, direct tuple fields and branches with the same proven facts. Never infer freshness from the shape of the stored value. For conflicting alternatives, return incomplete only if evaluation reaches the affected mixed comparison.

3. **Compare a tuple with text in operand order.** Add a worker helper in `internal/eval/comparison.go`. Pass the comparison site, its facts and both evaluated values. Keep exact comparison for pairs that cannot contain a directional comparison. When both operands are proven tuples, compare lengths and then recurse by position, preserving operand order at every level. A nested tuple against a string follows the same rule as a direct pair. Stop before evaluating any later comparison after a decisive mismatch.

   For a proven tuple on the left and text on the right, check sequence keys and character count before elements. Walk Unicode code points in order without interning substrings. Compare each part with one character. Stop at the first difference and support nested singleton tuples within the evaluator's depth limit.

   Preserve errors and cancellation. Use `Worker.unsupported` with the original location for ambiguous mixed comparisons, including the reverse direction. Negate only a completed answer for `#`, `/=` and `\notin`. Route `internal/eval/eval.go`, `expression.go` and `dispatch.go` through the same rule for explicit equality. Keep `Worker.equal`, `Pool.Equal`, `Pool.Compare` and cache invalidation exact. Test language-level changes separately in step 5.

4. **Prepare one lookup for each finite right operand.** In `internal/eval/sets.go`, separate evaluation from probing. Leave ordinary sets on the existing paths when mixed comparison is impossible. For an affected inline set, evaluate every element once in source order before searching. Preserve later effects and errors even after an early matching candidate. Search in TLC order with the stored element on the left. Stop comparing on the first match.

   **Normalized lookup reverses the direction.** For a normalized singleton, compare the probe on the left against its only element. A tuple probe can match a string. A string probe against a tuple can fail. Treat an empty set as a miss. Apply this rule to proven normalized state sets and precomputed constants.

   Never substitute a linear scan or gotla's binary search for a mixed search in a larger normalized set. [Permuting three strings](../../experiments/milestone-6.5/tuple-comparisons.md#normalized-search) changed the TLC verdict. Return incomplete for order-dependent mixed searches until TLC's ordering can be established. Keep existing exact searches when the comparison cannot cross kinds, including inside tuples.

   **Preserve image order before sorting.** Both `collect` in `internal/eval/quantifiers.go` and `quantify` in `internal/eval/functions.go` finish with `Pool.Set`. Share ordered collection for affected images before that conversion. Check `internal/eval/expression.go:135-147` for ordinary, simple, range and multiple bindings. Reuse canonical contents only if order cannot matter.

   **A filter inherits the status after enumeration.** For a [filter over a finite enumeration](../../experiments/milestone-6.5/tuple-comparisons.md#filters-and-images), mark the result normalized. The equivalent identity image is fresh. Carry the distinction through both collection paths even if `Worker.filtered` returns the original handle. Keep the status unknown when the source enumeration rule is uncertain.

   For an enumerated union, evaluate both operands once. An empty left side inherits the right lookup. A nonempty left side needs the fresh union's order and duplicate checks. Support `s \cup {}` and homogeneous tuple unions. Stop incomplete for unproved mixed order or normalization. Never force an unbounded domain into a set.

   Share the prepared lookup across `\in`, `\notin`, `\subseteq`, membership in `SUBSET`, intersection and difference. Intersection and difference inherit both the left elements and the left normalization status. Carry this fact into subsequent probes, even when the inner operation compares only strings. Evaluate the right operand once even with multiple probes. Preserve the left traversal order where observable. Keep scratch local to the evaluation, bound storage by the collection limits and poll during long loops.

5. **Respect previous assignments.** In `internal/compile/lower.go`, identify the `Each` and `Bind` pair generated for assignment-shaped membership. Retain the original slot, right operand and continuation. At `internal/eval/eval.go` entry to that pair, check whether the slot is already bound. If so, test its value once, skip the generated bind on success and backtrack on failure. Otherwise check the domain before enumeration. Limit this change to affected finite sites and retain existing generator optimizations elsewhere.

   **Check normalization before emitting a choice.** TLC can [discard a tuple during enumeration](../../experiments/milestone-6.5/tuple-comparisons.md#enumerating-a-mixed-domain). Require the same surviving elements as TLC. Keep exact enumeration for proven homogeneous domains with compatible nested shapes.

   For an ordered pair of mixed elements, compare the later element against the first. If equal, retain only the first. If equivalent normalization is unproved, stop incomplete before emitting any choice.

   Preserve the source elements until this decision. Apply it at the original set producer on demand, before `Pool.FinishSet` can discard order. Cover image, filter and other bound domains in `internal/eval/functions.go` and `quantifiers.go`, including optimized enumerators. Never normalize an inline set for a direct membership test.

   For repeated explicit equality, compare the assigned value on the left. Distinguish explicit assignment, enumeration and `UNCHANGED` when emitting the action tape. Keep composition bookkeeping separate. Exercise Init, Next, backtracking and enabledness. Preserve the first bound value, undo depth and source step. Check all [assignment controls](../../experiments/milestone-6.5/tuple-comparisons.md#assignment-controls), including the difference between one and two distinct states.

   **Separate language change tests from state identity.** Follow the [direction controls](../../experiments/milestone-6.5/tuple-comparisons.md#change-tests) in `internal/compile/lower.go:164-180` and `expr.go:161-168,316-323`. Compare old against new for action brackets, occurrence subscripts, computed `UNCHANGED` and a prebound `UNCHANGED x` in Next. A prebound variable under `ENABLED` compares the tentative assignment against the old value. Preserve simple copies for unbound variables.

   Apply the same old-to-new subscript comparison to `internal/compile/enabled.go:19`, `temporal.go:281-285` and the change probe in `internal/eval/enabled.go:82-95`. Keep the original subscript order. Fall back to the expression when a slot shortcut lacks the required facts. Never substitute state identity for a language comparison.

6. **Check every execution shortcut.** Review `internal/optimize/paths.go`, `actions.go`, `dependencies.go` and `plan.go` against the program facts. Gate masks, field tests, lookup and call tests, direct sets and subset pruning before they can bypass the comparison. Keep the original instruction available as the fallback. Ensure forwarded operands retain their original comparison site.

   Reject cache reuse when equal keys could hide different tuple origins, lookup order or effects. Apply this to callers as well as the comparison itself. Check recursive calls, fixed values, invariant reuse and temporal predicates. Retain ordinary caches when the result is independent of those distinctions. Compare planned and ordinary execution before enabling each shortcut.

   **Check both fairness shortcuts.** `internal/compile/fullnext.go:8-43` checks only the outer kind. After step 2, clear unsafe `FullNext` flags before returning the program. Gate `Generation` in `internal/optimize/plan.go:305-314` with the same recursive proof. The tag check in `internal/eval/generated.go:24-37` cannot distinguish nested origins. Require exact comparison throughout the assignments and fairness subscripts or use ordinary pair evaluation.

7. **Qualify and document the change.** Run the test plan below. Update `docs/architecture.md` for the program facts, `docs/development.md` for supported forms and `docs/acceptance.md` for diagnostic and trace coverage. Record production results separately from the prototype in `experiments/milestone-6.5/tuple-comparisons.md`. Update `CHANGELOG.md` and refresh `README.md` with the measured build and PR link.

## Assumptions validated

- **A finished instruction identifies the lookup rule. Refuted.** The [instruction comparisons](../../experiments/milestone-6.5/tuple-comparisons.md#what-the-experiments-ruled-out) agreed despite different TLC outcomes. `internal/compile/expr.go:336-366` still has the original operand before lowering. Step 2 preserves it there.
- **Mapping shape alone proves tuple origin. Refuted.** The function and tuple control has equal entries but different results against text. `internal/program/program.go:194-231` exposes expression and action tapes. The frozen tuple variable has a tuple initializer and a self-copy. The image and union cases have a single tuple-set initializer. These permit the limited proof in step 2.
- **One directional rule covers the targeted operations. Confirmed for the tested cases.** The [live trials](../../experiments/milestone-6.5/tuple-comparisons.md#live-trials) recovered the remaining subset, intersection and difference misses. A later `PrintT(9)` produced one event for two probes. A later division by zero still failed.
- **The element always goes first. Refuted.** TLC uses the probe first for normalized sets. The [nested and stored cases](../../experiments/milestone-6.5/tuple-comparisons.md#normalized-search) also require comparison inside tuple pairs. Steps 2–4 cover these cases.
- **Falsifier.** Abandon this design if the target cases require merging string and tuple states or changing the equality used by state storage. The [frozen trials](../../experiments/milestone-6.5/tuple-comparisons.md#frozen-comparisons) recovered the target verdicts with unchanged storage. TLC also retained two distinct states in the reversed assignment test. The proposed compiler analysis still needs implementation tests.

## Project conventions to follow

- **`go.mod:1-3` and `AGENTS.md:52-68`.** Steps 1–7 use Go 1.27, the existing package layout, Go tests, formatting, vet, `checkci` and rebuilt CLI acceptance. No new dependency.
- **`docs/architecture.md:65,152-155,198`.** Steps 2–6 keep the program immutable and independent of syntax. Use `eval.New` as the control for `eval.NewPlanned`.
- **`docs/development.md:89-104`.** Steps 1 and 7 use shared contracts and real workers. Register independent tests and benchmarks in `internal/testcheck/workloads.json`. Keep fixture setup outside timed loops.
- **`AGENTS.md:70-78,121-127` and `docs/compatibility.md:28-52`.** Step 7 reports both suites, each changed case and the user-visible fix under Unreleased. Keep private evidence outside the repository.
- No migration, network service, port, background job or deployment changes apply to this local evaluator change.

## Test plan

| Layer | Scenarios and checks |
| --- | --- |
| Compiler | Distinguish equivalent instruction shapes with different origins. Cover constants, local reuse before and after cardinality, calls, overrides, tuple fields, self-copies, competing writers, recursion and exhausted analysis. |
| Evaluator | Cover empty, single, multiple, unequal and escaped characters, accents, nested tuples, nested functions and equal-length mismatches. Test both directions, all inequality spellings, functions with identical keys, records, model values and mixed element order. |
| Set operations | Use paired positive and negated predicates. Include empty sets, duplicates, image versus filter, stored sets, both union orders, powersets, multiple probes, intersection and difference. Verify later output, later faults and unreachable errors. |
| Direction | Require the [review examples](../../experiments/milestone-6.5/tuple-comparisons.md#normalized-search) for stored and inline sets, named constants, both image orders and nested probes. Exercise an identical slot in separate `ENABLED` and fairness frames. Test incomplete outcomes for both permutations of a larger normalized mixed search. |
| Optimization | Extend `internal/eval/plan_test.go:105-145` around sizes 8/9 and 11/12. Test small and large literal IDs, cached calls with identical entries, field access, repeated probes, cancellation and worker isolation. |
| Integration | Compare both workers on the same programs. Check counts, property, trace, model output, diagnostics and locations. Exercise action checks on known successors, deadlocks, fair loops, aliases, composition, symmetry and VIEW. |
| Generation | Test both element orders for a mixed generator and a quantified domain. Require one distinct state for the supported duplicate and two for the homogeneous control. Check nested duplicate removal and backtracking. |
| Fairness | Compare `x' = <<"a">>` and `x' = <<<<"a">>>>` in separate actions. Check occurrence labels, enabledness and errors against pair evaluation. Test both directions in all eight change controls. Disable `FullNext` and `Generation` independently and together. |
| CLI | Use `cmd/gotla/string_test.go:21-25` as the scenario pattern. Check text and JSON, exits 0/1/2/3/4, an existing output path with cause `write`, the `ALIAS` fallback, unsupported causes, malformed inputs and pending checks. Validate and format representative inputs twice. Recheck formatted models and saved PlusCal translations. Preserve source notices, metadata warnings, verdicts and exit statuses. Test a missing required translation. |
| Reference | Replay the original eight misses and three false alarms, the eight additional expanded alarms and ten equality rejections. Compare each recovered trace with TLC. Verify every new example with the pinned jar. Exclude TLC errors from verdict counts. |

**Score gate.** Compare the current remote base and candidate using `scripts/compatibility.py` on both suites. At `ecf6133`, the targets are at least 328/353 and 372/405. Require the named recoveries, no lost matches and no newly missed violations. Recheck every unscored change separately.

**Live gate.** Replay all [313 trials](../../experiments/milestone-6.5/tuple-comparisons.tsv) in both modes. Retain all 160 matches and recover the 18 incomplete calls, local definitions, conditionals, field reads and unrelated record cases. Require at least 178 of 182 conclusive matches with no false passes or false alarms. Only `unsupported-sort`, `p-morecprod`, `p-check-cartesian` and `p-check-cartesian-negative` may remain without verdicts.

Require the documented conclusive results for the additional assignment, normalized singleton, nested, image, filter, generator and change tests. Larger normalized mixed searches with unknown order must stop incomplete. Keep these additional controls outside both score denominators.

Report every conclusive gap, including the deliberate limit on larger normalized sets. Investigate any additional incomplete answer before accepting the scope.

**Performance gate.** Extend `BenchmarkMembership` and add compiler and comparison benchmarks. Cover ordinary models, large misses, early and late hits, multiple probes and mixed comparisons. Measure time, bytes and allocations. Investigate repeatable regressions against base before merging.

Run the four [TLA-006 workloads](../product.md#tla-006-performance) five times per tool on the same Mac with one worker. Compare base, candidate, Manyan, everystate and TLC with identical checks. Report median CPU, wall time and peak RSS per model. Apply both existing limits independently. Measure the new examples separately and exclude mismatched verdicts from speed comparisons.

## Risks and mitigations

- Losing construction order can hide an error. Check mixed elements in both orders before enabling a sorted lookup.
- A broad fallback can reject valid models. An unrelated record must have no effect on a proven tuple comparison. Report unresolved cases individually.
- Retained scratch space or repeated scans can increase memory and CPU. Keep ordinary lookup costs unchanged and release temporary references on every return.
- The optimizer can skip a fault or reuse an answer across different origins. Test both evaluation modes and disable the affected shortcut until they agree.

## Counterfactual

**Confirmed for the proposed scope.** Each success criterion has an implementation step and a check.

| Product requirement | Steps and evidence required |
| --- | --- |
| TLA-001, 004, 005, 017–020 | 1 and 7 preserve native use and existing files. Verify authoring and saved translations. |
| TLA-002, 011–015 | 1–6 recover named verdicts and replay counterexamples. Verify assignment order, distinct states and temporal loops. |
| TLA-003, 008–010, 016 | 3–7 distinguish unsupported comparisons from invalid inputs, preserve output order and retain the existing CLI error contract. |
| TLA-006 | 6–7 measure each workload and enforce both limits. |

## Open questions

No product decision is outstanding. The existing incomplete-check policy covers valid forms whose comparison behavior remains uncertain. See the [implementation results](../../experiments/milestone-6.5/tuple-comparisons.md#implementation-results) for measured coverage and remaining limits.
