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

## Stored string sets and Cartesian products

The follow-up to [#93](https://github.com/korya/gotla/issues/93) compared master `fdd7739` with the initial prototype `525b47641859`. Neither frozen suite changed. Score-v1 matched 349/353 and score-v2 matched 401/405. Both had zero missed or extra violations.

The original [trial table](tuple-comparisons.tsv) now yields **181/182** conclusive matches in both workers, up from 178. The three Cartesian cases recovered two passes and one invariant violation. The remaining case uses `SortSeq` to sort integers.

### Additional CLI checks

Run the [tuple comparison checks](../../docs/acceptance.md#tuple-comparison-checks). The separate `TestNormalizedTupleSearch` and `TestTextProductProbes` cases use TLC 2.19 with one worker. Each scenario also compares the ordinary and planned workers. The table counts scenarios once.

| TLC result | Cases | Master | Development build |
| --- | ---: | --- | --- |
| Pass | 25 | 16 incomplete, 9 input errors | 23 passes, 2 incomplete |
| Invariant violation | 15 | 10 incomplete, 5 input errors | 14 violations, 1 incomplete |
| Evaluation error | 5 | 5 input errors | 3 incomplete, 2 input errors |

All 18 [permutation probes](#normalized-search) match TLC. For a stored set, TLC sorts by whole string identifiers. Its [binary search](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/ValueVec.java#L151-L173) compares the tuple against the midpoint. Tuple length comes first, then character identifiers. A linear scan would miss six of the 18 outcomes.

Three new conclusive cases remain incomplete. TLC passed the generated-string and punctuation probes. It violated the invariant for `<<"h","i">> \in s` with `s = {"hi","ha","ho"}`. Gotla lacks a rank for the character `"o"`. These checks return exit 2 under TLA-003.

### Ordering controls

A separate diagnostic generated two groups of 800 membership expressions. Each group used five standard import lists and 160 named sets per module. Each set had two to ten strings. A tuple spelling one of them was the probe. The first group included keywords and numerals. The second used lowercase text. Compare each printed Boolean individually, since a successful run alone cannot establish agreement.

The initial rank table disagreed on 67 expressions in the first group. The corrected table matched all 1,600 printed results. TLC interns numerals during parsing, skips the module header marker and introduces `LAMBDA` before quoted values. The permanent `TestTupleTokenOrder` checks the order against the pinned printer. Two former incomplete rendering checks now reproduce TLC violations because the source contains both numerals. The controls still require exit 2 for a generated numeral with no rank.

### A set image changes an unrelated lookup

On 2026-12-31 we tested the development binary above against pinned TLC 2.19 on Apple Silicon. Use the [same commands](#string-and-tuple-comparisons-in-tlc) and this module with `INIT Init`, `NEXT Next` and `INVARIANT Check`.

```tla
---- MODULE Audit ----
EXTENDS Integers, Sequences, FiniteSets, TLC
VARIABLES x,s
C == {"aa": i \in {"ab"}}
Init == x = <<"a","b">> /\ s = {"ab","ba","aa"}
Next == x'=x /\ s'=s
Check == (x \in s)
====
```

Only change the body of `C`. The last column comes from a temporary Go build overlay on the development tree. It collected quoted literals from the syntax tree, visiting each image's bounds before its body. It kept the original pass over identifier and numeral tokens.

| Body of C | TLC exit | Prototype exit | Overlay exit |
| --- | ---: | ---: | ---: |
| `{"aa": i \in {"ab"}}` | 12 | 0 | 1 |
| `{"ab": i \in {"aa"}}` | 0 | 1 | 0 |
| `{"ba": i \in {"aa"}}` | 12 | 0 | 1 |
| `{"aa": i \in {"ba"}}` | 0 | 1 | 0 |
| `{"aa": i \in {"ba" : j \in {"ab"}}}` | 0 | 1 | 0 |
| `{{"aa": j \in {"ba"}}: i \in {"ab"}}` | 0 | 1 | 0 |
| `{"ba" : i \in {"aa"},j \in {"ab"}}` | 0 | 0 | 0 |

The prototype (`525b47641859`) missed two initial violations and raised four false alarms. The overlay (`c433613db3b0`) agreed on all seven verdicts and retained all 1,600 printed results above. The [integrated version](#integrated-lookup-results) also handles the reserved names below.

For the first row, prepend `PrintT(ToString(s)) /\` to the invariant expression. TLC and the overlay print the strings in the order `ab, aa, ba`. The prototype prints `aa, ab, ba`. The original seven checks do not call the printer. The discrepancy affects the verdict independently of rendering.

### Reserved names in a stored set

On 2026-12-31 the same pinned reference exposed a second source of missed violations. Remove `C` from the module above. Use `s = {"ab","aa","WF_"}` in Init and `Check == PrintT(ToString(s)) /\ (x \notin s)`. Repeat with `"SF_"` as the third string.

| Third string | TLC order | TLC exit | Image overlay exit | Revised overlay exit |
| --- | --- | ---: | ---: | ---: |
| `"WF_"` | WF_, ab, aa | 12 | 0 | 1 |
| `"SF_"` | SF_, ab, aa | 12 | 0 | 1 |

A separate printer control put `SF_`, `WF_` and `LAMBDA` in that order after the standard module names and before ordinary quoted strings. The revised overlay (`ec1358e11323`) added the first two at the same point as `LAMBDA`, respecting prior occurrences. Both counterexamples start in Init.

The image overlay also matched the printed string order and verdict on every row in the preceding table with the printer enabled. Both workers agreed in the temporary CLI tests with and without printing.

### What a product factor observes

On 2026-12-31 we ran the same configuration and TLC build on this second module. Replace the second factor and initial value as shown.

```tla
---- MODULE Audit ----
EXTENDS Integers, Sequences, FiniteSets, TLC
VARIABLE x
P == {"b"} \X {"c"}
Init == x = "ab"
Next == x'=x
Check == x \in ({"a"} \X {IF (CHOOSE k \in {"zz","aa"} : TRUE)="aa" THEN "b" ELSE "c"})
====
```

| Initial x | Second factor | TLC exit | Reserved-name overlay exit | Factor overlay exit |
| --- | --- | ---: | ---: | ---: |
| `"ab"` | As above | 12 | 0 | 1 |
| `"ab"` | As above with `{"aa","zz"}` | 0 | 0 | 0 |
| `"ab"` | `{IF k="zz" THEN <<"b">> ELSE <<1>> : k \in {"zz","aa"}}` | 0 | 2 | 0 |
| `"ab"` | `{IF PrintT(k) THEN "b" ELSE "z" : k \in {"zz","aa"}}` | 0 | 0 | 0 |
| `"a"` | `1` | 12 | 3 | 1 |
| `"zb"` | `1` | 12 | 3 | 1 |
| `"ab"` | `1` | 75 | 3 | 3 |
| `"ab"` | `({"b"} \X {IF PrintT(9) THEN "b" ELSE "z"})` | 12 | 3 | 1 |
| `"ab"` | `P` | 12 | 2 | 1 |

The fourth row also checks output order. TLC prints `"zz"` then `"aa"`. The reserved-name overlay reversed those events. The nested product prints `9` once. TLC exit 75 indicates an evaluation error.

A diagnostic overlay (`cdf250c7515e`) activated the existing ordered iterator for mixed finite comparisons with non-range bounds. It recovered the first four results including event order. It matched 401/405 on score-v2 with no status changes against `fdd7739`. This broad trigger can affect unrelated optimizations. We did not measure its performance.

A further diagnostic overlay (`f8e5052d76ab`) deferred type checking for a literal factor and recognized nested products through fixed references. It matched all rows above and the seven image and two reserved-name verdicts. The experiment only handled literal scalars. Production needs a general distinction between evaluating a factor and probing it.

For two more controls, set `P == {"a"} \X {"b"}` and `x = "ab"`. Use `Check == {x} \subseteq P` and `Check == {x} \in SUBSET P` separately. TLC passed both. The reserved-name overlay returned incomplete on both. Following the pure fixed definition to the product in `mixedSubset` recovered both passes in a diagnostic build (`94f9e599e2e0`). This checks dispatch only. The final implementation must also preserve normalization when following a reference.

### Avoid ordering unrelated domains

The broad ordering control failed on the public MCPaxosTiny model on 2026-12-31. It returned exit 2 at `Paxos.tla:36:21` with `unsupported:rendering evidence`. Triggering the same global mode only when an image or choice had a non-range bound also failed. The original model passed with 3,921 states.

A diagnostic build (`a6c6463ac789`) instead sorted temporary copies of all-text domains for images and choices in the ordinary iterator and planned collector. It left existing rendering requests intact. It passed MCPaxosTiny with 3,921 states and EWD840 with 302 states using the pinned public inputs and one worker. It retained 401/405 on score-v2, passed 82/82 local acceptance trials and matched all 20 checks below.

| Scenarios | Expected outcomes |
| --- | --- |
| Seven image probes without printing | Five passes and two violations |
| Two reserved names with printing | Two violations |
| Nine factor checks | Three passes, five violations and one input error |
| Two named subset checks | Two passes |

The diagnostic scanned instructions at runtime to identify relevant bounds. Production needs a compiler decision per bound and explicit fallback for unsupported domains. The experiment gives no performance estimate.

### Unknown order must stop the producer

With the product module above, use the following invariant.

```tla
Check == x \in ({"a"} \X {IF (CHOOSE k \in {"zz","+"} : TRUE)="zz" THEN "b" ELSE "c"})
         /\ PrintT(1+1) /\ PrintT(ToString({"zz","+"}))
```

Pinned TLC reported an initial violation with no output. The local ordering overlay passed and printed twice. The printer had assigned a rank to `"+"` as if it were an ordinary literal. The character restriction on the final search did not protect the earlier choice.

In another diagnostic build (`2b49be7a50c5`), the compiler omitted unproven quoted ranks from the shared table. Both permutations stopped incomplete before emitting anything. The tuple and rendering tests passed and score-v2 stayed at 401/405. The missing rank still costs a verdict. Keep this control separate from the 20 cases above.

### Structural and symmetry controls for implementation

On 2026-12-31 we compared TLC with the prototype and the restricted ordering experiment. Use the product module above, add `Id(s) == s` and set `P == {"a"} \X {"b"}`. The ordering experiment alone failed the structural controls.

| Input | TLC | Restricted experiment |
| --- | --- | --- |
| `x = "a"`, second factor `SUBSET 1`, `[{"a"} -> 1]` or `[foo : 1]` | Initial violation for each | Input error for each |
| Same factors with `x = "ab"` | Evaluation error for each | Input error for each |
| Second factor `SUBSET (1 \div 0)` with either input | Evaluation error for each | Input error for each |
| Each of the nine combinations below | Pass | Incomplete |
| `x \in Id({"a"} \X {IF PrintT(9) THEN "b" ELSE "z"})` | Pass and one event | Incomplete |

For the nine combinations, set `x = "ab"`. Test each of `Id(P)`, `Id({"a"} \X {"b"})` and `(IF x="ab" THEN P ELSE {})` as D. Check `x \in D`, `{x} \subseteq D` and `{x} \in SUBSET D`.

For the symmetry control add `CONSTANT S` and `Sym == Permutations(S)`. Configure `CONSTANT S = {v1,v2}` and `SYMMETRY Sym`. Keep `x = "ab"` and check `x \in ({"a"} \X {"b"}) /\ (\A s \in {"zz","aa"}: TRUE)`. TLC, the prototype and the restricted experiment passed. The broad ordering trigger returned incomplete.

## Integrated lookup results

On 2026-12-31 we compared master `fdd7739` (binary SHA-256 prefix `73ab77ff2bb4`) with the combined development build (`fa3d1300a8e4`). The results below supersede the prototype measurements for this change.

| Check | Master | Combined |
| --- | ---: | ---: |
| Frozen score-v1 | 349/353 | 349/353 |
| Frozen score-v2 | 401/405 | 401/405 |
| Original conclusive tuple trials | 178/182 | 181/182 |
| Additional conclusive cases in the [45-case comparison](#additional-cli-checks) | 0/40 | 37/40 |

Neither frozen suite had a change in status, outcome or exit. Both had zero missed and zero extra violations. The local acceptance suite passed 82/82. The trial groups overlap. Do not add them to each other or to the frozen scores.

- The three recovered Cartesian trials were `p-morecprod`, `p-check-cartesian` and `p-check-cartesian-negative`. Integer `SortSeq` remains unsupported.
- The separate comparison matched 23 passes and 14 violations. As with the prototype, two passes and one violation had unknown ranks and stopped incomplete. All five TLC errors stayed outside the denominator.
- All 18 stored-set permutations matched. All seven image cases produced the expected five passes and two initial violations, both with and without printing. Both reserved names produced initial violations in both modes. The two rendering controls using source numerals also reproduced the violations.
- Both workers passed the [factor, dispatch and order tests](../../cmd/gotla/tuple_lookup_test.go). These include the nine forwarded or conditional product probes, a forwarded effect with exactly one event, deferred structural errors, nested products, symmetry and guarded output. A named conditional set keeps its normalization when passed through an identity operator. An alias with unknown order preserves the violation and falls back to the concrete state.
- Negation, subset, powerset, intersection, difference, a repeated assignment followed by membership and a duplicate string matched seven additional pinned TLC checks. These controls are separate from the frozen suites.

### Reproduce the ordering stress check

Use Python 3 with the [pinned jar and runtime](../../testdata/tools.json). Run from the repository root with the paths to Java and the jar in the environment. The script verifies the jar digest and creates temporary modules. It exits on a missing or different printed answer.

```sh
go build -o bin/gotla ./cmd/gotla
python3 experiments/milestone-6.5/tuple-lookups.py \
  --java "$JAVA" --tlc "$TLA2TOOLS_JAR" --candidate "$PWD/bin/gotla"
```

The [generator](tuple-lookups.py) uses seed 42 for each vocabulary and reproduces the ten original modules byte for byte. All **1,600** printed answers matched TLC 2.19. These are individual probes within ten runs, not 1,600 independent models.

### Regressions caught during integration

An early attempt to reject every nested string in a bound stopped MCPaxosTiny. Equal record keys and constant tags cannot distinguish two witnesses. The worker now compares only varying positions for unknown nested text order. A second attempt required ranks for pure images even when a caller only needed a canonical set. Both private workloads stopped early. The final plan distinguishes direct probes, observable iteration and materialization. It still refuses a mixed pair whose surviving element could depend on the unknown order. The [configured image regression](../../cmd/gotla/tuple_lookup_test.go) covers that distinction without private inputs.

Five rendering trials with multiple user modules also showed why identifier discovery must finish before discarding uncertain literal order. Keeping the proven identifiers restored all five. The new ranked search still declines user imports.

### Performance of the combined build

We used Go 1.27.5 on an Apple M4 Max and one worker per process. The developer comparison alternated the execution order over five trials per tool on the same inputs and checked verdicts and state counts. Each column reports a separate median. The change column compares the combined build with master. Negative means a decrease. The host had competing work, with about 47% CPU idle at the start. Small differences may reflect interference. This comparison uses Manyan 0.23.0 for the [TLA-006 limits](../../docs/product.md#tla-006-performance). It is separate from release qualification.

| Model | Median | Master | Combined | Manyan | Change |
| --- | --- | ---: | ---: | ---: | ---: |
| EWD840 | CPU ms | 7.686 | 7.018 | 5.342 | -8.69% |
| EWD840 | Wall ms | 9.419 | 9.742 | 7.135 | +3.43% |
| EWD840 | Peak RSS MiB | 7.500 | 7.484 | 4.453 | -0.21% |
| MCPaxosTiny | CPU ms | 161.791 | 163.476 | 165.370 | +1.04% |
| MCPaxosTiny | Wall ms | 162.734 | 165.284 | 168.697 | +1.57% |
| MCPaxosTiny | Peak RSS MiB | 11.219 | 10.875 | 7.266 | -3.06% |
| Private 1 | CPU ms | 4,493.722 | 4,594.846 | 8,317.720 | +2.25% |
| Private 1 | Wall ms | 4,500.525 | 4,605.498 | 8,347.447 | +2.33% |
| Private 1 | Peak RSS MiB | 16.203 | 16.516 | 6.281 | +1.93% |
| Private 2 | CPU ms | 3,695.682 | 3,772.055 | 4,981.035 | +2.07% |
| Private 2 | Wall ms | 3,705.337 | 3,775.979 | 4,991.291 | +1.91% |
| Private 2 | Peak RSS MiB | 16.062 | 16.219 | 6.156 | +0.97% |

All 60 measurements passed their correctness checks. EWD840 and MCPaxosTiny reached 302 and 3,921 states. The two private workloads reached 9,396 and 11,340 states. No private model or raw capture is included here.

The combined build used more CPU than master in nine of ten paired private trials. The median increases of 2.25% and 2.07% merit a quieter repeat before claiming performance parity. Both were faster than Manyan. Both gotla builds exceeded the private memory limits of 15.703 and 15.391 MiB. The combined build used 2.63 times Manyan's peak memory on each. Both gotla builds also exceeded the EWD840 time limit of 8.919 ms in this run. MCPaxosTiny passed both limits. The thresholds remain unchanged.

### Independent benchmarks

Run from the repository root. Each row gives medians of five measurements on the same machine.

```sh
go test ./internal/compile ./internal/eval -run '^$' -bench '^Benchmark(LookupRanks|RankedLookup|RankedLookupLarge|CartesianString)$' -benchmem -count=5
```

| Benchmark | Time per operation | Bytes | Allocations |
| --- | ---: | ---: | ---: |
| Compile ranks with the TLC standard module | 5.691 µs | 7,272 | 17 |
| Probe three stored strings | 97.36 ns | 0 | 0 |
| Probe 1,024 stored strings in permuted token order | 207.250 µs | 8,192 | 1 |
| Check a three-character string against stored factors | 125.8 ns | 0 | 0 |

The small search uses a local eight-word buffer. The large search makes one private copy and sorts it on every probe. No rank-sorted set survives a lookup. The large result identifies a possible follow-up for models that repeatedly probe the same retained set.

### Repeat measurements

An isolated EWD840 repeat yielded 7.329 ms for master, 7.381 ms for the combined build and 6.053 ms for Manyan. Both gotla medians were within the 7.567 ms limit. An earlier attempt selected the public suite with an incompatible workload count. We excluded that attempt and used the four-workload manifest with the EWD840 test filter for this repeat.

We then repeated the full comparison on the same binaries and machine with about 74% CPU idle at the start. This run used the same five-trial procedure. Keep the two sets of medians separate.

| Model | Median | Master | Combined | Manyan | Change |
| --- | --- | ---: | ---: | ---: | ---: |
| EWD840 | CPU ms | 6.269 | 6.258 | 4.726 | -0.18% |
| EWD840 | Wall ms | 7.364 | 7.084 | 6.172 | -3.80% |
| EWD840 | Peak RSS MiB | 7.562 | 7.359 | 4.375 | -2.69% |
| MCPaxosTiny | CPU ms | 154.721 | 155.943 | 159.591 | +0.79% |
| MCPaxosTiny | Wall ms | 155.622 | 157.015 | 161.812 | +0.89% |
| MCPaxosTiny | Peak RSS MiB | 10.984 | 11.328 | 7.188 | +3.13% |
| Private 1 | CPU ms | 4,321.696 | 4,453.562 | 8,180.576 | +3.05% |
| Private 1 | Wall ms | 4,320.211 | 4,463.820 | 8,203.259 | +3.32% |
| Private 1 | Peak RSS MiB | 16.469 | 16.500 | 6.266 | +0.19% |
| Private 2 | CPU ms | 3,867.298 | 3,957.935 | 5,181.073 | +2.34% |
| Private 2 | Wall ms | 3,907.757 | 4,118.612 | 5,204.662 | +5.40% |
| Private 2 | Peak RSS MiB | 16.250 | 16.188 | 6.188 | -0.38% |

All 60 checks passed again. The EWD840 wall limit was 7.715 ms. Both public workloads met both limits. Both gotla builds exceeded the 15.664 and 15.469 MiB private memory limits. The candidate used 2.63 and 2.62 times Manyan's memory and met both private time limits. The host reached 45% idle at the end, so the repeat was also subject to competing load.

Both private CPU increases repeated in every pair. Across the two full runs, 19 of 20 private pairs used more CPU than master. Treat the 2–3% increase as a regression for follow-up. The data do not identify which execution path accounts for it. Peak memory changed by less than 0.4% on each private case in the repeat. No release exception or limit change applies.

### Dispatch prototype

On 2026-12-31 we tested [reading the current instruction directly](../../docs/milestones/evaluator-dispatch.md) in `expr` and `predicateTest`.
The Go overlay kept the combined #93 changes, followed the existing forward and passed values to helpers.
The SHA-256 prefixes were `73ab77ff2bb4` for master at `fdd7739`, `fa3d1300a8e4` for #93 and `b24078d10f00` for the prototype.

Each cell gives the median of five fresh processes on the same four configurations.
Each process used one worker on an Apple M4 Max with Go 1.27.5.
We reversed the build order on even rounds, leaving the prototype in the middle.
All 60 trials passed the development harness checks.

CPU idle fell from 63% to 47%.
Treat the short EWD840 measurements with particular caution. This run did not include Manyan.

| Workload | Metric | Master | #93 | Prototype |
| --- | --- | ---: | ---: | ---: |
| EWD840 | CPU ms | 7.586 | 7.844 | 7.065 |
| EWD840 | Wall ms | 8.265 | 8.405 | 7.694 |
| EWD840 | Peak RSS MiB | 7.469 | 7.594 | 7.469 |
| MCPaxosTiny | CPU ms | 160.000 | 160.177 | 154.171 |
| MCPaxosTiny | Wall ms | 160.304 | 161.175 | 155.430 |
| MCPaxosTiny | Peak RSS MiB | 11.266 | 11.047 | 11.219 |
| Private 1 | CPU ms | 4,414.517 | 4,473.750 | 4,118.695 |
| Private 1 | Wall ms | 4,417.161 | 4,482.278 | 4,121.561 |
| Private 1 | Peak RSS MiB | 16.281 | 16.203 | 16.312 |
| Private 2 | CPU ms | 3,814.712 | 3,869.396 | 3,522.236 |
| Private 2 | Wall ms | 3,814.566 | 3,875.010 | 3,523.060 |
| Private 2 | Peak RSS MiB | 16.234 | 16.344 | 16.375 |

Separate counters recorded 202 million and 154 million calls to `expr` on Private 1 and 2 respectively.
Neither workload called `searchText`, `sortText` or `textProduct`.
With `go tool objdump` we saw an extra address calculation in the #93 instruction copy.
The prototype removed the unconditional copy at both entry points.

We also measured mean retired instructions on Private 2 with macOS `/usr/bin/time -lp` in two runs with reversed order.
In billions, #93 used 64.408, the expression change alone used 63.671, the predicate change alone used 63.785 and both used 62.992.
A separate control restoring just the original conditional loop used 64.015 against 63.667 on master.
That control leaves the effect on CPU time unresolved.

We ran the following screen in #93, prototype, prototype, #93 order. For the prototype we supplied the temporary source overlay to Go.
All eleven cases had lower median ns/op across six samples per build, with unchanged allocations per operation.
The screen excluded the two forwarded argument cases.

```sh
go test -run '^$' -bench '^Benchmark(SourcePredicate|RecordFilter|Quantifiers|ComparisonLookup|Next|Pair)$' -benchmem -benchtime=200ms -count=3 ./internal/eval
```

The prototype passed 82/82 local trials and matched all 1,600 generated TLC outputs.
Agreement stayed at 349/353 and 401/405, with no changes in status, outcome or exit against #93.

### Integrated dispatch results

On 2026-12-31 we rebuilt the [two dispatch loops](../../docs/milestones/evaluator-dispatch.md) in the working tree. The integrated binary matched the prototype byte for byte. We also reproduced the pre-optimization binary from a source snapshot that included the new files in #93.

| Build | Source | SHA-256 prefix |
| --- | --- | --- |
| Master | `origin/master` at `fdd7739` | `73ab77ff2bb4` |
| #93 | Tuple lookup changes before dispatch optimization | `fa3d1300a8e4` |
| Integrated | #93 plus the two dispatch changes | `b24078d10f00` |

All three builds matched 349/353 on score-v1 and 401/405 on score-v2. Neither comparison showed a new missed violation, improvement, regression or other change of status, outcome or exit. The full decoded JSON and exit codes also matched #93 for all 506 expanded inputs, including 101 without a TLC verdict.

The integrated build passed 82/82 local acceptance trials and matched 1,600/1,600 generated TLC outputs. Package checks and the race detector in the evaluator and optimizer passed. The dispatch tests cover cache hits and misses, shared instructions and skipped errors. They distinguish a Boolean error at the call site from an error inside the target.

#### Whole processes

We used the same Apple M4 Max, Go 1.27.5, Manyan 0.23.0 and one worker per process. Before timing, the harness rejected a stale private configuration. We verified the frozen v0.8.0 file hashes against the prototype captures and used those inputs for both private workloads.

A temporary overlay of [TestSafetyComparison](../../cmd/reference/comparison_test.go) included EWD840 and replaced the historical membership control with #93. The first round ran master, #93, Manyan and the integrated build. Each subsequent round started one position later. The harness checked each result and required a positive CPU time. We took independent medians across five runs of each build on each workload. Both percentage columns compare the integrated build with the named baseline.

All 80 trials validated. CPU idle rose from 45% to 62% during the comparison. Other jobs were running.

| Workload | Median | Master | #93 | Integrated | Manyan | vs. master | vs. #93 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | CPU ms | 6.705 | 6.698 | 6.384 | 5.033 | -4.79% | -4.69% |
| EWD840 | Wall ms | 7.927 | 7.447 | 7.709 | 6.448 | -2.75% | +3.52% |
| EWD840 | Peak RSS MiB | 7.406 | 7.594 | 7.516 | 4.422 | +1.48% | -1.03% |
| MCPaxosTiny | CPU ms | 160.670 | 162.177 | 154.244 | 162.552 | -4.00% | -4.89% |
| MCPaxosTiny | Wall ms | 161.788 | 162.934 | 155.377 | 165.437 | -3.96% | -4.64% |
| MCPaxosTiny | Peak RSS MiB | 11.109 | 10.891 | 11.156 | 7.219 | +0.42% | +2.44% |
| Private 1 | CPU ms | 4,509.378 | 4,616.910 | 4,201.833 | 8,450.896 | -6.82% | -8.99% |
| Private 1 | Wall ms | 4,573.563 | 4,630.302 | 4,246.755 | 8,532.044 | -7.15% | -8.28% |
| Private 1 | Peak RSS MiB | 16.234 | 16.453 | 16.422 | 6.297 | +1.15% | -0.19% |
| Private 2 | CPU ms | 3,893.459 | 3,930.595 | 3,608.449 | 5,156.828 | -7.32% | -8.20% |
| Private 2 | Wall ms | 3,900.978 | 3,933.454 | 3,618.154 | 5,175.518 | -7.25% | -8.02% |
| Private 2 | Peak RSS MiB | 16.141 | 16.203 | 16.031 | 6.141 | -0.68% | -1.06% |

The integrated checker used less CPU than both gotla baselines in every round on each workload. Both private CPU regressions reversed. The two private models also used less CPU than Manyan. EWD840 still used more CPU than Manyan.

All four wall medians met the [TLA-006 limits](../../docs/product.md#tla-006-performance). Both public models passed the memory limit. Both private models still used 2.61 times Manyan's peak RSS, exceeding the 2.5 times limit. The limits were 15.742 and 15.352 MiB respectively. This development comparison leaves the release limits unchanged.

#### Public repeat

EWD840 took 0.262 ms longer than #93 by wall time despite using less CPU. We repeated both public workloads separately with the same inputs, binaries and rotation. All 40 trials validated. CPU idle fell from 63% to 30%.

| Workload | Median | Master | #93 | Integrated | Manyan | vs. master | vs. #93 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | CPU ms | 6.224 | 6.206 | 6.097 | 5.205 | -2.04% | -1.76% |
| EWD840 | Wall ms | 7.148 | 7.220 | 7.192 | 6.602 | +0.62% | -0.38% |
| EWD840 | Peak RSS MiB | 7.484 | 7.641 | 7.453 | 4.406 | -0.42% | -2.45% |
| MCPaxosTiny | CPU ms | 162.421 | 163.304 | 158.378 | 163.712 | -2.49% | -3.02% |
| MCPaxosTiny | Wall ms | 163.190 | 164.257 | 159.719 | 166.427 | -2.13% | -2.76% |
| MCPaxosTiny | Peak RSS MiB | 11.156 | 11.203 | 11.031 | 7.250 | -1.12% | -1.53% |

Both CPU medians again improved against both gotla baselines. The small EWD840 wall differences reversed direction against each baseline. The two runs give no consistent evidence of a change in elapsed time on this short workload. Both public workloads met both TLA-006 limits again.

#### Package measurements

The [ordinary predicate control](../../docs/development.md#check-ordinary-predicates-after-evaluator-changes) uses homogeneous values. It never invokes a ranked lookup. We applied the same benchmark source to #93 and the integrated evaluator. We ran three 300 ms samples per batch in the order #93, integrated, integrated, #93. Each row gives the median of six samples. Other development jobs were running, so treat the sizes of individual gains as estimates.

| Benchmark | #93 ns/op | Integrated ns/op | Change | Allocs/op on both |
| --- | ---: | ---: | ---: | ---: |
| `ComparisonLookup/short` | 283.450 | 261.150 | -7.87% | 0 |
| `ComparisonLookup/early` | 15,068.500 | 12,343.500 | -18.08% | 0 |
| `ComparisonLookup/late` | 29,344.500 | 27,023.500 | -7.91% | 0 |
| `ComparisonLookup/miss` | 29,060.500 | 26,613.500 | -8.42% | 0 |
| `ComparisonLookup/prepared` | 145.450 | 139.250 | -4.26% | 0 |
| `SourcePredicate` | 19.295 | 16.370 | -15.16% | 0 |
| `RecordFilter` | 981.550 | 895.600 | -8.76% | 2 |
| `InstructionDispatch/control` | 108.650 | 96.820 | -10.89% | 0 |
| `InstructionDispatch/planned` | 82.570 | 73.680 | -10.77% | 0 |
| `Next` | 29.900 | 26.650 | -10.87% | 0 |
| `Pair` | 28.480 | 23.510 | -17.45% | 0 |
| `ForwardedArgument/control` | 15.180 | 11.330 | -25.36% | 0 |
| `ForwardedArgument/planned` | 2.936 | 1.978 | -32.61% | 0 |
| `Quantifiers/control` | 1,490.500 | 1,350.500 | -9.39% | 0 |
| `Quantifiers/planned` | 1,335.000 | 1,172.500 | -12.17% | 0 |

## SortSeq results

On 2026-12-31, we compared master `4f3dc88` with the development build that evaluates `TLC!SortSeq`. The performance comparison used binaries with SHA-256 prefixes `2028bd5c4c93` and `f60648953173`.
We repeated both frozen suites against a clean build of the same master revision (`c6e9e29941e0`).
The final candidate matched the measured executable byte for byte.
Both comparisons used the same frozen inputs and expectations and produced the same case changes.

The final build passed 82/82 local acceptance trials. The package tests, benchmark smoke checks and race tests for compilation, optimization and evaluation passed.
We also ran the [documented CLI checks](../../docs/acceptance.md#tuple-comparison-checks) separately and compared all 27 successful examples in `TestSortSeq` directly with pinned TLC.
Each example matched the expected output in order.

| Check | Master | With SortSeq |
| --- | ---: | ---: |
| [Conclusive tuple trials](tuple-comparisons.tsv) | 181/182 | 182/182 |
| [score-v1](../../docs/compatibility.md) | 349/353 | 350/353 |
| score-v2 | 401/405 | 402/405 |
| Missed / extra violations in either suite | 0 / 0 | 0 / 0 |

Only `unsupported-sort` changed. The invariant asks whether sorting `<<2,1>>` with `LAMBDA a,b: a<b` gives `<<1,2>>`. The checker went from incomplete (exit 2) to pass (exit 0). The three remaining gaps in each suite are `expr-enabled`, `negdiv` and `negdiv2`. We excluded the 93 and 101 cases respectively where TLC gave no verdict. The tuple trials overlap the frozen suites. Both ordinary and planned execution check all 182 conclusive trials through the [CLI test](../../cmd/gotla/tuple_comparisons_test.go). The other 131 rows have no conclusive TLC verdict.

### Comparator checks

The [permanent scenarios](../../cmd/gotla/sort_test.go) cover strict and non-strict ties, forwarding, effects, invalid calls, state transitions, action properties, counterexamples and authoring. TLC 2.19 supplied the expected tuples and comparison order. It reproduced the two-state counterexample without `ALIAS`. This pinned version rejects the `ALIAS` directive, so the displayed fields are a separate gotla trace check. Errors stay outside the verdict score.

The return-edge test caught `NoWrap` on the transition from 2 to 0. Both tools reported the same four-state trace.
On a separate one-state model, gotla returned exit 2 with `output-limit` and left the invariant pending.
The [prefix test](../../docs/milestones/sort-seq.md#test-plan) verified all 342,698 events in order.
The array occupied 8,388,603 bytes. The next event required 25 more bytes.

We also generated every tuple of length zero through four over `{0,1,2}` in lexicographic order within each length. For each of six comparators we put the 121 calls in one invariant, joining `PrintT(SortSeq(tuple, comparator))` with conjunctions. Each model had one initial state and a self-loop. We compared the printed values in order between TLC 2.19 and the gotla CLI.

| Comparator | Matching tuples | Purpose |
| --- | ---: | --- |
| `<`, `>`, `<=`, `>=` | 484/484 | Increasing, decreasing and duplicate keys |
| `LAMBDA a,b: (a+1)%3=b` | 121/121 | Cyclic ordering |
| `LAMBDA a,b: PrintT(<<a,b>>) /\ a#b` | 121/121 | All 474 comparison events also matched in order |

These 726 examples exercise [TLC's insertion order](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/module/TLC.java#L377-L424). A different sorting algorithm could change model output or evaluate a failing comparison that TLC skips.

### Sorting measurements

On an Apple M4 Max running macOS, we rotated gotla (Go 1.27.5), Manyan 0.23.0 and TLC 2.19 through five fresh processes each.
Each process used one worker. TLC used the [pinned ARM64 Temurin 21.0.13.1+2 runtime](../../testdata/tools.json). The table gives whole-process medians. Both invariants are constant and each model visits one state, so startup matters. The second case replaces the input with `[i \in 1..256 |-> 257-i]` and the expected result with `[i \in 1..256 |-> i]`. All 30 runs passed. Master exits incomplete on the original input.

| Model | Checker | CPU ms | Wall ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| Frozen two-element sort | gotla | 3.272 | 4.519 | 6.312 |
| | Manyan | 2.840 | 3.916 | 3.328 |
| | TLC | 583.616 | 649.398 | 230.656 |
| 256 descending integers | gotla | 3.256 | 3.891 | 6.484 |
| | Manyan | 3.559 | 4.663 | 7.906 |
| | TLC | 646.219 | 673.414 | 237.047 |

For a separate measurement of the evaluator, we ran `go test -run '^$' -bench '^BenchmarkSortSequence' -benchmem -benchtime=300ms -count=5 ./internal/compile ./internal/eval`. Median lowering cost was 1,806 ns and 36 allocations per operation. Sorting 32 descending integers and checking the result with a reused worker took 5,403 ns per operation with zero heap allocations in the measured loop.

### Existing workload measurements

We ran the same three-way [safety comparison](../../cmd/reference/comparison_test.go) with master, the candidate and Manyan. Each workload used identical inputs, checks and one worker. All 60 trials validated. The table reports five-run medians with rotating order. CPU idle was 65% before the run and 49% after it. Treat small differences as estimates.

| Workload | Median | Master | With SortSeq | Manyan | vs. master |
| --- | --- | ---: | ---: | ---: | ---: |
| EWD840 | CPU ms | 6.442 | 7.018 | 5.145 | +8.94% |
| EWD840 | Wall ms | 7.568 | 7.887 | 6.737 | +4.22% |
| EWD840 | Peak RSS MiB | 7.484 | 7.250 | 4.406 | -3.13% |
| MCPaxosTiny | CPU ms | 152.657 | 152.417 | 162.973 | -0.16% |
| MCPaxosTiny | Wall ms | 153.466 | 153.007 | 164.917 | -0.30% |
| MCPaxosTiny | Peak RSS MiB | 11.078 | 11.266 | 7.234 | +1.69% |
| Private 1 | CPU ms | 4,110.929 | 4,110.943 | 8,292.868 | +0.00% |
| Private 1 | Wall ms | 4,115.469 | 4,192.647 | 8,331.499 | +1.88% |
| Private 1 | Peak RSS MiB | 16.297 | 16.516 | 6.281 | +1.34% |
| Private 2 | CPU ms | 3,521.351 | 3,522.310 | 5,075.701 | +0.03% |
| Private 2 | Wall ms | 3,538.476 | 3,537.765 | 5,088.392 | -0.02% |
| Private 2 | Peak RSS MiB | 16.125 | 16.141 | 6.141 | +0.10% |

All four wall times met [TLA-006](../../docs/product.md#tla-006-performance). Both builds exceeded the 2.5× peak RSS budget on the two private workloads. The candidate used 2.63× Manyan on both. The two public workloads met their memory budgets. These measurements are development checks, separate from release qualification.

#### EWD840 follow-up

The five-run median increased by 0.576 ms of CPU on EWD840. We repeated the safety comparison ten times with the same binaries and rotating order. Pooling all 50 validated runs per checker gave the following medians.

| Checker | CPU ms | Wall ms | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Master | 6.698 | 7.823 | 7.523 |
| With SortSeq | 7.107 | 8.111 | 7.445 |
| Manyan | 5.348 | 6.974 | 4.422 |

Two diagnostic comparisons tested how much of that difference persisted when we changed the measurement procedure. Neither replaces the three-way comparison.

- We launched the same gotla binaries directly in 100 pairs per model. We shuffled 50 pairs in each order with seed 93 and collected CPU time with `wait4`. All EWD840 checks passed with 302 states. The candidate used less CPU in 56 pairs. Median CPU time was 5.774 ms for the candidate and 5.802 ms for master. For the three-state Counter control, the candidate used less CPU in 50 pairs. The medians were 2.236 and 2.221 ms respectively.
- To reduce startup costs, a temporary overlay called the full CLI 64 times per process. We rotated three builds through 12 processes each and checked all 2,304 EWD840 verdicts and state counts. Median CPU per check was 3.621 ms on master, 3.591 ms with SortSeq and 3.535 ms with the new compiler but master's evaluator dispatch. The last build was a diagnostic control for a model that never sorts.

The increase in the rotating whole-process comparison did not reproduce consistently. These runs do not isolate a cause. EWD840 stayed within the wall-time budget in both three-way comparisons.
