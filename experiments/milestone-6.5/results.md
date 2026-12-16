# TLC compatibility survey

Gotla and TLC agree on **44 of 111 conclusive pairs**. Three matches have independent verification. The other 41 need review of the configured checks and evidence. The same frozen reference covers each change.

| Result | [Baseline](baseline/summary.md) | [Proof syntax](updated/summary.md) | [Quantified fairness](fairness/summary.md) | [Set union](union/summary.md) | [Finite sets](finite/summary.md) | [Sequences](sequence/summary.md) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Declared exhaustive pairs | 188 | 188 | 188 | 188 | 188 | 188 |
| Conclusive reference pairs | 111 | 111 | 111 | 111 | 111 | 111 |
| Verified matches | 3 | 3 | 3 | 3 | 3 | 3 |
| Agreements awaiting review | 26 | 29 | 31 | 36 | 38 | 41 |
| Candidate gaps | 82 | 79 | 77 | 72 | 70 | 67 |
| Discrepancies after mapping | 0 | 0 | 0 | 0 | 0 | 0 |
| Reference gaps | 77 | 77 | 77 | 77 | 77 | 77 |

Reference coverage was 111/188 (59.0%). Verified compatibility was 3/111 (2.7%). Verified reach was 3/188 (1.6%). The size of the reviewed set limits those last two measures.

## Proof syntax

The parser previously required a period on a proof step. The resolver also treated a parameterized operator in a `DEF` list as a call without arguments. The new parser accepts additional structured steps. The resolver looks up the named definition while preserving arity checks in expressions.

| Model | Previously | Both TLC and gotla now report |
| --- | --- | ---: |
| Simple | Syntax error | 723 distinct states |
| Lock | Syntax error | 12 distinct states |
| Peterson | Syntax error | 42 distinct states |

The other four proof cases still fail. SimpleRegular now reaches name resolution, Barriers reaches `PICK`, and MC_sums_even reaches `TAKE`. LockHS still needs support for proof-local definitions.

## What the evidence establishes

- EWD840 and MCPaxosTiny passed the reviewed front-end and configuration checks and matched 302 and 3,921 distinct states respectively. EWD840 also requires the temporal completion marker.
- Both DieHard witnesses start with empty jugs, obey the six permitted operations and reach the first state with four units in the big jug. Each trace is replayed independently.
- Of the 41 agreements awaiting review, 36 were passes with matching counts and five were violations. In SpecificationRefinement, `bad.cfg` requests only `Refinement`, which expands to `Mapping!Spec`. TLC identifies the boxed action in `abstract.tla` at line 28, columns 17–29. The mapping is restricted to those three file hashes. This case still needs binding review and independent witness replay.
- Timeouts accounted for 48 of the 77 reference gaps. Missing imports blocked 24 more pairs. Four had other TLC errors and one required an external executable dependency. The harness skipped the Hanoi class file and kept the pair in the inventory.

## Quantified fairness follow-up

After the proof fix, quantified fairness blocked 21 conclusive pairs across 17 roots. The first diagnostic names weak fairness in 20 cases and strong fairness in one. The [fairness probes](quantified-fairness.md) show that individual models can use both. A further pair has a quantified temporal formula. The binder distinguished these cases while rejecting unsupported behavior.

The [follow-up comparison](fairness/results.md) adds two matching passes on unchanged inputs. It preserves all 32 earlier agreements and leaves 77 candidate gaps. The [per-binding implementation](../../docs/milestones/quantified-fairness.md) tracks every participant independently. A single fairness condition on the combined action could let one participant starve.

## Binary set union

Gotla `8b483df` compiles `\union` to the same instruction as `\cup`. In three-state controls, TLC 2.19 and gotla accepted each spelling alone and both orders in a mixed chain. Both rejected `A \union B \cap C` without parentheses. The [parser tests](../../internal/parser/parser_test.go) check source spelling and grouping. The [CLI tests](../../cmd/gotla/finite_test.go) cover membership, duplicate elements, empty sets and a failing invariant after a union in a transition.

Comparing the [previous rows](fairness/pairs.csv) with the [new rows](union/pairs.csv) found changes in exactly eight pairs. Seven reached `\union` after the fairness change. The eighth, `kvstore`, already had that diagnostic. All 34 previous agreements held.

| Unchanged configuration | TLC distinct states | Gotla in both trials |
| --- | ---: | --- |
| Prisoner | 16 | Pass, 16 |
| PrisonerLightUnknown | 62 | Pass, 62 |
| PrisonerSolo | 2 | Pass, 2 |
| PrisonerSoloLightUnknown | 4 | Pass, 4 |
| kvstore | 2,641 | Pass, 2,641 |
| MCDisruptor_MPMC | 112,929 | Unsupported `Int` |
| MCDisruptor_MPMC_liveliness | 14,365 | Unsupported `Int` |
| SingleLaneBridge/MC | 3,605 | Unsupported temporal formula |

The five additional passes await independent review. The full acceptance suite passed all 90 native trials. The [survey summary](union/summary.md) records both receipts and the candidate binary digest.

## Finite set checks

Build `2aad55b` supports `IsFiniteSet`. Exactly seven rows changed between the [set union survey](union/pairs.csv) and the [finite set survey](finite/pairs.csv). All 39 previous matches held. Both new passes had four distinct states in both trials of each tool. The two configurations use different constant bindings and both request `Inv` with deadlock checking disabled. They await independent review.

| Configuration | TLC distinct states | Gotla in both trials |
| --- | ---: | --- |
| Paxos/MCConsensus | 4 | Pass, 4 |
| PaxosHowToWinATuringAward/MCConsensus | 4 | Pass, 4 |
| MCDisruptor_SPMC | 8,496 | Unsupported `Int` |
| AllocatorRefinement | 1,690 | Unsupported `\circ` |
| SchedulingAllocator | 1,690 | Unsupported `Seq` |
| SimpleAllocator | 400 | Unsupported temporal formula |
| TLCSailfish2 | Timeout | Unsupported operator arity |

The first six pairs have conclusive TLC results. The last remains a reference gap. All 90 native acceptance trials passed. See the [summary and receipts](finite/summary.md).

### Finiteness controls

The [CLI scenarios](../../cmd/gotla/finite_test.go) run through the binary and both worker modes. For comparison with TLC 2.19, use `Init == x = FALSE`, `Next == x' = ~x` and `INVARIANT OK` with `OK == IsFiniteSet(S)`. Extend `Integers`, `FiniteSets` and `Sequences` and substitute each expression for `S`.

| Argument | Observed result in both checkers |
| --- | --- |
| `{}`, `1..1000000000`, `SUBSET (1..40)`, `[1..20 -> BOOLEAN]` | Pass, 2 states |
| `<<1,2>>`, `[a \|-> 1]`, `[i \in {1} \|-> i]` | Pass, 2 states |
| `Nat`, `Int`, `STRING`, `Seq({1})`, `Seq({})` | Constant invariant is false |
| `IF x THEN {} ELSE Nat` | Invariant violation in the initial state |
| `1`, `TRUE`, `"abc"`, `{1 \div 0}` | Evaluation error |

General infinite values remain unsupported. For example, TLC accepts `IsFiniteSet({Nat})` and gotla reports an incomplete run.

`BenchmarkIsFiniteSet` took a median 15.58 ns with zero allocations. I ran five 200 ms samples on an Apple M4 Max with Go 1.27.5. This measures the worker predicate on a two-member set in a state variable. Large constructor and cache behavior have [separate tests](../../internal/eval/finite_test.go).

```sh
go test -run '^$' -bench '^BenchmarkIsFiniteSet$' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

## Sequence membership

The [sequence survey](sequence/summary.md) preserved all 41 earlier agreements. Comparing the [previous rows](finite/pairs.csv) with the [new rows](sequence/pairs.csv) shows ten changes. Eight configurations with conclusive TLC results previously stopped at `Seq`. Both trials of each tool gave the following results.

| Configuration | TLC | Gotla |
| --- | --- | --- |
| N-Queens/Queens, FourQueens | Violated `NoSolutions` | Violated `NoSolutions` |
| N-Queens/QueensPluscal, FourQueens | Violated `NoSolutions` | Violated `NoSolutions` |
| MCInnerFIFO | Pass, 3,864 states | Pass, 3,864 states |
| MCInnerSequential | Pass, 3,528 states | Unsupported fairness group |
| MCWriteThroughCache | Pass, 5,196 states | Expression expansion limit |
| MCAlternatingBit | Pass, 240 states | Unsupported temporal formula |
| SchedulingAllocator | Pass, 1,690 states | Unsupported `\circ` |
| MCChangRoberts | Pass, 137 states | Unsupported temporal formula |

Each FourQueens trace has five states. A separate replay checked the initial empty board. At each step it removed the selected partial board and recomputed legal extensions from column and diagonal conflicts. Both tools reached `sols = {<<2, 4, 1, 3>>}` for the first time in state five. The translated model kept `pc = "nxtQ"` throughout. The invariant failure ends the run before the termination property completes.

MCInnerFIFO uses three messages, `qLen = 3` and `qConstraint`. Gotla reported completion of `TypeInvariant` and deadlock checking. The three new agreements await the harness’s independent review of bindings and evidence.

TLC timed out on the two other changed configurations. MisraReachability replaces `Seq` with `LimitedSeq`. Gotla now runs that definition and passes with eight states. MCLamportMutex gets past its `Nat` override and stops at `[Proc -> [Proc -> Seq(Message)]]`. Both remain reference gaps.

### Sequence controls

For the two-state controls use `EXTENDS Integers, Sequences, TLC`, `Init == x = FALSE`, `Next == x' = ~x` and `INVARIANT OK`. Substitute the expressions below for `OK`. The [CLI scenarios](../../cmd/gotla/finite_test.go) also exercise both worker modes, configured replacements, model values, output order, invalid inputs and a counterexample after appending an element.

| Example | Result in TLC 2.19 and gotla | Controls with this outcome |
| --- | --- | ---: |
| `<<1,1,2>> \in Seq(1..2)`, `"abc" \in Seq({"a","b","c"})`, `<<{1}>> \in Seq(SUBSET (1..32))` | Pass, two states | 22 |
| `<<-1>> \in Seq(Nat)`, `<<1>> \in Seq({})` | Constant invariant is false | 12 |
| `<<1>> \in Seq(IF x THEN {} ELSE {1})` | Invariant violation when `x = TRUE` | 1 |
| `[i \in {1,3} \|-> i] \in Seq(Nat)`, `<<>> \in Seq({1 \div 0})` | Evaluation error | 25 |

All 60 controls that reached evaluation agreed on outcome. Two more probed parsing. Both parsers rejected `1..2 \X 1..3` without parentheses. Gotla accepted a string containing U+1F605 that TLC rejected during lexing. Four separate override controls agreed on the results of replacing `Seq` or `Nat` with a finite definition.

The standard `Seq(S)` supplies a membership test without a length bound. Enumerating it remains unsupported. All 90 native acceptance trials passed.

The [worker benchmark](../../internal/eval/sequence_test.go) checks a 32-element sequence stored in a state variable against `Seq(Nat)`. On an Apple M4 Max with Go 1.27.5, the median was 112.7 ns per check with zero heap allocations across five samples.

```sh
go test -run '^$' -bench '^BenchmarkSequenceMembership$' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

## Evidence and reproduction

Follow the [development procedure](../../docs/development.md#survey-tlc-compatibility). All six reports use the same pinned Examples inputs, six library files and reference receipt. We ran two trials per stage with a six-second deadline per process, one checker worker, up to five concurrent processes and separate working directories.

Java uses a 512 MiB maximum heap. Go uses a 512 MiB soft memory target. This measures compatibility under a fixed budget. It is unsuitable for a speed comparison.

The baseline binary came from `1a759c2`. The proof, fairness, set union and finite set builds came from `4fc6183`, `fda3f86`, `8b483df` and `2aad55b` respectively. The sequence build came from `bb4ea79`.

The earlier pilot below uses different budgets and dependencies. Keep its retries separate from the six reports.

## Earlier five-second pilot

The first pass found 21 matching exhaustive state counts and three matching invariant names among 89 conclusive TLC results. A fourth violation needs a property mapping. These are preliminary observations. The pilot alone cannot establish a verified percentage. Matching names and counts alone cannot prove coverage or validate a counterexample.

## Population

The [pinned Examples revision](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406) contains 83 project manifests. Their 430 module records describe 240 model entries. Use the [schema](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/manifest-schema.json) to pair every model with its enclosing module.

| Declared mode | Entries | Treatment |
| --- | ---: | --- |
| Exhaustive search | 188 | First pass, 160 distinct roots across 79 project directories |
| Symbolic | 46 | Separate mode |
| Generation | 3 | Separate mode |
| Simulation | 3 | Separate mode |

Every exhaustive pair had both files. In 38 pairs the filename stems differed. For example, `MCPaxosTiny.cfg` selects `MCPaxos.tla`. The snapshot contains two additional unlisted configurations under `tcp` and four uninitialized submodules. See the [upstream exclusions](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/.ciignore). No extra rows were inferred.

## First pass

Run counts refer to pairs throughout, including when several use the same root. The [188-row table](pilot.csv) records each pair once. Read the reference columns before interpreting the candidate.

| Stage | Observations |
| --- | --- |
| SANY and gotla validation | Both accepted 118. SANY alone accepted 14. Neither accepted 56. |
| TLC reference | 76 passes, 11 invariant failures, one action failure and one temporal failure |
| TLC gaps | 41 timeouts and 58 unresolved runs, including missing modules |
| gotla across all pairs | 22 passes, four violations, 74 incomplete checks, 82 input errors and six timeouts |

The five-second budget produced a TLC verdict for 89 of 188 pairs (47.3%). Short jobs and models with few dependencies have an advantage. The results do not estimate success across all TLA+ projects.

| Candidate result when TLC reached a verdict | Pairs |
| --- | ---: |
| Exhaustive pass with matching distinct count | 21 |
| Invariant violation with matching name | 3 |
| Action violation requiring review | 1 |
| Incomplete | 47 |
| Input error | 17 |
| Total | 89 |

One gotla pass lacks a first-pass TLC verdict. For `SlushSmall.cfg`, TLC printed a state count but the harness reached its deadline before observing a normal exit. A partial capture cannot establish agreement.

## Follow-up runs

The [74 retries](retry.csv) supplied 34 additional TLC verdicts. These pairs were all first-pass reference gaps. Each retry reran both tools on the same inputs within its profile. The columns `profile` and `reference_detail` distinguish the attempts and explain missing reference verdicts.

| Profile | Pairs | New TLC verdicts | Matching pass counts | Candidate gaps with a TLC verdict |
| --- | ---: | ---: | ---: | ---: |
| Previously timed out, same sources, 15 seconds | 41 | 11 | 2 | 9 |
| Missing a pinned library, added dependencies, 15 seconds | 33 | 23 | 3 | 20 |

For the second group, the first missing module had a source pin in [the public suite](../../testdata/suites/public.json). Stage all six pinned TLAPM files beside the root without replacing local files. They are TLAPS, FiniteSetTheorems, Folds, Functions, NaturalsInduction and WellFoundedInduction. Check their hashes first. These dependencies can differ from upstream library versions. Treat this as a distinct environment.

EWD840 reached 302 states and MCPaxosTiny reached 3,921 with those files. Both tools agreed on those counts. SlushSmall finished with 274,678 states in the longer source-only run.

Across profiles, 123 distinct pairs produced a TLC verdict. Of these, 26 matched passing state counts and three matched invariant names. One action failure needs review. Gotla reported 57 incomplete checks and 36 input errors. Another 65 pairs still lack a reference verdict. Do not pool the different budgets and dependencies into a verified compatibility rate.

An additional diagnostic run isolated the JVM temporary directory for `diskpaxos/MC_HDiskSynod.cfg`. The initial run reported a missing standard module, `TLC.tla`. The isolated run entered exploration and timed out. Keep the original row unresolved and give each JVM its own temporary directory in the permanent harness.

## Where to investigate

In the first pass the biggest diagnostic group concerns a temporal component in the behavior specification. Grouping by the first observed symptom helps prioritize investigation. It cannot predict how many checks a fix will unlock.

| First symptom among 64 incomplete or rejected pairs | Pairs |
| --- | ---: |
| Unsupported temporal component in the behavior | 21 |
| Configuration input error | 9 |
| Unsupported `Nat` or `Nat enumeration` | 8 |
| Syntax or semantic input error | 6 |
| Unsupported `SYMMETRY` | 5 |
| Unsupported `Seq` | 5 |
| Evaluation input error | 2 |
| Other incomplete results | 8 |

Combining the disjoint pairs with TLC verdicts yields 25 temporal component diagnostics and 22 syntax errors. Each group affects 20 distinct roots. Minimize these separately before attributing them to one feature. In particular, parser failures on SANY-accepted input deserve investigation even when a model would later hit an unsupported construct.

For example, [DiningPhilosophers](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/DiningPhilosophers/DiningPhilosophers.tla#L56-L60) quantifies strong fairness over philosophers. Inspect `internal/bind/bind.go:213–253` before changing the temporal engine. Simplifying the configuration would change what the user asked to check.

## Controls

**A legal finite trace.** Both checkers reported `NotSolved` for [DieHard](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/DieHard/DieHard.tla). Reading each state as the amounts in the big and small jugs gave the same path.

```text
(0,0) → (5,0) → (2,3) → (2,0) → (0,2) → (5,2) → (4,3)
```

A separate check enumerated the two fills, two empties and two maximal pours at each state. Both paths started empty, used legal transitions and ended with four gallons in the big jug. Replacing the third state with `(3,3)` failed that check. This exercise validates one witness rule.

**An ambiguous property name.** [SpecificationRefinement](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/SpecificationRefinement/bad.tla#L40-L47) checks `Refinement`. TLC exited 13 and named an action property at line 28 of `abstract.tla`. Gotla reported `Refinement` at that line. The manifest says liveness failure. Keep this row under review until independent mapping and replay confirm the failure.

## Reproduction

Use gotla commit `1a759c2ca34d19a3cc2b5c7c9b5bfe52c7041bf6` and Go 1.27.5 on Apple Silicon. Build with `go build -trimpath -o "$out/gotla" ./cmd/gotla` in a clean checkout. Use the [reference cache](../../docs/development.md#run-public-references) and verify the Java and TLC executable hashes against [the tool pins](../../testdata/tools.json). The pilot ran TLC 2.19 on Temurin 21.

1. Check out the pinned Examples commit without submodules. Read every `specifications/**/manifest.json` in lexical order. Retain module and configuration order. Select exact mode `exhaustive search`.
2. For each invocation, copy the project's tracked `.tla` and `.cfg` files to a fresh directory with their layout intact. Run in the root module's directory. No bundled classes, external libraries or project scripts participate in this pass.
3. Set `LANG=C`, `LC_ALL=C`, `TZ=UTC` and `GOMEMLIMIT=512MiB`. Use a temporary home and working storage. Run up to three pairs concurrently, one worker per checker. Use a five-second process deadline and poll combined output at 16 MiB.
4. Run the commands below separately for each pair. Use the root stem as `ROOT`, the exact configuration filename as `CFG` and absolute executable paths. Preserve each process status, including harness timeouts.

```sh
"$GOTLA" validate "$ROOT.tla" --json
"$GOTLA" check "$ROOT.tla" --config "$CFG" --workers 1 --json
"$JAVA" -Xmx512m -XX:+UseParallelGC -cp "$JAR" tla2sany.SANY "$ROOT.tla"
"$JAVA" -Xmx512m -XX:+UseParallelGC -cp "$JAR" tlc2.TLC -workers 1 -config "$CFG" "$ROOT"
```

For SANY require success, semantic processing of the root and no parse, abort or semantic error markers. A TLC pass needs exit zero, a completion message, no error and one final distinct-state count with an empty queue. Classify failures using both the diagnostic and status. The `property` row denotes the action diagnostic above. Compare successful gotla JSON only with exhaustive status and no pending checks. Keep early violation counts blank.

## Audit the counts

The following check uses the recorded CSV files and requires no reference binaries. Run it from the repository root. It rejects overlap among the rows with TLC verdicts.

```sh
python3 - <<'PYTHON'
from collections import Counter
from csv import DictReader
from pathlib import Path

folder = Path("experiments/milestone-6.5")
def rows(name):
    with (folder / name).open(encoding="utf-8") as stream:
        return list(DictReader(stream))

first, follow = rows("pilot.csv"), rows("retry.csv")
key = lambda r: (r["module"], r["config"])
gaps = {key(r) for r in first if r["comparison"] == "reference-gap"}
assert len(first) == len(set(map(key, first))) == 188
assert len(follow) == len(set(map(key, follow))) == 74
assert set(map(key, follow)) <= gaps
resolved = [r for r in first + follow if r["comparison"] != "reference-gap"]
assert len(resolved) == len(set(map(key, resolved))) == 123
print(Counter(r["gotla"] for r in resolved))
print(Counter(r["comparison"] for r in resolved))
PYTHON
```

The pilot tables contain one attempt per pair per profile. Timing near a deadline can change individual outcomes.
