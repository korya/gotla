# String and tuple comparisons in TLC

On 2026-12-29, gotla [ecf6133](https://github.com/korya/gotla/commit/ecf6133108360f870ce36cc674e11d2174af48b9) missed all eight violations from [#93](https://github.com/korya/gotla/issues/93). An experimental evaluator recovered all eight. This report records the experiments behind the [implementation plan](../../docs/milestones/tuple-comparisons.md).

## Reproduce the difference

Run with one worker and the configuration below. The [pinned tools](../../testdata/tools.json) include TLC 2.19 at `5a47802`. We used Go 1.27.5 on Apple Silicon and capped gotla at 1,000 states.

```tla
---- MODULE Audit ----
EXTENDS Integers, Sequences, FiniteSets, TLC
VARIABLES x, ok, s
C == {<<"a","b">>}
Init == x = "ab" /\ ok = TRUE /\ s = {<<"a","b">>}
Next == x'=x /\ s'=s /\ ok'= (x \notin {<<"a","b">>})
Check == ok
====
```

Save the module as `Audit.tla` and the configuration as `Audit.cfg`.

```text
INIT Init
NEXT Next
INVARIANT Check
```

Use the [pinned reference procedure](../../docs/compatibility.md#check-the-frozen-reference) to locate the jar.

```sh
gotla check Audit.tla --config Audit.cfg --workers 1 --max-states 1000 --json
java -cp "$TLA2TOOLS_JAR" tlc2.TLC -workers 1 -config Audit.cfg Audit
```

Gotla finds one state and passes. TLC finds a second state with `ok = FALSE` and reports a violation. Replace the right operand of `\notin` to test which distinctions matter.

| Right operand | TLC outcome |
| --- | --- |
| `{<<"a","b">>}`, `{t : t \in s}`, `s \cup {}` | Violation |
| `C`, `s`, `{} \cup s`, `{t \in s : TRUE}` | Evaluation error |

The [linear search](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/ValueVec.java#L151-L174) asks each [tuple](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/TupleValue.java#L88-L103) to compare itself with the string. Binary search on a normalized set asks the [string](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/StringValue.java#L47-L79) to compare itself with the tuple. [Union](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/SetEnumValue.java#L141-L214) returns the right operand unchanged when the left set is empty.

## What the experiments ruled out

- Inspecting the finished instruction alone loses information. A diagnostic build printed the same tail for positive membership in the inline set and in `C`. Both ended in `Tuple(3,5) Set(5,6) Contains(9,13)` with identical argument indexes.
- A function can have the same entries as a tuple. TLC accepts `<<"a","b">> = x` and rejects `[i \in 1..2 |-> IF i=1 THEN "a" ELSE "b"] = x`. Comparing that tuple directly with the function succeeds.
- A local definition can change lookup behavior. For `LET V == {<<"a","b">>} IN x \in V /\ Cardinality(V)=1`, TLC evaluates the predicate to true. Adding `/\ x \in V` at the end produces an error.
- A shortcut for small inline sets still missed the image and union violations. A program-wide check for any record rejected a valid inline test followed by `/\ [a |-> ok].a`.

## Frozen comparisons

Both [suites](../../docs/compatibility.md) use the same pinned expectations across binaries. The expanded suite includes the default cases.

| Trial | Default matches | Expanded matches | Misses, default / expanded | Extra violations, default / expanded |
| --- | ---: | ---: | ---: | ---: |
| Base | 307/353 | 343/405 | 17 / 21 | 9 / 21 |
| Membership | 318/353 | 362/405 | 9 / 13 | 6 / 10 |
| Tuple on the left of equality or inequality | 317/353 | 353/405 | 17 / 21 | 9 / 21 |
| Both changes | 328/353 | 372/405 | 9 / 13 | 6 / 10 |
| Both with the other set operations | 328/353 | 372/405 | 9 / 13 | 6 / 10 |

No scored match regressed. Twelve unscored cases changed to incomplete, including reversed membership and stored sets. The equality cases previously produced input errors.

## Live trials

We ran 75 frozen sequence cases and 238 additional variations against TLC. The table covers only the 182 conclusive results. Each row adds to the preceding one.

| Trial | Matches | Misses | Extra violations | Incomplete | Input errors |
| --- | ---: | ---: | ---: | ---: | ---: |
| Base | 48 | 24 | 79 | 1 | 30 |
| Membership and equality | 143 | 8 | 9 | 19 | 3 |
| Subset and powerset | 156 | 2 | 2 | 19 | 3 |
| Intersection and difference | 160 | 0 | 0 | 19 | 3 |

The [trial table](tuple-comparisons.tsv) records each input and outcome. Read each line as tab-separated text with literal quotes. The columns from `base` through `expanded` follow the four rows above. Count TLC exits 0 and 12 as a pass and an invariant violation respectively. Exclude every other TLC exit.

- A dash in all four source columns refers to the case name in [sequences and sets](../../testdata/compatibility/score-v1/sequences-and-sets.json) or the [expanded matrix](../../testdata/compatibility/score-v2/matrix-sequences.json).
- For the other cases, keep the first two module lines above. Insert `declarations`, replacing literal `\n` in that column only with line breaks. Append the last three fields as the bodies of `Init`, `Next` and `Check`. End with `====` and use the same configuration.
- The width sweep and ASCII control repeat one input under different names. We count trials, including that repeat. These examples stay outside the frozen score.

Use these predicates and their negations in the assignment to `ok'` to expose gaps outside the score. TLC evaluates each positive form to true.

```tla
{x} \subseteq {<<"a","b">>}
{x} \in SUBSET {<<"a","b">>}
{x} \cap {<<"a","b">>} = {x}
{x} \ {<<"a","b">>} = {}
```

The last build gave identical JSON with and without the execution plan across the 313 trials. All 61 reported counterexamples matched TLC's property and state values. The 22 remaining gaps included local definitions, helper calls, conditional sets, record expressions, Cartesian products and an unrelated sort.

TLC gave no verdict on 131 trials. The last build returned 84 incomplete checks, 36 input errors, nine passes and two violations on those inputs. None count as matches. The trials target failure modes and do not estimate agreement across projects.

## Assignment controls

Five additional tests checked how earlier assignments affect comparisons. Use just `VARIABLE x`, `Init == x = "ab"` and `Check == x = "ab"` with the same configuration.

| Next | TLC | Base |
| --- | --- | --- |
| `x'=x /\ x' \in {<<"a","b">>}` | Pass, one distinct state | Input error |
| `x' \in {<<"a","b">>} /\ x'=x` | Pass, two distinct states | Input error |
| `x' = <<"a","b">> /\ x'=x` | Pass, two distinct states | Input error |
| `x'=x /\ x' = <<"a","b">>` | Evaluation error | Input error |
| `x'=x /\ x \in {<<"a","b">>}` | Pass, one distinct state | Deadlock |

These assignment controls came after the live trials. The experimental builds used temporary code and have no performance qualification. Recreate these examples as permanent tests before implementing the fix.

## Normalized search

Follow-up probes found additional misses outside the 313 trials. Use the first module above with `C` replaced by `C2 == {"ab"}`. Set `x = <<"a","b">>` and `s = {"ab"}` in Init. Keep `ok = TRUE` and replace the set on the right of `\notin` in Next.

| Right operand | TLC outcome | Base |
| --- | --- | --- |
| `s`, `C2`, `s \cap {"ab"}`, `s \ {}` | Violation | Pass |
| `{"ab"}`, `s \cup {}` | Evaluation error | Pass |

[TLC's tuple comparison](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/TupleValue.java#L65-L103) compares lengths first, then elements. Its [string order](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/util/UniqueString.java#L222-L227) uses interned identifiers. Gotla uses lexical order in `internal/value/pool.go:139-154`.

Remove the `C2` declaration completely for the next test. Keep the same tuple probe and use `ok' = (x \notin s)`. Changing the order of the strings in Init changes the observed reference verdict.

| Initial s | TLC outcome | Base |
| --- | --- | --- |
| `{"ab","ba","aa"}` | Violation | Pass |
| `{"ab","aa","ba"}` | Pass | Pass |

All six permutations with three probes each produced 12 violations and six passes. The probes were the character tuples for `"ab"`, `"ba"` and `"aa"`. A linear scan would find a match in every trial. The proposed implementation reports incomplete when it cannot prove the required search order.

## Nested tuples and tentative assignments

Use the original module without the constant definition for these expressions. Change the initial value of `x` and the expression assigned to `ok'`.

| Initial x | Expression | TLC outcome | Base |
| --- | --- | --- | --- |
| `<<<<"a">>>>` | `x # <<"a">>` | Violation | Pass |
| `<<"a">>` | `x \notin {<<<<"a">>>>}` | Violation | Pass |
| `"ab"` | `<<<<"a">>>> = "a"` | Pass | Input error |
| `"ab"` | `<<[i \in 1..1 |-> "a"]>> = "a"` | Evaluation error | Input error |
| `"ab"` | `x \in {IF k=1 THEN <<"a","b">> ELSE <<1,2>> : k \in 1..2}` | Pass | Violation |
| `"ab"` | `x \in {IF k=1 THEN <<1,2>> ELSE <<"a","b">> : k \in 1..2}` | Evaluation error | Violation |

The next invariant passes in TLC. Replace the first assignment in `ENABLED` with `x' = [i \in 1..2 |-> IF i=1 THEN "a" ELSE "b"]`. TLC reports an evaluation error. The base reports input errors on both.

```tla
---- MODULE Audit ----
EXTENDS Integers
VARIABLE x
Init == x = <<"a","b">>
Next == x'=x
Check == ENABLED (x' = <<"a","b">> /\ x' = "ab")
====
```

## Enumerating a mixed domain

With `VARIABLE x`, `Init == x = "a"` and `Check == x = "a"`, try `Next == x' \in {"a", <<"a">>} /\ x'=x`. TLC passes with one distinct state. Gotla at the base reports an input error. Replacing the second assignment with a directional test alone could admit a second state.

[TLC enumerates a normalized domain](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/SetEnumValue.java#L432-L446). During [duplicate removal](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/ValueVec.java#L177-L200), it compares the later tuple against the earlier string and retains the string. Reversing these elements causes an evaluation error. The same results hold for `Next == \E y \in {"a", <<"a">>} : x'=y /\ x'=x`.

With the homogeneous domain `{<<"a">>,<<"b">>}`, TLC passes with two distinct states for both forms. Ordinary enumeration is safe here. The repeated equality retains the tuple containing `"a"` and rejects the tuple containing `"b"`.

## Change tests

[Action evaluation](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/Tool.java#L2309-L2341) compares the old value with the new one. [A prebound variable under ENABLED](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/Tool.java#L2975-L2991) reverses the direction for `UNCHANGED x`.

Use `VARIABLE x`, `Init == x = <<"a">>` and the definitions below. Configure `INIT Init`, `NEXT Next` and the indicated check. To reverse the pair, start with `"a"` and assign `<<"a">>` instead of `"a"`. The base reports input errors for all eight cases.

| Next | Safe | Configuration | TLC | TLC reversed |
| --- | --- | --- | --- | --- |
| `x' = "a"` | `[][FALSE]_x` | `PROPERTY Safe` | Pass | Error |
| `x' = "a"` | `[][UNCHANGED x]_x` | `PROPERTY Safe` | Pass | Error |
| `x' = "a" /\ UNCHANGED x` | `TRUE` | `INVARIANT Safe` | Pass | Error |
| `x' = x` | `ENABLED (x' = "a" /\ UNCHANGED x)` | `INVARIANT Safe` | Error | Pass |

The first three passing checks each reach two distinct states. The language can consider a transition unchanged while the storage keys remain different.

## Filters and images

[Filtering an enumerated set](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/Tool.java#L2040-L2083) inherits the source's normalization status after enumeration. A set image produces a fresh set. Use the first module without `C` and assign `ok' = (x \notin S)`. Substitute each expression below for `S` directly.

| Initial x | Domain D | `{t : t \in D}` | `{t \in D : TRUE}` | `{t \in D : FALSE}` |
| --- | --- | --- | --- | --- |
| `<<"a","b">>` | `{"ab"}` | TLC error | Violation | Pass |
| `"ab"` | `{<<"a","b">>}` | Violation | TLC error | Pass |

Replace `D` inline in each expression. The base passes all six checks.

## Implementation results

The implementation on 2026-12-29 recovered all eight missed violations in [#93](https://github.com/korya/gotla/issues/93). The comparison uses the unchanged [score suites](../../docs/compatibility.md), base `ecf6133` and the working build. The binary SHA-256 prefixes were `184287a99328` and `848ccb282f91`. The expanded suite includes the default suite.

| Suite | Base | Candidate | Missed violations | Extra violations | No gotla verdict | No TLC verdict |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| score-v1 | 307/353 (86.97%) | 328/353 (92.92%) | 17 → 9 | 9 → 6 | 20 → 10 | 93 |
| score-v2 | 343/405 (84.69%) | 372/405 (91.85%) | 21 → 13 | 21 → 10 | 20 → 10 | 101 |

Neither suite lost a match or gained a missed violation. The recovered violations were `guard-characters`, `guard-string`, `seq-empty-forward-notin`, `seq-single-forward-notin`, `seq-two-forward-notin`, `set-comprehension`, `set-inline` and `set-union`. Three false alarms and ten rejected equalities also recovered on score-v1. The additional eight recoveries in score-v2 were false alarms in the positive and boundary sequence matrix.

The same 23 unscored cases changed to incomplete in both suites. These were `eq-string`, the five forward equality and five reverse right-operand cases, both reverse membership variants in those five families, `set-filtered` and `set-in-state`. The base gave 11 input errors, five violations and seven passes. TLC gave no verdict on any of them.

### Replay against TLC

Both workers produced byte-identical JSON on all 313 [trials](tuple-comparisons.tsv). Among 182 conclusive reference runs, the candidate matched **178**. The 113 passes agreed on distinct state counts. All 65 violations agreed on the property and state values. This retained all 160 previous experimental matches and recovered the other 18 targeted cases.

| Remaining case | Candidate outcome | Reason |
| --- | --- | --- |
| `unsupported-sort` | Incomplete | `SortSeq` remains unsupported. |
| `p-morecprod`, `p-check-cartesian`, `p-check-cartesian-negative` | Input error | Cartesian product checks remain outside this change. |

Of the 131 trials without a TLC verdict, gotla reported 119 incomplete checks, eight input errors, three passes and one violation. The four conclusive gotla answers involved supplementary characters (`string-len`, `p-emojiF`) and set equality (`p-sub-equalset`, `p-sub-equalset-negative`). None contributes to agreement.

The additional direction, assignment, filter, image, generator and change controls recovered 35 conclusive answers. Two larger normalized searches (`p-rev-multihit`, `p-rev-multimiss`) and all 18 permutations and probe combinations in the order experiment stopped incomplete. Those 20 cases can depend on the reference's string ordering. They are separate from both frozen scores and the 313 trials.

The CLI scenarios also exercised VIEW, symmetry, deadlock, a known successor, fair progress and a stuttering counterexample against TLC. The nested fairness counterexample reaches the second state and stutters there. Action composition is a gotla-only control because the pinned TLC rejects it.

### Whole-process performance

Each [pinned tool](../../testdata/tools.json) ran five times per workload on the same Apple M4 Max. We used Go 1.27.5, one worker and identical inputs and checks. Each cell gives **median CPU ms / wall ms / peak RSS MiB**. Base, Manyan and candidate alternated order. TLC and everystate ran in a separate batch. Other activity on the Mac varied, particularly during the final batch. Treat small differences in elapsed time cautiously.

| Workload | Base | Candidate | Manyan |
| --- | ---: | ---: | ---: |
| EWD840 | 7.509 / 11.777 / 7.312 | 7.338 / 9.946 / 7.250 | 6.515 / 9.386 / 4.438 |
| MCPaxosTiny | 162.082 / 213.646 / 10.672 | 172.043 / 182.619 / 10.906 | 174.631 / 198.175 / 7.219 |
| Private 1 | 4,181.916 / 4,241.086 / 15.188 | 4,547.995 / 4,875.717 / 16.172 | 8,522.959 / 8,922.028 / 6.297 |
| Private 2 | 3,665.576 / 3,772.556 / 15.188 | 3,936.155 / 4,072.882 / 16.047 | 5,213.225 / 5,279.728 / 6.156 |

| Workload | everystate | TLC |
| --- | ---: | ---: |
| EWD840 | 6.709 / 8.020 / 12.469 | 854.889 / 772.007 / 265.453 |
| MCPaxosTiny | 346.182 / 348.377 / 14.766 | 3,067.504 / 1,842.362 / 902.891 |
| Private 1 | 29,619.921 / 29,837.700 / 17.062 | 66,335.113 / 67,625.185 / 10,152.234 |
| Private 2 | 16,653.090 / 16,686.660 / 17.219 | 27,407.294 / 27,231.263 / 10,204.375 |

**[TLA-006](../../docs/product.md#tla-006-performance) remains unmet.** All four wall times passed. The public workloads passed the RSS limit. The private workloads used 2.57× and 2.61× Manyan's RSS, exceeding the 2.5× limits by 0.43 and 0.66 MiB respectively. CPU versus base changed by −2.3%, +6.1%, +8.8% and +7.4% in table order.

An early guard disabled scalar memoization whenever a helper contained a possible mixed comparison. Restoring scalar keys and guarding fast comparisons at runtime removed most of that slowdown. A second profile found repeated allocations for fresh sets. Reusing worker scratch and allowing a closed helper to cache bounded text-only answers for text probes reduced peak memory. The remaining costs include the compiler's origin tables and runtime checks for uncertain operands.

### Small comparison models

Five one-worker runs per example, with the same units as above. These timings include startup. The base missed the first two violations and rejected the last two checks. Manyan exited 75 on all four. Their times are excluded.

| Trial | Verdict | Candidate | TLC |
| --- | --- | ---: | ---: |
| `guard-characters` | Violation | 3.678 / 5.722 / 6.203 | 576.968 / 633.998 / 97.453 |
| `p-rev-stored` | Violation | 3.561 / 6.027 / 6.172 | 622.132 / 649.403 / 96.391 |
| `seq-single-reverse-equal` | Pass | 4.156 / 7.112 / 6.109 | 621.430 / 687.828 / 97.125 |
| `gen-0-0` | Pass | 3.635 / 8.287 / 6.047 | 570.768 / 660.966 / 92.594 |


### Package benchmarks

Five 250 ms runs per benchmark with `-benchmem` and one package at a time. After an initial noisy lowering measurement, we repeated the existing benchmarks back to back on base and candidate. The table reports the medians from that repeat and the new candidate benchmarks.

| Benchmark | Base ns/op | Candidate ns/op | Candidate B/op | Candidate allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Lower | 753.9 | 725.6 | 2,828 | 18 |
| FunctionReuse | 46.71 | 47.54 | 8 | 1 |
| Membership | 34.92 | 34.70 | 0 | 0 |
| ComparisonAnalysis | — | 405.5 | 704 | 18 |
| ComparisonLookup/short | — | 238.8 | 0 | 0 |
| ComparisonLookup/early | — | 12,434 | 7 | 0 |
| ComparisonLookup/late | — | 25,214 | 17 | 0 |
| ComparisonLookup/miss | — | 25,341 | 17 | 0 |
| ComparisonLookup/prepared | — | 127.3 | 0 | 0 |

The existing benchmarks had identical allocation counts and byte totals on both revisions. The three large lookups evaluate all 1,024 elements even for an early match, preserving later effects and errors. The prepared case probes a single evaluated set eight times.

### Verification

Run the [comparison checks](../../docs/acceptance.md#tuple-comparison-checks) and [both score suites](../../docs/compatibility.md#compare-a-checker-pr). The candidate passed `python3 scripts/release.py check`, `gofmt -l .`, `go vet ./...`, `go run ./cmd/checkci` and all 82 local acceptance trials. The working CLI build matched the measured candidate byte for byte. A clean build of [f00ff08](https://github.com/korya/gotla/commit/f00ff0813b5cebe136a52dc04ee99b6d598e7c8e) had SHA-256 prefix `468a200f80fb`. Both suites reproduced every comparison result on this build.
