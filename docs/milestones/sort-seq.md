# Sort sequences in TLC comparison order

The native `SortSeq` implementation preserves the comparisons that can change a verdict.
The [implementation results](../../experiments/milestone-6.5/tuple-comparisons.md#sortseq-results) cover all 182 conclusive tuple trials.
The regression suite checks output before errors, captures, and comparisons with strings.

## Approach summary

The compiler binds two elements to a comparator using the same call machinery as `SelectSeq`.
The worker evaluates the input once and copies it into a temporary tuple.
It inserts each new item by comparing it with successive neighbors to its left.
A false result ends that insertion immediately.

This order matters because a comparator can print, fail or move equal keys.
A library sort can change which pairs the model observes.
The optimizer must track the input and any variables the comparator reads from its surroundings.
The parser, CLI, formatter and state store need no new interfaces.
Reverse order costs quadratic time, with one result tuple and temporary storage for the comparator.

## Out of scope

Keep the existing limits on Unicode, mixed equality and configured operators that require extra instance arguments.
Leave `SelectSeq` behavior unchanged.
Defer alternative sorting algorithms, new caches and changes to the release limits.
This work covers one TLC operator. It does not establish general TLC compatibility.

## Plan

1. **Keep the original test as the acceptance criterion.**
   Use `testdata/compatibility/score-v1/sequences-and-sets.json:546` unchanged.
   In `cmd/gotla/tuple_comparisons_test.go:50`, run every conclusive row, including `unsupported-sort`.
   Require the real CLI and both workers to agree on the pass and its single reachable state.
   Keep all 131 inconclusive rows outside the denominator.

2. **Keep the prototype's compiler contract.**
   The resolver already requires a binary operator at `internal/resolve/standard.go:41`.
   In `internal/compile/operator.go:195`, resolve named, local, forwarded, configured and anonymous comparators.
   Share the existing built-in operations and effect flags for supported infix comparators.
   Pass compiled locals through `predicateCall` in `internal/compile/bindings.go:197`.
   Keep the unary path for `SelectSeq`.
   Reject unsupported substitutions before exploration.

   Keep `program.SortSeq` at `internal/program/program.go:110`.
   Operand A selects the input, B selects the comparator, and Value starts two consecutive local slots.
   Reserve B = −1 for a bare numeric or quoted comparator body, including parentheses.
   Raise that error when execution reaches the sort, even for an empty input.
   A branch that skips the sort must skip the error.

3. **Keep comparison order observable.**
   Dispatch through `internal/eval/expression.go:243` to `internal/eval/sequence.go:294`.
   Copy tuples and functions indexed by `1..n` with `copySequence`.
   Convert text with `appendCharacters` from `internal/eval/string_sequence.go:135`.
   Move values only, keeping the keys in place.
   Use `matches` at `internal/eval/quantifiers.go:162` to reclaim temporaries safely.
   Poll for cancellation inside the comparison loop.

   For `SortSeq(<<3,2,1>>, <)` the worker makes these calls in order.

   | Incoming item | Left neighbor | Partial result after the insertion |
   | --- | --- | --- |
   | 2 | 3 | `<<2,3>>` |
   | 1 | 3, then 2 | `<<1,2,3>>` |

   Mark `SortSeq` as a mapping producer in `internal/compile/comparison.go:80`.
   Otherwise, a model that only sorts text can skip mixed comparison analysis.
   Keep the tuple result at line 354 and the composite marker in `internal/compile/rendering.go:23`.
   In `internal/optimize/dependencies.go:150`, bind both slots only inside the comparator.
   Include the source sequence and captured reads in the enclosing cache key.
   Effects or unknown dependencies prevent reuse.

4. **Add the missing regression cases.**
   Extend `cmd/gotla/sort_test.go` with the probes below.
   Use the CLI and worker comparison at `cmd/gotla/tuple_comparisons_test.go:17` for invariant cases.
   Use `cmd/gotla/finite_test.go:135` for action violations and output limits.
   Check output, pending properties, error location and exit status on failures.
   Keep the original unsupported display test meaningful with a different unsupported expression in `cmd/gotla/finite_test.go:1423`.

5. **Recheck the candidate and publish the evidence with the change.**
   Follow [the compatibility procedure](../compatibility.md#compare-a-checker-pr) on the actual base and final candidate.
   Record both scores, each changed case and the performance comparison in the PR.
   Keep the original measurements in [the report](../../experiments/milestone-6.5/tuple-comparisons.md#sortseq-results).
   Identify the pinned ARM64 Temurin 21.0.13.1+2 runtime from `testdata/tools.json:10–15` when quoting TLC timings.
   The Java executable matched the pinned digest. Both the launcher and JVM library are ARM64 despite the TLC banner.
   Update `README.md` with the score and PR link when the PR exists.
   Retain the Unreleased entry in `CHANGELOG.md` and the examples in `docs/development.md`.

## Assumptions validated

The base was `4f3dc88`. A fresh build of the working tree matched the measured binary with SHA-256 prefix `f60648953173`.
Line references point to the implementation and its tests.

| Assumption | Initial assessment | Evidence and verdict |
| --- | --- | --- |
| The existing resolver and call scopes suffice. | Verified | `internal/resolve/standard.go:41` and `internal/compile/bindings.go:368` handle arity and captures. Forwarding a comparator that prefers 2 yielded `<<2,3,1>>` in both tools. Confirmed. |
| Insertion reproduces the pairs TLC visits. | Risky | The [generated comparison](../../experiments/milestone-6.5/tuple-comparisons.md#comparator-checks) matched 726 results and all 474 printed pairs. Confirmed for these inputs. |
| Reusing temporary storage preserves the caller's values. | Risky | `cmd/gotla/sort_test.go:118` exercises 780 nested comparisons. `internal/eval/sequence_test.go:140` cancels after five events and repeats the sort. Both passed. Confirmed. |
| A sorted function or string behaves like a tuple. | Plausible | TLC 2.19 and gotla both returned true for the three character comparisons below. Confirmed for these inputs. |

**Falsifier.** Reject this design if a valid probe visits different pairs, changes a capture or returns a different sequence.
The additional probes found no such difference.
The tools report failures differently. TLC can repeat prints during setup and error reporting.
Gotla preserves the events from its own evaluation under [TLA-010](../product.md#tla-010-model-output-and-distinct-states).

Commit `aa9e3e3` introduced the sequence helpers. Commit `1662912` changed evaluator dispatch.
The only consumers of `predicateCall` are filtering and sorting.
The new instruction also affects tuple classification, rendering and dependency analysis.
The resolver and CLI tests already cover wrong arity at `cmd/gotla/finite_test.go:2173`.
No separate sorting engine or new test harness is necessary.

## Project conventions to follow

- **`AGENTS.md:11,60–65`**. Step 5 uses the repository's Go toolchain, release check, gofmt, vet, package checks, build and local acceptance.
- **`docs/architecture.md:72–84`**. Steps 2 and 3 keep mutable state in each worker. Both modes share the same behavior tests.
- **`AGENTS.md:55–56`**. Step 4 uses Go tests and real CLI scenarios. Keep component tests and benchmarks in `internal/testcheck/workloads.json:157–216`.
- **`AGENTS.md:72–78`**. Step 5 compares pinned references and keeps private evidence outside the checkout.
- **`docs/README.md:10–17`**. Step 5 keeps the design, operating instructions and measurements in their respective guides.
- **`docs/architecture.md:19–20`**. The operation runs synchronously inside a worker. It needs no ports, services, migrations, new dependencies or background jobs.

## Test plan

**Unit tests.** Keep independent tests for lowering, dependency keys and cancellation.
Use `internal/compile/lower_test.go:679`, `internal/optimize/choices_test.go:121` and `internal/eval/sequence_test.go:140`.
Check slot order, captured next-state reads, rejection of effectful reuse, input immutability and reuse after interruption.

**Integration tests.** Retain strict and non-strict ties, strings, functions, nested calls, configuration overrides and invalid comparators.
Add these cases from the local comparison with pinned TLC 2.19.
Use `EXTENDS Integers, Sequences, FiniteSets, TLC` with a single state and a self-loop.

| Scenario | Input or comparator | Required result |
| --- | --- | --- |
| Capture a changing key | `[k \in 1..3 |-> SortSeq(<<3,1,2>>,LAMBDA a,b:a=k /\ b#k)]` | `<<<<1,3,2>>, <<2,3,1>>, <<3,1,2>>>>` |
| Recursive operator | `Lt(a,b) == IF a=0 THEN b>0 ELSE IF b=0 THEN FALSE ELSE Lt(a-1,b-1)` | Declare `RECURSIVE Lt(_,_)`. Sorting `<<3,1,2>>` yields `<<1,2,3>>`. |
| Skip a failing comparison | Compare `<<1,3,2>>`. Print each pair and return false except for division by zero on `<<2,1>>`. | Only `<<3,1>>` and `<<2,3>>` print before the unchanged tuple. |
| Keep duplicate events | `SortSeq(<<1,1,1>>,LAMBDA a,b:PrintT(<<a,b>>) /\ a<=b)` | Require three identical `<<1,1>>` events followed by the printed result `<<1,1,1>>`. |
| Preserve output on error | `SortSeq(<<3,2,1>>,LAMBDA a,b:PrintT(<<a,b>>) /\ 1 \div (a-1)=1)` | Exit 3 with evaluation error and the two events `<<2,3>>`, `<<1,3>>`. |
| Compare the result to text | Sort `"ba"`, a singleton function returning `"a"`, and a function returning `"b"` then `"a"`. Always return true. | The results equal `"ab"`, `"a"` and `"ab"` respectively. |
| Preserve the mixed comparison limit | `SortSeq(<<1>>,LAMBDA a,b: TRUE)="a"` | TLC reports an error. Gotla stops with exit 2 at `internal/eval/comparison.go:101`. Neither returns a verdict. |

**End to end.** Keep the two-state counterexample and the three-state action property at `cmd/gotla/sort_test.go:147`.
Replay both states, including the change from `flag=TRUE` to `flag=FALSE`.
Check `q` before and after sorting and verify the incoming action at each step.
For the current fixture, `Init` points to `Audit.tla:7:23` and `Next` to `Audit.tla:8:9`.

TLC reproduced the concrete trace without `ALIAS`. The pinned version rejects that directive, so check display fields separately in gotla.
At `cmd/gotla/sort_test.go:240`, validate and check before and after formatting.
Require an idempotent second pass and unchanged configuration bytes.

**Check a transition to a known state.** Run the `NoWrap` case at `cmd/gotla/sort_test.go:186`.
Use the three-state counter and the existing `check` helper at `cmd/gotla/finite_test.go:135`.

Set `PROPERTY NoWrap`. Require exit 1, kind `action` and property `NoWrap`.
The tuple helper expects an invariant violation on exit 1.
Both TLC and the prototype found an action violation with the trace `0 → 1 → 2 → 0`.

```tla
Init == x=0
Next == x'=(x+1)%3
NoWrap == [][Head(SortSeq(<<x,x'>>,<))=x]_x
```

**Check the output limit.** Use the same finite model helper for a separate one-state model.
Set `INVARIANT Check`. The tuple helper expects an unsupported feature on exit 2.

```tla
Check == Len(SortSeq([i \in 1..1000 |-> i],LAMBDA a,b:PrintT(<<a,b,a,b>>)))=1000
```

The prototype stopped with `output-limit` and exit 2. The property stayed pending.
An independent enumeration matched all 342,698 events.
For each incoming integer `a`, the left neighbors run from 1 through `a-1`.

The JSON array occupied 8,388,603 bytes. The next event required 25 more bytes.
Use the prefix check at `cmd/gotla/filter_output_test.go:85` as a guide.

**Manual checks.** Use [the package and acceptance commands](../../AGENTS.md#check-a-change) and [both frozen suites](../compatibility.md#compare-a-checker-pr).
Repeat the [generated comparator checks](../../experiments/milestone-6.5/tuple-comparisons.md#comparator-checks) for any change to comparison order or effects.
Repeat the [sorting benchmarks](../../experiments/milestone-6.5/tuple-comparisons.md#sorting-measurements) and the four workload comparisons if production code changes.
Use the same hardware, one worker and matching verdicts.
Report CPU, elapsed time and peak RSS independently.

| Acceptance measure | Master | Prototype target to retain |
| --- | ---: | ---: |
| Conclusive tuple trials | 181/182 | 182/182 |
| score-v1 | 349/353 | 350/353 |
| score-v2 | 401/405 | 402/405 |
| Missed or extra violations | 0 | 0 |

Require every previous match and the recovered pass. Stop on any new mismatch, even if the totals improve.

## Risks and mitigations

- **Long sorts.** Reverse order takes `n(n−1)/2` comparisons. Keep cancellation inside the loop. The comparator can allocate additional temporary values.
- **Skipped effects.** Reusing a result can omit output. Exercise repeated pairs and check every event in order.
- **Performance variation.** [EWD840 measurements](../../experiments/milestone-6.5/tuple-comparisons.md#ewd840-follow-up) disagree across runs. Keep all results and investigate a repeatable slowdown.
- **Release qualification.** Both builds exceed the private memory limit. The prototype used 2.63 times Manyan on each private workload. Keep the 2.5 times limit.

## Counterfactual

**Confirmed with gaps.** Each feature criterion has a step. The separate release memory requirement remains unmet.

| Product criterion | Evidence required |
| --- | --- |
| TLA-001, TLA-002 and TLA-004 | Steps 1 and 5 run the existing inputs with the native checker and preserve every verdict. |
| TLA-003, TLA-008 and TLA-016 | Steps 2 through 4 check cancellation, unsupported forms, arity errors and exit codes. |
| TLA-010, TLA-011 and TLA-014 | Steps 3 and 4 preserve event order, check actions and validate the concrete counterexample. |
| TLA-005, TLA-019 and TLA-020 | Step 4 checks formatting and validation using the existing authoring commands. |
| TLA-006 | Step 5 reports each model separately. The existing private memory overrun remains outside this change. |

## Open questions

No product or architecture decision remains. The [verification report](../../experiments/milestone-6.5/tuple-comparisons.md#sortseq-results) covers the approved tests and known limits.
