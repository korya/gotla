# Rechecking 33 configurations on master at `02bab86`

**Three more configurations have repeatable TLC comparisons.** CoffeeCan1000Beans, MCLeastCircularSubstringMedium and `bosco` passed twice in both checkers with matching counts. All three tools passed DijkstraMutex, but [TLC's state count varied](dijkstra.md).

| Evidence across the 188 configurations | Before this recheck | After this recheck |
| --- | ---: | ---: |
| [Original survey](../extended/summary.md), matching verdicts | 111/111 | 111/111 |
| Independently verified in that survey | 110/111 | 110/111 |
| Separate retries, matching verdicts by default | 43/44 | 46/47 |
| Separate retries with [`--temporal-view`](../temporal-view.md) on MCDistributedReplicatedLog | 44/44 | 47/47 |
| Still without a repeatable comparison | 33 | 30 |

The totals combine several revisions. The [first recheck](README.md) counted DijkstraMutex. The new run excludes it and adds `bosco`, leaving the same totals.

We reran only the [33 open pairs](../reassessment/README.md) on December 18, 2026. These retries use different deadlines and library profiles from the frozen survey. For MCDistributedReplicatedLog, the opt-in verdict applies only to its projected graph.

## Repeatable comparisons

The [pair ledger](refresh-pairs.csv) tracks every configuration across gotla, TLC and Manyan. The [trial ledger](refresh-trials.csv) covers 131 model checks including retries. We require two complete passes each from gotla and TLC, with consistent distinct counts across all completed runs. Manyan supplies a separate comparison. We kept every conflicting result.

| Configuration | Gotla and TLC distinct states | Checks in gotla | Manyan |
| --- | ---: | --- | --- |
| CoffeeCan1000Beans | 501,500 | TypeInvariant, EventuallyTerminates, MonotonicDecrease, LoopInvariant, TerminationHypothesis, deadlock | Set size limit |
| MCLeastCircularSubstringMedium | 1,007,232 | TypeInvariant, Correctness, deadlock | Pass at 1,007,232 |
| bosco | 1,072,452 | TypeOK, Lemma3_0, Lemma3_1, Lemma4_0, Lemma4_1, deadlock | Pass at 1,072,452 |

**The longer retries resolved `bosco`.** The initial gotla and Manyan attempts timed out. TLC passed once, timed out and then repeated its pass. All three tools finished with the same count when given more time.

**Gotla repeated every returned result.** All 33 validations succeeded. We compared exit codes and JSON byte for byte across repeats. All 19 results available in the [first recheck](README.md) at `208f123` still matched.

All 14 passing models reported exhaustive coverage with exactly the expected checks complete and none pending. See [TLA-002](../../../docs/product.md#tla-002-property-verdicts-and-counterexamples) and [TLA-010](../../../docs/product.md#tla-010-model-output-and-distinct-states).

## What remains open

| Reason for exclusion | Pairs | Evidence |
| --- | ---: | --- |
| Variable state count | 1 | DijkstraMutex passed at both 33,288,510 and 33,288,512 states in TLC. |
| Missing TLC verdict | 10 | Gotla passed each model twice. TLC stopped before completing the requested checks. |
| Gotla resource limit | 13 | All three tools hit a resource limit on each configuration. |
| Unsupported operation | 5 | Gotla returned exit 2 twice for each model. |
| Executable dependency | 1 | All three tools reproduced a violation using the Hanoi source fallback. |

### Ten gotla passes without a TLC verdict

An empty queue does not establish a temporal verdict. Both CoffeeCan3000Beans and ElevatorLivenessLarge reached the same state count in TLC and gotla. TLC still had liveness checks to complete.

| Configuration | Gotla states | TLC outcome |
| --- | ---: | --- |
| CoffeeCan3000Beans | 4,504,500 | Java exhausted its heap during liveness checking. |
| ElevatorLivenessLarge | 50,653 | TLC was checking eight temporal branches at the 750-second deadline. |
| CarTalkPuzzle, Model_3 | 0 | TLC stopped before initialization. Gotla evaluated the assumptions and printed the [expected solution](../finite-spaces/results.md#original-inputs) once. |
| YoYoAllGraphs | 26,731 | TLC could not enumerate `Seq({1})`. |
| MCEWD687a | 18,028 | TLC could not enumerate `Seq({Leader})`. |
| SpanTreeTest5Nodes | 410,112 | TLC finished initialization. Its last sample showed 45,465 states queued. |
| aba_asyn_byz | 5,843,977 | TLC stopped during intermediate temporal checks. |
| bcastFolklore | 501,552 | TLC last reported 216,909 states queued. |
| PConProof | 1,009,133 | TLC last reported 116,755 states queued. |
| EWD998Chan | 1,524,022 | TLC last reported 84,537 states queued. |

### Unsupported operations and the Hanoi trace

Gotla reported five unsupported inputs. The trial ledger records the first source location and pending checks for each.

| Configuration | Gotla diagnostic | Reference behavior |
| --- | --- | --- |
| SpanTreeRandom | Effect in weak fairness | TLC passed at 1 and 4,924 states. Manyan passed at 79,550. The tools sampled graphs separately. |
| TestGraphs, TestMCReachability | `STRING` enumeration in IOUtils | TLC also failed on `STRING`. Manyan denied I/O. |
| EWD998ChanTrace | `TLCGet("level")` in `VIEW` | TLC failed on `STRING`. Manyan denied environment access. |
| SmokeEWD998_SC | `JavaTime` | TLC failed on the integer exit value in IOEnvExec. Manyan denied CSV output. |

All three tools reported the same 32-state Hanoi violation of `NotSolved`. We checked all 31 moves against the disk rules and verified that only the last state reached `<<0, 0, 31>>`. See [TLA-014](../../../docs/product.md#tla-014-safety-traces). The original model includes a [Java override](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/tower_of_hanoi/Bits.java). We kept `Bits.class` disabled, so this comparison covers the source fallback only.

### Searches that hit a limit

Gotla hit the deadline on 12 configurations after retries and the memory guard on BPConProof. MCNanoLarge timed out after both 240 and 600 seconds. Its last attempt peaked at 1,409 MiB. The [earlier retry](README.md#how-far-the-search-progressed) crossed the memory guard.

We sampled two searches separately using the [same instrumentation](README.md#how-far-the-search-progressed) as before. The [samples](refresh-progress.csv) show lower bounds on progress in those processes. They cannot tell us how far an unmodified process got.

| Probe | Stop | Admitted | Expanding ID | Waiting | CPU s | Elapsed s | Peak MiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| BPConProof | RSS | 16,854,152 | 14,226 | 16,839,926 | 180.852 | 121.072 | 2,088.33 |
| MCNanoLarge | Time | 11,734,996 | 4,121,127 | 7,613,869 | 143.739 | 180.548 | 764.48 |

**BPConProof remains memory bound.** The collector ran 17 times by the 91.6-second sample and another 712 times by 119.9 seconds. Waiting states occupy a consecutive range of IDs in the [search](../../../internal/search/search.go). Their number alone does not explain the memory cost.

MCNanoLarge reached a similar state count to the earlier 180-second probe. Peak RSS fell from 1,562 MiB to 764 MiB in those two probes. The different system loads and search progress prevent attributing that difference to a specific change.

## What the process measurements tell us

Manyan used less CPU on all seven shared passes. Gotla used less peak memory on YoYoAllGraphs, MCEWD687a and EWD998Chan. Manyan used less on the other four.

`bosco` had the largest absolute CPU gap at 92.485 seconds. ElevatorLivenessLarge had the largest relative gap at 3.37 times Manyan’s CPU time. DijkstraMutex had the largest gap in peak RSS at 689 MiB.

The runs overlapped on a busy Mac. Repeat those three cases in isolation before drawing performance conclusions under [TLA-006](../../../docs/product.md#tla-006-performance).

Each cell shows **CPU seconds / elapsed seconds / peak RSS in MiB** for the last ordinary trial. The table includes every gotla pass with a matching count in another checker. Only the first gotla column uses [earlier trials](trials.csv). The two controlled TLC runs on DijkstraMutex appear separately in the trial ledger.

| Configuration | Gotla `208f123` | Gotla `02bab86` | TLC | Manyan |
| --- | ---: | ---: | ---: | ---: |
| CoffeeCan1000Beans | 2.009 / 1.998 / 155.92 | 2.232 / 2.586 / 139.44 | 41.293 / 81.165 / 991.88 | Error |
| MCLeastCircularSubstringMedium | 2.354 / 2.345 / 138.47 | 2.516 / 3.034 / 138.98 | 126.569 / 218.834 / 1,264.12 | 1.375 / 2.512 / 92.11 |
| bosco | Timeout | 235.023 / 238.303 / 75.72 | 302.153 / 292.778 / 1,184.30 | 142.538 / 145.416 / 60.39 |
| DijkstraMutex | 134.626 / 152.699 / 1,989.70 | 141.558 / 216.614 / 1,623.89 | 293.076 / 435.970 / 1,286.19 | 94.055 / 207.154 / 934.89 |
| ElevatorLivenessLarge | 2.277 / 3.091 / 35.36 | 2.154 / 2.839 / 36.23 | Timeout | 0.639 / 1.343 / 33.16 |
| YoYoAllGraphs | 0.757 / 0.959 / 16.78 | 0.711 / 0.955 / 16.00 | Error | 0.657 / 0.929 / 33.88 |
| MCEWD687a | 0.704 / 0.898 / 11.70 | 0.638 / 0.990 / 11.81 | Error | 0.361 / 0.585 / 13.86 |
| EWD998Chan | 102.723 / 139.008 / 258.62 | 101.583 / 173.444 / 255.77 | Timeout | 92.917 / 133.819 / 398.64 |

Manyan also passed SpanTreeRandom and reproduced the Hanoi trace. Its other 25 attempts ended at 17 deadlines, two memory limits, two set size limits and four denied I/O operations. None of these diagnostic runs replaces a TLC verdict.

## Recommended next checks

1. **Measure the CPU gap in isolation.** Run `bosco`, DijkstraMutex and ElevatorLivenessLarge five times per tool on a quiet machine with matching checks. Compare CPU, elapsed time and peak RSS before choosing an optimization.
2. **Measure retained memory at equal counts.** Profile BPConProof near 14 and 16 million states. Separate live values, state rows and indexes before changing storage.
3. **Retry the two unfinished liveness checks separately.** CoffeeCan3000Beans needs more Java heap. Give ElevatorLivenessLarge more time. Require two complete verdicts and preserve the previous unsuccessful trials.

## Reproduction

We built clean commit `02bab86686cb0044ebb64ee74d30ea43af59f967` with Go 1.27.5 on an Apple M4 Max. The machine ran macOS 26.5.1 with 128 GiB of RAM. The gotla binary had SHA-256 `eadcfc8638d94dede8c6f9b85e58046c3ab3ddbb5ccfbb5ebd99546bd23dde70`.

1. Select the rows without two completed TLC passes in the [41-pair ledger](../reassessment/checks.csv). Use the complete module and configuration paths. Three Toolbox models use `MC.cfg`.
2. Follow the [build and staging instructions](../reassessment/README.md#reproduction) with the same Examples revision, library profiles and JARs. Verify each input digest and compare staged copies byte for byte. Keep the I/O overrides disabled.
3. Run `validate` with a ten-second deadline. Run `check`, TLC and [Manyan 0.23.0](../../../testdata/tools.json) with one worker and no state cap. For Manyan use `"$MANYAN" -workers 1 -config "$config" "${module%.tla}"` in the staged directory.
4. Apply the limits in [each trial](refresh-trials.csv). Compare the full gotla responses, configured properties and deadlock policy. Repeat the [fingerprint controls](dijkstra.md#repeat-the-tlc-checks) separately.

| Tool | Initial wall limit | RSS guard | Follow-up |
| --- | ---: | ---: | --- |
| Gotla, `GOMEMLIMIT=2GiB` | 210 to 420 s | 2,048 MiB | Repeat returned results with at least 240 s. Give MCNanoLarge another 600 s and `bosco` two 720 s retries. |
| TLC, Temurin 21.0.13.1, `-Xmx2g -XX:+UseParallelGC` | 300 to 1,080 s | 3,200 MiB | Repeat passes and Hanoi. Allow 840 s for each controlled run and 540 s for the third `bosco` run. |
| Manyan | 180 s or 360 s for DijkstraMutex | 2,048 MiB | One diagnostic trial per configuration plus a 720 s retry for `bosco` |

The main batches ran up to four gotla, five TLC and three Manyan processes concurrently. Some extra trials and probes overlapped. The monitor sampled RSS and elapsed time about every half second. Processes could overshoot either limit between samples.

Blank exits indicate external stops. These differ from [TLA-003 incomplete results](../../../docs/product.md#tla-003-incomplete-runs). Counts for stopped references reflect their last progress report when available. CPU includes user and system time across threads. We measured elapsed time with a monotonic clock and peak RSS with macOS `wait4`.
