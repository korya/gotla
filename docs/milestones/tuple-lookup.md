# Check string products and stored string sets against TLC

Extend the [#93](https://github.com/korya/gotla/issues/93) fix from v0.8.0 to stored sets and Cartesian products. The initial prototype passed models that violated their invariants. The [integrated results](../../experiments/milestone-6.5/tuple-comparisons.md#integrated-lookup-results) record the fixes and remaining limits.

## Approach summary

A string can stand for a tuple of characters during a product membership test. The worker evaluates every factor once and tests its type only when a character reaches it. Order can affect a choice inside a factor, so the compiler must request ordered iteration even without a printer.

For the opposite direction, TLC searches a stored string set by comparing a tuple with the midpoint. It sorts whole strings by the order in which it interned them, then compares the probe by length and character ranks. The compiler must therefore visit the domains of each set image before its body, even in an unused definition. Share the resulting ranks with rendering while keeping state identity and the canonical set order unchanged. When the worker needs an unknown rank, return an incomplete check. This sacrifices coverage to avoid guessing a verdict.

## Out of scope

Leave integer `SortSeq`, general set and record equality, mixed domain enumeration and wider Unicode compatibility for separate work. Keep the CLI, file formats, state keys, frozen suites and release limits unchanged. Do not introduce a cache for sorted sets.

## Plan

1. **Preserve the failing inputs.** Add the [seven image cases](../../experiments/milestone-6.5/tuple-comparisons.md#a-set-image-changes-an-unrelated-lookup) to `cmd/gotla/tuple_comparisons_test.go`. Add the [reserved names](../../experiments/milestone-6.5/tuple-comparisons.md#reserved-names-in-a-stored-set) as separate controls. Run each case with and without printing. Check the initial trace, property, printed order and process status. Add the [product controls](../../experiments/milestone-6.5/tuple-comparisons.md#what-a-product-factor-observes), including both orders of the choice domain. Record TLC errors separately.

2. **Compute ranks in two passes.** In `internal/compile/rendering.go:72`, keep identifier and numeral discovery in parser order, including the standard module tables. After scanning the imports, intern `SF_`, `WF_` and `LAMBDA` in that order unless already present. Collect quoted values separately from the whole module tree. Use the child links in `internal/syntax/tree.go:66`. For an image, visit all bounds from left to right before its first child. Apply this rule recursively.

   Visit ordinary children in source order for reviewed constructs. Preserve first occurrence, including repeated tokens and names that also appear as literals.

   Bound traversal by the syntax tree size and check cancellation during long walks. Use an explicit stack or a checked depth limit. Where syntax, imports or literal decoding leave the relative order uncertain, retain only the proven prefix. Never assign ranks to later values across that gap.

   Apply the character restriction before publishing either table. [Punctuation in a choice](../../experiments/milestone-6.5/tuple-comparisons.md#unknown-order-must-stop-the-producer) bypassed a check limited to the final lookup. Neither `internal/value/order.go:43` nor an untracked iterator may recover an unproved rank. A known but unranked literal can leave the relative order of later known values intact. Distinguish that case from a missing subtree. Test the shared table against rendering controls before enabling new searches.

3. **Limit rank use to eligible comparisons.** Keep the prototype's immutable ranks in `internal/program/comparison.go`. In `internal/compile/comparison.go:367`, skip configured assignments and user imports for the new lookup. Reject uncertain module order, including unreviewed nested modules and companions. In `internal/compile/lower.go:677,712`, apply the same rule to checking and alias programs. Reuse existing rendering ranks only with equivalent evidence. A simple lookup without ordered producers must leave rendering tracking disabled.

   **Preserve order before the lookup.** Reject the [global ordering trigger](../../experiments/milestone-6.5/tuple-comparisons.md#avoid-ordering-unrelated-domains). It broke MCPaxosTiny. Record which bounds require ordering on the comparison plan, leaving unrelated quantifiers untouched. For programs with mixed lookups, cover image and choice bounds, including helpers and values computed before a probe. Include prebound action probes even when lowering removed the membership instruction.

   Use a shared helper in `internal/eval/functions.go:36` and `internal/eval/quantifiers.go:57` before visiting a marked domain. Preserve existing rendering requests. For untracked string domains, return a temporary view sorted by the same whole string ranks as step 4. Keep range and singleton traversal unchanged. Do not assume lexical order when evidence runs out.

   Inspect `internal/eval/expression.go:153` and `internal/optimize/plan.go:19` for shortcuts that skip iteration. Fall back to the ordinary iterator for affected groups. If an unsupported domain can change the result, stop incomplete before choosing a witness or emitting affected events. Compare both workers with and without printing. Require MCPaxosTiny and EWD840 to retain their verdicts and counts.

   Test the [safety symmetry control](../../experiments/milestone-6.5/tuple-comparisons.md#structural-and-symmetry-controls-for-implementation). The CLI rejects tracked rendering with safety symmetry at `cmd/gotla/main.go:141–143`. The unrelated universal quantifier must leave this model untracked and passing. Keep the existing restriction when rendering itself needs tracking.

4. **Match the search path.** In `internal/eval/lookup.go:167,205`, preserve fresh linear scans and singleton direction. Require a proven tuple and a normalized set containing only strings for the new search. Sort a local copy by whole string rank. Use the upper midpoint of each half-open interval and return immediately on equality. Compare lengths first, then the first unequal character by rank. Limit rank-dependent strings to ASCII letters, digits and underscores. Stop incomplete on missing evidence at the original expression.

   Keep canonical values untouched. Check cancellation while gathering, sorting and comparing. Exercise membership, negation, subset, powerset, intersection, difference, repeated assignments and planned lookup paths. Compare the alias fallback with ordinary verdicts.

5. **Check products without building them.** Keep `internal/eval/sets.go:90,170` as the shared entry for subsets and membership. In `internal/eval/product.go:13,50`, prepare each factor once before checking arity. Preserve structural checks from `internal/eval/sequence.go:20` and ordered probes from `internal/eval/lookup.go:28`. Separate preparation from membership. Preserve raw values for deferred type checks, including references, calls and conditional results. Never coerce a scalar to a set during preparation. A fault in its expression still occurs immediately.

   Apply this split to powersets, function spaces and record spaces. Evaluate their operands in source order and retain their values until the probe. Do not call `checkFinite` at preparation time on these paths. A wrong length or earlier miss skips type checks. Division by zero must still surface even on a wrong length.

   Preserve product shape through fixed references, forwarding and chosen branches. Recursively evaluate nested operands once in source order, including effects. A single character cannot match a nested product's arity. Do not materialize it or use a finiteness check that validates an unreachable operand. Leave shared sequence and recursive key semantics unchanged.

   In `internal/eval/lookup.go:351,409`, resolve proven product references before materializing a membership or subset operand. Follow pure fixed references and preserve normalization from the original use site. Keep the original path for other sets. Require the same behavior for a named product inside a powerset and as a subset target.

   Handle `Scope`, `Save` and planned `CachedCall` before losing the product shape. Follow the binding in `internal/compile/expr.go:200–219`. Prove a transparent, single-use argument before following it to its operand. Reset the scope once as in `internal/eval/calls.go:233–243`. Evaluate only the selected conditional arm. Never retry a consumed guard or effect on fallback.

   Preserve the phase and saved value rules in `internal/eval/eval.go:180–205`. Bypass cached materialization when a structural probe needs the original producer. If a shared argument already lost its shape, use its saved value only with equivalent evidence. Otherwise return incomplete without forcing the argument again.

   Keep the tuple path intact. Test mixed subset probes in both orders. Decline uncertain comparisons before returning a verdict that depends on their order. Keep string interning within the existing worker budget. Test errors and output in later factors even when the first character misses.

6. **Qualify the combined change.** Register independent tests and benchmarks in `internal/testcheck/workloads.json`. Update the experiment report, development, acceptance and architecture guides. Distinguish prototype and final measurements. Refresh `README.md` with both the measured result and the checker PR link. Update `CHANGELOG.md` under Unreleased.

## Assumptions validated

| Assumption | Verdict and evidence |
| --- | --- |
| Quoted strings always follow file order | **Refuted.** The [unused definition](../../experiments/milestone-6.5/tuple-comparisons.md#a-set-image-changes-an-unrelated-lookup) caused two missed violations and four false alarms. |
| Syntax retains the needed order | **Confirmed for images.** The parser places the body first at `internal/parser/expr.go:225`. The resolver already visits bounds first at `internal/resolve/project.go:585–597`. |
| One rank table serves both consumers | **Partial.** The image overlay matched all seven verdicts with and without printing. The revised overlay recovered both reserved-name violations. Unknown contexts still need the fallback in steps 2–4. |
| Correct ranks alone guarantee a verdict | **Refuted.** A choice inside a factor yielded a false pass without ordered iteration. The [factor experiment](../../experiments/milestone-6.5/tuple-comparisons.md#what-a-product-factor-observes) corrected all nine outcomes and output order. |
| Global ordering is safe | **Refuted.** The [local ordering experiment](../../experiments/milestone-6.5/tuple-comparisons.md#avoid-ordering-unrelated-domains) restored both public verdicts and retained the new controls. |
| Existing preparation handles forwarded and structural factors | **Refuted.** The [structural controls](../../experiments/milestone-6.5/tuple-comparisons.md#structural-and-symmetry-controls-for-implementation) still fail. Step 5 must retain producer shape and defer type checks. |
| Character probes can share factors | **Confirmed for the original controls.** The [original table and extra controls](../../experiments/milestone-6.5/tuple-comparisons.md#stored-string-sets-and-cartesian-products) recovered the three Cartesian verdicts. The two-probe subset emitted one event. |

**Falsifier.** Reject the approach if the same known token order and operand shapes require different verdicts across workers or rendering modes. The source-order prototype failed the reference check. The image overlay matched both workers on the image matrix but failed both reserved-name cases. Repeat the combined matrix in step 6.

## Project conventions to follow

- `AGENTS.md:21–39` and `docs/architecture.md:317–325` keep compiled data immutable and worker scratch local in steps 2–5.
- `go.mod:3`, `.github/workflows/ci.yml:18–31` and `AGENTS.md:52–68` govern Go, formatting, vet, package tests, benchmarks and local acceptance in step 6.
- `cmd/gotla/tuple_comparisons_test.go:17–48` runs the CLI and compares both workers. Reuse that helper in step 1.
- `AGENTS.md:70–78,124–132` and `docs/compatibility.md:28–52` govern step 6 measurements, PR reporting and release notes.
- No new dependency, service, migration, port or background process applies.

The sweep found no open PR at review time. Base `fdd7739` includes the rendering optimizations. Keep the worker rank cache in `internal/value/order.go:43` separate from compilation. Its renderer requires tracking. Sequence and indexed function checks also share domain preparation. Limit the new conversion to product membership.

## Test plan

| Layer | Required evidence |
| --- | --- |
| Compiler | Check repeated names, numerals, standard imports, unused definitions, nested images, multiple bounds, unknown imports, configured values, aliases and cancellation. |
| Evaluator | Exercise both workers, both comparison directions, missing ranks, empty sets, duplicate strings and sizes around the eight-entry scratch array. Check worker isolation and canonical order. |
| CLI | Run the image matrix with and without printing. Require the two initial violations and five passes in each mode. Preserve explicit incomplete outcomes and check pending properties. |
| Products | Test flat and grouped products, accents, empty and wrong lengths, stored factors, images, filters, generator backtracking, effects and faults. Verify validation and a second formatting pass. |
| Regression | Retain all supported [tuple trials](../../experiments/milestone-6.5/tuple-comparisons.md#stored-string-sets-and-cartesian-products), all permutation results and both rendering violations. Preserve incomplete controls for unknown generated ranks. |
| Manual | Replay pinned TLC with one worker. Save the generated ordering inputs or a reproducible generator before counting the stress comparison as permanent evidence. |
| Performance | Benchmark compilation, product membership and repeated normalized searches with allocation counts. Compare whole processes under [TLA-006](../product.md#tla-006-performance). Report CPU, elapsed time and peak RSS separately. |

Repeat the [checker comparison](../compatibility.md#compare-a-checker-pr) against the fetched PR base. Inspect every changed outcome, including unscored changes. Block submission on any new missed violation, false alarm or lost match. The table lists acceptance targets. Only the frozen suites exclude all new scenarios. The prototype matched one of the seven image checks.

| Control | Minimum result for this change |
| --- | ---: |
| Original conclusive trials | 181/182 |
| Additional conclusive CLI scenarios | 37/40 with three explicit incomplete controls |
| Stored set permutations within those scenarios | 18/18 |
| Image regressions without printing | 7/7 |
| Reserved names with printing | 2/2 |
| Additional product controls including named subsets | 10/10 conclusive verdicts, one separate evaluation error and exact output |
| Forwarded products and selected branches | Nine passes plus one effectful pass with one event |
| Structural type checks | Three initial violations and five separate evaluation errors |
| Unrelated quantifier with symmetry | Exhaustive pass |
| Punctuation in either choice order | Exit 2 with no events or trace |
| Frozen score-v1 | 349/353 |
| Frozen score-v2 | 401/405 |

## Risks and mitigations

A new syntax form can reorder literal discovery. Require reference tests before extending the proof. Missing evidence must leave a property pending. A display failure must preserve its underlying verdict.

Sorting costs O(n log n) per lookup with O(n) temporary space. Measure repeated large probes before considering reuse. Compare against master and Manyan under identical conditions. Report absolute performance failures separately from regressions. The v0.8.0 exception does not apply to this work.

## Counterfactual

**Confirmed for plan coverage.** Each outcome has a plan step. The diagnostic overlays still lack the structural and forwarding fixes. Full compatibility and release qualification remain separate claims.

| Product criteria | Steps and acceptance evidence |
| --- | --- |
| TLA-001, 004, 005, 017–020 | Steps 5–6 retain existing inputs, native operation, authoring checks and deterministic formatting. |
| TLA-002, 010–015 | Steps 1–6 compare verdicts, output, trace values and state counts. Run existing deadlock, action, fair loop and saved translation controls. |
| TLA-003, 008, 009, 016 | Steps 1–6 distinguish unsupported order, invalid input and execution failure. Cover all CLI exits. |
| TLA-006 | Step 6 measures every workload against the unchanged time and memory limits. |

## Open questions

No product or architecture decision remains. The [regression scenarios](../../cmd/gotla/tuple_lookup_test.go) cover the approved plan. A pure image can skip ordering when its consumer only needs a canonical set and no mixed pair depends on insertion order.
