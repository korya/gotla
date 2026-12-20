# Visited-state index results

The checker used less CPU than master in every DijkstraMutex round. The median fell by 4.64%. All searches preserved their expected verdicts and state counts.

## Whole processes

We compared [master at ac96033](https://github.com/korya/gotla/commit/ac9603388c7111f6916a2ba89418b645d3ca8c5a), the [implemented index](../../../internal/store/store.go) and pinned Manyan 0.23.0. The [75 trials](production.csv) ran from 2026-12-19 to 2026-12-20 on one Apple M4 Max. Each [configuration](../deferred-predicate-clearing/README.md#whole-processes) ran five times per tool with one worker in a fresh directory. We ran processes serially and rotated the starting tool by model and round. Both gotla binaries used Go 1.27.5 and `GOMEMLIMIT=2GiB`.

Each row shows medians for the full process. CPU sums user and system time from wait4. Wall time uses a monotonic clock. RSS measures peak resident memory. The changes compare unrounded medians with master. Wins count rounds with lower CPU than master.

| Model | CPU change | Wall change | RSS change | CPU wins |
| --- | ---: | ---: | ---: | ---: |
| DijkstraMutex | -4.64% | -4.92% | -0.22% | 5/5 |
| LeastCircularSubstring Medium | -2.00% | -2.05% | -0.06% | 5/5 |
| ElevatorLivenessLarge | +0.36% | +0.56% | -0.66% | 2/5 |
| YoYoAllGraphs | -0.42% | +0.12% | -0.19% | 4/5 |
| bosco | -1.63% | -1.89% | +1.27% | 4/5 |

| Model | Build | CPU s | Wall s | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| DijkstraMutex | Master | 114.098 | 114.784 | 664.516 |
| DijkstraMutex | Candidate | 108.799 | 109.137 | 663.062 |
| DijkstraMutex | Manyan | 81.183 | 81.499 | 1086.891 |
| LeastCircularSubstring Medium | Master | 2.225 | 2.216 | 138.406 |
| LeastCircularSubstring Medium | Candidate | 2.180 | 2.171 | 138.328 |
| LeastCircularSubstring Medium | Manyan | 1.244 | 1.251 | 98.828 |
| ElevatorLivenessLarge | Master | 1.580 | 1.580 | 35.359 |
| ElevatorLivenessLarge | Candidate | 1.586 | 1.589 | 35.125 |
| ElevatorLivenessLarge | Manyan | 0.584 | 0.588 | 31.891 |
| YoYoAllGraphs | Master | 0.655 | 0.659 | 16.062 |
| YoYoAllGraphs | Candidate | 0.653 | 0.659 | 16.031 |
| YoYoAllGraphs | Manyan | 0.604 | 0.607 | 32.484 |
| bosco | Master | 69.880 | 70.339 | 61.609 |
| bosco | Candidate | 68.744 | 69.008 | 62.391 |
| bosco | Manyan | 139.462 | 139.941 | 57.062 |

All 50 gotla results matched the saved master JSON byte for byte. All 25 Manyan runs matched the expected generated and distinct counts and reported no errors or pending states. These models do not establish [release qualification](../../../docs/product.md#tla-006-performance) or resolve the [TLC count discrepancy](../recheck-33/dijkstra.md).

Both indexes use four bytes per slot. Peak RSS moved in both directions. Small changes can reflect measurement noise.

## Elevator follow-up

Elevator used 0.36% more median CPU in the main comparison. We ran [ten extra pairs](elevator-repeat.csv) with alternating order and kept them separate. Master used 1.5933 CPU seconds and the candidate used 1.5873 seconds at the median (-0.37%). The candidate used less CPU in seven of ten pairs. The change in direction suggests no consistent CPU regression.

## Store benchmarks

The [package measurements](benchmarks.csv) isolate the index from model execution. Each build ran five times per case with a 200 ms target and alternating order. Both builds used the same collision benchmark. It forces 64 distinct keys into one starting bucket. The synthetic result measures the effect of filtering a long cluster.

| Benchmark | Master ns/op | Candidate ns/op | Change |
| --- | ---: | ---: | ---: |
| `BenchmarkCompactHit` | 90,700 | 88,593 | -2.32% |
| `BenchmarkCompactInsert/flat` | 6,920,419 | 5,676,206 | -17.98% |
| `BenchmarkCompactInsert/packed` | 9,469,548 | 7,500,988 | -20.79% |
| `BenchmarkCompactInsert/spill` | 11,764,704 | 9,264,099 | -21.26% |
| `BenchmarkCompactMixed/flat` | 8,924,103 | 7,548,828 | -15.41% |
| `BenchmarkCompactMixed/packed` | 11,420,490 | 9,500,196 | -16.81% |
| `BenchmarkCompactMixed/spill` | 14,137,677 | 11,188,948 | -20.86% |
| `BenchmarkInsert` | 96,776 | 88,025 | -9.04% |
| `BenchmarkHit` | 57,717 | 48,102 | -16.66% |
| `BenchmarkMixed` | 156,866 | 141,791 | -9.61% |
| `BenchmarkTaggedCollisions` | 4,410 | 1,779 | -59.66% |

## Correctness

The production store matched every returned ID and insertion flag across the [recorded Dijkstra replay](README.md#isolated-replay). The replay covered 146,018,023 one-word operations and 33,288,512 distinct rows.

The implementation passed 90 native acceptance trials, package checks and race tests for storage, search and temporal analysis. The CLI tests exercised invariant, action, deadlock and temporal traces across packed overflow. Unit tests covered wraparound, equal hashes, capacity, cancellation during growth and the loss of tag bits as the table grows.
