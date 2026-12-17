# Seven additional matches on the retry profiles

On 2026-12-17, gotla `475eeea` retained all nine earlier matches and added six passes and one safety violation. **16 of the 31 repeatable reference results now agree.** The other 15 stop before a verdict. The [frozen survey](../summary.md) still has 111 matches, including three independently verified.

| Original reason | Pairs | Matches before | Matches now | Gotla blocked | Missing verdict |
| --- | ---: | ---: | ---: | ---: | ---: |
| Deadline | 48 | 8 | 11 | 3 | 34 |
| Missing sources | 24 | 1 | 5 | 9 | 10 |
| Configuration parsing | 4 | 0 | 0 | 3 | 1 |
| Executable dependency | 1 | 0 | 0 | 0 | 1 |
| **Total** | **77** | **9** | **16** | **15** | **46** |

All seven gains used the original model and configuration and TLC 2.19. That brings the pinned subset to 16 matches in 24 repeatable results. The seven cases requiring an alternate TLC release remain blocked. The [per-attempt results](pairs.csv) retain all 116 attempts and the excluded row from the [investigation](../../reference-gaps/summary.md). Select `selected=yes` to count each configuration once. All 16 matches remain outside the frozen score and await formal review.

| Configuration | Change | Both rounds |
| --- | --- | ---: |
| bcastByz | Compile `[](P => <>Q)` as leads-to | Pass, 14,424 states |
| bcastByzNoBcast | Same response obligation without broadcast | Pass, 45 states |
| MCYoYoNoPruning | Reuse declarations shared by local instances | Pass, 60 states |
| MCYoYoPruning | Same imports with pruning enabled | Pass, 102 states |
| MCParReach | Resolve `WF_R!vars(R!Next)` in the instance | Pass, 393 states |
| MCLamportMutex | Check FIFO queues in nested function spaces | Pass, 724,274 states |
| MCCheckpointCoordinationFailure | Check log fields and call the original operator through a local instance | `SafetyInvariant` violation |

## Checking the safety trace

The configuration replaces `ShouldReplaceLease`. Its replacement uses `LET CC == INSTANCE CheckpointCoordination` to invoke the original definition and also allows lease replacement when the leader holds the lease. On the last transition, `CanTakeCheckpoint` changes from true only for `n2` to true for both `n2` and `n3`. That breaks mutual exclusion.

Both runs emitted the same 12-state trace. To check [TLA-014](../../../../docs/product.md#tla-014-safety-traces), a scratch module extended `MCCheckpointCoordination` and bound the three model values to their original names. It encoded each reported state as a tuple in `AllVars` order. With symmetry reduction removed for concrete replay, it retained the configuration's constants, replacements, state constraint and invariants and restricted the original predicates to the supplied path.

```tla
ReplayInit == Init /\ AllVars = TraceRows[1]
ReplayNext == /\ Next
              /\ \E i \in 1..(Len(TraceRows)-1):
                     /\ AllVars = TraceRows[i]
                     /\ AllVars' = TraceRows[i+1]
```

Pinned TLC admitted the initial state and all 11 transitions, then reported `SafetyInvariant` at state 12. This checks the concrete safety witness. The main survey still requires a reviewed binding and a replay registered in the harness for verified credit.

## Reproduction

Use the [original retry profiles, module digests and reference receipts](../../reference-gaps/summary.md#reproduction-details) with the same pair selection, deadlines and library precedence. The [frozen build receipt](../summary.md) identifies the executable and review digests. The table records the new candidate receipts. Runs overlapped, so elapsed times are unsuitable for speed comparisons.

| Profile | Candidate receipt |
| --- | --- |
| extended | `candidate-488360434:ee40e50517bec5f1150b734011990d21317f33c7347b0cbd2a49567b7a984f41` |
| sources | `candidate-2470778413:19dad16fd3ed5133c35acbc13f9cb95951586988ff18b58d4e701b4b3d6f5dfd` |
| imports | `candidate-1539314184:895466495bf6529682fa9d863871a652f21f1c778855520fd9dac63a1d2435be` |
| longer | `candidate-2312254428:7f87b4db2000efc3b79ca734b9cb9f0137fad64b28aee4ed119c48c34fb587bd` |
| boundary | `candidate-1135148349:48a8ed0abdb9ec29ce4188875a83b4d68715d0394566dc13b11cb68737368079` |
| alternate | `candidate-589396704:6c1b7718fc56e45f1e4c92c2180f687ae13c131df6df3955d54174109cbde361` |
| composition | `candidate-1311249250:e609ba72c17e1712b3624d1856aac36e1ba7368272f62f1afd5ef1aefda4e98b` |
| elevator | `candidate-863279352:1d2bf20f9d7862ffd965a3b3fa2c70dfac8ac2a3de812aad01102aaf94108bee` |
