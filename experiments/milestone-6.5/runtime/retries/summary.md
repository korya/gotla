# Runtime queries and conditional symmetry

The [previous build](../../operators/retries/summary.md) matched 25 of 31 repeatable reference results in the separate retry profiles. Gotla `a1e0f43` matched **27 of 31**. Both new agreements used the original module and configuration without edits. Both still await formal review.

| Configuration | Profile | Reference | Gotla, both rounds |
| --- | --- | --- | --- |
| MCDieHardest | alternate | TLC v1.8.0 | `NotSolved` violation at state 12 |
| MultiPaxos_MC_small | boundary | TLC 2.19 | Pass, 343,796 distinct states |

[All retry attempts](pairs.csv) retain the original selection. Filter on `selected=yes` to count the 77 pairs once. The selected results include 27 agreements, one state count discrepancy, three incomplete checks and 46 pairs without repeatable reference results. The [frozen comparison](../summary.md) uses different deadlines and dependencies. These retries stay outside its score.

## DieHardest

The model assumes a single breadth-first worker. It checks `TLCGet("config").mode` and `TLCGet("config").worker`, then initializes registers 2 and 3 to 999 with `TLCSet`. The configured `Spec` uses `NextInterleaved`. Another action in the module reads `TLCGet("level")` and writes registers during search. That action is outside this behavior and remains unsupported.

TLC 2.19 reported an undefined configuration query. The alternate reference supplied both fields and found a solution. A separate TLC v1.8.0 probe confirmed that `.deadlock` reflects the configured deadlock setting. The [supported subset](../../../../docs/development.md#compatibility-limits) deliberately leaves TLC-specific fields such as the Java installation path unavailable.

### Concrete replay

The two gotla runs emitted identical JSON. A scratch module extended `MCDieHardest` and defined `ReplayRows` from `trace.states`, in the original variable order `<<c1, c2, s1, s2>>`. The replay kept the constants, assumptions and `NotSolved` invariant. It constrained initialization and each step to the reported path.

```tla
ReplayInit == Init /\ vars = ReplayRows[1]
ReplayNext == /\ NextInterleaved
              /\ \E i \in 1..(Len(ReplayRows)-1):
                   /\ vars = ReplayRows[i]
                   /\ vars' = ReplayRows[i+1]
```

TLC v1.8.0 admitted the initial state and all 11 transitions, then reported `NotSolved` at state 12. Both configurations reached four gallons. The two-jug configuration took six moves and the three-jug configuration took five. This supplies [TLA-014](../../../../docs/product.md#tla-014-safety-traces) replay evidence. The survey still requires a separate review of the configured checks.

## MultiPaxos

The helper selects `Permutations(S)` only when `Cardinality(S) > 1`. The original configuration uses three replicas and one member in each of the read and write sets. Only the replica group contributes permutations. The compiler binds each call separately, and the evaluator checks the selected groups for overlap and size before exploration. Both runs completed `TypeOK`, `Linearizability` and deadlock checking. The 90-second reference profile produced two passes with the same distinct-state count.

## Remaining differences

- `MCCRDT` and `MCReplicatedLog` require temporal assumptions of the form `<>[][A]_v` and action composition with `\cdot`. The latter model also quantifies the assumption.
- `MCDistributedReplicatedLog` has a computed view that merges distinct states. Gotla stops before recording a potentially spurious temporal edge.
- `MCKVsnap` still passes on both tools with [different state counts](../../operators/retries/summary.md#state-count-discrepancy) because gotla keeps the full temporal graph.

## Reproduction

Use the [original retry inputs, reference receipts and library digests](../../reference-gaps/summary.md#reproduction-details) and the [candidate build](../summary.md). The profile table records the two-round runs. These checks measure compatibility and have no performance acceptance role.

| Profile | Candidate receipt |
| --- | --- |
| extended | `candidate-2623830469:11348271d9a2394f33c1d6c65dc6d353c7613923365dde3456e5df5c2b922cae` |
| sources | `candidate-2960020438:570b8ac6e0b338e5438526871dd248825979e5fd22f3c5e18df77c4b30ea6c59` |
| imports | `candidate-493308810:ed289c4a63eb88d579c5f2487673e7b86cc23a0be3847a570e3ec4d1fbc7f35c` |
| longer | `candidate-4034391894:94593c7002eb4fccbc9ba65c8775af3bf7f93466eea004d322956fba07f6ab9e` |
| boundary | `candidate-1085136457:e858cab7b211a826a87e624ff9e19619d3a50ea301f8dc053280efba0c2f5e47` |
| alternate | `candidate-2831932274:277a8b5a26de2c99177614a60d5d1787f40d55b4a7300fc2f9ff52ca989d45f9` |
| composition | `candidate-3184830642:d91848edab81d5f895f3a4269e84b5841772d593efeb627d61ae9f86002e7d91` |
| elevator | `candidate-634768566:539e14979025e99fe6c7e8894922755e5d08f9105b9cd681df63e5fc7bc3c356` |

The [first frozen run](../first-summary.md) had one timeout each on SimpleRegular and AllocatorImplementation. The other round passed with 277,726 and 17,701 states respectively. We repeated the full 188-pair profile with the same executable and reference receipt, preserving the six-second limit and both rounds. All 111 conclusive cases agreed on the repeat, including the three independently verified cases.

The candidate passed all 90 native acceptance trials and all 88 front-end trials. The package checks included the independent compiler and register benchmarks.
