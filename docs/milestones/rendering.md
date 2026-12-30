# Preserve TLC spellings when ToString controls a check

Recover the missed violations in [#94](https://github.com/korya/gotla/issues/94) without counting an equal state twice. Keep the information needed to render a value separately from the key that identifies it.

## Approach summary

TLC prints `1..3` and `{1, 2, 3}` differently even when both occur in one tuple. The original checker expanded the interval and shared the resulting set. A guard that compares its spelling can hide the next state.

The compiler will identify two needs independently. Workers preserve construction history when the model can render a composite value. They also follow TLC enumeration order when a choice or the order of printed values matters, even for integers. The store will compare canonical keys and restore the first concrete representative for expansion and replay.

This costs extra memory only where rendering needs it. Ambiguous cases can stop a check early. The CLI, input formats and equality rules stay the same.

## Out of scope

- Leave unrelated arithmetic, `ENABLED` and sorting gaps for separate work. Preserve both frozen suites and the independent TLC expectations.
- Target model-visible `ToString` under pinned TLC 2.19. Leave standalone pretty-printing, general Java text parity and new language features outside this change.
- Keep the safety and temporal algorithms, the `VIEW` opt-in and the release limits. No persisted state migration or new CLI flag.

## Plan

### 1. Establish the contract before changing execution

Add `cmd/gotla/rendering_test.go` beside `finite_test.go`. Reproduce the [guard and controls](../../experiments/milestone-6.5/rendering.md#reproduction-and-scope) on the base. Require exit 1, invariant `Check` and the path from `ok = TRUE` to `ok = FALSE` with x unchanged. Require the positive invariant and the explicit-set guard to pass with one state.

Capture output, property names, counts and traces independently of verdict totals. Use the frozen rendering cases and the [additional probes](../../experiments/milestone-6.5/rendering.md#when-the-same-record-changes-order). Add focused fixtures for new boundaries before enabling each path.

Run the [generation controls](../../experiments/milestone-6.5/rendering.md#which-equal-state-arrives-first) in both orders. Verify the first spelling and the verdict. Repeat for successors of a common initial state. Keep inconclusive TLC inputs separate.

### 2. Preserve construction facts and identify the affected programs

Add optional rendering facts to `internal/program`. Populate them in `internal/compile/expr.go`, `bindings.go` and `lower.go` before expansion loses the original use. Follow the separation between expression and action indices in `internal/program/comparison.go:3–26`. A possible origin guides evaluation. The actual constructor supplies the spelling at runtime.

- Distinguish tuple, function, record, `:>`, interval and enumerated set. The two record paths currently share an opcode at `internal/compile/expr.go:333–335,422–432`.
- Preserve the boundaries of module constants, local definitions, argument sharing, substitutions and direct literals. Keep record keys in construction order. Store immutable field ranks separately from gotla string IDs.
- Inspect the whole lowered checking program. Include helpers, fairness bindings, computed views, assumptions and postconditions. Propagate demand to the worker supplying the pool. A proven scalar result needs no occurrence of its own. Analyze its dependencies separately. Unknown flow enables tracking but never forces an argument. Keep a direct range shortcut when the instruction itself supplies both endpoints.
- Classify `ALIAS` separately in `internal/compile/lower.go:685–711`. Display alone must never activate the new search features or spend the new metadata budget. Read matching retained facts or reconstruct only proven spellings within display limits. For unknown or exhausted display data use `_ALIASEvalError` through `internal/trace/trace.go:24–42`. Propagate cancellation. Never guess the alias string.
- Preserve existing alias literal IDs and comparison safeguards in `internal/compile/comparison.go:72–84,162–173`. Today alias literals already share the program string table and can affect comparison plans. Isolate new display evaluation in `internal/eval/alias.go:17–24` with read-only input facts and row-local copies on mutation. Discard local generated strings and normalization changes after each row, including failures. Keep existing ID and byte limits from `internal/value/pool.go:495–507`.
- Record two independent flags for occurrence retention and ordered enumeration. The `generation-selection00` case needs ordered enumeration with no retained occurrences. Leave both off when neither is needed. Use bounded analysis like `internal/compile/comparison.go:65–95`. On exhaustion conservatively enable both checks for affected code. Never infer a tuple from its integer keys or a range from its elements.

### 3. Separate the value used for equality from the occurrence used for text

Extend `internal/value/pool.go` with an optional worker-owned table. Keep `Word` and canonical entries the same size. Give a retained occurrence its own handle only when its representation or a child needs it. Store the canonical word, constructor, normalization status and sparse child references. A single canonical word can have several occurrences.

| Proposed pool operation | Contract |
| --- | --- |
| `Keep` | Return the canonical word. Recursively strip presentation handles before interning children, hashing or packing relations. |
| `RetainOccurrence` | Retain a bounded representation including necessary children. Share immutable descriptors. Preserve a shared reference only when the model actually shares the occurrence. |
| `Items` | Expose elements in canonical key order with the selected child occurrences. Preserve shape through lookup, destructuring and argument binding. |
| `ModelText` | Render a demanded occurrence within the existing size limit. Distinguish unavailable evidence from a text limit. |

Reserve a checked tag only for stable composites. Bit 61 is a candidate below the temporary and relation flags in `internal/value/pool.go:21–39` and `relation.go:7–12`. Check every ordinal encoder and decoder before using it. Protect scalar bits including negative integers. Keep decorated handles out of ordinal arithmetic, relation masks, hash buckets and exact row comparisons.

Audit `Equal`, `Compare`, `Ordinal`, `canonical`, relation lookups and `WithValue`. Use canonical identity for stable equality and structural comparison for temporary values. Keep the existing directional string and tuple checks. Never collapse two occurrences on an update solely because their mathematical values match.

Allocate scratch descriptors lazily alongside borrowed values. Reset them on every rewind and clear reused slots. Give retained descriptors their own checkpoint alongside `Retained`.

A duplicate can add metadata without adding canonical words. Roll back both checkpoints even when `Rollback` would return early at `pool.go:378–381`. Keep live candidate metadata usable through the action check. Invalidate pending promotions and cached references on reuse.

Charge descriptor blocks, child references, scratch high-water capacity and saved row data against a separate worker budget. Start with a proposed 64 MiB ceiling, aligned with the existing generated text budget. Check capacity before allocation and poll for cancellation. Stop incomplete on overflow. Bound traversal by the shared value graph and avoid copying expanded subtrees.

### 4. Render values through the evaluator

In `internal/eval/text.go` use `ModelText` only for `ToString`. Keep the decimal shortcut, 8 MiB rendering limit and `InternText` budget. Render a direct empty range as `{}`. Evaluate endpoints once in order and avoid enumerating a direct large interval.

| Path in `internal/eval` | Required behavior |
| --- | --- |
| `sets.go` and `expression.go` | Preserve nonempty range origin, explicit sets, nested elements and duplicate selection. Respect evaluation order. |
| `sequence.go` and `string_sequence.go` | Carry tuple origin through `Append`, concatenation, `Tail`, `SubSeq` and `SelectSeq`. A tuple domain can render as an interval. A function's equal domain can render as a set. |
| `layouts.go` and `functions.go` | Carry record order through the generic and planned constructors. Preserve affected paths through `EXCEPT`, overriding, field selection and nested updates. |
| `eval.go`, `expression.go` and `fairness.go` | Retain occurrences across fixed expressions, saved arguments, registers and temporal bindings. Preserve lazy evaluation and output order. |

Preserve the distinction between an unforced local function and one already indexed by a lookup. Check `internal/compile/indexed.go:156–171` and `internal/eval/expression.go:202–213`. Exercise both orders of lookup and `DOMAIN` in the [local function control](../../experiments/milestone-6.5/rendering.md#local-functions-and-replay). Never force a value early to discover its spelling.

Cover the tuple and record generators in `internal/eval/product.go:68–80` and `finite.go:65–82` too. Filtered initial states can bypass ordinary constructors even during plain evaluation. Carry the same facts or fall back to the ordinary constructor before producing any value.

Keep standalone `PrintT`, assertion diagnostics and alias field formatting on their existing APIs. When they consume an actual `ToString` result, preserve that string. Cross-check raw output separately. Keep the TLA-010 event limit distinct from rendering failures.

### 5. Match normalization and candidate order

For a fresh literal, use its field order. For a normalized record, use TLC's identifier order. Verify normalized module constants separately from fresh inline literals. Equality can normalize a shared record between two calls. Track the change on that occurrence only. Never mutate an interned value or a previously saved state.

Audit each operation on a shared object. Sorting a set for `ToString` or raw `PrintT` and converting a record for `@@` can normalize its members or fields. Apply each effect once, update the shared occurrence and invalidate dependent cached answers. Mark unverified effects unknown. Preserve output events even when rendering has an effect.

Derive relative ranks from identifier tokens in the resolved source graph. Process the root file first and preserve proven module discovery order. Ignore comments and quoted strings in the tested cases. Never iterate `syntax.Graph.Files` or `Unit.Imports` as an ordered list. Include earlier declarations, parameters and names in otherwise unused definitions.

Start with verified root-module ranks and single-field records. Check for names already interned by TLC and for standard-module or import dependencies. Extend the proven subset with pinned comparisons before trusting imported ranks.

Track TLC string token order separately from identifier discovery. Verify string sets, string-keyed functions and sets of records against pinned TLC. Include preloaded names, repeated literals and dynamically generated strings. Keep canonical lexical ordering internal.

**Choose the first candidate before storage.** `internal/eval/eval.go:364–410` and `internal/eval/functions.go:34–55` can iterate values in the order imposed by `internal/value/pool.go:150–155,212–229`. The generation controls show why canonical order can miss a violation.

1. Identify domains whose order can affect a demanded spelling, a choice, an event or the first admitted state. Include `Init`, `Next`, `CHOOSE`, filtered sets, nested quantifiers and producer order across branches.
2. Preserve the first equal occurrence before sorting or eliminating duplicates. Check `internal/eval/lookup.go:197–225` and each collection path. Use a bounded, stable TLC-order iterator for affected domains. For records with identical fields, compare values at the first differing field in normalized TLC field order. Verify the actual producer against TLC before generalizing this rule. Keep canonical lookup and hashing unchanged.
3. Prove the order before yielding any candidate that could affect the result. If competing orders remain possible, stop incomplete there. Waiting for a duplicate can allow a false violation on the first candidate. Never re-execute a producer to discover its order.

Keep an explicit unknown status when rank, normalization timing or aliasing remains uncertain. Propagate it through construction and lookup. If competing orders would change demanded text, return a located unsupported result. Do not stop on an unused branch.

Use the paired tests in the [record experiment](../../experiments/milestone-6.5/rendering.md#when-the-same-record-changes-order) as the minimum. Compare order before and after equality, on admission, in fresh expressions and after fixed evaluation. Verify both helper and direct calls.

### 6. Put one identity boundary around ordinary storage

Factor one prepare and finish operation into `internal/store/composite.go`. Call it around both ordinary and packed insertion in `compact.go:110–129`.

Follow `internal/search/search.go:80–128`. Constraints see the live candidate first. On admission, normalize that occurrence including affected children before computing `VIEW`, symmetry keys or state checks. Do this once at the outermost insertion, including duplicates. Keep the rejected candidate in its post-constraint form for state and edge checks. Test the [observed phases](../../experiments/milestone-6.5/rendering.md#when-normalization-happens) with pure views.

Hash and pack only canonical keys. Save sparse occurrence references by fresh state ID after insertion. For duplicate keys preserve the first representative and discard speculative allocations.

Restore the representative after decoding each raw row in `Compact.Lookup`, including suffix rows. Conversion and rehashing must always read raw keys. Use separate decoded and decorated buffers with the lifetime promised by `internal/search/search.go:19–24`. No rendering table, row fields or per-state allocation when tracking is off.

- **VIEW.** In `internal/store/view.go` distinguish the computed or slot key from the concrete row. Retain the first concrete occurrence and any required merged target in `representatives.go`. Preserve the current merge policy. Apply the temporal mismatch check below to the concrete destination under both temporal policies, even if `Pool.Equal` succeeds or a computed view drops the relevant variable. Run it before either recorder at `cmd/gotla/main.go:157–162`. A spelling difference alone must never set `Merged`. For a true merge under opt-in, require the preserved target to carry the correct occurrence.
- **Symmetry.** In `internal/store/symmetry.go` compare canonical images. Save the concrete occurrence even for an identity winner if the key loses information. Restore nested occurrences through renaming or decline the affected reduction. Fall back to concrete exploration for the optional progress proof when eligibility fails.
- **Safety.** Keep checking action properties on the actual candidate even when the destination is known. Never substitute the first representative for that edge. Preserve the failing transition through replay.
- **Temporal checks.** State predicates read the first admitted representative. For every duplicate, compare relevant occurrence facts with the saved representative before rollback. Keep a per-insertion mismatch flag through the safety checks. Consume it when recording the actual edge, including self-loops. If a temporal label or fairness check might distinguish the target, stop incomplete before using a substituted edge. Leave state-only checks on their admitted representative. Reserve `RecordView` and explicit targets for genuine projected witnesses. Any non-nil target slice selects `ViewLoop` in `internal/trace/trace.go:146–149`.
- **Replay.** Add an optional fallible witness renderer to `internal/trace/trace.go:119–129` and propagate errors through `Build` and `Loop`. Use retained and borrowed occurrences for affected fields, nested values and rejected or repeated targets. Preserve the JSON schema and ordinary diagnostic printer. If the asserted transition cannot be replayed from the original inputs and the witness, stop incomplete. Never display an expanded set in place of an interval that controls a guard.

**Witness syntax.** Use a replayable TLA+ value expression for a representation-sensitive field. For example, use `((1 :> 1) @@ (2 :> 2))` for the tested integer-keyed function and `<<1, 2>>` for the tuple. Both yield the same model text but their domains render differently. Verify each emitted form with pinned TLC. Reject unknown forms when replay depends on the distinction.

Test the emitted bindings independently in small TLC modules that check the original initial predicate, transition and failure. Use negative controls replacing the interval or function with its equal counterpart. The generic value parser in `internal/conformance/replay/value.go:80–93,155–165` rejects interval syntax. Keep this dedicated replay test separate from event comparison.

Wire all store selections and the progress trial in `cmd/gotla/main.go:110–135,177–186`. Keep the `search.Visited` interface unchanged. Keep the existing state limit and event limit independent. Never continue with partial metadata or publish a pass after a failed insertion.

**Failures.** Define typed errors in `internal/value` for missing evidence, exhausted metadata and unreplayable witness fields. Propagate them through stores and traces. At the evaluator or `cmd/gotla/main.go:194–209` boundary, translate them to `source.Error` with kind `unsupported` and a location from the requesting expression or step. Use causes `unsupported:rendering evidence`, `unsupported:rendering storage` and `unsupported:rendering witness` respectively.

Assert exit 2, pending checks and the preserved event prefix via `internal/app/check/check.go:68–115`. Keep cancellation, output-limit, state-limit and write failures distinct. Alias-only failures follow the display fallback in step 2.

### 7. Make reuse safe before enabling the feature

Start affected programs with plain execution. Select the fallback before transformations in `internal/optimize/plan.go` and before `internal/eval/plan.go` installs static values. Leave scalar-only plans enabled when proved safe. Do not mark the program effectful merely to suppress caches.

Audit plain execution too. Include indexed tables, fixed definitions, set filters, `EXCEPT` reuse, projections and the separate alias and computed-view workers. Bypass any shortcut that substitutes an equal element with different origin. Retain required language bindings even when optional caches are off. A cache may reuse output only when its key covers occurrence and normalization dependencies. Check scratch revision and lifetime on every hit.

Check the [equal-value shortcuts](../../experiments/milestone-6.5/rendering.md#operations-that-return-an-equal-value) explicitly. Apply language comparison effects even on a self-comparison before returning true at `internal/eval/frame.go:63` or `comparison.go:19`. Keep internal equality for hashing and indexing free of those effects. A no-op `EXCEPT` can require a fresh occurrence. A full-width `SubSeq` or empty override can change the result constructor. Guard the returns in `internal/eval/functions.go:227–228,258–265` and `sequence.go:258–259`.

Review `internal/eval/labels.go:93–122`, `edges.go:21–59` and the symmetry trial independently. Gate `FullNext` independently of batch execution, following `internal/compile/comparison.go:162–173`. Disable unproven shortcuts for generated fairness masks and self-loops in `internal/temporal/graph.go:265–269,305–308,323–325`. Compare each label with direct source and target evaluation. Distinguish explicit self-loops from synthetic stuttering.

Re-enable individual optimizations only after differential tests and benchmarks. Share both activation flags across the compiler, planner and worker. Gate only shortcuts relevant to each flag. Never silently drop a property.

### 8. Qualify and document

Implement in reviewable stages. Land scenario tests with their fixes. Keep the new execution path private until construction, storage and cache checks work together.

Record the supported subset in `docs/development.md` and the ownership rules in `docs/architecture.md`. Update `docs/acceptance.md` for new scenarios. Tell users to rerun affected checks in `CHANGELOG.md` and `README.md`. Keep prototype numbers out of the development score.

## Assumptions validated

The hypothesis fails if a single admitted key must expand twice to match the tested TLC behaviors. It also fails if workers require presentation data in mathematical keys. The [experiment record](../../experiments/milestone-6.5/rendering.md) separates the earlier disposable prototype from later controls.

| Assumption and initial risk | Evidence | Result and consequence |
| --- | --- | --- |
| One spelling per canonical word, risky | TLC prints both forms inside one tuple. Guessing intervals lost six previous matches. | Refuted. Attach information to occurrences in step 3. |
| One canonical state with an independent representative, risky | The equal-state controls counted one state. The revised prototype restored the 66,000-state cycle and matched all 40 scored rendering cases. | Confirmed for the tested paths. Step 6 guards unproven edge semantics. |
| Saving the first gotla representative suffices, risky | In two of four generation probes master passed a failing model. The selection controls reversed the first record. | Refuted. Step 5 must establish generation order before step 6 saves a state. |
| Record source order or root ranks alone suffice, risky | A shared argument printed b then a. Earlier imports changed the first field of an equal record. | Refuted. Step 5 requires evidence for both order and normalization. |
| Plain execution avoids every cache, plausible | `internal/eval/eval.go:192–203` retains fixed values. `internal/value/update.go:20–33` reuses updates. | Refuted. Steps 3 and 7 cover both paths. |
| Disabled tracking can leave state layout unchanged, verified | `internal/store/store.go:15–28` holds the exact row index. `representatives.go:7–36` already separates concrete data. | Confirmed structurally. Measure allocation and performance in step 8. |

The source sweep found related work in `c6bf3e2` on tuple comparisons. Reuse its flow analysis pattern while keeping occurrence data dynamic. No competing open PR appeared during review. Production bounds, imported names and temporal behavior remain validation gates.

## Project conventions to follow

- **`AGENTS.md:9–18,54–68` and `.github/workflows/ci.yml:23`.** Use Go 1.27.5, the existing Go tests, gofmt, vet, release checks, `checkci` and local acceptance in steps 1 and 8.
- **`docs/architecture.md:20–27,315–325,348–368`.** Preserve package boundaries, worker ownership, exact keys and borrowed row lifetimes in steps 2–7. Document the new occurrence handle alongside canonical handles.
- **`internal/archtest/packages.json:112–118` and `internal/testcheck/workloads.json:149–154,226`.** Keep current imports. Register independent tests and benchmarks for the changed critical components. Use actual checker engines and the CLI fixture runner.
- **`docs/compatibility.md:28–80` and `AGENTS.md:71–78`.** Compare both suites to remote master. Report newly missed violations first, then every recovery, loss and other change. Refresh the README score and PR link together. Keep private evidence outside Git.
- **`docs/README.md:7–23`.** Separate experiment evidence from design and product requirements. No ports, migrations, external services, async jobs, new dependencies or runtime Java are involved.

## Test plan

| Layer | Required checks |
| --- | --- |
| Compiler | Distinguish constructors and definition boundaries. Test scalar-only with and without an ordering dependency, unknown, unreachable and indirect calls, imported names, module order and alias-only demand. |
| Values | Check equal hashes of canonical keys, negative integers, nested equal siblings, forced collisions, relation packing, old and new spellings after updates, slot reuse and rollback with unchanged canonical count. |
| Store | Run the same identity contract on ordinary and packed stores. Exercise 65,535, 65,536, 65,537 and 66,000 states with limit 80,000. Test suffix fallback, repeated keys, cancellation, budget exhaustion, projected targets and symmetry winners. |
| Evaluation | Compare plain and planned evaluation. Vary helper sharing, cold and warm caches, both operand orders, fixed values, tuple domains, sets of equal elements, recursive calls, registers and model events. Check the direct `1..2000000` shortcut and `3..1`. |
| Generation | Test reversed record ranks, both guards, string keys, at least three equal occurrences, inline and streamed constructors, and an ambiguous domain that must stop before the first failure. |
| Temporal | Exercise explicit self-loops, stuttering, generated masks, plain `FullNext`, known targets with different spellings, state-only predicates and true projected loops. Assert the loop kind and replay or the precise incomplete outcome. |
| Replay | Require `x = 1..3` in text and `"x":"1..3"` in both JSON states of #94. Independently evaluate Init and Next with the printed bindings. Verify the transition from true to false. Replacing x with the equal set must break replay. Repeat with a domain guard that fails for a function and passes for the corresponding tuple. |
| Display | Compare pass and violation runs with and without `ALIAS` at a low allocation limit. Require identical outcomes on these fixtures, field fallback, cancellation and isolation across rows. Include generated text near capacity and a rejected target with shared children. |
| CLI | Run both polarities in guards and invariants. Assert exit status, exact names, counts, trace steps and printed text. Include action violations on known targets, fair loops, deadlock, aliases, unsafe rendering, input errors, text and JSON, and unchanged files. Validate and format representative modules, then recheck the formatted copies. |
| CLI failures | Exercise an unwritable `--output` destination, exit 4 and the failed operation. Require an input error for missing required translations. Verify the notice and saved-source verdict when metadata mismatches. Retain the TLA-017 stutter witness. |
| Manual | Run pinned TLC with isolated temporary directories. Compare the cases above and repeat the existing exploratory probes. Separate input rejections from completed checks. Run focused race tests and the full local suite. |

The observed base is `bf17258`. Recompute the comparison if the base changes. Require every previous scored match, zero newly missed violations and every recovery below. Distinguish an incomplete result from agreement.

| Suite | Master | Target | Missed / extra target |
| --- | ---: | ---: | ---: |
| score-v1 | 340/353 | At least 349/353 | 0 / 0 |
| score-v2 | 384/405 | At least 401/405 | 0 / 0 |

Require all 40 scored rendering cases, 86/86 extra verdicts and every captured `ToString` event on those inputs. Check raw printing separately.

Run all 42 order controls, six generation controls and nine phase controls. Require both generation orders for initial states and successors, plus every equal-value shortcut and local function control. Require both output orders for the shared and fresh record examples. Document any unproven ordering as incomplete and count it separately. Keep the existing rejection of effects in `VIEW`.

Verify the unscored `text-rec` rejection separately. The four unrelated gaps are `expr-enabled`, `negdiv`, `negdiv2` and `unsupported-sort`.

Benchmark lowering, promotion, rendering, insertion, rollback and lookup independently using `docs/development.md:96–108`. Include disabled, integer-only and deeply nested inputs. Verify zero extra retained bytes per state when disabled.

Run TLA-006 on the same Mac with five trials per tool, one worker and identical checks. Report CPU, wall time and peak RSS for master, candidate, Manyan, everystate and TLC. Compare only equivalent verdicts. Report existing private RSS misses separately and investigate any new regression before submission.

## Risks and mitigations

- A prototype can pass every small example and break at packing. Require the conversion and duplicate tests before rollout.
- Names outside the root and normalization through shared objects can change order. Preserve uncertainty and test for an explicit incomplete result at the demanded call.
- Shared trees can expand exponentially. Bound text, metadata, recursion and cancellation latency independently. Test the last accepted allocation and the first rejected one.
- Disabling reuse can slow affected models. Measure the four standard workloads and rendering-heavy probes. Roll back individual shortcuts to the checked path. If evidence is missing, stop incomplete.

## Counterfactual

**Confirmed for the design.** Each criterion has a validation step. The prototype supplies feasibility evidence. See the [implementation results](../../experiments/milestone-6.5/rendering.md#implementation-results) for the remaining performance gap.

| Criterion | Steps |
| --- | --- |
| Original inputs, authoring controls and saved translations, TLA-001, TLA-005 and TLA-017 | 1 and 8 |
| The guard sees `1..3` and changes ok to false, TLA-002 and TLA-011 | 1–6 |
| Explicit incomplete runs, input errors and CI outcomes, TLA-003, TLA-008, TLA-009 and TLA-016 | 3–8 |
| Candidate order, output order, counts, known states and deadlock, TLA-010 through TLA-012 | 3–7 |
| Fairness, safety traces and loop replay, TLA-013 through TLA-015 | 6–8 |
| Native operation, bounded cost and performance, TLA-004 and TLA-006 | 2, 3, 6–8 |

## Implementation notes

The approved implementation wraps the outer visited store. It defers retaining occurrence descriptors until an insertion succeeds, so duplicate candidates need no descriptor rollback. The worker keeps the 64 MiB metadata budget. When the program needs rendering evidence the planner allows [closed calls](rendering-reuse.md) and [selected filters and scalar helpers](rendering-projections.md) to reuse results. Temporal checks still evaluate edges directly, including real self-edges. Unsupported order, symmetry and merged action cases stop incomplete. See the [ownership rules](../architecture.md#values-and-state-identity), [limits](../development.md#rendering-values) and [implementation measurements](../../experiments/milestone-6.5/rendering.md#implementation-results).
