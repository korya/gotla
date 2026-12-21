# String operations in finite models

Let unchanged TLA+ models build strings and use them with the standard sequence operators.
Keep the existing tuple path and store generated text in the worker that evaluates the model.
Require exact output, command coverage and regression measurements before merging.

The [implementation measurements](../../experiments/milestone-6.5/string-sequences/README.md) cover both tool orders.
The [executable tests](../../cmd/gotla/string_test.go) include string membership, generated state values and saved PlusCal translations.
The implementation shares substrings only with text the worker already retains for the entire run.

## Approach summary

The compiler already identifies both concatenation spellings and the standard sequence operators.
The evaluator currently expects tuples or functions for these operations.
Dispatch on the first evaluated value because the same expression can receive different types across states.
Keep strings as text, except where TLC produces a tuple.
Reuse the existing predicate bindings for filters and the string pool for durable values.

Combine direct chains of text concatenations before storing their result to avoid retaining every prefix.
This saves space but requires careful tests for operand order and nested evaluation.
Keep the grammar, command interfaces and file formats unchanged.

## Out of scope

- Defer string indexing, new equality rules, `DOMAIN` on strings, `SortSeq` and enumeration of infinite sequences.
- Keep the existing PlusCal subset. Leave external scripts, Java compatibility wrappers and unrelated TLC workflows for separate work.
- Exclude general expression fusion, native compilation and changes to release budgets. Keep private models, logs and measurements outside the repository.

## Plan

1. **Freeze the oracle.** Add small public modules and configurations in `testdata/models/`.
   Derive expected values by hand and check them against pinned TLC. Save the reference versions and baseline failures.
   Include a wrong invariant for each positive family to detect skipped work.
   Freeze an external migration manifest before edits. Pin input hashes, revisions, TLC version, flags and the independent expected file digest.
   Record each configuration's expected states, headers and per-value frequencies. Capture raw reference events separately from sorted output.
   Capture existing model results from the same base commit that supplies the performance controls.
2. **Preserve text identity.** Reuse `internal/value/pool.go` and the interning path in `internal/eval/text.go`.
   Keep literal IDs stable, check duplicates before charging storage and isolate workers sharing one program.
   Check sizes before allocation. Copy retained slices that would pin larger buffers.
   Keep the current limits of 64 MiB of generated text and 1,048,576 strings including literals.
   Keep the separate 8 MiB rendering limit for `ToString`.
3. **Dispatch by value.** In `internal/eval/expression.go`, evaluate the first operand once.
   Handle text in `internal/eval/sequence.go` or an adjacent helper. Keep tuple operations on indexed pairs.
   Follow the contract below. Use one pass over Unicode code points like existing sequence membership.
   Preserve whitespace, escapes and combining marks without normalization. Treat supplementary characters as a gotla extension where TLC rejects the source.
   Poll during scans and enforce tuple limits before building mappings.
   Bind each filter argument through the existing local slot. Preserve outer locals, scratch lifetimes and predicate effects.
   Filter text in one pass. Grow a bounded buffer of retained character IDs and charge the tuple limit only for matches.
   Stop incomplete on the first excess match. Never call a predicate twice to size the result.
4. **Bound temporary work.** Keep the binary case simple. For nested left operands, walk only directly connected concatenations.
   Evaluate the leftmost operand once. For text, check each right operand in order and join once.
   For tuples, apply each original operation in order using the accumulated value. Never retry an operand.
   Stop at calls, binding boundaries and right subtrees. Evaluate each through the ordinary evaluator.
   Preserve instruction locations, cancellation, depth checks and the first failing operation. Bound temporary storage and release references after nested calls.
   Check the 64 MiB construction ceiling at each text addition before visiting another operand.
   Charge durable storage only for the final text of a direct chain. Temporary prefixes spend no pool entries or retained bytes.
   An existing final value succeeds even at capacity. A new value exceeding remaining storage stops incomplete at the final operation.
   Compare with ordinary binary evaluation below resource limits. Require the long chain stress test to finish with bounded retention.
5. **Check every consumer.** Audit `internal/compile/expr.go`, `internal/compile/operator.go` and `internal/optimize/plan.go` for direct and forwarded calls.
   Inspect `internal/optimize/dependencies.go:119-140`. Measure conservative handling of concatenation, append and extraction before expanding cache eligibility.
   Confirm dependency tracking for captured predicates, primed values and state changes. Check the worker pool wiring in `cmd/gotla/main.go`.
   Exercise generated strings in search, traces, temporal checks, views, symmetry, aliases, postconditions and output.
   Change consumers only for reproduced failures. Keep the existing representations and report schema.
6. **Exercise the four commands.** Add executable scenarios beside `cmd/gotla/recursive_test.go`.
   Replace the obsolete unsupported assertions in `cmd/gotla/finite_test.go:2854` with exact results.
   Add formatting goldens under `testdata/format/` and translation workflows under `testdata/pluscal/workflows/`.
   Register independent tests and benchmarks for each changed critical component in `internal/testcheck/workloads.json`. Run the test plan below.
7. **Measure and document.** Adapt `experiments/milestone-6.5/recursive-operators/measure.go` for public workloads and retain raw samples separately from summaries.
   Investigate repeatable regressions before submission. Rerun after fixes.
   Update `docs/development.md`, `docs/acceptance.md` and `CHANGELOG.md` under Unreleased with the implementation.

### Operator contract

| Expression or input | Expected result |
| --- | --- |
| `"a" \o "bc"` or `"a" \circ "bc"` | `"abc"`. Empty text is the identity. |
| `Append("a","bc")` | `"abc"`. Reject a nontext suffix for either operation on text. |
| `<<1>> \o "ab"` | `<<1,"a","b">>`. Preserve the tuple result for an empty suffix. |
| `Append(<<1>>,"ab")` | `<<1,"ab">>`. Append the entire value as one element. |
| `Len("éa")`, `Head("éa")`, `Tail("éa")` | Expect `2`, `"é"` and `"a"`. Empty text has length zero. Its head and tail raise evaluation errors. |
| `SubSeq("abc",1,2)` | `"ab"`. Use inclusive one-based indices. Reject noninteger bounds and nonempty ranges outside the string. |
| `SubSeq("abc",6,2)` | `""`. Reversed integer bounds produce empty text even outside the domain. |
| `SelectSeq("abc",Keep)` with `Keep(a) == a # "b"` | `<<"a","c">>`. Preserve order and duplicates. Empty input or no matches yields `<<>>`. |

## Assumptions validated

A disposable build from `9b6621b` needed only evaluator dispatch for text concatenation.
The experiment would fail if generated text lost identity or required new syntax.
It completed an output comparison against an independent corpus without changing the inputs.
This probe covered binary text concatenation only. The remaining operators still need implementation tests.

| Assumption and attempted falsification | Evidence |
| --- | --- |
| Both spellings reach the same instruction | `internal/compile/expr.go:19-24` maps both to `Concat`. TLC 2.19 produced `"ab"` for both spellings. |
| Existing membership provides a character policy | `internal/eval/sequence.go:96-105` iterates runes. TLC counted `é` once and rejected a supplementary character in the probe source. |
| A uniform string result might suffice | TLC 2.19 refuted this. Filtering out b returned `<<"a", "c">>`. A tuple followed by text expanded the characters. Text followed by an empty tuple failed. |
| A worker can retain computed values | `internal/value/pool.go:490-513` shares IDs with literals and limits generated bytes. The cycle below completed without losing computed values. |
| Binary interning might scale to long chains | The pool experiment below refuted this. Prefixes exhausted the byte budget before all final strings fit. |

The storage probe built 4,096 unique strings per trial with an empty pool.
Start with each zero-padded four-digit decimal from 0000 through 4095. Append one lowercase x per remaining part.
Count the bytes in the pool after each trial. These counts exclude map overhead and scratch memory.

| Parts | Completed with every prefix | Bytes with every prefix | Bytes with only final results, all 4,096 completed |
| ---: | ---: | ---: | ---: |
| 2 | 4,096 | 20,480 | 20,480 |
| 32 | 4,096 | 2,539,520 | 143,360 |
| 64 | 4,096 | 9,289,728 | 274,432 |
| 192 | 3,513 | 67,108,730 | 798,720 |

A second disposable probe confirmed the storage failure in a model.
Cycle x from 1000 through 5095. Compare 191 successive concatenations onto `ToString(x)` with one concatenation of the same suffix.
The binary prototype stopped with `unsupported:generated string storage`.
Joining the text once completed all 4,096 states. This diagnostic assumed text operands and covered no tuple or error paths.

The binary prototype used more CPU than Manyan on a state cycle.
All three tools reported 100,001 distinct states with `INIT Init`, `NEXT Next` and `INVARIANT Inv`.
Changing only the final suffix on the right to `"?"` made all three tools report a violation at zero.

The medians include wrapper overhead across five rotating runs per tool on one Mac with one worker.
These measurements guide tuning. They cannot qualify the final implementation.
The local directory `~/.local/share/gotla/experiments/string-sequences/` holds `patch.py`, `Fold.tla`, `Fold.cfg`, `run.py` and `samples.txt`.
Use the patch only in a disposable copy of the base.

```tla
EXTENDS Naturals, Sequences, TLC
VARIABLE x
Init == x=0
Next == x'=(x+1)%100001
Inv == ("id" \o ToString(x)) \o "!" = "id" \o (ToString(x) \o "!")
```

| Tool | Wall ms | CPU ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Binary prototype | 83.55 | 102.48 | 51.34 |
| Manyan 0.23.0 | 85.64 | 82.33 | 76.39 |
| TLC 2.19 | 782.41 | 940.43 | 363.08 |

## Project conventions to follow

- Steps 1 and 7 follow `AGENTS.md:54-76` for independent expectations, package checks and private evidence.
- Steps 2 through 5 follow `docs/architecture.md:17-30` for worker ownership and separation of engines from CLI operations.
- Steps 3 and 4 use `internal/eval/frame.go:23-44` for evaluation errors, unsupported operations and cancellation.
- Step 6 follows `cmd/gotla/main_test.go:30` and `cmd/gotla/finite_test.go:37` for command runs and worker comparisons.
- Step 7 follows `docs/product.md:74-98` for release comparisons. No new dependency, package, flag, configuration key or deployment change is necessary.

## Test plan

### Scenario coverage

Require at least 126 distinct behaviors across the following families.
Give each case an ID, source, independent expectation and test owner. Count each behavior once regardless of output mode.
Track every operator against applicable input types, empty values, invalid operands and execution contexts. Explain any gaps before review.

| Family | Minimum | Distinct examples |
| --- | ---: | --- |
| Concatenation | 12 | Both spellings, both associations, empty sides, alternating spellings, dynamic suffixes |
| Mixed values | 10 | Both operand orders, nested tuples, indexed functions, model values, conditional types |
| Length and ends | 12 | Empty, singleton, repeated, multibyte and computed strings |
| Append and extraction | 12 | Multicharacter suffixes, whole ranges, singletons, concatenated slices |
| Filtering | 10 | Named, lambda, forwarded, captured, nested, repeated, no matches, nonboolean and failing predicates |
| Bounds and failures | 10 | Reversed, zero, negative, excessive, wrong type, error precedence, skipped branches |
| Text fidelity | 10 | Quotes, backslashes, tabs, line breaks, accents, combining marks and supplementary characters |
| Identity | 12 | Literal equality, membership, set deduplication, record fields, function keys, hashing, worker reuse |
| Recursion | 10 | Folds, forwarded callbacks, nested captures, unused arguments and demanded errors |
| Search and time | 10 | Cycles, merged states, deadlocks, action failures on known states, fair loops and trace replay |
| Output | 10 | Ordered events, escapes, duplicates, aliases, postconditions, source locations and failed writes |
| Limits | 8 | Exact and excess budgets, duplicates at capacity, cancellation, deep chains and output truncation |

### Unit and integration checks

- Compare generated small inputs against an independent character and tuple implementation. Seed fuzz tests with every boundary above.
- Test string IDs after scratch resets, pool expansion and parallel workers. Run race tests for changed packages.
- Test repeated nested predicates, invalid types, side effects and earlier errors that must suppress later output.
- Test `SelectSeq("",IsFiniteSet)` and its nonempty counterpart. TLC returned an empty tuple and failed on invocation respectively.
- Filter 1,048,577 characters into zero, exactly 1,048,576 and one excess match. Count predicate calls and verify the stopping point.
- Put a print after an oversized prefix. Require no event. Test a new prefix followed by an existing final value at capacity.
- Compare ordinary and optimized evaluation on matching inputs. Check values, state counts, verdicts, events, diagnostics and valid witnesses.
- Benchmark each changed critical component independently. Record time, allocations, retained bytes and effects on the tuple path.
- Exercise the pool stress case directly and through a long expression. Account separately for source literals and generated operands.

### Executable and manual checks

- **Validate** each public module. Accept well-formed runtime failures at validation. Reject invalid syntax, unresolved names and arity errors with status 3.
- **Check** every operator through the binary in text and JSON. Assert exit 0 for completion, 1 for violations and 2 for limits or cancellation.
  Assert 3 for evaluation errors and 4 for failed output writes. Verify exhaustive flags, counts, source spans and traces where applicable.
  Test the 8 MiB encoded event limit with escaping. Keep only the complete prefix.
- **Format** at least 20 additional input variants against reviewed goldens. Include every operator, comments, CRLF, escaped literals, long chains and nested predicates.
  Verify preview, dirty and clean checks, explicit writes, idempotence and unchanged protected regions. Revalidate and recheck results after formatting.
  Verify malformed inputs leave bytes untouched.
- **Translate** supported PlusCal assignments, guards and loops using each operator across the suite.
  Check previews, missing translations, stale checksums, replacement refusal, explicit regeneration and preserved source.
  Verify the saved verdict and checksum notices in text and JSON before regeneration. Require exit 3 for missing required translations.
  Validate, format and check saved translations. Include a case where regenerating changes a pass into a violation.
- **Migration** runs all seven unchanged private configurations with the original deadlock policy.
  Require exhaustive completion, the expected event count per configuration and byte equality after the original consumer's ordering and deduplication.
  Compare each value's raw multiplicity with the manifest before sorting. Check ordered events for deterministic public fixtures separately.
- **Regression** runs the package checks and acceptance commands in `AGENTS.md`. Add representative successes and failures to acceptance.
  Repeat the TLC survey on a clean committed build using the same capture. Compare each result and independent verification status against the base.

### Reproducible public workloads

Freeze inputs and expected results before tuning. Use the cycle above unless a row specifies the shorter cycle from the storage probe.

| Workload | Expected work |
| --- | --- |
| Binary and nested | Prefix decimal x with id. Add a trailing exclamation mark in the nested variant. Check lengths against decimal digit boundaries. |
| Chains | Run the shorter cycle with 31 and 191 additions. Check exact equality against one suffix literal. |
| Filter | Use x parity to select a or b from 32 copies of ab. Match a tuple containing 32 copies of the selected character. |
| Recursive output | On the shorter cycle, append a letter through eight recursive calls to a callback returning `"x"`. Emit one eight-character string per state. |
| Text in state | Store the decimal rendering alongside x. Require agreement and exactly 100,001 distinct states on wraparound. |
| Tuple control | Append x to `<<1,2>>` and check the third element. Require the full cycle. |

### Performance decisions

Measure CPU time, launch-to-exit wall time and peak RSS per workload.
Use five rotating runs, one worker, pinned versions, identical checks and the same Mac. Keep all samples and report medians.
Check outputs and distinct states before comparing times. Mark unsupported runs and mismatches separately.

- Compare the base, candidate, Manyan and TLC on existing workloads. Include everystate on all four TLA-006 workloads.
  Cover EWD840, MCPaxosTiny, both private controls, tuple operations, ordinary recursion and forwarded callbacks.
- Compare the candidate against TLC and Manyan on short and long chains, filters, recursive output, the cycle above and private generation.
  Use the cycle above with `x < 100001` to isolate search cost. Record baseline failures without treating them as timings.
- Target lower CPU and wall time than TLC and CPU parity with Manyan. Investigate misses with profiles before recommending further work.
  Define CPU parity as a median no higher than Manyan's. Apply the TLA-006 wall and memory limits per release model.
  Show the same limits as diagnostics for other models. Hold any repeatable CPU or wall target miss on new workloads for explicit review.
  Supply the profile and measured trade-off before requesting an exception. A missing comparator cannot establish parity.
- Repeat apparent regressions in reverse order under comparable load. Inspect allocation changes and CPU profiles.
  Block submission on repeatable regressions against the base or unexplained differences in behavior. Disclose unresolved noise and reference gaps.
  Report pre-existing release misses separately. Never offset one workload with another.

## Risks and mitigations

- Direct chains can skip a failing inner operation. Test source locations and event order with a failing middle operand.
- Recursive calls can still retain prefixes across call boundaries. Measure them separately and fail incomplete on storage exhaustion.
- Character rules can differ outside TLC's accepted source repertoire. Label extension cases separately and use explicit expectations.
- Timings can hide startup costs or skipped work. Pair small cases with repeated operations and include deliberately wrong invariants.

## Counterfactual

**Confirmed for the plan.** Every requested outcome has a verification step. The comparison identifies remaining CPU gaps for review.

| Criterion | Steps |
| --- | --- |
| Unchanged inputs, native use and routine invocation, TLA-001, TLA-004, TLA-018 | 1, 3, 6 |
| Verdicts, incompleteness, errors and output, TLA-002, TLA-003, TLA-008 through TLA-010, TLA-016 | 2 through 6 |
| Safety, deadlocks, fairness and witnesses, TLA-011 through TLA-015 | 5, 6 |
| Authoring and saved translations, TLA-005, TLA-017, TLA-019, TLA-020 | 6 |
| Reference performance and regression protection, TLA-006 | 6, 7 |
| Scenario coverage and exact migration output | 1, 6, 7 |

TLA-007 covers other toolchain workflows outside this change.

## Open questions

Review the remaining CPU gaps against Manyan before submission. The release thresholds remain unchanged.
