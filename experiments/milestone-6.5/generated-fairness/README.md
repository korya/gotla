# Automatic reuse of generated transitions

The checker found all three target models without model-specific rules. It used 53.2% less CPU on Elevator Large, 46.5% less on ReadersWriters and 56.0% less on SingleLaneBridge than master. Each exceeded the [20% target](../../../docs/milestones/fairness-reuse.md) and used less CPU than Manyan. Manyan used less peak memory on all three. Against master, Bridge used 0.27 MiB more and the other two used less.

[Earlier experiments](https://github.com/korya/gotla/pull/65) selected actions by hand. Here the compiler matches whole branches of Next. For overlapping branches the graph combines all matching actions for each pair of states. This lets the checker skip both enabledness probes and repeated action tests while retaining the original trace.

## Whole processes

Cells give separate medians of **CPU ms / elapsed ms / peak RSS MiB**. The change column compares candidate CPU with the baseline. [Raw trials](production.csv) identify master at 6d89cc5 as `plain`, the optimized build at d4d45e3 as `auto` and Manyan 0.23.0 as `manyan`.

| Model | States | Master | Candidate | Manyan | Change |
| --- | ---: | ---: | ---: | ---: | ---: |
| Large | 50653 | 1140.681 / 1149.118 / 38.633 | 533.725 / 536.578 / 37.680 | 601.822 / 611.764 / 35.633 | -53.2% |
| Readers | 21527 | 239.433 / 240.998 / 17.133 | 128.019 / 128.524 / 16.945 | 188.668 / 192.146 / 14.984 | -46.5% |
| Bridge | 3605 | 88.100 / 89.047 / 10.625 | 38.743 / 40.141 / 10.899 | 69.452 / 71.612 / 7.625 | -56.0% |
| Dining | 58 | 4.623 / 5.746 / 6.406 | 4.450 / 5.429 / 6.476 | 4.805 / 6.548 / 4.508 | -3.7% |
| Chang | 137 | 4.779 / 5.669 / 6.476 | 4.784 / 5.662 / 6.492 | 4.251 / 5.853 / 4.172 | +0.1% |
| Prisoners | 214 | 4.955 / 6.075 / 6.196 | 4.279 / 5.449 / 6.274 | 4.098 / 5.939 / 4.133 | -13.6% |
| Sync | 129 | 4.888 / 6.088 / 6.054 | 5.053 / 5.913 / 6.101 | 3.934 / 5.888 / 4.031 | +3.4% |
| Dining-12 | 12098 | 426.610 / 427.154 / 22.039 | 430.011 / 431.836 / 22.148 | 1950.377 / 1963.729 / 33.461 | +0.8% |
| Chang-5 | 5455 | 57.595 / 58.767 / 10.039 | 57.569 / 58.974 / 10.094 | 39.374 / 41.335 / 6.719 | 0.0% |
| Prisoners-8 | 17494 | 292.011 / 293.228 / 12.930 | 92.538 / 93.292 / 13.078 | 118.055 / 120.816 / 11.954 | -68.3% |
| Sync-11 | 2049 | 51.722 / 52.919 / 10.015 | 52.168 / 53.010 / 9.960 | 18.538 / 20.447 / 6.734 | +0.9% |
| Medium | 4122 | 89.373 / 90.560 / 12.180 | 43.946 / 44.589 / 12.320 | 77.153 / 79.458 / 14.469 | -50.8% |
| YoYo | 26731 | 512.413 / 514.238 / 16.609 | 505.458 / 508.296 / 16.695 | 622.739 / 630.494 / 34.242 | -1.4% |
| Substring | 1007232 | 711.490 / 708.861 / 126.477 | 707.906 / 705.678 / 126.257 | 1264.397 / 1276.314 / 98.859 | -0.5% |

The enlarged Prisoners model saved 68.3% CPU. Dining-12, Chang-5 and Sync-11 used ordinary evaluation. CPU on those controls changed by less than 1% in either direction. Sync-11 and Chang-5 remain slower than Manyan. Treat sub-millisecond differences on tiny cases as inconclusive.

## Isolate the correctness fix

The [second series](corrected.csv) starts from `fixed` at fc08b1a, which corrects variable substitution through INSTANCE without enabling reuse. The speedups persist.

| Model | States | Fix alone | Candidate | Manyan | Change |
| --- | ---: | ---: | ---: | ---: | ---: |
| Large | 50653 | 1153.606 / 1161.823 / 38.594 | 538.913 / 541.060 / 37.094 | 604.648 / 610.195 / 34.398 | -53.3% |
| Readers | 21527 | 240.469 / 241.097 / 16.930 | 128.318 / 129.007 / 16.766 | 185.721 / 188.811 / 14.633 | -46.6% |
| Bridge | 3605 | 89.452 / 90.730 / 10.781 | 37.041 / 37.943 / 10.922 | 69.638 / 71.708 / 7.640 | -58.6% |

## Method

Use the [pinned examples](../../../testdata/compatibility/catalog.json) under specifications. Names below give directory and configuration stem. Use the matching module unless specified.

| Key | Input | Larger variant |
| --- | --- | --- |
| Large, Medium | MultiCarElevator/ElevatorLivenessLarge and ElevatorLivenessMedium, module Elevator | |
| Readers | ReadersWriters/MC | |
| Bridge | SingleLaneBridge/MC | |
| Dining | DiningPhilosophers/DiningPhilosophers | N from 5 to 12 |
| Chang | chang_roberts/MCChangRoberts | N from 3 to 5 |
| Prisoners | Prisoners/Prisoners | Extend p1 through p4 to p1 through p8, retaining p1 as counter |
| Sync | ewd840/SyncTerminationDetection | N from 7 to 11 |
| YoYo | YoYo/YoYoAllGraphs | |
| Substring | LeastCircularSubstring/MCLeastCircularSubstringMedium, module MCLeastCircularSubstring | |

Each series used six rounds on an Apple M4 Max with one worker, rotating tool order in fresh directories. Go 1.27.5 builds used GOMEMLIMIT=2GiB. Run `gotla check MODULE.tla --config MODEL.cfg --json --workers 1` and `manyan -workers 1 -config MODEL.cfg MODULE`. CPU sums user and system time from wait4. Elapsed time uses a monotonic clock. Peak RSS comes from wait4. All processes passed exhaustively with matching distinct counts. The two Go builds in each series returned identical JSON.

Separate instrumented runs compared graph labels and outcomes with master. Reuse was active on both Elevator sizes, Readers, Bridge and both Prisoners sizes. It stayed off on Dining-12, Chang-5 and Sync-11. All nine comparisons matched.

These are engineering measurements. [TLA-006 release qualification](../../../docs/product.md#tla-006-performance) requires separate evidence.

## Additional checks

Changing Elevator Medium to demand arrival at floor 99 produced a liveness violation with exit status 1 in both builds. The 454,050 bytes of labels and 29,384 bytes of JSON matched exactly with reuse active.

The [public controls](controls.csv) use the pinned TLA-006 inputs, five rotating rounds and the default Go memory limit. EWD840 took over 200 ms to launch and complete for each tool in the first round. All trials remain in the data. Its small CPU difference is too noisy to attribute to reuse.

| Model | States | Master | Candidate | Manyan | Change |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 302 | 7.972 / 11.115 / 6.750 | 7.017 / 8.135 / 6.828 | 6.022 / 9.014 / 4.375 | -12.0% |
| MCPaxosTiny | 3921 | 150.220 / 154.154 / 10.297 | 150.729 / 152.296 / 10.422 | 162.720 / 165.428 / 7.203 | +0.3% |
