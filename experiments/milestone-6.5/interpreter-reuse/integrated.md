# Integrated interpreter measurements

We compared [master](https://github.com/korya/gotla/commit/58bc5268e1e08b402d2eb983a9e3d964a1e6687c), [the integrated implementation](https://github.com/korya/gotla/commit/3048c404c28812b4464e2f09af32d7be8801b61c) and Manyan 0.23.0. The [earlier prototypes](README.md) were measured separately.

## Whole processes

Each row shows median **CPU seconds / elapsed seconds / peak MiB**. Changes and wins compare the integrated build with master. Each configuration ran five times per tool.

| Workload | Master | Integrated | Manyan | CPU change | Wall change | RSS change | CPU wins |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Elevator | 1.609 / 1.608 / 35.328 | 1.116 / 1.116 / 38.609 | 0.580 / 0.583 / 32.797 | -30.6% | -30.6% | +9.3% | 5/5 |
| Substring | 2.189 / 2.177 / 134.484 | 0.685 / 0.678 / 125.656 | 1.243 / 1.248 / 98.812 | -68.7% | -68.9% | -6.6% | 5/5 |
| YoYo | 0.662 / 0.664 / 16.016 | 0.494 / 0.494 / 16.578 | 0.611 / 0.614 / 32.953 | -25.5% | -25.6% | +3.5% | 5/5 |
| Dijkstra | 108.403 / 108.997 / 686.781 | 63.138 / 63.281 / 751.438 | 80.582 / 81.024 / 1079.062 | -41.8% | -41.9% | +9.4% | 5/5 |
| bosco | 69.174 / 69.356 / 64.516 | 66.822 / 67.001 / 64.531 | 140.270 / 141.119 / 56.766 | -3.4% | -3.4% | +0.0% | 5/5 |
| EWD840 | 0.00654 / 0.00821 / 6.578 | 0.00625 / 0.00835 / 6.703 | 0.00526 / 0.00733 / 4.391 | -4.5% | +1.8% | +1.9% | 4/5 |
| MCPaxosTiny | 0.15067 / 0.15159 / 10.188 | 0.14785 / 0.14966 / 10.234 | 0.16049 / 0.16313 / 7.188 | -1.9% | -1.3% | +0.5% | 5/5 |

The integrated checker used less CPU in all 25 paired rounds on the five main workloads. All four targets cleared the 20% CPU reduction goal. Elevator still used 1.92 times Manyan’s CPU. Dijkstra saved 45.3 CPU seconds at a cost of 64.7 MiB more peak RSS than master.

## What changed between prototype and implementation

[Architecture and fallback rules](../../../docs/architecture.md) describe the production paths. Each stage preserves the original interpreter for cases where it cannot establish the required conditions.

1. Dispatch eligible scalar program counters directly to the matching action. Keep the action mark for counterexamples.
2. Thread forward jumps without moving instructions. Reuse a guard only when dispatch already proved it.
3. Cache single-key function updates in a worker-local table. Compare all key fields, publish only retained values and invalidate on rollback.
4. Remember successful pure single-input invariants in an 8 KiB bitset indexed by retained value ordinal. This takes precedence over pairwise tracking on Dijkstra.
5. Inherit successful clauses with unchanged inputs. Recheck affected pairs in the original order for eligible universal quantifiers. An early integration took about 0.88 CPU seconds on Substring. A short membership expression can still scan a large set. Applying the cost threshold once to the plan lets it retain short clauses too.
6. Track the actual source and destination reads of temporal checks. Reuse only matching inputs. The optional batch starts at 256 states and excludes unsupported graph and action shapes.

## Method

The [five model configurations](../deferred-predicate-clearing/README.md#whole-processes) used an Apple M4 Max, Go 1.27.5, one worker and a fresh directory for each process. The harness verified input and Manyan hashes and set `GOMEMLIMIT=2GiB` for gotla. It rotated the starting tool across rounds. The first long round ran master, Manyan and then the integrated checker. CPU is user plus system time from `wait4`, which also supplied peak RSS. Elapsed time uses a monotonic clock. Wins compare CPU within the same round.

See [individual trials](integrated.csv) and [public controls](integrated-controls.csv). Background work and some overlap with validation and controls make small differences uncertain. Short runs can produce no idle counter ticks. These measurements address interpreter CPU use. [TLA-006](../../../docs/product.md#tla-006-performance) separately requires a release comparison of elapsed time and memory.

The [component measurements](components.csv) use five 200 ms samples per benchmark. Median action dispatch dropped from 849.6 to 83.79 ns, invariant lookup from 61.22 to 4.92 ns and changed-pair checks from 8,931 to 646.3 ns. These are isolated comparisons within the integrated build. They cannot predict whole-process savings by addition.

One Manyan trial on Dijkstra crossed a host clock interruption. We kept round two in the table (95.403 CPU seconds, 152.944 elapsed seconds). A separate repeat measured 81.981 CPU seconds, 83.272 elapsed seconds and 1,107 MiB peak RSS. Substituting that repeat leaves the CPU median unchanged.

## Correctness checks

- All five main models completed exhaustively. Both gotla builds reproduced the stored JSON byte for byte with no pending checks. Manyan reported the expected generated and distinct counts, an empty queue and no errors. The [Dijkstra reference discrepancy](../recheck-33/dijkstra.md) remains separate.
- All 90 acceptance trials passed. Package tests, benchmark checks, vet and race tests across the seven affected runtime packages passed.
- Exit status and both output streams matched master for 224 pair cases, 180 scalar dispatch cases, 11 distinct Dijkstra variants and 1,200 temporal cases. The temporal cases included 400 with an enlarged initial domain to exercise the graph size threshold.
- Instrumented Elevator runs matched on all 7,439,988 bytes of state, enabledness, edge and stuttering labels. Their SHA-256 was `8ea2506dd1c684e2c93a698078e602cde4221dfd4e8fc2839c2531d5ea022faa`.
- A separate 41-configuration comparison at a 10,000-state limit matched master on 34 limits, five unsupported results, one violation and one pass. These comparisons provide regression coverage only. They add no independent TLC verdicts.
