# Quantified fairness results

The [188-pair survey](summary.md) found two additional matches with TLC on unchanged inputs. All 32 previous agreements held. Three matches have independent verification and 31 await review. Gotla still has 77 gaps among the 111 pairs with a conclusive TLC result.

## Compatibility

Both checkers completed both trials with the same distinct state counts. `ACP_NB_TLC` requests safety and liveness properties. `2PCwithBTM` requests the invariants `TypeOK` and `Consistency` with deadlock detection. Its fairness domains require validation even though safety checking needs no temporal graph.

| Configuration | Previous gotla | Current gotla | TLC |
| --- | --- | ---: | ---: |
| ACP_NB_TLC | Unsupported fairness | 4,284 | 4,284 |
| 2PCwithBTM | Unsupported fairness | 1,245 | 1,245 |

The [case table](pairs.csv) differs from the [previous table](../updated/pairs.csv) on exactly 28 pairs. All 28 stopped at quantified fairness before this change. The remaining 160 rows are identical. No pair produced a contradictory verdict.

| Next result | Conclusive TLC | TLC timeout |
| --- | ---: | ---: |
| New matching pass | 2 | 0 |
| `\union` | 7 | 0 |
| `IsFiniteSet` | 4 | 0 |
| `ENABLED` | 2 | 4 |
| Other temporal formula | 2 | 1 |
| `Seq` | 2 | 0 |
| Other quantified formula | 1 | 1 |
| Expression expansion limit | 1 | 0 |
| Candidate timeout | 0 | 1 |

The four-process Dijkstra mutex configuration timed out twice in both tools. Keep it outside the conclusive population. The [set union follow-up](../results.md#binary-set-union) covers `\union`. The [earlier probes](../quantified-fairness.md#public-models) show that replacing the alias in diagnostic copies allowed four Prisoner configurations to pass. Only unchanged inputs earn survey credit.

## Correctness checks

The build at `fda3f86` passed all 90 native acceptance trials. The [four-state controls](../quantified-fairness.md) matched pinned TLC 2.19 for continuous and alternating service under weak and strong fairness. A combined action admitted starvation. Requiring the 65th participant changed a violation to a pass. Removing that obligation restored the violation.

The [CLI scenarios](../../../cmd/reference/actors_test.go) replay violations independently of the product's action labels. The [worker scenarios](../../../cmd/gotla/temporal_test.go) cover tuple and shared bindings, dependent domains, overrides, instances, empty properties, limits and safety precedence. All temporal goals disappearing yields `incomplete` with pending requests. Unreachable state reads in a domain still trigger the conservative rejection described in the [plan](../../../docs/milestones/quantified-fairness.md).

## Whole-process comparison

I compared `origin/master` at `1f5f221`, gotla `fda3f86` and Manyan 0.23.0 on the same Apple M4 Max. Both Go builds used Go 1.27.5 with `-trimpath -buildvcs=true`. Each configuration ran five times per tool with one worker. I rotated order, staged the pinned inputs and checked every exit, verdict and distinct state count. All 60 processes completed successfully.

Each value is a separate median. CPU time sums user and system time from macOS `wait4` for the direct child. Peak RSS uses its maximum resident bytes divided by 1,048,576. Wall time covers launch to exit. The last column compares the candidate with master.

### CPU time in ms

| Workload | Master | Quantified fairness | Manyan | Change from master |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 6.708 | 6.939 | 5.394 | +0.231 (+3.4%) |
| MCPaxosTiny | 137.283 | 138.421 | 158.885 | +1.138 (+0.8%) |
| Private 1 | 9,920.697 | 9,903.952 | 8,259.236 | -16.745 (-0.2%) |
| Private 2 | 5,507.737 | 5,492.424 | 5,025.145 | -15.313 (-0.3%) |

### Wall time in ms

| Workload | Master | Quantified fairness | Manyan | Change from master |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 8.365 | 8.711 | 7.612 | +0.346 (+4.1%) |
| MCPaxosTiny | 137.873 | 139.976 | 160.967 | +2.103 (+1.5%) |
| Private 1 | 9,954.386 | 9,942.871 | 8,317.993 | -11.515 (-0.1%) |
| Private 2 | 5,517.463 | 5,503.536 | 5,044.275 | -13.927 (-0.3%) |

### Peak RSS in MiB

| Workload | Master | Quantified fairness | Manyan | Change from master |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 6.250 | 6.328 | 4.375 | +0.078 (+1.2%) |
| MCPaxosTiny | 10.578 | 10.656 | 7.188 | +0.078 (+0.7%) |
| Private 1 | 13.500 | 13.500 | 6.250 | +0.000 (+0.0%) |
| Private 2 | 13.281 | 13.547 | 6.141 | +0.266 (+2.0%) |

All four workloads fit the [wall-time and memory limits](../../../docs/product.md#tla-006-performance) against Manyan. The largest time ratio was 1.195 on Private 1. The largest RSS ratio was 2.206 on Private 2. Background processes were active and the shortest workload varied across runs. Treat small differences as preliminary.

These workloads check for regressions in existing use. They do not exercise quantified fairness. This development comparison leaves the full four-tool release run and separate clean-Mac checks pending.

## Cost by participant count

I ran five 200 ms benchmark samples per case on the same Mac. The compiler lowers two clauses. The worker binds one clause alongside an ordinary action. The graph has 512 states, 512 ring transitions and 512 stutters. Labeling uses inexpensive callbacks to isolate graph cost. The monitor searches for a fair loop on the labeled ring.

Each cell gives median nanoseconds, bytes allocated and allocation count per operation.

| Operation | 1 participant | 8 participants | 65 participants |
| --- | ---: | ---: | ---: |
| Compile | 3,380 / 8,160 / 65 | 3,339 / 8,160 / 65 | 3,321 / 8,160 / 65 |
| Expand | 227 / 1,112 / 8 | 559 / 2,896 / 20 | 2,964 / 21,016 / 83 |
| Label | 8,700 / 2,064 / 4 | 24,173 / 13,072 / 4 | 156,915 / 114,776 / 4 |
| Check loop | 36,472 / 57,272 / 45 | 40,822 / 57,272 / 45 | 81,639 / 57,560 / 47 |

Compilation cost stayed flat. Labeling grew the most. The ordinary single-action labeling benchmark took 7,994 ns and 1,552 bytes in four allocations. It omits the extra state predicate in the quantified benchmark. Actual enabledness searches can add substantial work to each label.

```sh
go test -p 1 -count=5 -run '^$' -bench '^Benchmark(Fair.*|TemporalLower|Label|Monitor)$' -benchtime=200ms -benchmem ./internal/compile ./internal/eval ./internal/temporal
```

Use the [survey instructions](../../../docs/development.md#survey-tlc-compatibility) with the receipts in the [summary](summary.md) to reproduce the scores. Private inputs and raw captures stay outside the repository.
