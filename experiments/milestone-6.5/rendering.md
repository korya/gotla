# How ToString can hide a counterexample in gotla

Gotla can pass a model that TLC rejects when a transition or check depends on rendered text. Canonical storage loses the distinction between equal values that TLC spells differently. **Keep the spelling for each occurrence and retain canonical keys for state identity.**

## Reproduction and scope

On 2026-12-29, the checker at [bf17258](https://github.com/korya/gotla/tree/bf17258) missed every run of [#94](https://github.com/korya/gotla/issues/94) in three repeat trials. The pinned TLC 2.19 and the final prototype found the same two-state violation each time. An unchanged input can produce a different reachable graph under TLA-002 and TLA-014.

| Tool | Exit | Observed result |
| --- | ---: | --- |
| Master | 0 | Exhaustive pass, one distinct state |
| TLC 2.19 | 12 | Invariant Check fails in state 2 |
| Final prototype | 1 | Invariant Check fails in state 2 |

Use the [text-guard fixture](https://github.com/korya/gotla/blob/bf17258/testdata/compatibility/score-v1/rendering.json) or the module in #94. Run each tool in its own directory with the same module and configuration.

```sh
gotla check Audit.tla --config Audit.cfg --workers 1 --max-states 1000 --json
java -Djava.io.tmpdir="$PWD" -Xmx256m -XX:ActiveProcessorCount=2 -cp "$TLA2TOOLS_JAR" tlc2.TLC -workers 1 -config Audit.cfg Audit
```

Master returned the following JSON.

```json
{"version":1,"outcome":"pass","pending":[],"completed":["Check","deadlock"],"exhaustive":true,"count":1}
```

TLC printed the following failure.

```text
Error: Invariant Check is violated.
Error: The behavior up to this point is:
State 1: <Initial predicate>
/\ ok = TRUE
/\ x = 1..3

State 2: <Next line 6, col 9 to line 6, col 44 of module Audit>
/\ ok = FALSE
/\ x = 1..3
```

The value model predates this behavior. [647b96a](https://github.com/korya/gotla/commit/647b96a) introduced canonical storage. [786ba96](https://github.com/korya/gotla/commit/786ba96) introduced the direct interval shortcut. [aa9e3e3](https://github.com/korya/gotla/commit/aa9e3e3) retained that split when optimizing integers.

[53e7df1](https://github.com/korya/gotla/commit/53e7df1) added the frozen verdicts. Issue #94 reports the behavior on v0.6.0 and v0.7.0. This study tested merged master.

## Why the verdict changed

1. **Why did the invariant pass?** The successor kept `ok = TRUE`. The trace above and the one-state master result show where the executions diverged.
2. **Why did the successor differ?** The guard tests whether the text differs from `"1..3"`. In `print-range`, master produced `"{1, 2, 3}"` and TLC produced `"1..3"`.
3. **Why did the text differ?** [toString](https://github.com/korya/gotla/blob/bf17258/internal/eval/text.go#L11-L32) recognizes an immediate range instruction. Variables and nested values reach the generic printer. The direct control passes on master.
4. **Why can't the printer restore the spelling?** [setExpr](https://github.com/korya/gotla/blob/bf17258/internal/eval/sets.go#L175-L189) expands ranges into set elements. The [record layout](https://github.com/korya/gotla/blob/bf17258/internal/eval/layouts.go#L50-L77) also writes fields at sorted offsets. The renderer sees only the resulting elements.
5. **Why does the information stay lost?** [Keep](https://github.com/korya/gotla/blob/bf17258/internal/value/pool.go#L322-L378) shares equal trees. [Composite](https://github.com/korya/gotla/blob/bf17258/internal/store/composite.go#L17-L35) uses those same words to identify and retrieve states. Equal siblings can share one word while requiring different text.

| Classification | Evidence |
| --- | --- |
| Symptom | A pass hides the second state. |
| Immediate cause | A string comparison returns the opposite Boolean. |
| Root cause | The evaluator has only a canonical value when the model needs the construction history too. |

The falsifying test puts an interval and an equal explicit set in one tuple. TLC prints `<<1..3, {1, 2, 3}>>`. Reversing them reverses the spellings. One global label per interned set cannot reproduce either pair.

## Related paths and assumptions

| Assumption | Test | Result |
| --- | --- | --- |
| Consecutive integers identify an interval | Render explicit sets and nested sets as intervals | Refuted. Six existing matches regressed. |
| All intervals use dot notation | Render `9..1` directly and after storage | Refuted. Both produce `{}` in [TLC](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/IntervalValue.java#L308-L315). |
| Record source order always suffices | Declare `a == 3` before constructing `[b \|-> 1, a \|-> 0]` | Refuted. Direct rendering starts with b. Stored rendering starts with a. |
| Tuple and function domains always print alike | Compare a tuple and a function over the same integer keys | Refuted. The [tuple domain](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/TupleValue.java#L223) prints as an interval. |
| Equal representations can share a visited key | Switch from an interval to its explicit set with all other variables unchanged | Confirmed for this input. TLC and the prototype both count one state. |
| Each lookup must recover the admitted spelling | Change a second variable while switching representations | Confirmed. The two-state trace distinguishes both spellings. |

TLC can reorder record fields when [fingerprinting](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/RecordValue.java#L472-L481). Its [normalization](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/RecordValue.java#L332-L360) compares [interned token numbers](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/util/UniqueString.java#L222-L227). The prototype approximated this order with first occurrences in the root module. That approximation needs further work for imports and preloaded names.

- **Incorrect verdicts.** An invariant comparing `ToString(DOMAIN x)` with `"1..2"` missed a violation for `x = Append(<<1>>, 2)`. Keeping tuple origin through sequence operations recovered it.
- **Incorrect output.** A passing `EXCEPT` example still printed fields in the wrong order. Preserving the record layout across updates fixed that probe. Also test `@@`, nested records and `VIEW`.
- **Incorrect state counts in an intermediate prototype.** Packed storage bypassed the ordinary key conversion. This failure arose in the experiment. Restore the occurrence only after looking up the canonical key.
- **Other consumers to audit.** Check memoized calls, predicate reuse, symmetry, temporal replay, aliases and trace output. Their full behavior remains unverified. Rerun affected older checks with TLC.

## Experiments and decision

The experimental prototype recovered every scored rendering case while preserving all previous matches. The two suites overlap. The default suite includes 28 scored rendering cases and the expanded suite includes 40.

| Experiment | Default matches | Expanded matches | Missed violations, default / expanded | Extra violations, default / expanded | Lost matches |
| --- | ---: | ---: | ---: | ---: | ---: |
| Master | 340/353 | 384/405 | 4 / 8 | 4 / 8 | Baseline |
| Guess ranges from consecutive integers | 342/353 | 394/405 | 1 / 1 | 5 / 5 | 6 |
| Preserve interval and tuple origin | 348/353 | 400/405 | 1 / 1 | 0 / 0 | 0 |
| Also preserve record layouts and use canonical storage keys | 349/353 | 401/405 | 0 / 0 | 0 / 0 | 0 |

Guessing ranges turned `render-nested-set`, `render-power`, `render-tuple-set`, `text-explicit` and `text-guard-set` into extra violations. It raised an input error for `text-set`.

The remaining four cases lack a gotla verdict. They are `expr-enabled`, `negdiv`, `negdiv2` and `unsupported-sort`. The unscored case `text-rec` changed from pass to input error. TLC rejected its constant invariant.

Live TLC runs used the pinned JAR on Apple Silicon with one worker. Two initial parallel runs failed while parsing modules. I gave each process a separate temporary directory and repeated all 41 reference runs. All outcomes then matched the frozen expectations.

| Independent replay | Master | Final prototype |
| --- | ---: | ---: |
| Scored rendering cases from the frozen suites | 23/40 | 40/40 |
| Extra cases with a TLC verdict | 68/86 | 86/86 |
| Extra cases with printed values matching TLC | 17/55 | 55/55 |

The 55 output checks overlap the extra cases. These local probes supplement the frozen suites. The counts describe the prototype and do not certify a production build.

I compared the exit category, the invariant name for violations and the distinct count for passes. I also compared all captured model output on these inputs. TLC rejected one of the 87 extra configurations. It stays outside the verdict counts.

The larger cycle exposed a defect after the small suite passed. Set `x = 1..3` and `n = 0`. Keep x unchanged, advance n modulo N, and require `ToString(x) = "1..3"`. Set the state limit to 80,000.

| N | Ordinary path only | Both storage paths | TLC |
| ---: | ---: | ---: | ---: |
| 65,535 | 65,535 | 65,535 | No run |
| 65,536 | Incomplete | 65,536 | 65,536 |
| 65,537 | Incomplete | 65,537 | No run |
| 66,000 | Incomplete | 66,000 | 66,000 |

[Compact storage](https://github.com/korya/gotla/blob/bf17258/internal/store/compact.go#L110-L131) switches paths at 65,536 rows. Giving both paths the same canonical key and retaining the renderable representative separately removed the failure.

## Replay the additional cases

The [trial table](rendering.tsv) preserves 144 inputs across 87 exploratory cases, 42 ordering tests, six generation controls and nine normalization probes. Each row contains the complete input files as one JSON object. Split each line on literal tabs, decode the files and output columns as JSON and write each file into an empty directory. Use the commands above with one directory per process. A dash means the measurement does not apply or the tool did not run.

Each tool has an exit status, distinct state count when available and ordered output. The gotla columns include the failing property when present. Exit 12 from TLC in the generation controls identifies an invariant failure. Exit 2 from master in the phase probes means unsupported effects in `VIEW`.

The `probe-` rows compare TLC, master and the last prototype. We counted passes with matching distinct counts and invariant violations named `Check`. Compare the full list of model output strings in order. The prototype used the shared printer even for direct `PrintT`. In `probe-printboth`, distinguish the raw tuple event from the string event when testing the narrower production change.

We repeated the original 128 examples on master and TLC. The replay reproduced all recorded master results and TLC observations. We also rebuilt the inputs from all 144 table rows in isolated directories. Master and TLC reproduced every recorded exit, available state count and output list. The disposable prototype is no longer available for replay.

The `order-` rows compare master and TLC only. All 42 checks passed in TLC. Master agreed on 39 verdicts and matched 17 of the 38 output lists that contained events. The other three verdicts were initial violations in `order-action`, `order-branch` and `order-dups`.

## When the same record changes order

A second experiment found a boundary the prototype did not cover. We ran 42 more trials on the same base and TLC on 2026-12-29. They test the [implementation plan](../../docs/milestones/rendering.md). They do not contribute to the scores.

Use the following module with `INIT Init`, `NEXT Next` and `INVARIANT Check`. Each output cell below gives the first field of each printed record.

```tla
---- MODULE Audit ----
EXTENDS Integers, Sequences, FiniteSets, TLC
VARIABLE x
a == 3
F(y) == PrintT(ToString(y)) /\ y = [a |-> 0, b |-> 1] /\ PrintT(ToString(y))
Init == x = 0
Next == x'=x
Check == F([b |-> 1, a |-> 0])
====
```

| Control | TLC | Master |
| --- | --- | --- |
| Shared argument as above | b then a | a then a |
| Same argument without the equality | b then b | a then a |
| Module constant R holding the record, printed twice | a then a | a then a |
| Same body using a local `LET` definition for the argument | b then a | a then a |
| Replace each use with a separate record literal | b then b | a then a |
| Store the record in x and print once, keeping the earlier definition of a | a | a |
| Store the record without an earlier definition of a | b | a |
| Mention a only in a comment or quoted string before storing the record | b | a |
| Use a as a formal parameter before storing the record | a | a |

The [TLC equality method](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/value/impl/RecordValue.java#L112-L113) normalizes records before comparing their fields. A cached rendered string can become stale even during one expression. Reordering the canonical map would also affect unrelated occurrences.

### Import order

The root module alone cannot determine all field ranks. Use the previous module without `a` or `F`. Append `Help, Second` to the imports. Define `Init == x = G` and `Check == PrintT(ToString(x))`. Define H in Help and G in Second.

| H | G | TLC first field | Master first field |
| --- | --- | --- | --- |
| `[zebra \|-> 1, apple \|-> 0]` | `[apple \|-> 0, zebra \|-> 1]` | zebra | apple |
| `[apple \|-> 0, zebra \|-> 1]` | `[zebra \|-> 1, apple \|-> 0]` | apple | apple |

With only Help, bind x to H from the first row. TLC prints zebra first. Adding `apple == 0` in the root after Check changes the first field to apple. Prior names in imported standard modules can also matter. For example, the stored record `[b |-> 1, a |-> 0]` printed a first when defined in Help under these imports.

### Equal states

When x starts at `1..3`, replace it with `{1,2,3}` and leave every other variable unchanged. TLC passed `Check == ToString(x)="1..3"` with one distinct state. It also passed with `PROPERTY Goal` for `Goal == [] (ToString(x) = "1..3")`. Master violated Check at initialization in both cases. The state predicate uses the admitted representative. These runs do not establish what all fairness checks observe.

## Which equal state arrives first

The `generation-` controls use the following definitions with the same imports and configuration as the shared argument test.

```tla
Init == \E r \in {[zebra |-> 0, apple |-> 1], [zebra |-> 1, apple |-> 0]} :
           x = (IF r.zebra = 0 THEN 1..3 ELSE {1,2,3})
Next == x'=x
Check == PrintT(ToString(x)) /\ ToString(x) # "1..3"
```

| Earlier declaration | Guard selects the interval for | TLC first spelling | TLC verdict | Master |
| --- | --- | --- | --- | --- |
| None | zebra = 0 | `1..3` | Violation | Pass |
| `apple == 3` | zebra = 0 | `{1, 2, 3}` | Pass | Pass |
| None | zebra = 1 | `{1, 2, 3}` | Pass | Pass |
| `apple == 3` | zebra = 1 | `1..3` | Violation | Pass |

Master printed the explicit set every time. To isolate enumeration, bind x directly to `r.zebra` and only print its value. Without the declaration TLC prints 0 then 1. Master prints 1 then 0. With the declaration both print 1 then 0. Saving the first spelling alone can still select the wrong representative.

We also moved the same four choices to successors. Use `Init == x = {}`. Move the quantifier to `Next` and replace the assignment to x with `x' = (IF …)`. Keep Check unchanged. Each tool printed the initial empty set first. The second spelling and the verdict in all four variations matched the table above.

## When normalization happens

The nine `phase-` rows test side effects and admission order. With an earlier definition of a, TLC prints b first in the shared argument. Printing a two-record set containing that argument, rendering the set, or applying `@@` makes the next call print a first. Master always starts with a. For the string set and function over `{"zebra","apple"}`, TLC prints zebra first and master prints apple first.

| Observation on a fresh record | TLC first field |
| --- | --- |
| Constraint | b |
| Computed view after admission | a |
| Invariant after admission | a |
| Invariant after rejection by the constraint | b |

The changing-state probe repeats the constraint and view observations on successors, including the final duplicate. Two probes print inside `VIEW` to observe TLC directly. Master rejects those effects. Use pure views when testing gotla and preserve the rejection for effectful inputs.

## Operations that return an equal value

Four additional controls expose shortcuts even in plain execution. Keep `Next == x'=x` and the same imports. For the first two set `Init == x = 0`. Use `Check == LET F == [z |-> 0, x |-> 1] IN PrintT(ToString(F)) /\ Test /\ PrintT(ToString(F))`, replacing Test with the expression below. The table gives the first field before and after that test.

| Test | TLC | Master |
| --- | --- | --- |
| `F = F` | z then x | x then x |
| `[F EXCEPT !.z = @] = [x \|-> 1, z \|-> 0]` | z then z | x then x |

TLC can normalize the original even in a self-comparison. Comparing the result of a no-op update leaves the original untouched.

For the remaining two controls, bind x to the first column and print `ToString(DOMAIN x)` followed by `ToString(DOMAIN (expression))` in Check.

| x | Expression | TLC | Master |
| --- | --- | --- | --- |
| `[k \in 1..2 \|-> k]` | `SubSeq(x,1,2)` | `{1, 2}` then `1..2` | `{1, 2}` twice |
| `<<1,2>>` | `x @@ <<>>` | `1..2` then `{1, 2}` | `{1, 2}` twice |

## Local functions and replay

With `Init == x = 1` use `Check == LET F[i \in 1..2] == i + x IN PrintT(ToString(DOMAIN F)) /\ F[1] = 2`. TLC prints `{1, 2}`. Swap the two conjuncts and it prints `1..2`. Master prints `{1, 2}` in both orders.

For a replay control use `Next == x'=x` and the following invariant.

```tla
Check == PrintT(ToString(x)) /\ PrintT(ToString(DOMAIN x)) /\ ToString(DOMAIN x) # "{1, 2}"
```

All three values print as `<<1, 2>>`. Only the tuple passes in TLC. Master reports a violation in all three cases.

| Initial x | TLC domain text | TLC outcome |
| --- | --- | --- |
| `[i \in 1..2 \|-> i]` | `{1, 2}` | Violation |
| `((1 :> 1) @@ (2 :> 2))` | `{1, 2}` | Violation |
| `<<1,2>>` | `1..2` | Pass |

The function expression in the second row preserves the tested domain behavior when replayed. Simply copying the model's printed tuple into a witness changes the verdict.

## Limits

The prototypes ran in disposable workspaces. They used extra rows, unbounded metadata and a shared rendering path. Neither their allocation cost nor their approximation of record order is suitable for release. Recheck every claim on the implementation and keep release performance separate.

## Implementation results

On December 29, 2026 we compared the implementation with [master at bf17258](https://github.com/korya/gotla/tree/bf17258). There were **no newly missed violations, no lost matches and no extra violations** on either [frozen suite](../../docs/compatibility.md). Both runs used the same TLC expectations. The expanded suite includes the default suite.

| Suite | Master | Candidate | Missed | Extra | No gotla verdict | No TLC verdict, excluded |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| score-v1 | 340/353 (96.32%) | 349/353 (98.87%) | 4 → 0 | 4 → 0 | 5 → 4 | 93 |
| score-v2 | 384/405 (94.81%) | 401/405 (99.01%) | 8 → 0 | 8 → 0 | 5 → 4 | 101 |

- **Missed violations recovered.** `render-tuple-range`, `text-guard`, `text-inverse` and `text-record` now fail as expected. The four negative `matrix-rendering` combinations of direct or helper calls with guards or invariants also fail.
- **Spurious violations removed.** `text-args`, `text-larger`, `text-nested` and `text-variable` now pass. So do the four corresponding positive matrix cases.
- **Other changes.** `text-nest` now passes. The excluded `text-rec` changed from a pass to a false constant error. TLC rejects that input.
- **Remaining gaps.** Gotla gives no verdict on `expr-enabled`, `negdiv`, `negdiv2` and `unsupported-sort`. No score here measures all of TLA+.

### Independent controls

The [CLI suite](../../cmd/gotla/rendering_test.go) reads the original files and TLC columns from the [trial table](rendering.tsv). It compares the ordered output, the state count for passes and the property for violations. The exploratory rows have 86 matching verdicts and one rejected constant. All 42 order controls, all six generation controls and seven of the nine phase controls agree. The other two cases (`phase-view` and `phase-stateDependent`) deliberately print inside `VIEW`. Gotla returns exit 2 and leaves checks pending. Altogether 141 runs returned matching verdicts and output. These observations are separate from the frozen scores.

For #94, the trace preserves `x = 1..3` in both rows. Pinned TLC accepted the initial binding, guard and change from `ok = TRUE` to `FALSE`. Substituting `{1,2,3}` in the first binding failed that replay. The function-domain control distinguishes `(1 :> 1 @@ 2 :> 2)` from `<<1,2>>` even though both have the same keys and values. With a limit of 80,000, counter rings retaining the interval passed with exactly 65,535, 65,536, 65,537 and 66,000 states. The store test also forces a full-width suffix after conversion.

The [implementation](../../docs/architecture.md#values-and-state-identity) allocates worker-local occurrence records and keeps the first admitted spelling. Tracked models take the direct evaluation path. When printing and `ToString` share live objects, the event printer observes their forms too. The standalone diagnostic printer retains its own behavior. The [limits](../../docs/development.md#rendering-values) cover uncertain ordering, merged temporal edges, symmetry and display fallback.

### Whole-process measurements

Five trials per executable and workload on the same Apple M4 Max, macOS 26.5.1, with one worker and pinned inputs. The reference run measured master, TLC 2.19, Manyan 0.23.0 and everystate 0.4.6. It returned 80 valid results. A second run alternated master and candidate within each round, using the same arguments and environment. All 40 exits succeeded and both output streams matched the corresponding gotla reference trial byte for byte. Binary SHA-256 prefixes were `ea01fce46466` for master and `d4a532cf774e` for the final candidate. Timings include startup. Other workloads were active on this Mac, so small differences are uncertain.

| Workload | Tool | Median CPU (ms) | Median wall (ms) | Median peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | Master (reference run) | 7.894 | 9.075 | 7.484 |
| EWD840 | Master (paired) | 6.682 | 7.916 | 7.344 |
| EWD840 | Candidate (paired) | 7.134 | 7.945 | 7.422 |
| EWD840 | Manyan | 6.511 | 8.381 | 4.391 |
| EWD840 | everystate | 8.872 | 10.229 | 12.484 |
| EWD840 | TLC | 1,099.993 | 713.596 | 266.688 |
| MCPaxosTiny | Master (reference run) | 159.184 | 169.097 | 11.094 |
| MCPaxosTiny | Master (paired) | 162.256 | 164.685 | 10.797 |
| MCPaxosTiny | Candidate (paired) | 163.806 | 166.332 | 11.016 |
| MCPaxosTiny | Manyan | 165.803 | 168.194 | 7.250 |
| MCPaxosTiny | everystate | 349.703 | 352.577 | 14.750 |
| MCPaxosTiny | TLC | 2,944.906 | 1,690.187 | 901.109 |
| Private 1 | Master (reference run) | 4,354.354 | 4,421.357 | 16.312 |
| Private 1 | Master (paired) | 4,506.815 | 4,542.017 | 16.000 |
| Private 1 | Candidate (paired) | 4,512.776 | 4,581.639 | 16.172 |
| Private 1 | Manyan | 8,209.299 | 8,236.688 | 6.281 |
| Private 1 | everystate | 29,646.134 | 29,858.864 | 17.156 |
| Private 1 | TLC | 60,385.861 | 60,578.008 | 10,260.625 |
| Private 2 | Master (reference run) | 3,805.865 | 3,824.309 | 16.156 |
| Private 2 | Master (paired) | 3,906.463 | 3,941.442 | 16.062 |
| Private 2 | Candidate (paired) | 3,888.032 | 3,928.170 | 16.000 |
| Private 2 | Manyan | 5,015.171 | 5,038.359 | 6.156 |
| Private 2 | everystate | 16,798.339 | 16,844.352 | 17.156 |
| Private 2 | TLC | 26,761.121 | 26,717.431 | 10,270.484 |

[TLA-006](../../docs/product.md#tla-006-performance) passed all four wall-time limits and both public memory limits. **Both private RSS checks failed on master and the candidate.** The candidate used 16.172 MiB against a 15.703 MiB limit on Private 1 and 16.000 MiB against 15.391 MiB on Private 2. This is a development comparison. The release thresholds are unchanged.

The first implementation raised median CPU by 9.03% on MCPaxosTiny, 4.38% on Private 1 and 3.82% on Private 2 against their respective paired baselines. Go's inliner reported a cost of 174 for `Pool.Items` against a budget of 80. Moving the occurrence lookup into the stable handle path brought the cost to 77. We also restored the existing pool field offsets and fast paths for equal words and canonical handles. Repeating the comparison gave CPU differences of +0.96%, +0.13% and −0.47% respectively. The five EWD840 trials showed +6.76% CPU (+0.452 ms) and +0.36% wall time.

We checked the EWD840 difference with 100 additional alternating pairs. Master and candidate median CPU were 6.403 and 6.398 ms, median wall times 7.275 and 7.363 ms, and median peak RSS 7.344 and 7.398 MiB. The median of the within-pair differences was +0.044 ms CPU and +0.039 ms wall time. These short runs did not reproduce the initial CPU gap. We kept the five-trial measurements above for TLA-006.

### Component costs and verification

Run `go test -run '^$' -bench BenchmarkRender -benchmem -benchtime=120ms -count=3 ./internal/value ./internal/store ./internal/compile ./internal/eval`. The table shows medians. Bytes per operation include temporary allocations. They measure a different quantity from peak process RSS.

| Operation | ns/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Prove scalar output | 12.21 | 0 | 0 |
| Plan a stored interval | 312.2 | 272 | 3 |
| Render a fixed interval in a predicate | 62.11 | 8 | 1 |
| Render a tuple containing an interval and an equal set | 115.6 | 24 | 2 |
| Render 128 nested tuples | 3,756 | 1,912 | 8 |
| Retain the interval and set tuple | 189.7 | 112 | 1 |
| Insert a fresh row with tracking disabled | 58.0 | 73 | 1 |
| Insert a fresh row with tracking enabled | 128.7 | 173 | 2 |
| Revisit a duplicate and decode its representative | 100.5 | 16 | 1 |
| Read the tracked row | 7.833 | 0 | 0 |

The two insertion cases use the same two-column inputs. Tracking adds work and storage on that path. With tracking disabled the ordinary store owns the row and has no occurrence table. A scalar proof and a tracked lookup both ran without allocations.

The release file check, gofmt, vet, `checkci` and all 82 local acceptance trials passed. Focused race tests covered compilation, values, evaluation, storage, traces, temporal labels and CLI scenarios.

### Cost of disabling the optimizer

Seven private generation workloads used about 21 times as much CPU with rendering enabled. The four standard benchmarks above do not exercise this fallback. Each generator ran once per tool on the same Mac with one worker. Other jobs ran concurrently. Compare the size of the slowdown rather than small timing differences.

| Tool | Total CPU (s) | Total wall (s) | Highest peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| Master | 8.71 | 8.75 | 25.05 |
| Candidate | 182.79 | 178.97 | 31.58 |
| Manyan | 15.28 | 15.41 | 25.25 |
| Diagnostic build with optimizer enabled | 11.89 | 11.88 | 34.08 |

All seven generators produced the expected 20,019 records after sorting. Raw event order changed. The diagnostic build kept the rendering metadata but restored the optimizer. It recovered much of the time spent evaluating repeated calls and filters.

**Restoring the optimizer unconditionally can hide a violation.** The diagnostic build still matched 401/405 verdicts but broke 16 additional output controls. In [TestRenderingFreshRecordGuard](../../cmd/gotla/rendering_test.go), TLC and the candidate both rejected the second state. Master and the diagnostic build passed. A safe optimization must preserve the order of fresh record fields.

#### Public controls

A counter ring shows that even a single call to `ToString` can slow the entire search. Use `EXTENDS Naturals, TLC` and run the following definitions with `INIT Init`, `NEXT Next` and `INVARIANT Check`. Replace the body of `Check` with each expression below. Use one worker and `--max-states 120000`.

```tla
VARIABLES n, v
Init == n = 0 /\ v = {1,2,3}
Next == n' = (n + 1) % 100000 /\ v' = v
Check == n < 100000
```

Both builds passed all variants with 100,000 states. The figures are medians of five alternating pairs per variant.

| Expression | Master CPU (ms) | Candidate CPU (ms) | Master peak (MiB) | Candidate peak (MiB) |
| --- | ---: | ---: | ---: | ---: |
| `n < 100000` | 25.64 | 25.69 | 12.56 | 12.92 |
| `ToString(n) # ""` | 41.83 | 42.67 | 22.63 | 22.52 |
| `ToString(1..3) = "1..3"` | 24.06 | 24.12 | 12.83 | 12.56 |
| `ToString(v) = "{1, 2, 3}"` | 34.11 | 56.98 | 13.53 | 17.56 |
| `ToString(<<v, n % 5>>) # ""` | 39.44 | 65.16 | 13.66 | 17.36 |
| `\A i \in {1,2,3} : ToString(n) # ""` | 57.64 | 71.12 | 23.52 | 23.64 |
| `IF n=1 THEN ToString(v) = "{1, 2, 3}" ELSE TRUE` | 26.22 | 38.28 | 12.61 | 16.92 |

Adding weak fairness to the set check raised median CPU from 79.47 to 119.20 ms across the two builds. Peak RSS rose from 25.64 to 31.09 MiB. Use `Spec == Init /\ [][Next]_<<n,v>> /\ WF_<<n,v>>(Next)` and `Live == []<>(n=0)`. Replace the two behavior directives with `SPECIFICATION Spec` and add `PROPERTY Live`.

Both builds returned identical JSON and exit codes for 187 of 188 public pairs with a 1,000-state limit. CarTalkPuzzle exceeded 15 seconds on both. The matching outputs included 95 incomplete searches and 26 input errors. This comparison checks for changes against master. It does not measure agreement with TLC.
