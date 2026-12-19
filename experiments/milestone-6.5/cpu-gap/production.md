# Pruning powerset choices in successor actions

On `bosco`, the [optimizer](../../../docs/milestones/powerset-actions.md) cut median CPU time by 69.2% and wall time by 69.1% relative to `master`. Peak RSS rose by 1.61 MiB. The checker used 49.1% less CPU and 26.5% more peak memory than Manyan.

## Whole-process results

| Checker | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| gotla `6c5acf8` | 232.928 | 235.376 | 75.55 |
| gotla with pruning | 71.799 | 72.768 | 77.16 |
| Manyan 0.23.0 | 140.987 | 142.089 | 61.00 |

Each cell is the median of five processes. We reused the [December 18 baseline trials](trials.csv) and ran [five candidate trials](production.csv) on December 19. Before the candidate runs we rechecked both baseline binaries once. The extra `master` run used 231.024 CPU seconds, 233.209 wall seconds and 76.97 MiB. Manyan used 143.083 CPU seconds, 145.197 wall seconds and 59.67 MiB. We kept those checks separate from the medians.

All runs passed with 1,072,452 distinct states. Candidate JSON matched `master` byte for byte. The Mac was busy, with average CPU idle between 23.88% and 56.43% across candidate runs. Candidate CPU time ranged from 70.80 to 72.29 seconds. Peak RSS ranged from 75.23 to 84.56 MiB, so the small median memory increase is uncertain.

## Why this works

The [first guard in bosco](README.md#bosco-spends-nearly-half-its-samples-checking-subsets) checks whether each process can receive the chosen messages. If a message is unavailable, every subset containing it fails. With eight possible messages, the checker needs only nine guard evaluations per process and state. It tests the empty set and each singleton. It then builds larger sets from the messages that passed, preserving their order.

The [experimental implementation](README.md#what-the-experiments-changed) tested availability too early. A later invalid union could hide an earlier state limit or violation. The [evaluator](../../../internal/eval/subset_actions.go) now runs the rest of each successful choice before testing the next one. The [CLI tests](../../../cmd/gotla/finite_test.go) compare ordered output, errors, limits and counterexamples with ordinary interpretation. An [evaluator test](../../../internal/eval/subset_actions_test.go) compares every allowed set for bases of size zero through ten.

We counted work in a separate build. Each of the 1,072,452 states had three process choices. The optimized evaluator made 96.5% fewer calls to the first guard. Both versions passed exactly the same number of choices to the remaining action.

| Work on `bosco` | `master` | With pruning |
| --- | ---: | ---: |
| First guard evaluations | 823,643,136 | 28,956,204 |
| Choices passing the first guard | 95,014,272 | 95,014,272 |
| Generated states including initial states | 29,223,200 | 29,223,200 |

To repeat the counts, instrument `guardedSubsets` to count bindings, calls to `w.yes` and calls to `w.walk` across both loops. Count generated states at `traversal.visit`. Keep these counters out of timed runs.

## Verification

All 90 full acceptance trials and 82 local trials passed. Package checks and focused race tests passed. The [evaluator benchmark](../../../internal/eval/subset_actions_test.go) uses eight elements with five allowed and emits 32 choices. Median time across five samples fell from 13,242 to 834 ns per operation. Both paths reported zero heap allocations per operation.

## Release workloads

We ran each binary five times per workload, rotating the order each round. All 60 processes passed. Every gotla result matched the baseline JSON. The candidate met both [TLA-006 limits](../../../docs/product.md#tla-006-performance) on all four workloads. A three-tool development comparison does not qualify a release.

Each cell shows median CPU milliseconds / wall milliseconds / peak RSS in MiB.

| Model | gotla `6c5acf8` | gotla with pruning | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| EWD840 | 7.035 / 9.159 / 6.58 | 6.678 / 8.035 / 6.59 | 5.391 / 8.039 / 4.36 |
| MCPaxosTiny | 154.090 / 154.999 / 10.02 | 153.686 / 155.166 / 10.05 | 159.028 / 161.132 / 7.19 |

The [public trials](production-controls.csv) include all timings. Blank idle percentages mean the host counters did not advance during that process. EWD840 wall time varied from 7.23 to 18.95 ms on `master` alone. Avoid inferring a general speedup from these small controls. Private evidence stays outside the repository.

## Reproduction

Use the [baseline procedure](README.md#how-to-repeat-the-measurements) on the same Apple M4 Max with macOS 26.5.1 and Go 1.27.5. Build the candidate with `go build -o gotla ./cmd/gotla` from `6c5acf8` plus the powerset changes. Its measured SHA-256 was `80c47250b0c3f687863f5838547ead9e325eae6a46ad7312aec7935c9fb0728e`. Use one worker and the original inputs for each process. Set `GOMEMLIMIT=2GiB` for gotla on `bosco` and use default memory settings for the release workloads.

Run `go test -run '^$' -bench 'Benchmark(GuardedSubsets|SubsetGuards)$' -benchmem -count 5 ./internal/optimize ./internal/eval` to isolate planning and execution. These benchmarks use synthetic inputs.
