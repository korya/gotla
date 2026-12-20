# Deferred clearing in the evaluator

The evaluator used less CPU in all five paired runs on DijkstraMutex and LeastCircularSubstring Medium. The other models showed smaller changes. Peak memory varied in both directions.

## Whole processes

On 2026-12-19 we ran master at `ac19465`, the [implementation](../../../internal/eval/predicates.go) and pinned Manyan 0.23.0 serially on one Apple M4 Max. We rotated the starting tool by workload and round. Each [configuration](README.md#whole-processes) ran five times per tool with one worker. Go 1.27.5 built both gotla binaries. Both used `GOMEMLIMIT=2GiB`.

The [75 trials](production.csv) record CPU time, elapsed time and peak RSS in MiB. We summed user and system CPU from wait4 and used a monotonic clock for elapsed time. Each cell gives the median over five fresh processes. CPU change compares candidate and master medians before rounding. Wins count rounds with lower candidate CPU.

| Model | Master CPU s | Candidate CPU s | Change | Wins |
| --- | ---: | ---: | ---: | ---: |
| Dijkstra | 117.002 | 113.047 | -3.38% | 5/5 |
| Substring | 2.361 | 2.221 | -5.92% | 5/5 |
| Elevator | 1.596 | 1.595 | -0.07% | 4/5 |
| YoYo | 0.663 | 0.651 | -1.81% | 4/5 |
| bosco | 69.904 | 69.155 | -1.07% | 4/5 |

| Model | Build | CPU s | Wall s | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| Dijkstra | Master | 117.002 | 117.209 | 699.125 |
| Dijkstra | Candidate | 113.047 | 113.198 | 698.172 |
| Dijkstra | Manyan | 79.983 | 80.237 | 1237.047 |
| Substring | Master | 2.361 | 2.385 | 138.250 |
| Substring | Candidate | 2.221 | 2.213 | 138.938 |
| Substring | Manyan | 1.237 | 1.242 | 98.828 |
| Elevator | Master | 1.596 | 1.597 | 35.266 |
| Elevator | Candidate | 1.595 | 1.595 | 35.219 |
| Elevator | Manyan | 0.587 | 0.591 | 31.172 |
| YoYo | Master | 0.663 | 0.664 | 16.016 |
| YoYo | Candidate | 0.651 | 0.652 | 16.031 |
| YoYo | Manyan | 0.602 | 0.605 | 32.609 |
| bosco | Master | 69.904 | 69.989 | 66.188 |
| bosco | Candidate | 69.155 | 69.209 | 63.234 |
| bosco | Manyan | 139.222 | 139.574 | 61.984 |

All gotla runs matched the saved master JSON byte for byte, including completed checks and distinct states. Manyan reported the expected generated and distinct counts, an empty queue and no error. These diagnostic models do not establish [release qualification](../../../docs/product.md#tla-006-performance). Small differences can reflect host load and measurement noise.

## Evaluator benchmarks

We ran each case five times for 200 ms per sample with the same benchmark code in both builds. Each case reported zero allocations. The [raw samples](benchmarks.csv) include the cost of repeated lookups.

| Case | Master ns/op | Candidate ns/op |
| --- | ---: | ---: |
| `BenchmarkSourcePredicate` | 14.78 | 15.42 |
| `BenchmarkEdgeBatch/setup` | 115.0 | 1.961 |
| `BenchmarkEdgeBatch/first` | 154.0 | 153.8 |
| `BenchmarkEdgeBatch/hit` | 2.674 | 2.659 |
| `BenchmarkEdgeBatch/destination` | 21.76 | 21.78 |

Unused batches avoided the clear. The first eligible lookup cost about the same in both builds. The repeated predicate benchmark took slightly longer with the extra branch. Each iteration tests three arguments. The occurrence hit benchmark bypasses predicate evaluation.

Run the package comparison with the same tests on both revisions.

```sh
go test -run '^$' -bench 'BenchmarkEdgeBatch|BenchmarkSourcePredicate' -benchmem -count=5 -benchtime=200ms ./internal/eval
```
