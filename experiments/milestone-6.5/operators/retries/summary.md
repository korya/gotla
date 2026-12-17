# Infix operators and counterexample aliases

The [frozen survey](../summary.md) retained all **111 agreements** on gotla `adb2d5d`. All 11 changes to [frozen rows](../pairs.csv) occurred among pairs without a conclusive reference. Three matches have independent verification and 108 await review.

## Separate retries

The [previous build](../../response/retries/summary.md) matched 16 of the 31 repeatable TLC results. In this build, **25 match**, one has a different state count and five still stop before a verdict. Another 46 pairs lack repeatable reference evidence. The [per-attempt results](pairs.csv) include 116 attempts and one excluded pair. Filter on `selected=yes` to count each of the 77 configurations once. These retries use different libraries, deadlines or TLC versions and stay outside the frozen comparison.

| Configuration | Change exercised | Both rounds |
| --- | --- | ---: |
| MCBakery | Declare and resolve `\prec` | Pass, 655,200 states |
| MCQuicksort | Cite `**` in a proof and test membership in a filtered powerset | Pass, 4,548 states |
| SDP Attack New Solution | Use infix operators defined in Bitwise | Pass, 2,881 states |
| SDP Attack | Same operators on the vulnerable model | `DataAccessSafeLaw` violation |
| EWD998ChanID | Resolve `\prec` and `++` and check the computed view for collisions | Pass, 14 states |
| DiningPhilosophers_anim | Bind the display expression without invoking animation code | Pass, 58 states |
| TokenRing | Check an existing configuration with `ALIAS` | Pass, 46,656 states |
| SlidingPuzzles_anim | Preserve the safety trace when SVG rendering fails | `KlotskiGoal` violation |
| Hanoi_anim | Resolve `&` in the TLA+ definitions and preserve the safety trace | `NotSolved` violation |

Five additions used pinned TLC 2.19 and four used the v1.8.0 release. The remaining operator case, MCKVsnap, passes on both checkers with different state counts.

## State count discrepancy

MCKVsnap passes `\intersect` as an operator argument. Its nested folds instantiate the same recursive local definition with different arguments. Each expansion now has a separate recursion frame.

The unchanged configuration combines `SYMMETRY TxIdSymmetric` with the temporal property `Termination`. TLC reports 32,293 states. Gotla keeps the full temporal graph and reports 189,664. Both check `TypeOK`, `SnapshotIsolation` and `Termination`. In a diagnostic copy, removing only the symmetry directive made pinned TLC pass with **189,664** distinct states out of 365,596 generated. The comparison retains the original configuration and records a discrepancy. The diagnostic run supplies no additional agreement.

## Replaying the three violations

Each concrete trace was identical across the two rounds. A scratch module extended each original module. It defined `ReplayVars` as a tuple of all variables in sorted name order and `ReplayRows` as the corresponding tuples from `trace.states`. The replay used the original constants and replacements, the original initialization and next-state predicates, and the named failing invariant.

```tla
ReplayInit == Init /\ ReplayVars = ReplayRows[1]
ReplayNext == /\ Next
              /\ \E i \in 1..(Len(ReplayRows)-1):
                   /\ ReplayVars = ReplayRows[i]
                   /\ ReplayVars' = ReplayRows[i+1]
```

| Model | TLC | Transitions replayed | Final failure |
| --- | --- | ---: | --- |
| SDP Attack | 2.19 | 10 | `DataAccessSafeLaw` at state 11 |
| SlidingPuzzles_anim | v1.8.0 | 116 | `KlotskiGoal` at state 117 |
| Hanoi_anim | v1.8.0 | 7 | `NotSolved` at state 8 |

For both animations, TLC and gotla report `_ALIASEvalError`. The error messages differ. Gotla cannot run the external serializers, and no SVG output was generated. The replay omitted presentation and temporal checks. It tests the concrete safety path under [TLA-014](../../../../docs/product.md#tla-014-safety-traces). It does not promote a row to independently verified status.

A separate three-state model projected `[now |-> x, later |-> x']`. Both tools displayed `0 → 1` and `1 → 2`. The finite witness ended with `2 → 2`. The fair temporal counterexample closed with `2 → 0`.

## Remaining blockers

| Configuration | Why checking stops |
| --- | --- |
| MCDieHardest | Reads runtime information through `TLCGet("config")`. |
| MultiPaxos_MC_small | Selects the symmetry group conditionally. |
| MCCRDT and MCReplicatedLog | Require additional temporal assumptions and action composition. |
| MCDistributedReplicatedLog | Its computed view merges distinct states. The checker stops before admitting a potentially spurious temporal cycle. |

## Reproduction

The candidate passed 90 native acceptance trials and 88 front-end trials. The package checks included tests and one iteration of each registered benchmark.

Use the [original retry profiles, reference receipts and module digests](../../reference-gaps/summary.md#reproduction-details) and the [candidate build](../summary.md). Each profile compares two rounds using one worker per checker. These runs measure compatibility. Concurrent activity makes them unsuitable for comparing performance.

| Profile | Candidate receipt |
| --- | --- |
| extended | `candidate-1617548747:8751ae1381e8fa5eaab291ca5e9b189f227e007015155618bdfdc40bc0e5514a` |
| sources | `candidate-3488031588:2b5bc6c7751fa7800e2d12ff1344bf234b62d67a1e84a309cb7099bdddaf4302` |
| imports | `candidate-2297115468:d7ada94e7440491093cb660c2fb6f0656878181731b4e687ee3fffd178a15dd1` |
| longer | `candidate-866433892:4658e650a7811dfc5758373c98feb1611cae3a4973ac9b18d8e57d228a479c7b` |
| boundary | `candidate-3874751086:ed885ba3c719e535f1732959b3cfb34f17010d980fbfcd8ed417354aa6ad8e65` |
| alternate | `candidate-4141256177:d18e6b40594ac79b9d96b503a89ba3cd74dd6dc1d1d79acaf5e3371296870404` |
| composition | `candidate-824352038:0d2de909f37c973615e947b6e57c1127c4e6a18bcb10f22616c41b0c9ca619e4` |
| elevator | `candidate-135142537:824cd7f8860d949328eabfff72fa364ba7f6ffb5dda5c9b98e9a77fe2257edd0` |

The [first extended run](extended-first.csv) (`candidate-3861926577:b8c444e73d72f61d52a894090b81faaa5b346df64bc5424655c322b15f0922ad`) overlapped other work on a saturated Mac. GameOfLife and MCKVsnap timed out in round one and passed in round two. We repeated all 52 pairs in that profile with the same 30-second deadline. The table uses the complete repeat for that profile.
