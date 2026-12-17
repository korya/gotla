# Action composition and eventual restrictions

The [previous candidate](../../runtime/retries/summary.md) matched 27 of 31 repeatable TLC results. Gotla `59b5782` matched **29 of 31** across the same retry profiles. Both additional matches need independent review. The [frozen survey](../summary.md) retained all 111 agreements. Its [188 per-model results](../pairs.csv) were unchanged.

| Original configuration | Behavior | TLC v1.8.0, both rounds | Gotla, both rounds |
| --- | --- | --- | --- |
| MCCRDT | `FairSpec` | Pass, 25,000 states | Pass, 25,000 states |
| MCReplicatedLog | `WriteFairSpec` | Pass, 1,363 states | Pass, 1,363 states |

Each original configuration replaces `Next` with `ReductionNext` and checks `TypeOK`, `Safety`, `Convergence` and deadlock. In the composed branches, one action updates the data and a second action removes a common offset or log prefix. Only the final state reaches the model constraint and search.

The models also require eventual restrictions. MCCRDT allows gossip and stuttering in the repeating suffix. MCReplicatedLog imposes one restriction for each node and transaction. A finite prefix can include other steps. The [architecture guide](../../../../docs/architecture.md) describes how gotla enforces these assumptions.

## Additional ReplicatedLog checks

In scratch copies of `MCReplicatedLog.cfg`, we replaced only `WriteFairSpec` with each alternative listed in that file. These one-off diagnostic runs stay outside the survey totals.

| Behavior | TLC | Gotla | Replay of gotla's trace by TLC |
| --- | --- | --- | --- |
| `Spec` | Convergence violation | Same | 16 states, back to 5 |
| `InsufficientlyFairSpecA` | Convergence violation | Incomplete | No trace |
| `InsufficientlyFairSpecB` | Convergence violation | Same | 10 states, back to 2 |
| `InsufficientlyFairSpecC` | Convergence violation | Same | 10 states, back to 2 |
| `ExecFairSpec` | Pass | Pass, 1,363 states | |
| `EffectivelyFalseSpecA` | Pass | Pass, 1,363 states | |
| `EffectivelyFalseSpecB` | Pass | Pass, 1,363 states | |

`InsufficientlyFairSpecA` applies `WF_vars(Next)` to the replacement action itself. That check needs enabledness and occurrence tests for composition. Gotla currently supports composition only while generating successors. The two `EffectivelyFalse` behaviors illustrate why a pass alone supplies limited evidence. Inconsistent assumptions can eliminate every fair behavior.

### Replay procedure

A scratch module extended `MCReplicatedLog` and bound `Rows` to the reported `<<log, executed>>` tuples. `Loop` was the one-based loop entry from the JSON trace. We used a position variable because the same concrete state can occur more than once.

```tla
Advance == pos' = IF pos = Len(Rows) THEN Loop ELSE pos+1
ReplayInit == Init /\ pos=1 /\ vars=Rows[1]
ReplayNext == Advance /\ ReductionNext
Follow == vars'=Rows[pos']
ReplaySpec == /\ ReplayInit
              /\ [][ReplayNext]_<<vars,pos>>
              /\ WF_pos(Advance)
```

We conjoined each variant's original fairness assumptions with `ReplaySpec`, kept the model constraint and added `ACTION_CONSTRAINT Follow`. Advancing the position forces the replay to traverse the loop. Putting the row check directly after the composition in `ReplayNext` initially led to a deadlock at position 10 in `Spec`. Applying it to the completed transition admitted all expected steps.

TLC reported the same violation in each replay. All 36 state positions and the three closing edges matched the JSON traces. This checks the specific witnesses under [TLA-015](../../../../docs/product.md#tla-015-liveness-traces).

## Remaining differences

In [all retry attempts](pairs.csv), filter on `selected=yes` to count each of the 77 original reference gaps once. Of those, 46 still lack a repeatable TLC outcome. The two outstanding differences among the other 31 are unchanged.

- `MCDistributedReplicatedLog` projects distinct states onto the same `VIEW`. Gotla stops to avoid reporting a cycle that might have no concrete replay.
- `MCKVsnap` passes on both tools. Gotla retains 189,664 states in the full temporal graph. TLC reports [32,293 with symmetry](../../operators/retries/summary.md#state-count-discrepancy).

## Reproduction

Use the [original profiles, libraries and reference receipts](../../reference-gaps/summary.md#reproduction-details) and the [candidate binary digest](../summary.md). The composition profile used TLC v1.8.0 with `-Dtlc2.tool.impl.Tool.cdot=true` and the additional module sources. Gotla answers the corresponding `TLCGet` query automatically. The two-round runs measure compatibility. Timings from concurrent profiles are unsuitable for performance comparisons.

| Profile | Candidate receipt |
| --- | --- |
| extended | `candidate-3692517883:15a2859a4ffeefb85f181deda5a57fe6bc43e0f5a4ebdeeb99c3163878d6cbed` |
| sources | `candidate-2819357946:a299ff5b8e90c7ba395b41715b71dee18cabeae4fb2e608d1e32b5e79df17dfc` |
| imports | `candidate-2890309378:d661bb012e21f1b500f1153ea85769e6f75fad6ea7e1a887291f4c990a16c604` |
| longer | `candidate-581218069:1ce0c01a9f4ba09b3fb65389978ad9dacee67345ac2423e7428b56f910dacbc7` |
| boundary | `candidate-2336233241:7c94248e0c0a46bcf09626bfdaaff4247cb8d289e923265cb5b716c143954f54` |
| alternate | `candidate-4061393067:ef99af07ab575892b3bcdfcd47aedae1d1f9fd279c296b7a47f885f2e5c864c4` |
| composition | `candidate-3717932663:14e062dfda62bceb9216f44d07b06d0de581233320f584880849e4ab65547d47` |
| elevator | `candidate-3888536750:645b7baf695d2c2f6ebaf15e03be5f79a01352381703ed50c3acf3fdd9737b89` |

All 90 native acceptance trials and all 88 front-end trials passed. The package checks include a two-step counter benchmark, interruption and reuse tests, and checks for forbidden closing edges.
