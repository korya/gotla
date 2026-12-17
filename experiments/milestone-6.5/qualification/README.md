# Milestone 6.5 closeout

The [survey](summary.md) at `b192a83` meets the [Milestone 6.5 criteria](../../../docs/plan.md#65-measure-and-improve-tlc-compatibility). Full TLC compatibility remains open.

| Evidence | Configurations | Result |
| --- | ---: | --- |
| [Frozen survey](pairs.csv) | 111 conclusive | All verdicts match. Independent review covers 98 passes and 12 violations. One sampled pass lacks the original inputs. |
| [Separate retries](retries.csv) | 31 conclusive under other profiles | 25 passes, five invariant failures and one temporal failure. The last needs `--temporal-view`. |
| [Additional passes](probes.csv) | 2 | Both tools agree on verdicts and state counts in two rounds. |
| [Outstanding configurations](probes.csv) | 44 | No repeatable comparable TLC result. These remain outside the agreement rate. |

The [full acceptance suite](../../../docs/acceptance.md#run-a-candidate) passed 90/90 trials on the same binary. Package tests, benchmark checks, `go vet` and focused race tests passed. To repeat the frozen comparison, follow the [survey procedure](../../../docs/development.md#survey-tlc-compatibility) with the reference receipt recorded in the [survey summary](summary.md).

Both offline reports from the final candidate match byte for byte. The original 188 rows retain their keys. The [first survey](../baseline/summary.md) had 82 candidate gaps among the same 111 conclusive rows. The final survey has zero gaps, zero discrepancies and no observed false pass. This establishes compatibility for the reviewed observations under the selected checks. The results cannot establish general TLA+ equivalence.

## Separate retries

Use the [same staging, pinned sources, reference receipts and deadlines](../reference-gaps/summary.md#reproduction-details) as the earlier retries. The six profiles include different TLC versions and options. Never pool their scores with the six-second survey.

For each configuration, we ran `validate` and `check --workers 1 --json` twice. We checked the exit status and compared the requested names from the configuration with the completed and pending lists. For passes we required exhaustive completion, an empty pending list and the distinct-state count from TLC. The candidate produced identical JSON to `465754d` for every invocation, including the two additional opt-in runs.

- **Scope.** MCKVsnap uses symmetry during liveness checking. TLC warns that this can hide failures. EWD998ChanID and MCtcp use constraints during liveness checking. Results apply to the configured domains.
- **Invariant failures.** We replayed both tools’ state sequences from both rounds. For each distinct sequence a scratch TLC module extended the original root and added a position variable. It required the original initial predicate and the recorded first state. Each step required the original next relation and the exact next recorded state. DieHardest uses `NextInterleaved`. CheckpointCoordination retains `StateConstraint`. The requested invariant first failed at the recorded final state. Deleting the second state caused a deadlock in all five controls.
- **Rendering.** The animated Hanoi and sliding puzzle references emitted `_ALIASEvalError` for `Json.textSerialize`. Replay excluded this display field. The underlying violations match. Rendering equivalence remains unverified.
- **Temporal failure.** We checked each log move, closing projection, six weak fairness clauses and persistent pairwise disagreement on both loops using the [log rules](../temporal-view.md#why-the-loop-is-possible). Strict mode still returns incomplete. The flag permits a claim about the projected graph only.

TLC itself checked the constrained replay modules. These diagnostics do not receive the independent verification credit reserved for the frozen harness and its separate replay rules.

## Random graph control

The untouched `MCReachabilityTestRandomGraphs.cfg` selects five graphs per evaluation. The original captures identify no graph. In a scratch copy we wrapped `SuccSet2(RandomSuccCount)` with a local binding and `PrintT` before returning its value. This exposed multiple evaluations. Gotla printed 100 graphs and TLC printed 30. Instrumentation can affect evaluation frequency.

Both tools passed all four obligations on a shared set of 130 distinct recorded graphs. To reproduce this control in an external copy, stage the pinned MisraReachability dependencies. Replace the `RandomSuccSet` definition in `MCReachabilityTest.tla` with the output of the second command. Append `CONSTANTS n1=n1 n2=n2 n3=n3 n4=n4` to the copied configuration. Leave the four-node set and limited sequence override intact.

```sh
python3 experiments/milestone-6.5/qualification/graph_control.py
python3 experiments/milestone-6.5/qualification/graph_control.py --emit
```

The first command checks the four mathematical claims independently using bit sets for all 65,536 directed graphs, including self-loops. Three successor expansions cover all paths of at most four nodes. That bound suffices because removing any repeated vertex preserves reachability. This experiment cannot recover the draws in the frozen run.

## Closing probes

The [probe ledger](probes.csv) starts with the 46 configurations left after the first retries. We staged dependencies as in the [reference investigation](../reference-gaps/summary.md#reproduction-details). All 46 validate with the staged TLA+ sources. We excluded executable overrides, including `Bits.class` in the Hanoi Toolbox directory.

The `TLC` column records the earlier inconclusive reason. The first diagnostic compared `ea4e140` at four seconds with `5834450` at eight seconds. Both ran with one worker, `GOMEMLIMIT=512MiB` and a 10,000-state cap. The deadlines differ, so the columns show the first obstacle each run encountered and cannot measure speed. Of the nine newly runnable configurations, eight reached the state cap and one timed out. At 250,000 states and 60 seconds, seven reached the new cap and two finished. Blank cells indicate no follow-up probe.

We removed the state cap for the two completions and allowed 150 seconds per invocation with one worker and a 512 MiB heap setting (`-Xmx512m -XX:+UseParallelGC` for TLC, `GOMEMLIMIT=512MiB` for gotla). Both tools passed twice with the following distinct states. The final gotla binary repeated both checks twice with identical JSON, all requested checks complete and none pending.

| Model | TLC profile | Checks | TLC states | gotla states |
| --- | --- | ---: | ---: | ---: |
| BufferedRandomAccessFile | alternate, 1.8.0 | 15 | 3,316 | 3,316 |
| TLCSailfish1 | extended, 1.7.4 | 4 | 109,604 | 109,604 |

### Remaining gaps in priority order

1. **Search cost.** TLC ran out of time on 36 of the remaining 44. On the gotla side, 29 reached the initial state cap and two reached the deadline. Profile the seven that reached 250,000 states before raising limits again. A bounded run cannot establish a pass.
2. **Language support.** Twelve gotla probes stopped at unsupported operations. Three need large function spaces, two enumerate `STRING` and two enumerate `Seq`. The other five involve conditional quantified fairness, effects in fairness, a temporal formula, `POSTCONDITION` and `ToString`. Start with finite cases that can yield a reference verdict. Infinite domains require a finite restriction or a sound symbolic treatment.
3. **Reference quality.** The other eight TLC outcomes involve four missing IO or string overrides, two non-enumerable sequence domains, inconsistent random samples in SpanTreeRandom and a dependency on a compiled Hanoi override. A source-only Hanoi run found a `NotSolved` violation. It cannot establish equivalence with the compiled override.

The categories above describe two different tools on the same rows. Use the ledger to see where the obstacles overlap.

## Performance

The final candidate met both [TLA-006 limits](../../../docs/product.md#tla-006-performance) on every agreed workload. Each elapsed median may exceed Manyan by at most the smaller of 25% and two seconds. Each median peak RSS may be at most 2.5 times Manyan’s. CPU time is diagnostic. Private 1 had 615 ms to spare on elapsed time. Private 2 had 1.125 MiB to spare on memory.

[Five rounds](timings.csv) on an Apple M4 Max with 128 GB, macOS 26.5.1, one worker per process. The builds were `master` at `ea4e140`, gotla at `b192a83` and Manyan 0.23.0. Both Go binaries used Go 1.27.5 and `CGO_ENABLED=0 go build -trimpath -buildvcs=true`. The candidate SHA-256 was `87a5cdfcf8b45a99f3c71599f47655ddb1e8849a74ebe369586aeb3e419d1ea4`.

We used the pinned safety inputs, checks, environment and arguments from the full measurement suite, rotating the three tools each round. Each invocation had to pass and report the expected distinct count. We also checked gotla’s completed and pending lists. We timed process launch through exit with a monotonic clock. macOS `wait4` supplied user plus system CPU time and peak resident bytes. Each column reports its own median. No project tests ran alongside this comparison. These measurements cover development builds on the safety workloads. Liveness costs and four-tool release qualification require separate runs.

| Workload | Build | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) | Elapsed / Manyan | RSS / Manyan |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | master | 7.905 | 11.682 | 6.719 | 1.388× | 1.530× |
| EWD840 | gotla | 6.691 | 8.533 | 6.609 | 1.014× | 1.505× |
| EWD840 | Manyan | 5.592 | 8.419 | 4.391 | 1.000× | 1.000× |
| MCPaxosTiny | master | 151.309 | 152.734 | 10.969 | 0.940× | 1.529× |
| MCPaxosTiny | gotla | 148.892 | 149.927 | 10.875 | 0.923× | 1.516× |
| MCPaxosTiny | Manyan | 160.063 | 162.476 | 7.172 | 1.000× | 1.000× |
| Private 1 | master | 10,059.997 | 10,120.352 | 13.844 | 1.239× | 2.209× |
| Private 1 | gotla | 9,548.888 | 9,555.777 | 13.922 | 1.170× | 2.222× |
| Private 1 | Manyan | 8,135.970 | 8,170.444 | 6.266 | 1.000× | 1.000× |
| Private 2 | master | 5,580.614 | 5,591.888 | 14.016 | 1.119× | 2.288× |
| Private 2 | gotla | 5,408.088 | 5,415.029 | 14.188 | 1.083× | 2.316× |
| Private 2 | Manyan | 4,988.374 | 4,999.450 | 6.125 | 1.000× | 1.000× |

### Variability and earlier trials

- The first EWD840 launch of the new binary took 225.5 ms. We retained it. Including [20 additional launches per tool](short-runs.csv), the 25-run elapsed medians were 7.114 ms on master, 6.833 ms on gotla and 6.081 ms on Manyan. The 12.4% gap across these launches illustrates why the five-run result alone gives a poor estimate of startup cost.
- A preliminary four-tool run at `f84c3b6` with TLC 2.19, everystate 0.4.6 and Manyan 0.23.0 overlapped development tests. Private 1 took 10,350.597 ms against 8,338.908 ms, missing the limit by 11.689 ms.
- The [intermediate comparison](before-fairness.csv) at `5834450` passed all four memory limits. EWD840 took 8.388 ms against 6.288 ms and missed the time limit by 0.53 ms. The other workloads met both limits.
- Reusing a worker’s fairness callback reduced `BenchmarkEnabled` from 75.97 ns and 160 bytes per operation to 47.94 ns and zero allocated bytes in a 200 ms benchmark per build. The safety workloads do not isolate this change and cannot attribute startup differences to it.
