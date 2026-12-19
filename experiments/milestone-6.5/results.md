# TLC compatibility survey

Gotla and TLC agree on **111 of 111 conclusive pairs**. TLC gave a conclusive result on 111 of 188 pairs. [110 matches](extended/summary.md) have independent verification. One agreement involves unrecorded random samples. The same frozen reference covers each change.

The [Milestone 6.5 closeout](qualification/README.md) recovered 33 comparable configurations. [Further checks](extended/README.md) added MCbtree and EWD998PCal. [MCInnerSerial](powersets/README.md#original-mcinnerserial) added one more. [Rechecking the remaining 41](reassessment/README.md) recovered 8 additional comparisons. The [latest 33 retries](recheck-33/refresh.md) confirmed three more.

Gotla matches 46 of 47 by default and all 47 with the [opt-in VIEW check](temporal-view.md). Another 30 configurations lack a repeatable comparison. TLC gave [different state counts for DijkstraMutex](recheck-33/dijkstra.md) despite consistent safety verdicts.

| Result | [Baseline](baseline/summary.md) | [Proof syntax](updated/summary.md) | [Quantified fairness](fairness/summary.md) | [Set union](union/summary.md) | [Finite sets](finite/summary.md) | [Sequences](sequence/summary.md) | [Temporal properties](temporal/summary.md) | [Syntax and configuration](frontend/summary.md) | [Symmetry](symmetry/summary.md) | [Integer domains](domains/summary.md) | [Enabled actions](enabled/summary.md) | [Stability](stability/summary.md) | [Recursive functions](recursion/summary.md) | [Lookups](lookups/summary.md) | [LAMBDA](lambda/summary.md) | [Sequence operations](sequence-operations/summary.md) | [Instances and products](instances/summary.md) | [Initial predicates and action arguments](initial-actions/summary.md) | [Six additional agreements](conclusive/summary.md) | [Independent replay](independent-replay/summary.md) | [Deterministic reviews](deterministic/summary.md) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Declared exhaustive pairs | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 | 188 |
| Conclusive reference pairs | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 | 111 |
| Verified matches | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 3 | 6 | 110 |
| Agreements awaiting review | 26 | 29 | 31 | 36 | 38 | 41 | 52 | 72 | 79 | 82 | 86 | 88 | 91 | 91 | 94 | 97 | 100 | 102 | 108 | 105 | 1 |
| Candidate gaps | 82 | 79 | 77 | 72 | 70 | 67 | 56 | 36 | 29 | 26 | 22 | 20 | 17 | 17 | 14 | 11 | 8 | 6 | 0 | 0 | 0 |
| Discrepancies after mapping | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Reference gaps | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 | 77 |

Reference coverage was 111/188 (59.0%). Verified compatibility was 110/111 (99.1%). Verified reach was 110/188 (58.5%). The 77 inconclusive references limit what we can infer from the agreement rate.

## Deterministic configurations

The [two-round survey](deterministic/summary.md) on `ea2213b` kept all six previously verified results and verified 104 additional configurations. The [per-pair report](deterministic/pairs.csv) has the same verdicts, state counts and timeouts as the [previous report](independent-replay/pairs.csv). Only the review classifications and reasons changed. Both offline regenerations were byte-identical.

The harness checked 220 candidate bindings across two rounds. The 110 verified pairs include 98 passes and 12 violations. We replayed 48 witnesses across both tools and rounds, covering 812 recorded states. This establishes agreement on the reviewed obligations and observations. It does not prove identical reachable graphs or general TLA+ equivalence.

### Independent counterexample replay

The [source reviews](../../testdata/compatibility/reviews.json) bind the module and configuration together. The two FourQueens cases both use `MC.tla` and `MC.cfg`. Their directory paths distinguish their obligations. The replay package checks each tool’s state sequence independently.

| New case | States per witness | What the replay checks |
| --- | ---: | --- |
| MissionariesAndCannibals | 12 | Each crossing moves one or two people from the correct bank. Both banks remain safe. The east bank first empties at the end. |
| FourQueens | 5 | Each move removes one partial placement and adds every legal extension to the work set or solutions. |
| FourQueens with PlusCal | 5 | The same placement rule applies and `pc` stays at `"nxtQ"` until the first solution. |
| SlidingPuzzles | 117 | One piece slides one square at a time with no overlap or boundary crossing. The large block reaches the exit. |
| StaleShrinkV3Cascade | 16 | Each node waits four ticks before rechecking a snapshot with the tie-breaking rule. The final release leaves no holders. |
| StaleShrinkV6TooShort | 10 | A one-tick delay and the patient rule allow all four holders to leave using stale observations. |
| ACP_NB_WRONG_TLC | 13 | One participant commits. After the participant and coordinator fail, the other can abort. The first conflicting decisions violate `AC1`. |
| MC_spanning | 3 | The root sends a message. The recipient adopts it as parent. The directed graph lacks the reverse edge required by `TypeOK`. |

[Mutation tests](../../internal/conformance/replay/invariants_test.go) delete each state in turn and change individual values, including votes, program counters, snapshots and piece positions. A valid path can differ between tools. For example, TLC’s first boat carries one missionary and one cannibal while gotla’s carries two cannibals.

### What a pass establishes

We compare the requested behavior, constants, substitutions, assumptions, properties and deadlock policy against the original inputs. TLC must finish exploration, and gotla must report exhaustive completion with the exact requested checks and no pending work. A liveness pass also needs evidence that TLC completed temporal checking. The following categories overlap.

| Case | Interpretation |
| --- | --- |
| Nine constant-only configurations | Both tools completed the configured assumptions and reported zero states. The checks include evaluating finite graphs, arithmetic and printed values. |
| Two other empty check lists | `abstract.cfg` explores four states and `ACP_SB_TLC.cfg` explores 54,944. Both disable deadlock checking. Neither requests a named property. |
| Five configurations with output | Four print during startup and Echo prints during initialization. Comparison preserves event order, multiplicity and the boundaries between the two arguments of `Print`. |
| Seven symmetry configurations | The counts refer to the configured symmetry classes. In `MCPaxos.cfg` the acceptor and value sets are singletons, so the only permutation is the identity. TLC warns about those sets. |
| One `VIEW` configuration | `MCNanoSmall.cfg` checks safety with 3,003 distinct pairs of `distributedLedger` and `received`. The view omits `hashFunction` and `lastHash`. This result applies to the projected model. |
| Eight constrained configurations | Counts apply to the admitted state space. TLC warns about constraints in five liveness runs. Their results apply only with the stated limits. |

`MCReachabilityTestRandomGraphs.cfg` asks for five random graph samples. Neither tool records the selected graphs in its output. Both report a pass with zero explored states, but the samples could differ. The separate `MCReachabilityTestAllGraphs.cfg` evaluates every successor relation on three nodes and is independently reviewable. It does not cover the sampled four-node domain.

## Independent replay

The [two-round survey](independent-replay/summary.md) on `254b04e` preserved all 111 agreements and verified three more configurations. We compared the full module and configuration paths against the [previous survey](temporal-symmetry/pairs.csv). All three previously verified cases retained credit. No discrepancy or candidate gap appeared among the 111 conclusive references.

| Newly verified configuration | Evidence from each tool in each round |
| --- | --- |
| `DieHard/MCDieHarder.cfg` | The substituted capacities are 3 and 5. Seven states follow legal fills, drains or maximal pours. Only the final state has four units. |
| `SpecificationRefinement/bad.cfg` | Both threads read zero. The second write leaves the counter at one. This concrete step is legal and breaks the abstract action required by `Refinement`. |
| `SpecifyingSystems/RealTime/MCRealTimeHourClock.cfg` | Time advances from 1 to 4, then an hour tick resets the timer. Stuttering at 4 violates `ErrorTemporal`. The fairness clause is commented out. |

The [manifest](../../testdata/compatibility/reviews.json) pins each configuration and its module closure. The harness checked 12 candidate bindings and replayed 16 witnesses across four violations, two tools and two rounds. Both offline regenerations of the summary and [per-pair CSV](independent-replay/pairs.csv) were byte-identical. The results establish the reviewed checks and observations. Equal state counts alone cannot establish identical graphs.

Only one other row changed. Both frozen TLC runs of `MCLamportMutex` exceeded six seconds. The previous gotla build passed once in 5.996 seconds and timed out once. This build timed out twice. Two separate one-worker checks with a 30-second deadline passed in 6.058 and 6.084 seconds with 724,274 distinct states each, matching the [extended reference](temporal-symmetry/retries.csv). The pair remains outside the 111 conclusive references.

## Proof syntax

The parser previously required a period on a proof step. The resolver also treated a parameterized operator in a `DEF` list as a call without arguments. The new parser accepts additional structured steps. The resolver looks up the named definition while preserving arity checks in expressions.

| Model | Previously | Both TLC and gotla now report |
| --- | --- | ---: |
| Simple | Syntax error | 723 distinct states |
| Lock | Syntax error | 12 distinct states |
| Peterson | Syntax error | 42 distinct states |

At that stage, four other proof cases still failed. SimpleRegular reached name resolution, Barriers reached `PICK` and MC_sums_even reached `TAKE`. LockHS needed proof-local definitions. The [later survey](#syntax-and-configuration) revisits all four.

## What the evidence establishes

- EWD840 and MCPaxosTiny passed the reviewed front-end and configuration checks and matched 302 and 3,921 distinct states respectively. EWD840 also requires the temporal completion marker.
- Both DieHard witnesses start with empty jugs, obey the six permitted operations and reach the first state with four units in the big jug. Each trace is replayed independently.
- The [verification blueprint](../../docs/milestones/independent-verification.md) describes how to extend the [current reviews](deterministic/pairs.csv). The one remaining unverified agreement uses `RandomElement`.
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

## Temporal properties

The [temporal survey](temporal/summary.md) adds 11 matching passes. All 44 earlier matches held. The [previous results](sequence/pairs.csv) showed nine conclusive configurations blocked by `unsupported:temporal formula`. Each now passes on unchanged files with the same distinct state count in both trials of both tools.

| Configuration | Property or condition that needed support | Distinct states |
| --- | --- | ---: |
| DiningPhilosophersPCal | Each philosopher is free from hunger infinitely often | 67 |
| SingleLaneBridge/MC | Every car eventually enters or exits when required | 3,605 |
| LiveHourClock | A changing tick occurs infinitely often and each hour recurs | 12 |
| MCLiveInternalMemory | Each processor gets a response and meets both fairness properties | 4,408 |
| MCAlternatingBit | Each sent data value eventually arrives when the bits differ | 240 |
| SimpleAllocator | Response per client and resource, plus recurring satisfaction | 400 |
| MCChangRoberts | An initial candidate implies an eventual winner | 137 |
| SyncTerminationDetection | Termination persists once reached | 129 |
| nbacg_guer01 | Initial conditions imply invariants and a continuing condition implies eventual decisions | 24,922 |

Two additional configurations passed. MCInnerSequential uses independent processor and register groups in its fairness assumption and `AlwaysResponds` property. Both tools visited 3,528 states. MCInternalMemory visited 4,408 states after `713c935` let the configured `Send` and `Reply` operators assign a primed output argument. MCLiveInternalMemory also needed this fix.

All eleven passes had no pending checks in gotla. TLC logged temporal completion for the ten configurations with temporal goals in both trials. The survey still requires independent binding and evidence review for these agreements. The [new rows](temporal/pairs.csv) also include two changed reference gaps. DijkstraMutex finished with 90,882 states in gotla and cf1s_folklore timed out. TLC timed out on both.

### Temporal controls

The [CLI tests](../../cmd/gotla/temporal_test.go) distinguish an initial condition from a trigger that may occur later. They also check that a response for one participant cannot satisfy another participant’s obligation. For example, take `Init == x = FALSE` and `Spec == Init /\ [][Next]_x /\ WF_x(Next)`. Both models below visit two states.

| Property | `Next == x' = ~x` | `Next == x' = TRUE` |
| --- | --- | --- |
| `\A b \in BOOLEAN : []<>(x=b)` | Pass | Fails when `FALSE` never returns |
| `\A b \in BOOLEAN : (x=b) ~> (x#b)` | Pass | Fails on the obligation for `TRUE` |
| `[]<><<Next>>_x` | Pass | Fails once steps stop changing `x` |
| `[](x => []x)` | Fails on the return to `FALSE` | Pass |

Of 26 local controls, 23 produced comparable verdicts with TLC 2.19. Both tools returned 13 passes and 10 temporal violations on the same inputs. The remaining controls illustrate three boundaries.

- TLC rejected a domain that reads a sibling variable. Gotla stopped as incomplete. Nest the quantifiers to express a dependent domain.
- A universal goal over an empty domain was the only requested property. TLC reported a tautology and gotla stopped as incomplete. Both evaluated the remaining goal when another component was present.
- TLC passed `\E b \in BOOLEAN : []<>(x=b)` on the toggling model. Gotla still reports existential temporal quantification as incomplete.

The [loop oracle](../../internal/temporal/monitor_test.go) checked 2,800 additional combinations of two-state graphs, predicates, action occurrences and fairness. It enumerates finite prefixes and repeating paths directly, then checks any returned witness. The full native acceptance suite passed all 90 trials.

The [recurrence benchmark](../../internal/temporal/graph_test.go) uses a prebuilt 512-state graph with two changing successors and a stutter per state. Weak fairness rules out infinite stuttering. The median of five samples was 28.778 µs per check, 19,264 bytes and 14 allocations on an Apple M4 Max with Go 1.27.5. This measures the monitor alone.

```sh
go test -run '^$' -bench '^BenchmarkRecurrence$' -count=5 -benchtime=200ms -benchmem ./internal/temporal
```

## Syntax and configuration

The [new survey](frontend/summary.md) adds 20 agreements, with all 55 previous agreements unchanged. Of the 21 configurations originally blocked by syntax or configuration errors, 13 now agree with TLC. Seven other configurations benefit from the same changes. The [pair comparison](frontend/pairs.csv) records 36 remaining candidate gaps, down from 56. The 77 reference gaps remain outside the denominator.

Both tools ran twice on unchanged files. The 17 new passes matched distinct state counts and gotla reported no pending checks. Three more configurations matched the violated invariant. All 20 still need independent review.

| Previous gap | Configuration | Result in both tools |
| --- | --- | --- |
| Configuration | CarTalkPuzzle models 1 and 2, PrintValues, SimpleMath, Stones, BlockDagTest | Pass, zero states each |
| Configuration | MCMajority | Pass, 2,733 states |
| Configuration | ACP_SB_TLC | Pass, 54,944 states |
| Configuration | ACP_NB_WRONG_TLC | `AC1` violation, 13 states in each trace |
| Syntax | MCFindHighest | Pass, 742 states |
| Syntax | MCLeastCircularSubstringSmall | Pass, 8,554 states |
| Syntax | Barriers | Pass, 29,279 states |
| Syntax | MC_sums_even | Pass, zero states |
| Proof step or name resolution | Consensus and SimpleRegular | Pass, 4 and 277,726 states respectively |
| Operator substitution | MCTwoPhase | Pass, 4 states |
| Subset of `Nat` | StaleShrink and StaleShrinkV6Wait2x | Pass, 16,848 and 43,348 states respectively |
| Subset of `Nat` | StaleShrinkV3Cascade and StaleShrinkV6TooShort | `Safety` violations, 16 and 10 states per trace respectively |

Zero states means the model had no variables or configured behavior. Gotla evaluated its assumptions without inventing an initial state. The printed values in both CarTalkPuzzle runs and Stones matched TLC after ignoring layout. PrintValues emitted the same values with a different record field order. MCMajority overrides `Seq` inside an imported module. ACP_SB_TLC has an empty property list and ACP_NB_WRONG_TLC assigns an unused literal constant.

Both tools’ `AC1` witnesses end with `p0` committed and `p1` aborted. The `Safety` witnesses end with `holds = {}` even though `R = 1`. These checks cover the final predicates and trace lengths. Independent replay of the initial states and transitions is still pending.

### Remaining blockers

All 12 previous syntax errors and nine configuration errors cleared in the conclusive set. Eight of those pairs reached a different limitation.

| Configuration | Next blocker |
| --- | --- |
| MCBinarySearch | Building the configured sequence space exceeds the function space limit |
| MCReachabilityTestAllGraphs and MCReachabilityTestRandomGraphs | Binding `Succ` through the parameterized instance `P(Succ)` |
| MCNanoSmall | Missing `Bags` module |
| MCPaxos and MCVoting | Unsupported `SYMMETRY` directive |
| TransitiveClosure | Evaluating a recursive function over `Nat` by enumeration |
| VoteProof | Expression expansion limit |

At this stage, `SYMMETRY` was the most common first diagnostic, affecting seven of the 36 candidate gaps. LockHS also advanced past a proof step and stopped at an `UNCHANGED` expression. That build parsed additional subexpression selectors. The [symmetry build](#symmetry-reduction) executes two forms. Proof verification remains outside the checker.

### Focused checks

TLC 2.19 and gotla agreed on acceptance or rejection for 22 configuration controls. Five passed with zero states, seven passed with two states and ten failed. Controls included partial behavior declarations, missing constants, false assumptions and properties, unused literal assignments, unknown overrides and empty lists. Diagnostics can differ.

Twelve more controls covered `Print` evaluation order and return values, integer powers and invalid subset operands. Both tools rejected `0^0`, negative exponents, overflow and incompatible subset operands. Both accepted `(-2)^31`. The [CLI scenarios](../../cmd/gotla/finite_test.go) include these cases, proof scope boundaries and model-specific overrides. The full native acceptance suite passed all 90 trials.

We ran five samples of each isolated benchmark on an Apple M4 Max with Go 1.27.5.

| Fixture | Median time per operation | Heap allocations |
| --- | ---: | ---: |
| Parse a structured proof | 2.073 µs | 16 |
| Resolve a prepared module | 558.5 ns | 19 |
| Bind a configuration | 617.7 ns | 10 |

```sh
go test -run '^$' -bench '^Benchmark(StructuredProof|Bind|Resolve)$' -count=5 -benchtime=200ms -benchmem ./internal/{parser,bind,resolve}
```

## Symmetry reduction

The [symmetry survey](symmetry/summary.md) adds seven matching passes and retains all 75 earlier agreements. Both trials of each tool reported the same distinct state counts on unchanged inputs. Gotla had no pending checks on those seven pairs. They still need independent review of the bindings and evidence.

The [pair results](symmetry/pairs.csv) also show five changes outside the conclusive set. TLC timed out on all five. Gotla completed FastPaxos with 25,617 states, reached a `Seq` limitation on two CheckpointCoordination configurations and timed out on two KeyValueStore configurations.

### How much work did symmetry save?

We ran the same gotla binary with the original configuration and with only `SYMMETRY` removed. A separate TLC 2.19 control without symmetry confirmed all seven full counts. The controls used a 45-second deadline and did not change the frozen survey.

| Configuration | Full states | Reduced states | Full CPU (ms) | Reduced CPU (ms) | Full peak RSS (MiB) | Reduced peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCFlashWithMutex | 8,096 | 2,024 | 86.307 | 30.446 | 10.31 | 9.66 |
| MCGermanCMPWithMutex | 2,163 | 1,107 | 11.984 | 9.417 | 6.33 | 6.36 |
| MCGermanControl | 1,461 | 735 | 11.583 | 8.887 | 6.47 | 6.39 |
| MCGermanData | 3,390 | 852 | 36.271 | 13.034 | 6.97 | 6.78 |
| MCPaxos | 25 | 25 | 6.018 | 5.611 | 8.17 | 8.05 |
| MCVoting | 599 | 77 | 21.449 | 8.143 | 7.17 | 7.05 |
| SimplifiedFastPaxos/Paxos | 48,514 | 1,207 | 1,829.155 | 212.143 | 26.09 | 9.31 |

These are medians of five fresh processes per mode on an Apple M4 Max with Go 1.27.5. We alternated mode order each round, starting with symmetry enabled. Each invocation used `gotla check` with `--workers 1 --json`, an explicit configuration and `GOMEMLIMIT=512MiB`. We recorded process user plus system CPU time and peak RSS using `wait4`. All 70 runs passed.

SimplifiedFastPaxos/Paxos used 88% less CPU time and 64% less peak memory. Its median elapsed time fell from 1,825 ms to 215 ms. MCPaxos has two singleton groups. Small differences in its timings and memory use may reflect noise.

MCGermanData showed scheduling delays during the full run. Its unreduced elapsed times ranged from 35 to 191 ms. We repeated five rounds. Symmetry reduced median CPU time from 32.079 to 11.922 ms. Median elapsed time fell from 33.580 to 13.372 ms.

### Correctness and limits

The [store test](../../internal/store/symmetry_test.go) partitions 7,776 rows by first occurrence of each model value, independently of the production algorithm. It checks the resulting classes with every hash forced to collide. Additional scenarios exercise nested function keys, shared values, state limits, cancellation and concrete counterexamples.

The model author must ensure that renaming preserves the model and its checks. Gotla accepts `Permutations(S)` and unions of such calls on disjoint sets of model values. A product above 5,040 permutations returns incomplete. MCPaxos and MCVoting also required numeric list or theorem statement selectors. SimplifiedFastPaxos/Paxos required the `\intersect` spelling.

A [TLA+ guide](https://tla.msr-inria.inria.fr/tlatoolbox/doc/model/model-values.html) explains why reduction can change liveness results. In a four-state control with an eventuality, TLC issued a warning and counted two states. Gotla checked all four. The [CLI tests](../../cmd/gotla/finite_test.go) exercise both a passing temporal property and a violation. Separate controls confirmed that TLC can run overlapping sets and explicit permutation functions that gotla currently reports as incomplete.

The median cost to prepare domains of sizes three and four was 159.4 ns over five samples. Revisiting a nested state under two symmetry groups took 577.6 ns with zero heap allocations.

```sh
go test -run '^$' -bench '^BenchmarkSymmetr' -count=5 -benchtime=200ms -benchmem ./internal/{eval,store}
```

## Symbolic membership

Eight [previous gaps](symmetry/pairs.csv) named `Nat`, `Int` or `Nat enumeration`. Six models only needed to check existing values. For example, `f \in [D -> Nat]` checks the keys against finite `D` and tests each value for membership in `Nat`. This requires neither a cutoff for `Nat` nor a list of all possible functions. Two other models define recursive functions indexed by `Nat`.

### Unchanged models

The [integer domain survey](domains/summary.md) adds three agreements and preserves all 82 previous ones. Both trials of each tool gave the following outcomes.

| Configuration | What the model checks | Outcome |
| --- | --- | --- |
| MCDieHarder | Positive jug capacities and natural contents | `NotSolved` violated in seven states |
| MCDisruptor_MPMC | Integer counters and buffer slots holding an integer or `NULL` | Passed with 112,929 distinct states |
| AsyncTerminationDetection | Natural numbers indexed by node, with safety and liveness checks | Passed with 4,097 distinct states |

We replayed both traces from each checker against the jug rules. Each starts at `(0, 0)`, uses only fill, empty or pour operations within capacities three and five, and first reaches four units at `(3, 4)`. All three agreements still need the survey’s full review.

Three other rows changed outside the conclusive set. SpanTreeRandom reached `RandomElement`, EnvironmentController reached a temporal operand and MC_HDiskSynod timed out in both trials. TLC timed out in at least one trial for each of these configurations.

### Remaining cases

The next table uses temporary copies to isolate the remaining failures. These runs do not count toward agreement.

| Original configuration | Next limitation | Result on a diagnostic copy |
| --- | --- | --- |
| MCDisruptor_MPMC_liveliness | Quantified `<>[]` | Both passed with 14,365 states after removing `Liveliness`. |
| MCDisruptor_SPMC | Quantified `<>[]` | Both passed with 8,496 states after removing `Liveliness`. |
| SpanTree | `ENABLED Next` in two properties | Both passed with 1,236 states after removing `Safety` and `Liveness`. |
| TransitiveClosure | Recursive functions indexed by `Nat` | Rewriting them as recursive operators let TLC pass with zero states. Gotla stopped at the local operator `RR(s,t)`. |
| MCEcho | Recursive function indexed by `Nat` in `Relation` | The same rewrite let TLC pass with 75 states. Gotla stopped at multiple initial predicates. |

### Focused checks

Across 86 small control runs, including repeats, both checkers accepted 59 and rejected 27. The nine successful runs with printed values agreed on their order. The [CLI scenarios](../../cmd/gotla/finite_test.go) cover filtered ranges, unions with model values, exact function keys, records, local definitions, substitutions, incompatible types and attempts to enumerate infinite domains.

The full native acceptance suite passed all 90 trials. The [evaluator benchmark](../../internal/eval/domain_test.go) checked a prebuilt function with 32 keys against `[1..32 -> Nat]` in a median of 183.9 ns with zero heap allocations across five samples. This excludes parsing, compilation and construction of the inputs.

```sh
go test -run '^$' -bench '^BenchmarkDomainMembership$' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

### Full checks on the new agreements

| Configuration | CPU time (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| MCDieHarder | 2.553 | 3.880 | 5.73 |
| MCDisruptor_MPMC | 660.135 | 660.694 | 20.06 |
| AsyncTerminationDetection | 45.595 | 45.717 | 15.14 |

Each column gives the median of five fresh processes per configuration on an Apple M4 Max with Go 1.27.5. We used `gotla check` with the original configuration, `--workers 1 --json` and `GOMEMLIMIT=512MiB`. We measured elapsed time with a monotonic clock and used `wait4` for user plus system CPU time and peak RSS. Every run reproduced the survey outcome. MCDieHarder stopped at the counterexample. The previous build stopped at unsupported expressions on all three models, so these results establish a baseline for future comparisons.

## Enabled actions

The [enabled action survey](enabled/summary.md) covers all four configurations where `ENABLED` was the first diagnostic in the [previous survey](domains/pairs.csv). Both trials of each tool passed with the original source and configuration. All 85 previous agreements held. Gotla reported every requested check complete with none pending in both trials. The four new agreements await independent review.

| Configuration | What it exercises | Distinct states in each tool |
| --- | --- | ---: |
| CoffeeCan100Beans | A termination step that leaves the can unchanged and a property selected by the initial count of white beans | 5,150 |
| DiningPhilosophers | `ENABLED Next` as a deadlock invariant alongside starvation and livelock checks | 58 |
| ElevatorSafetySmall | Negated `ENABLED` guards inside actions that close doors or stop a car | 4,122 |
| SpanTree | A safety postcondition and eventual termination when `Next` is disabled | 1,236 |

A probe looks for a witness using the same action evaluator as successor generation. It owns its tentative assignments and backtracking stack. A partial assignment can suffice. The probe leaves the outer successor and search queue intact. Plain `ENABLED A` accepts stuttering. `ENABLED <<A>>_v` requires a change in `v`.

After the first change, CoffeeCan reached an additional temporal formula. For `IF P THEN <>Q ELSE <>R`, gotla now checks `P => <>Q` and `~P => <>R`. Each initial state selects one obligation. Later changes in `P` cannot switch the obligation.

### Focused checks

Across 98 control runs, TLC and gotla agreed on 78 passes with two states each and 11 violations. Seven violations were temporal, two were invariant failures and two were action failures. Both tools stopped on the other nine inputs. Gotla reported four input errors and five incomplete runs. The latter involved unbound primed variables or infinite enumeration. TLC reported errors in those five cases.

The [finite CLI scenarios](../../cmd/gotla/finite_test.go) cover partial assignments, backtracking, nested probes, substitutions, model output and evaluation errors. The [temporal scenarios](../../cmd/gotla/temporal_test.go) check fairness, stuttering, counterexamples and conditional eventualities with multiple initial states.

The full native acceptance suite passed all 90 trials. The [evaluator benchmark](../../internal/eval/enabled_test.go) searched `0..3` for a value greater than two while leaving another variable unspecified. The median was 118.6 ns per search with zero heap allocations over five samples.

```sh
go test -run '^$' -bench '^BenchmarkEnabledPredicate$' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

### Cost of the four new checks

| Configuration | CPU time (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| CoffeeCan100Beans | 26.301 | 26.014 | 14.25 |
| DiningPhilosophers | 3.506 | 4.728 | 6.06 |
| ElevatorSafetySmall | 44.150 | 45.047 | 10.70 |
| SpanTree | 22.555 | 24.097 | 7.81 |

These are medians of five fresh processes per configuration on an Apple M4 Max with Go 1.27.5. Each run used `gotla check` with the original configuration, `--workers 1 --json` and `GOMEMLIMIT=512MiB`. A monotonic clock measured elapsed time. `wait4` supplied user plus system CPU time and peak RSS. All 20 runs passed with the expected state counts. The previous build could not complete these checks.

### Outside the conclusive set

Six other configurations reached `ENABLED` in the previous build. TLC timed out in the frozen survey on all six. Gotla now reaches the function space limit on CoffeeCan1000Beans and CoffeeCan3000Beans. ElevatorSafetyMedium and ElevatorSafetyLarge reached the six-second deadline.

Gotla completed ElevatorLivenessMedium and ElevatorLivenessLarge twice each with 4,122 and 50,653 distinct states respectively. A separate TLC retry with one worker and a 512 MiB heap matched the medium result in seven seconds. The large configuration exceeded 45 seconds.

With a 120-second deadline, TLC found 50,653 distinct states on the large configuration and emptied its queue. It timed out during the final temporal checks. The state counts agree, but the TLC liveness verdict remains unknown. These retries do not change the survey totals.

## Eventual stability

The [stability survey](stability/summary.md) checks both Disruptor configurations with `Liveliness` enabled. The [earlier diagnostic copies](#remaining-cases) omitted that property. Each original configuration also checks `TypeOk` and `NoDataRaces` and sets `CHECK_DEADLOCK FALSE`.

| Configuration | Reader and sequence pairs | Distinct states in each tool | CPU time (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCDisruptor_MPMC_liveliness | 20 | 14,365 | 408.343 | 405.111 | 18.95 |
| MCDisruptor_SPMC | 30 | 8,496 | 161.064 | 158.034 | 15.42 |

Both tools passed both trials at the counts shown above. All 89 previous agreements held. The two new agreements await independent review.

One other configuration changed outside the conclusive set. EnvironmentController previously stopped at an unsupported temporal operand in gotla. Both tools now time out under the six-second survey deadline. A separate 45-second retry of each tool also timed out, so neither produced a verdict.

The property requires each reader to eventually retain the correct value for each published sequence number. Both models bound publication with `MaxPublished = 10` and a state constraint. The results cover the constrained graphs only.

Timing and memory are medians of five fresh gotla processes per configuration on an Apple M4 Max with Go 1.27.5. Each used `gotla check` with the original configuration, `--workers 1 --json` and `GOMEMLIMIT=512MiB`. We used a monotonic clock for elapsed time and `wait4` for user plus system CPU time and peak RSS. All ten runs completed the three checks with the expected counts. The previous build stopped before exploration.

### Counterexample checks

We changed temporary copies of each model in two ways, independently. We removed the reader fairness assumptions, then separately changed the expected value at position `i+1` from `i` to `i+1`. Both tools detected a temporal violation in all four runs. These copies are outside the survey.

TLC and gotla agreed on 16 passes and 36 temporal violations in 52 small controls. These covered stuttering, a finite prefix before stability, toggling, multiple initial states, weak and strong fairness, finite quantifiers and conjunctions. We replayed all 36 gotla traces separately against their initial states, allowed steps, fairness assumptions and failed properties.

The [monitor tests](../../internal/temporal/monitor_test.go) compare 2,920 two-state cases against direct loop enumeration with up to two fairness assumptions. A three-state test requires a loop to visit separate branches for the fairness action and the false predicate. Replay rejects a trace if the predicate fails only before the loop begins.

The [isolated benchmark](../../internal/temporal/graph_test.go) finds and validates a violation on a 512-state ring. The ring has one false state and one weak fairness assumption. Across five samples the median was 30.265 µs, 64,632 bytes and 49 heap allocations per check.

```sh
go test -run '^$' -bench '^BenchmarkStability$' -count=5 -benchtime=200ms -benchmem ./internal/temporal
```

## Recursive functions

The [recursive function survey](recursion/summary.md) closes all three gaps attributed to expression expansion. Both trials passed on the original inputs with the same state counts as TLC. These agreements still need independent review.

The old compiler expanded the body of a named function at every self-reference. All three models reached depth 257 with more than 99% of the 262,144 expansion steps still available. Raising the limit would have postponed the same failure. The compiler now emits a call back to the body it is compiling. The evaluator checks each requested key and restores the caller's bindings on return. Both depth limits remain at 256.

| Configuration | Recursive computation | Maximum compiler depth before → after | Distinct states | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Prisoners | Sum over a shrinking set | 257 → 10 | 214 | 4.87 | 6.11 | 5.94 |
| MCWriteThroughCache | Reconstruct memory from earlier queue entries | 257 → 19 | 5,196 | 71.71 | 73.05 | 7.78 |
| VoteProof | Check earlier ballots | 257 → 26 | 6,962 | 367.55 | 371.86 | 9.63 |

Temporary compiler counters recorded the maximum depth at name resolution. The time and memory columns use an uninstrumented build on an Apple M4 Max. Each is the median of five separate one-worker processes with a 512 MiB Go memory target. CPU includes user and system time. Elapsed time includes process startup. The previous build stopped before exploration, so there is no baseline for comparing runtime.

In 48 small recursive examples, TLC and gotla agreed on 40 passes with matching state counts and eight rejected inputs. The printed values also matched. Requesting the same key twice can print twice. That build shared compiled instructions and left results uncached. The [later optimization](#recursive-function-memoization) excludes effectful bodies. The [CLI tests](../../cmd/gotla/finite_test.go) cover repeated output, tuple arguments, local aliases, state-dependent domains, invalid keys and runaway recursion.

Separate controls for ordinary functions revealed existing differences. Gotla can evaluate an unused key that divides by zero, try to enumerate `Nat` on direct application or print a different number of times. These differences also occurred on the previous build. A tuple pattern takes one tuple argument. Gotla now rejects two separate arguments in that case, as TLC does.

Two more original configurations now pass the recursive calls over `Nat`. TransitiveClosure stops at the local operator `RR(s,t)` and MCEcho stops at multiple initial predicates. Both remain gaps. PConProof and PaxosCommit previously stopped at unsupported expressions and now reach the six-second timeout. TLC also timed out on both, so they remain outside the conclusive set.

The [isolated benchmark](../../internal/eval/indexed_test.go) sums 32 natural numbers recursively. The median of five samples was 2.389 µs per sum with zero heap allocations per operation after warmup.

```sh
go test -run '^$' -bench '^BenchmarkIndexedFunction$' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

## Ordinary function lookups

The [lookup survey](lookups/summary.md) uses the original 188 configurations. Every row matched the previous report. Agreement remains at 94 of 111 conclusive pairs, including three independently verified matches.

TLC can evaluate `F[2]` for `F[n \in 0..3] == 6 \div n`. The previous checker evaluated `F[0]` while building the table and reported division by zero. The new evaluator checks the requested key and binds it directly. Direct applications can also use `Nat`, `Int` and `STRING` without enumerating them.

### Focused comparisons

We compared 112 small cases with the pinned TLC build, including the previous 48 recursive cases. These development runs are separate from the survey. We compared pass or rejection, distinct states on passes and printed values in order.

| Agreement with TLC | Previous build | Lookup build |
| --- | ---: | ---: |
| Outcome and passing state count | 94/112 | 112/112 |
| Also matched model output | 61/112 | 111/112 |

The new build matched 97 passes and 15 rejected inputs. One output difference remains. Given an unused scalar `G == Print(99,0)` followed by a constant function that prints, TLC also prints `99  0`. Gotla leaves the unrelated scalar unevaluated.

The [CLI tests](../../cmd/gotla/finite_test.go) cover named and anonymous functions, local aliases and functions passed to or returned by operators. They also check invalid keys, model output and a violation trace. Repeated state-dependent calls can print the body twice. TLC tries to evaluate finite constant functions before checking assumptions. For functions that can print in the root module, gotla keeps only a completed table. If a later key fails, the earlier output remains visible and direct applications can still succeed.

### Repeated lookups in small constant tables

Applying every function by key slowed down models that repeatedly read the same small constant tables. It also prevented the optimizer from recognizing fixed lookups inside other expressions. The compiler preserves fixed lookups for simple, pure functions with at most 32 listed keys. The domain must be a literal set or a union of literal sets.

The first demand can build a table. If a key fails, the worker discards the partial table and returns to evaluating the requested keys individually. The [regression cases](../../cmd/gotla/finite_test.go) include an incomplete `CASE`, an invalid key after fallback and a whole table with a division by zero.

### Cost of a single requested key

We used a synthetic model to isolate the cost of building a table once per state. Save this as `Lookup.tla`.

```tla
---- MODULE Lookup ----
EXTENDS Naturals
VARIABLE x
Init == x=0
Next == x'=(x+1)%1024
F[n \in 0..2047] == n+x
OK == F[x]=2*x
====
```

```sh
printf 'INIT Init\nNEXT Next\nINVARIANT OK\n' > Lookup.cfg
GOMEMLIMIT=512MiB gotla check Lookup.tla --config Lookup.cfg --json --workers 1
```

Both builds and TLC passed with 1,024 distinct states. The table shows medians of seven processes per build on an Apple M4 Max. We alternated which build ran first. CPU includes user and system time. Elapsed time includes startup.

| Build | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| Previous (`75b4201`) | 45.75 | 40.10 | 11.77 |
| Lookup (`bb95d6a`) | 3.16 | 4.31 | 5.61 |

The first batch ran during heavy system load. Its median elapsed times were 87.73 ms and 10.40 ms. The table shows the repeat batch, including the first run of each binary. The previous build took 38.67–44.88 ms. The lookup build took 4.09–8.96 ms. The 9.3× speedup applies to this workload.

The [isolated benchmarks](../../internal/eval/indexed_test.go) test a lookup in `0..3` and `0..1000000000`. Median times across five samples were 43.83 ns and 43.88 ns respectively. Both reported zero heap allocations per operation after warmup.

```sh
go test -run '^$' -bench '^BenchmarkFunctionLookup' -count=5 -benchtime=200ms -benchmem ./internal/eval
```

## LAMBDA and operator arguments

The [LAMBDA survey](lambda/summary.md) adds three agreements. All 94 earlier agreements are unchanged. The new cases still need formal review under the survey rules.

- CigaretteSmokers passes with six states. Its `ChooseOne` predicate reads the current state.
- SlidingPuzzles reaches the `KlotskiGoal` invariant violation. Its predicate captures a local value. Checking `board \in SUBSET Piece` directly avoids enumerating the powerset of 20 positions.
- TransitiveClosure passes with zero states. Its `ASSUME` checks a relation by passing a named binary operator to `TC5`.

An independent replay checked both saved TLC traces and both gotla traces for SlidingPuzzles. Each started on the specified board and reached the goal after 116 moves. Every move translated one piece by one square horizontally or vertically. All ten pieces stayed inside the board without overlap. The large block first reached the bottom center in the last state. Gotla left `TypeOK` and deadlock checking pending at the violation.

Three more configurations now pass validation. ReadersWriters stops at `SelectSeq`. Both MultiPaxos-SMR configurations stop at a symmetry expression and still lack a conclusive TLC result.

### Operator argument checks

In 87 separate comparisons, gotla matched TLC on 64 passes, 19 input errors and four violations. Passing state counts and printed values agreed. The violations covered two invariants, one action property and one temporal property. The previous build matched 11 of these cases.

A separate import probe exposed an existing difference. Gotla accepts `SelectSeq` through `TLC` without explicitly importing `Sequences`. The pinned reference rejects that use. At the LAMBDA stage, gotla checked the predicate arity of both `SelectSeq` and `SortSeq` but could not evaluate either one.

### Cost of the three new cases

These are medians of five CLI runs per model on an Apple M4 Max with one checker worker and `GOMEMLIMIT=512MiB`. CPU time includes user and system time. The previous build rejected all three inputs before completing the checks.

| Model | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| CigaretteSmokers | 3.20 | 6.20 | 5.84 |
| SlidingPuzzles | 589.02 | 588.32 | 17.38 |
| TransitiveClosure | 3,876.85 | 1,638.44 | 716.97 |

TransitiveClosure reached over 716 MiB of peak RSS in all five runs. The model checks relations during assumption evaluation, before state exploration. Peak RSS includes memory outside the Go heap.

The compiler benchmark lowers a prepared model with an inline predicate. The median was 1,736 ns per operation across five samples, with 5,216 bytes and 38 heap allocations per operation.

```sh
go test -run '^$' -bench '^BenchmarkLambdaLower$' -count=5 -benchtime=200ms -benchmem ./internal/compile
```

## Temporary storage during quantified checks

The [TransitiveClosure investigation](transitive-closure.md) explains the high memory use above. Reusing temporary storage lowered median peak RSS from 716.47 to 12.88 MiB in paired trials. Elapsed time fell by 40.0% on TransitiveClosure and rose by 9.4% on SlidingPuzzles. The [follow-up survey](scratch-survey.md) preserved all 188 rows.

## Comparison of nested values

The [SlidingPuzzles investigation](sliding-puzzles.md) resolved the slowdown observed after scratch reuse. Median elapsed time fell from 642.95 to 496.04 milliseconds. The original baseline was 595.17 milliseconds. TransitiveClosure took 668.07 ms and peaked at 12.84 MiB. The [new survey](comparison-survey.md) preserved all 188 results.

## Sequence operations and CASE actions

The [sequence operations survey](sequence-operations/summary.md) changes exactly three of the [previous 188 rows](lambda/pairs.csv). We also ran the released v0.2.0 executable against the frozen reference and reproduced the previous rows exactly. Both trials for each new match completed all configured checks with no pending checks. These matches await independent review.

| Configuration | First blocker in v0.2.0 | Distinct states in TLC and gotla | Checks completed by gotla |
| --- | --- | ---: | --- |
| SchedulingAllocator | `\circ` | 1,690 | TypeInvariant, ResourceMutex, AllocatorInvariant, ClientsWillReturn, InfOftenSatisfied, ClientsWillObtain, deadlock |
| AllocatorRefinement | `\circ` | 1,690 | SimpleAllocator, deadlock |
| ReadersWriters/MC | `SelectSeq` | 21,527 | TypeOK, Safety, Liveness, deadlock |

The allocator removes a queue entry by concatenating two slices. Removing the first or last item requires one empty slice.

ReadersWriters filters a queue by request type. Once that worked, its `ReadOrWrite` action exposed another problem. The compiler had treated an entire `CASE` as a Boolean test. It now generates the selected arm's assignments, including `UNCHANGED`, as it does for `IF`. A disabled arm cannot fall through to another arm.

### Sequence controls

In 20 separate comparisons with TLC 2.19, 18 had matching values or evaluation errors. The other two used string inputs. TLC returned `"ab"` for `SubSeq("abc",1,2)` and `<<"a","b","c">>` for `SelectSeq("abc", LAMBDA a: TRUE)`. Gotla reported both as incomplete.

The [CLI tests](../../cmd/gotla/finite_test.go) also cover state capture, nested predicates, counterexamples and action branches. A bare standard operator such as `PrintT` fails as a predicate on a nonempty sequence in TLC 2.19. The lambda form works.

Four additional action controls matched TLC on initial assignments, multiple successors, overlapping conditions and fallback selection. The full acceptance suite passed all 90 trials.

### Sequence performance

Medians of five separate processes per completed combination on an Apple M4 Max, one worker, with `GOMEMLIMIT=512MiB` for gotla. Each run used a fresh copy of the inputs. We rotated the tool order and checked successful completion and distinct-state counts. The three values in each cell are **CPU milliseconds / elapsed milliseconds / peak RSS MiB**. CPU includes user and system time. We excluded incomplete v0.2.0 runs from timing.

| Model | v0.2.0 | gotla cfb9aa7 | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| EWD840 | 6.890 / 8.188 / 6.641 | 6.887 / 7.993 / 6.688 | 5.345 / 7.106 / 4.453 |
| MCPaxosTiny | 153.541 / 154.104 / 11.078 | 152.997 / 154.057 / 10.969 | 162.558 / 164.970 / 7.234 |
| SchedulingAllocator | Incomplete | 64.880 / 65.874 / 10.109 | 31.409 / 33.576 / 5.734 |
| AllocatorRefinement | Incomplete | 100.243 / 101.121 / 11.000 | 46.124 / 48.077 / 5.484 |
| ReadersWriters | Incomplete | 411.030 / 407.209 / 22.344 | 185.675 / 188.300 / 14.656 |

On the three newly supported models, gotla took 1.96–2.16 times Manyan's elapsed time and used 1.52–2.01 times its peak memory. Manyan reports aggregate completion. These observations do not establish independent property coverage or qualify a release.

Compiling the selection fixture took 1,532 ns, 5,376 bytes and 34 allocations. These are medians of five samples with Go 1.27.5. Slicing 64 elements and retaining 48 in order took 995.1 ns with zero heap allocations per operation after warm-up.

```sh
go test -run '^$' -bench '^BenchmarkSequence(Lower|Operations)$' -count=5 -benchtime=200ms -benchmem ./internal/{compile,eval}
```

## Parameterized instances and Cartesian products

The [new survey](instances/summary.md) preserves all 100 previous agreements and adds three. These are headline matches awaiting review. Two configurations evaluate assumptions in a variable-free module. Zero states is the expected result for those checks.

| Configuration | Previous result | Both TLC and gotla |
| --- | --- | --- |
| MisraReachability/MCReachabilityTestAllGraphs | Unsupported `Succ` | Pass, 0 states |
| MisraReachability/MCReachabilityTestRandomGraphs | Unsupported `Succ` | Pass, 0 states, sampled graphs |
| glowingRaccoon/product | Integer operand error | Pass, 305 states |

MisraReachability instantiates a module with a different successor function for each graph. Gotla had lifted the imported assumption into the caller before binding the instance argument. As in TLC 2.19, `INSTANCE` makes definitions available and `EXTENDS` inherits assumptions. Each qualified use now resolves its own actual arguments. The random configuration also needs single-key functions, left-biased override and `RandomElement`.

The all-graphs configuration ranges over 512 directed graphs on three nodes. The random configuration makes five draws on four nodes, and duplicate graphs can collapse in the resulting set. The tools may draw different graphs. The random result establishes agreement on the observed verdict only. Gotla reports the sampling caveat in text and JSON. A stateful check that needs a random draw still returns incomplete.

The glowingRaccoon failure appeared inside a recursive sum. An ungrouped product of three sets produced a nested pair, so the first addition received a tuple. The corrected product yields triples. Explicit grouping still creates nested pairs. Both trials completed `TypeOK`, `thirdCycleProduct`, `stagesSpec` and `primerDepleted` with no pending checks.

Six rows without a conclusive reference changed diagnostics. Four now get past `@@` syntax and stop at missing modules. SpanTreeRandom stops at a fairness effect, and BPConProof now hits the deadline. All 77 reference gaps remain outside the denominator.

### Controls

Gotla and TLC 2.19 agreed in 33 small comparisons. Both tools produced 17 passes, 14 rejected assumptions or evaluation errors, one syntax error and one invariant violation. The [CLI scenarios](../../cmd/gotla/finite_test.go) exercise argument scope, false theorems, tuple shape, function override order and product operand errors. A mismatch or empty candidate cannot mask a division by zero in a later factor.

On copies of each graph model, we printed the graph count and the four theorem results. We then required the fourth result to be false. Both tools reported 512 and 5 graphs respectively in those trials, printed four true values and rejected the false assumption. Changing `thirdCycleProduct` to require a nonzero initial product gave an initial-state violation in both tools. The original survey inputs were unchanged. All 90 acceptance trials passed.

### Performance of the instance and product changes

Medians of five completed CLI runs per cell on an Apple M4 Max with one worker. The values are **CPU milliseconds / elapsed milliseconds / peak RSS MiB**. CPU includes user and system time. We rotated tool order, used fresh input copies, set `GOMEMLIMIT=512MiB` for gotla and checked verdicts and state counts.

The earlier build stopped before checking the three new cases. Manyan reports aggregate completion. Random draws were independent across runs.

| Model | Previous build 13f6f8e | gotla f5fa2bd | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| EWD840 | 7.671 / 8.879 / 6.688 | 8.573 / 9.765 / 6.672 | 6.199 / 8.453 / 4.438 |
| MCPaxosTiny | 152.013 / 153.095 / 11.000 | 154.788 / 155.779 / 11.172 | 161.204 / 163.525 / 7.203 |
| All graphs | Incomplete | 1,401.701 / 1,374.318 / 12.875 | 764.672 / 768.356 / 4.359 |
| Random graphs | Incomplete | 585.092 / 577.922 / 12.734 | 240.049 / 241.965 / 4.438 |
| glowingRaccoon/product | Evaluation error | 15.200 / 16.229 / 7.844 | 8.544 / 10.325 / 4.984 |

The initial EWD840 timing varied by almost a millisecond between builds. A separate 15-run repeat with the same rotation gave these medians. Elapsed time differed by less than 1% between gotla builds on each model.

| Model | Previous build 13f6f8e | gotla f5fa2bd | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| EWD840 | 6.789 / 7.963 / 6.688 | 6.906 / 7.975 / 6.625 | 5.307 / 6.942 / 4.453 |
| MCPaxosTiny | 151.514 / 152.063 / 11.047 | 152.207 / 153.059 / 10.969 | 160.818 / 163.191 / 7.203 |

The three new cases took 1.57–2.39 times Manyan's elapsed time. The graph checks used 2.87–2.95 times its peak RSS. These are additional compatibility workloads outside the four release benchmarks.

Resolving two instance uses took 341.9 ns, 800 bytes and eight allocations. These are medians of five samples with Go 1.27.5. Enumerating the 64 triples from three four-element sets took 340.7 ns with zero heap allocations per operation after warm-up.

```sh
go test -run '^$' -bench '^Benchmark(InstanceArguments|CartesianProduct)$' -benchmem -count=5 -benchtime=200ms ./internal/resolve ./internal/eval
```

## Initial predicates and action arguments

The [survey](initial-actions/summary.md) retained all 103 previous agreements and added two. Both runs of each model matched TLC 2.19 on the original files. The two new agreements still need independent verification.

| Model | Previous result | Both TLC and gotla | Checks completed by gotla |
| --- | --- | --- | --- |
| MCEcho | Multiple initial predicates unsupported | Pass, 75 states | `TypeOK`, `AncestorProperties`, deadlock |
| LockHS | `UNCHANGED` expression unsupported | Pass, 28 states | `TypeOKHS`, `InvHS`, `LockInv`, `Spec`, `PSpec`, deadlock |

Echo starts with `PrintT(R) /\ Spec`. Gotla now evaluates each initial predicate in source order before admitting a state. It printed the graph once in each trial. Echo also calls `Assert` inside an action. A failed assertion stops the run with an evaluation error.

LockHS passes an action through `NoStutter(NoHistoryChange(l0(self)))`. Evaluating the argument as a Boolean lost the assignments it needed to make. Gotla now expands the action where the wrapper uses it, preserving the caller's bindings.

Only one other [pair](initial-actions/pairs.csv) changed diagnostics. The asynchronous Byzantine agreement model reached an unsupported temporal formula after passing the tuple check. TLC timed out in both rounds, so it remains a reference gap.

### Focused checks

All 11 small [CLI scenarios](../../cmd/gotla/finite_test.go) agreed with TLC. Eight passed, two violated an invariant and one stopped on a failed assertion. The controls cover an empty initial set, output order, nested action arguments, computed expressions under `UNCHANGED` and both assertion outcomes. The full acceptance suite passed all 90 trials.

### Performance of Echo and LockHS

The table reports medians of 15 measured launches per tool and model after one warm-up. Values are **CPU milliseconds / elapsed milliseconds / peak RSS MiB**. CPU combines user and system time. Each run used a fresh input copy, one worker and an Apple M4 Max. We rotated tool order and set `GOMEMLIMIT=512MiB` for gotla. We checked each verdict and distinct-state count.

| Model | Previous build eacffc6 | gotla 63c0adb | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| MCEcho | Incomplete | 180.461 / 176.426 / 19.750 | 4.868 / 6.490 / 4.500 |
| LockHS | Incomplete | 5.397 / 6.497 / 8.016 | 6.537 / 8.261 / 5.875 |
| EWD840 | 6.636 / 7.790 / 6.625 | 6.705 / 7.722 / 6.750 | 5.277 / 7.045 / 4.422 |
| MCPaxosTiny | 154.379 / 155.483 / 11.000 | 155.305 / 156.328 / 11.000 | 162.817 / 164.983 / 7.203 |

The two public release workloads changed by less than 1% in elapsed time. Echo and LockHS are additional compatibility cases. Echo took 27.2 times Manyan's elapsed time and 4.4 times its peak RSS. LockHS finished faster than Manyan and used more memory.

### Echo diagnostic runs

The cost concentrates in the recursive transitive closure that `AncestorProperties` uses. Each diagnostic used a separate copy and kept the same 75 states. The elapsed times below are five-run medians after one warm-up.

| Change on the copy | gotla elapsed (ms) |
| --- | ---: |
| Original model | 177.166 |
| Remove the `IsConnected` assumption | 169.327 |
| Omit `AncestorProperties` | 8.839 |
| Omit both | 4.242 |
| Expand the closure for three nodes with both checks enabled | 5.006 |

The last control replaced the recursive `trcl[n]` with four named definitions in `Relation.tla`. Each level used the preceding relation, starting with the original edges at level zero. This rewrite depends on the configured node count. It suggests testing reuse of intermediate relations within one evaluation. The survey and Manyan comparison use the original model.

## Recursive function memoization

On the original MCEcho files, gotla finished 31.9 times faster and used 67% less peak memory. The new build finished 13.8% sooner than Manyan and used 42.9% more peak memory. All three checked 75 distinct states.

### Why Echo improved

Echo builds a transitive closure to check connectivity and ancestry. To compute one level, the recursive function repeatedly asks for the entire relation at the preceding level. Counting evaluations of the function body on a separate instrumented build exposed the repetition.

| Outer application | Previous body evaluations | With reuse |
| --- | ---: | ---: |
| Connectivity | 1,387 | 4 |
| Ancestry, first completed state | 40,495 | 4 |
| Ancestry, second completed state | 32,706 | 4 |
| Ancestry, third completed state | 33,667 | 4 |
| Total | 108,255 | 16 |

The CPU profile attributed 65% of samples to the indexed evaluator including its callees. In a separate Go benchmark, we compiled Echo once and measured planning and exploration per run. Heap allocation fell from 34,454,729 to 802,346 bytes per run. Allocation counts fell from 194,673 to 637. The CLI timings below include building the program from source files on each launch.

The [optimizer](../../internal/optimize/plan.go) selects single-key functions over `Nat` or `Int` with at least two self-references and no observable effects. A [worker](../../internal/eval/indexed.go) can reuse a successful result within one outer application. The cache holds 32 entries and compares the full key. A deeper call must evaluate the body again to preserve the recursion limit. Each worker clears the cache on return or failure and evicts borrowed values before recycling their storage.

### CLI measurements

Each cell gives median **CPU milliseconds / elapsed milliseconds / peak RSS MiB**. CPU combines user and system time. We measured 15 launches per tool and model after one warm-up on an Apple M4 Max. We rotated the tools, used one worker and copied the inputs to a fresh directory for each process. Both Go builds used Go 1.27.5 and `GOMEMLIMIT=512MiB`.

| Model | Previous build 63c0adb | gotla 56609ee | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| MCEcho | 180.312 / 176.696 / 19.766 | 4.300 / 5.544 / 6.453 | 4.762 / 6.432 / 4.516 |
| LockHS | 5.535 / 6.617 / 8.047 | 5.528 / 6.987 / 8.062 | 6.669 / 8.719 / 5.859 |
| EWD840 | 6.883 / 7.987 / 6.766 | 6.844 / 8.043 / 6.688 | 5.295 / 7.132 / 4.438 |
| MCPaxosTiny | 155.333 / 157.384 / 11.031 | 156.034 / 156.939 / 11.000 | 162.753 / 166.478 / 7.281 |
| Prisoners | 4.919 / 5.963 / 6.109 | 5.012 / 6.234 / 6.125 | 4.104 / 5.972 / 4.141 |
| MCWriteThroughCache | 76.951 / 78.791 / 7.828 | 77.534 / 78.976 / 7.844 | 47.729 / 49.721 / 4.156 |
| VoteProof | 380.466 / 382.291 / 9.859 | 380.872 / 383.134 / 9.797 | 880.067 / 884.908 / 15.391 |

The longer workloads changed by less than 1% in elapsed time between gotla builds. We repeated the shorter controls with 45 measured launches each. The initial differences on LockHS and Prisoners shrank to less than 1%.

| Model, repeat | Previous build 63c0adb | gotla 56609ee | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| LockHS | 5.465 / 6.840 / 8.031 | 5.514 / 6.841 / 8.047 | 6.675 / 8.579 / 5.875 |
| EWD840 | 6.796 / 8.144 / 6.688 | 6.842 / 8.244 / 6.750 | 5.379 / 7.274 / 4.422 |
| Prisoners | 4.615 / 5.917 / 6.141 | 4.619 / 5.966 / 6.141 | 3.953 / 5.861 / 4.109 |

Echo benefits from repeated lookups during the same computation. Prisoners uses set keys. MCWriteThroughCache uses a finite domain, and VoteProof has one self-reference per recursive frame. These models retain the earlier evaluation strategy. MCWriteThroughCache remains slower than Manyan.

### Correctness controls

The [new survey](recursive-memo/summary.md) produced a [per-model CSV](recursive-memo/pairs.csv) identical to the [previous CSV](initial-actions/pairs.csv). Agreement remains 105/111, including three independently verified matches. All 90 acceptance trials passed. Race tests passed for the evaluator and optimizer.

The previous and optimized builds returned identical JSON and exit codes on nine focused cases. TLC agreed on six passes and two evaluation errors. Both gotla builds stopped at the existing limit of 256 recursive frames on the ninth case. TLC completed that case. The [CLI cases](../../cmd/gotla/finite_test.go) cover changes in state, captured arguments, mapping results, key collisions, nested calls, output order, invalid keys and division by zero.

On a separate copy, we negated the ancestor property once every node had finished. TLC and both gotla builds reported the violation with a 16-state trace. Both gotla traces were identical.

The [isolated benchmark](../../internal/eval/indexed_test.go) evaluates two calls to the same preceding key at each of ten levels. The median fell from 109,780 ns to 1,048 ns across five samples. Both paths made zero heap allocations after warm-up.

```sh
go test ./internal/eval -run '^$' -bench '^(BenchmarkRecursiveMemo|BenchmarkIndexedFunction)$' -count=5 -benchmem -benchtime=200ms
```

## Six additional agreements

On 2026-12-17, the [new survey](conclusive/summary.md) retained all 105 earlier agreements and added six across six roots. Both trials used the original modules and configurations. Of 111 conclusive pairs, 99 agree on a pass and distinct-state count, ten on an invariant violation, one on an action violation and one on a liveness violation. The [per-model results](conclusive/pairs.csv) keep all six additions in the group awaiting independent review.

| Configuration | What changed | Both trials with each tool |
| --- | --- | ---: |
| MCBinarySearch | Filter finite sequence spaces before retaining mappings | Pass, 27,953 states |
| MCNanoSmall | Resolve Bags imports, apply an action override and use the configured `VIEW` | Pass, 3,003 states |
| SpanTreeTest4Nodes | Resolve the Randomization import | Pass, 3,984 states |
| MCLiveWriteThroughCache | Keep quantified weak and strong fairness and check the explicit recurrence alternatives | Pass, 5,196 states |
| MCRealTimeHourClock | Generate bracketed actions and check stabilization after a trigger | `ErrorTemporal` violation |
| AllocatorImplementation | Check every weak fairness clause for every message | Pass, 17,701 states |

BinarySearch considers 488,280 sequences over five values at lengths 1 through 8. The evaluator can discard rejected mappings during the scan and reuse the closed set of sorted sequences. The Nano and spanning tree configurations import standard modules without evaluating their bag or sampling operations. Tests that request those operations still report incomplete.

### Reviewing the clock failure

TLC reports an unnamed temporal failure. The [original configuration](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/SpecifyingSystems/RealTime/MCRealTimeHourClock.cfg) selects `ErrorTemporal` alone. Fairness and the other properties are commented out. The [reporter](../../cmd/reference/survey_report_test.go) maps this failure only for the reviewed hashes of the configuration, root and HourClock dependency. Replaying the previous candidate receipt with that mapping preserved all six previous gaps.

Both tools returned the same three states and a stuttering loop in both trials. We replayed all four traces against the clock rules.

| Step | `now` | `hr` | `t` | Check |
| --- | ---: | ---: | ---: | --- |
| Initial | 1 | 2 | 0 | The hour and time are in range and the timer starts at zero. |
| Advance time | 4 | 2 | 3 | Time advances by three with the hour unchanged. The timer reaches its allowed maximum. |
| Tick | 4 | 3 | 0 | The timer meets the minimum of one. The hour advances and the timer resets. |
| Repeat the last state | 4 | 3 | 0 | Both bracketed actions can stutter. The timer remains zero. |

The property `[]((now # 4) => <>[](now # 4))` is triggered in the initial state. The loop keeps `now` equal to four forever. This explains the failure. The survey still requires a separate binding and witness review for verified credit.

### Additional checks

Seven small comparisons with pinned TLC covered two temporal violations and five passes. They tested a quantified recurrence disjunction, a trigger in the prefix, delayed stabilization, mixed fairness, a projected counter, two bracketed actions and a filtered sequence space. The [temporal tests](../../cmd/gotla/temporal_test.go) and [finite tests](../../cmd/gotla/finite_test.go) include negative controls. All 90 native acceptance trials passed.

Five rows changed outside the denominator. Gotla passed MCFlashWithMutexLive with 8,096 states and MCNanoMedium with 530,587. MCNanoLarge timed out and SpanTreeTest5Nodes reached the powerset limit. TLC timed out on all four. Both tools lack `BagsExt` for EWD998PCal. These five pairs remain among the 77 inconclusive reference pairs.

## Response properties, local instances and sequence membership

The [frozen survey](response/summary.md) at `475eeea` retained all 111 agreements. Every conclusive [row](response/pairs.csv) matches the previous run. The six-second limit matters. During a concurrent run with other checks, SimpleRegular timed out once and passed once with 277,726 states. Running the full survey separately under the same deadline produced both matching passes.

The [separate retries](response/retries/summary.md) added six matching passes and a `SafetyInvariant` violation. Pinned TLC replayed the 12-state safety trace. These seven configurations need additional sources or a longer reference deadline. Keep them separate from the frozen comparison.

The candidate passed all 90 native acceptance trials. The same source tree also completed 88 front-end trials without gaps.

## Infix operators and counterexample aliases

The [frozen survey](operators/summary.md) at `adb2d5d` retained all 111 agreements. On the [separate retries](operators/retries/summary.md), nine more configurations matched in both rounds. TLC replayed all 133 concrete transitions across the three new violations. MCKVsnap passed with different state counts. A diagnostic TLC run without symmetry reproduced all 189,664 states in gotla's full temporal graph.

## Runtime queries and conditional symmetry

The [frozen repeat](runtime/summary.md) at `a1e0f43` retained 111 agreements after two single-round timeouts in the [first run](runtime/first-summary.md). On the [separate retry profiles](runtime/retries/summary.md), MCDieHardest reproduced the `NotSolved` violation and MultiPaxos_MC_small passed with 343,796 states. TLC replayed the 12-state DieHardest witness.

## Evidence and reproduction

Follow the [development procedure](../../docs/development.md#survey-tlc-compatibility). The nineteen reports in the table use the same pinned Examples inputs, six library files and reference receipt. We ran two trials per stage with a six-second deadline per process, one checker worker, up to five concurrent processes and separate working directories.

Java uses a 512 MiB maximum heap. Go uses a 512 MiB soft memory target. This measures compatibility under a fixed budget. It is unsuitable for a speed comparison.

The baseline binary came from `1a759c2`. The proof, fairness, set union and finite set builds came from `4fc6183`, `fda3f86`, `8b483df` and `2aad55b` respectively. The sequence build came from `bb4ea79`, the temporal build from `4fe031e` and the syntax and configuration build from `76d52ca`. The symmetry build came from `fd183fd` and the integer domain build from `27b63e6`. The enabled action build came from `70fce9e` and the stability build from `a2bf52c`. The recursive function build came from `75b4201` and the ordinary lookup build from `bb95d6a`.

The LAMBDA build came from `5a85f36`. The sequence operations build came from `cfb9aa7`. The instance and product build came from `f5fa2bd`. The initial predicate and action argument build came from `63c0adb`. The six additional agreements use candidate `da0dd66` and reporter `5213221`.

The earlier pilot below uses different budgets and dependencies. Keep its retries separate from the main survey.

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

## Action composition and eventual restrictions

The [frozen comparison](composition/summary.md) at `59b5782` retained all 111 agreements. The [separate retries](composition/retries/summary.md) added MCCRDT and MCReplicatedLog. Both completed their safety and convergence checks in two rounds with the same state counts as TLC. Seven extra ReplicatedLog variants exposed one limitation outside the survey. Fairness over a composed action still returns incomplete.

## Symmetry and temporal progress

Gotla `01f6e7f` retained [all 111 agreements](temporal-symmetry/summary.md). The [MCKVsnap investigation](temporal-symmetry/README.md) closed the state count discrepancy and reduced median elapsed time from 12.79 s to 2.46 s. The [31 conclusive retries](temporal-symmetry/retries.csv) now have 30 default matches. MCDistributedReplicatedLog needs [explicit projection](temporal-view.md) to reproduce its liveness failure.
