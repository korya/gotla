# First recheck of 33 configurations at `208f123`

**Historical results.** See the [repeat on `02bab86`](refresh.md) for the current totals. TLC later reported two different state counts for DijkstraMutex. Longer retries confirmed `bosco`. The results below describe the first run.

**Gotla and TLC each passed three more unchanged configurations twice.** CoffeeCan1000Beans, MCLeastCircularSubstringMedium and DijkstraMutex bring the [separate retries](../reassessment/README.md) to **46/47** by default. The [opt-in VIEW check](../temporal-view.md) makes that **47/47**. Another **30** of the 188 configurations lack a reliable comparison.

The [frozen survey](../extended/summary.md) remains at 111/111 agreements with 110 independently verified. The retries use different reference versions and deadlines. They add no independent verification credit.

The [pair ledger](pairs.csv) lists the verdicts and blockers for every configuration. The [trial ledger](trials.csv) records CPU seconds, elapsed seconds, peak RSS in MiB, limits, exits, check names and progress. Each tool ran on all 33 pairs. The 141 trials include every retry.

| Gotla result after retries | Pairs | Comparison |
| --- | ---: | --- |
| Exhaustive pass | 13 | Three repeatable TLC matches, eight TLC timeouts and two TLC enumeration errors |
| Invariant violation | 1 | All three tools reproduced the Hanoi trace using only source files |
| Unsupported input | 5 | One fairness effect and four models using runtime or I/O operations |
| External stop | 14 | Twelve timeouts and two memory stops on the final attempts |

Of 16 initial gotla timeouts, three passed twice on retry. Every returned gotla result repeated with the same exit status and byte-identical JSON. Across the original survey and follow-ups, 157/188 pairs have matching verdicts by default and 158/188 with the projection enabled for MCDistributedReplicatedLog.

## New repeatable comparisons

Both checkers passed each model twice with matching distinct counts. Gotla returned byte-identical JSON with exhaustive coverage and no pending checks. We checked the configured names and deadlock policy under [TLA-002](../../../docs/product.md#tla-002-property-verdicts-and-counterexamples) and [TLA-010](../../../docs/product.md#tla-010-model-output-and-distinct-states).

| Configuration | Distinct states | Checks | Gotla trials | TLC trials | Manyan |
| --- | ---: | --- | --- | --- | --- |
| CoffeeCan1000Beans | 501,500 | TypeInvariant, EventuallyTerminates, MonotonicDecrease, LoopInvariant, TerminationHypothesis, deadlock | Pass twice | Pass twice | Set size limit |
| MCLeastCircularSubstringMedium | 1,007,232 | TypeInvariant, Correctness, deadlock | Pass twice | Pass, timeout, pass | Pass |
| DijkstraMutex, Safety-4-processors | 33,288,512 | MutualExclusion through the Toolbox invariant, deadlock | Timeout, pass, pass | Timeout, pass, pass | Pass |

The DijkstraMutex retries show why a timeout needs context. The first gotla run used 117 CPU seconds in 181 elapsed seconds. The two successful runs used 144 and 135 CPU seconds. Both reached the same verdict as Manyan. On CoffeeCan, Manyan rejected the set construction above one million elements on both sizes.

**These measurements diagnose resource limits.** Jobs overlapped on a shared Mac. The same completed DijkstraMutex search took TLC 600 and 325 elapsed seconds. CPU time was much closer at 315 and 304 seconds. Use isolated five-run comparisons for [TLA-006](../../../docs/product.md#tla-006-performance).

### Process measurements on shared passes

Each cell shows CPU seconds / elapsed seconds / peak RSS in MiB for the final attempt. A row requires a pass in gotla and at least one other tool with the same distinct count.

| Configuration | Gotla | TLC | Manyan |
| --- | ---: | ---: | ---: |
| CoffeeCan1000Beans | 2.009 / 1.998 / 155.92 | 38.408 / 71.242 / 985.19 | Error |
| MCLeastCircularSubstringMedium | 2.354 / 2.345 / 138.47 | 147.529 / 383.174 / 1,279.20 | 1.362 / 2.454 / 98.92 |
| DijkstraMutex | 134.626 / 152.699 / 1,989.70 | 303.724 / 324.981 / 1,289.19 | 96.180 / 178.886 / 962.88 |
| ElevatorLivenessLarge | 2.277 / 3.091 / 35.36 | Timeout | 0.663 / 0.773 / 38.80 |
| YoYoAllGraphs | 0.757 / 0.959 / 16.78 | Error | 0.682 / 1.354 / 38.50 |
| MCEWD687a | 0.704 / 0.898 / 11.70 | Error | 0.378 / 0.657 / 13.42 |

Manyan used less CPU on all five shared passes. ElevatorLivenessLarge had the largest relative CPU gap. DijkstraMutex had the largest absolute CPU and memory gaps. Repeat those two in isolation before choosing an optimization.

Manyan also passed SpanTreeRandom and reproduced the source-only Hanoi violation. The remaining 26 attempts ended in 18 timeouts, two memory stops, two set size errors and four denied I/O operations. The memory stops occurred on aba_asyn_byz and bcastFolklore.

## Where gotla finished without a TLC comparison

Ten more configurations passed twice in gotla. An empty queue or matching progress count alone cannot establish a reference verdict.

| Configuration | Gotla states | TLC stop |
| --- | ---: | --- |
| CoffeeCan3000Beans | 4,504,500 | Same count but 1,971,429 states still queued at the last progress report |
| CarTalkPuzzle, Model_3 | 0 | Deadline during startup. Gotla evaluated the assumptions and printed the [expected solution](../finite-spaces/results.md#original-inputs) once per run. |
| ElevatorLivenessLarge | 50,653 | Same count and empty queue. Eight branches of temporal checks remained in progress. |
| SpanTreeTest5Nodes | 410,112 | Deadline during initialization after reporting 512 initial states |
| YoYoAllGraphs | 26,731 | Cannot enumerate `Seq({1})` |
| MCEWD687a | 18,028 | Cannot enumerate `Seq({Leader})` |
| aba_asyn_byz | 5,843,977 | Deadline during intermediate temporal checks |
| bcastFolklore | 501,552 | Deadline during intermediate temporal checks |
| PConProof | 1,009,133 | Deadline with 89,044 states queued at the last sample |
| EWD998Chan | 1,524,022 | Deadline with 82,143 states queued at the last sample |

Manyan matched the gotla passes and counts on ElevatorLivenessLarge, YoYoAllGraphs and MCEWD687a. Those results cannot substitute for TLC. Both aba_asyn_byz and EWD998Chan needed longer gotla retries to confirm their earlier passes.

The Hanoi Toolbox model produced a source-only violation. All three tools reported `NotSolved` with the same 32-state trace. We checked every move under [TLA-014](../../../docs/product.md#tla-014-safety-traces). Each moved the smallest disk on its tower onto an empty tower or a larger disk. All five disks remained present exactly once. Only the last state reached `<<0, 0, 31>>`.

The [executable override](../../../docs/milestones/milestone-6.5.md) remains outside the comparison. No run loaded `Bits.class`.

## Unsupported inputs

Five models stopped twice with exit 2 and the same diagnostic. The [trial ledger](trials.csv) lists the source locations and any pending properties.

| Configuration | First gotla blocker | Reference evidence |
| --- | --- | --- |
| SpanTreeRandom | Effect in weak fairness | TLC passed at 40,209 and 65,396 states. Manyan passed at 79,550. The sampled edges were not fixed across tools. |
| TestGraphs, TestMCReachability | Enumeration of `STRING` in IOUtils | TLC also failed to enumerate the domain. Manyan requires I/O permission. |
| EWD998ChanTrace | `TLCGet("level")` in `VIEW` | TLC failed on `STRING` while evaluating an assumption. Manyan blocked access to the environment. |
| SmokeEWD998_SC | `JavaTime` | TLC failed on the integer exit value in the source fallback for `IOEnvExec`. Manyan blocked CSV output. |

## Resource limits

All three tools hit resource limits on these 14 configurations. Gotla exceeded the memory guard on BPConProof and MCNanoLarge. Every other final attempt in this table hit its deadline. Each cell shows CPU seconds / elapsed seconds / peak RSS in MiB for that attempt. The tools had different deadlines and could stop at different points in the search.

| Configuration | Gotla | TLC | Manyan |
| --- | ---: | ---: | ---: |
| MCKVSSafetyLarge | 164.233 / 210.594 / 578.70 | 248.457 / 301.671 / 1,699.09 | 65.400 / 181.073 / 361.41 |
| MCKVSSafetyMedium | 164.253 / 210.572 / 562.59 | 260.897 / 300.316 / 1,449.42 | 65.700 / 181.086 / 363.39 |
| ElevatorSafetyLarge | 186.339 / 211.198 / 781.66 | 260.910 / 301.371 / 1,103.98 | 61.920 / 181.310 / 368.41 |
| ElevatorSafetyMedium | 186.037 / 211.203 / 565.28 | 251.492 / 300.354 / 1,135.55 | 61.632 / 181.287 / 222.64 |
| MultiPaxos_MC | 162.521 / 210.587 / 542.03 | 256.714 / 300.845 / 1,595.92 | 66.215 / 180.693 / 202.33 |
| MCNanoLarge | 148.680 / 158.766 / 2,071.89 | 230.404 / 300.665 / 1,403.84 | 93.193 / 182.047 / 507.41 |
| SlushLarge | 163.946 / 210.611 / 1,628.06 | 231.497 / 301.551 / 1,138.30 | 83.348 / 181.553 / 745.30 |
| bosco | 187.311 / 211.172 / 63.05 | 224.684 / 300.350 / 1,038.19 | 65.797 / 181.550 / 30.64 |
| BPConProof | 170.772 / 126.232 / 2,083.98 | 163.682 / 302.228 / 1,096.53 | 94.365 / 182.089 / 844.16 |
| c1cs | 218.881 / 210.571 / 834.52 | 266.731 / 301.589 / 1,235.83 | 113.757 / 182.499 / 432.09 |
| TLCSailfish2 | 186.906 / 211.174 / 634.59 | 278.924 / 300.586 / 1,602.34 | 115.364 / 182.422 / 96.72 |
| EnvironmentController | 200.889 / 210.479 / 356.89 | 275.768 / 300.661 / 857.80 | 129.849 / 180.947 / 1,673.25 |
| MC_HDiskSynod | 201.279 / 210.450 / 523.84 | 309.636 / 300.109 / 1,770.14 | 147.070 / 181.054 / 203.28 |
| EWD998 | 200.871 / 210.515 / 645.02 | 290.357 / 300.385 / 1,709.22 | 145.735 / 180.985 / 488.02 |

### How far the search progressed

Separate [progress samples](progress.csv) show how far gotla explored two original inputs. We used the [previous sampling method](../reassessment/README.md#where-exploration-stops) in a separate instrumented build. Each probe ran for up to 180 seconds under the 2,048 MiB guard. The ledger keeps the first sample, every tenth sample thereafter and the final sample. The counts are lower bounds on progress in those probes.

To sample, count calls to `traversal.visit` and check the clock every 512 calls. After a second, record `frontier`, the current state ID and the visit count. Read `HeapAlloc`, `TotalAlloc` and `NumGC` with `runtime.ReadMemStats`. Subtract the current ID from `frontier` to count waiting states.

| Probe | Stop | Admitted | Expanding ID | Waiting after this ID | CPU s | Elapsed s | Peak MiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| BPConProof | RSS | 15,023,432 | 12,383 | 15,011,049 | 183.203 | 114.777 | 2,052.06 |
| MCNanoLarge | Time | 11,570,867 | 4,051,157 | 7,519,710 | 153.254 | 180.135 | 1,562.02 |

BPConProof still exceeded 2 GiB without a state cap. The earlier probe last saw 8,117,055 states. The [block layout](../retention/entry-blocks.md#production-results) removed a growth spike at that size, but the search kept retaining new values. The new probe recorded 21 garbage collections in the first 81 seconds and another 778 over the final 32 sampled seconds.

The [search](../../../internal/search/search.go) represents waiting states as an interval of consecutive IDs. The queue length alone tells us little about memory use.

MCNanoLarge reached different limits in separate processes. The first unmodified run timed out at 1,472 MiB. The retry exceeded 2,048 MiB after 159 seconds. The instrumented probe timed out while still admitting states. Its count cannot tell us how far the unmodified retry progressed.

## Recommended next steps

1. **Memory.** Profile BPConProof at 8, 12 and 14 million admitted states. Repeat at 8 and 11 million for MCNanoLarge. Measure live bytes in retained values, state rows and hash indexes at each point. Compare changes at equal counts before retrying without a cap.
2. **Execution speed.** Run DijkstraMutex and ElevatorLivenessLarge five times each in isolation against Manyan. Confirm matching counts and checks, then profile the largest reproducible CPU gap.
3. **Reference coverage.** Give TLC isolated retries on CoffeeCan3000Beans and ElevatorLivenessLarge first. Both reached the gotla state count, with work still pending. Require two complete verdicts.
4. **Language support.** Freeze one sampled edge set for a separate SpanTreeRandom control. Check whether fairness and successor generation see the same graph. Preserve the random original as a separate case.

## Reproduction

We used clean commit `208f123d49c3ae0540a6d2521d8573b2cd23e469` on 2026-12-18. The Apple M4 Max ran macOS 26.5.1 with 128 GiB RAM and Go 1.27.5. All three executables ran natively on arm64. The CLI SHA-256 was `2749a8d454fe5b2c9a560904c08c9d38f6230c3a2519f75efe72cf7908e8cb17`.

1. Take the [previous 41 pairs](../reassessment/checks.csv) and remove the eight with two TLC passes. Preserve the full module and configuration paths. Three Toolbox models share the filename `MC.cfg`.
2. Follow the [staging and build procedure](../reassessment/README.md#reproduction) with the same Examples revision, library profiles and [tool pins](../../../testdata/tools.json). Verify source and configuration bytes against the catalog and each staged copy. Use only TLA+ sources and configurations. Keep I/O overrides disabled. Set `GOMEMLIMIT=2GiB` for gotla and use Temurin 21.0.13.1 with `-Xmx2g -XX:+UseParallelGC` for TLC.
3. Run `validate` on every module with a ten-second deadline. All 33 succeeded. Run `check` and each reference on the original inputs with one worker and no state cap. For Manyan, run `"$MANYAN" -workers 1 -config "$config" "$module_stem"` from the staged directory.
4. Keep every trial. Compare complete gotla JSON and exit codes across repeats. Count only two matching completed passes per checker with matching distinct counts and unchanged requested properties. Keep sampled inputs and executable dependencies separate.

| Tool | Initial deadline | RSS guard | Repeats |
| --- | ---: | ---: | --- |
| Gotla `208f123` | 180 s | 2,048 MiB | Repeat returned results with 240 s. Retry timeouts with 210 s and confirm any new verdict with 240 s. |
| Manyan 0.23.0 | 180 s | 2,048 MiB | One diagnostic trial per configuration |
| TLC | 300 s | 3,200 MiB | Repeat completed verdicts. Use 1.7.4 (`5a47802`) except for the alternate profile with 1.8.0 (`7c00e6c`). |

Three initial gotla timeouts received longer retries. DijkstraMutex, aba_asyn_byz and EWD998Chan each had two more attempts with 360 seconds. TLC had 480 seconds to confirm LeastCircularSubstring after a timeout and 780 seconds each for two DijkstraMutex retries.

The initial batches ran up to four gotla, four TLC and three Manyan processes concurrently. We sampled RSS and elapsed time about every half second. The monitor stopped each process when a sample exceeded either limit. A blank exit means an external stop. These stops differ from the incomplete results specified by [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). For stopped TLC runs, counts describe the last printed progress when available.

Peak RSS comes from `wait4`. CPU includes user and system time across threads, so it can exceed elapsed time. Wall time starts at launch. The trial ledger covers model checking only. Empty fields indicate unavailable counts or check lists.
