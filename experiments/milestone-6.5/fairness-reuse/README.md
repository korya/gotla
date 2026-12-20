# Reusing generated transitions for fairness checks

The Elevator prototype saved 53.9% of CPU time against [master at 6d89cc5](https://github.com/korya/gotla/commit/6d89cc5bf28284c0171fea76490f468daf044329). It used 12.6% less CPU than Manyan 0.23.0. We mapped actions by hand for each model. These historical trials measure the prototypes.

The [automatic implementation](../generated-fairness/README.md) saved 53.2% CPU on Elevator Large in a separate comparison against the same baseline. The compiler identifies eligible actions without manual mappings.

## How to read the tables

Cells show separate medians of **CPU ms / elapsed ms / peak RSS MiB**. Each comparison uses the last prototype column before Manyan, or the last variant when Manyan is absent. Wins count rounds with less CPU than plain. We use unrounded measurements for comparisons.

- **plain** runs the original baseline at 6d89cc5. **manyan** runs the pinned release.
- **pgo** trains Go on twelve profiles of this same Elevator workload. It estimates the benefit of profile-guided compilation on its training model.
- **edge** records the generating action and its bound argument. It combines all actions for the same ordered pair of state IDs. It keeps the enabledness probes.
- **both** and **ext** also infer enabledness from outgoing changing steps. The experiment assumes exhaustive generation of each eligible action and a full state subscript.
- **lin** replaces repeated scans of a source’s successors with a table of action bits indexed by destination. It clears only touched entries after each source.

## ElevatorLivenessLarge

The [Elevator trials](elevator.csv) record seconds and MiB. The confirmation series rotates five builds across rounds 21 through 30.

| Model | States | plain | pgo | edge | both | manyan | CPU vs plain | Wins |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Elevator | 50653 | 1103.87 / 1107.73 / 38.51 | 1040.74 / 1044.52 / 39.16 | 739.14 / 742.43 / 37.23 | 508.56 / 512.21 / 37.12 | 581.98 / 585.68 / 31.27 | -53.9% | 10/10 |

The exploratory series used rounds 1 through 10. A separate compiler comparison used rounds 11 through 15.

| Model | States | plain | edge | both | manyan | CPU vs plain | Wins |
|---|---:|---:|---:|---:|---:|---:|---:|
| Elevator | 50653 | 1093.93 / 1101.41 / 38.56 | 733.73 / 733.32 / 37.09 | 494.48 / 494.38 / 37.16 | 567.65 / 570.96 / 31.25 | -54.8% | 10/10 |

| Model | States | plain | pgo | CPU vs plain | Wins |
|---|---:|---:|---:|---:|---:|
| Elevator | 50653 | 1099.14 / 1104.55 / 38.55 | 1038.66 / 1069.91 / 39.20 | -5.5% | 5/5 |

## Other configurations

The [twelve-round series](models.csv) includes six other models and ElevatorLivenessMedium. The largest gains came from models with several fairness actions. The four smallest original configurations took under five CPU milliseconds each. Startup and background work make small differences uncertain.

| Model | States | plain | ext | manyan | CPU vs plain | Wins |
|---|---:|---:|---:|---:|---:|---:|
| Readers | 21527 | 233.95 / 235.56 / 16.86 | 119.00 / 119.58 / 16.73 | 181.30 / 183.34 / 14.80 | -49.1% | 12/12 |
| Bridge | 3605 | 86.54 / 87.62 / 10.83 | 36.00 / 36.41 / 11.05 | 68.57 / 70.77 / 7.57 | -58.4% | 12/12 |
| Dining | 58 | 3.90 / 5.13 / 6.45 | 3.78 / 4.94 / 6.46 | 4.33 / 5.90 / 4.47 | -2.9% | 7/12 |
| Chang | 137 | 4.08 / 5.19 / 6.51 | 3.80 / 5.04 / 6.53 | 3.81 / 5.49 / 4.14 | -6.9% | 11/12 |
| Prisoners | 214 | 4.44 / 5.52 / 6.29 | 3.73 / 4.84 / 6.28 | 3.92 / 5.49 / 4.09 | -16.0% | 10/12 |
| Sync | 129 | 4.43 / 5.56 / 6.23 | 4.40 / 5.46 / 6.25 | 3.59 / 5.30 / 3.97 | -0.6% | 9/12 |
| Dining-12 | 12098 | 413.27 / 412.85 / 21.90 | 183.18 / 182.39 / 22.80 | 1875.19 / 1882.93 / 33.83 | -55.7% | 12/12 |
| Chang-5 | 5455 | 56.49 / 57.41 / 10.16 | 25.91 / 27.12 / 7.80 | 38.47 / 40.11 / 6.57 | -54.1% | 12/12 |
| Prisoners-8 | 17494 | 287.62 / 288.08 / 12.89 | 82.78 / 83.37 / 13.39 | 116.48 / 119.00 / 11.88 | -71.2% | 12/12 |
| Sync-11 | 2049 | 49.12 / 50.05 / 10.21 | 50.06 / 50.59 / 10.40 | 18.15 / 19.92 / 6.70 | +1.9% | 5/12 |
| Medium | 4122 | 85.84 / 86.18 / 12.09 | 40.79 / 41.76 / 12.10 | 75.81 / 78.14 / 14.39 | -52.5% | 12/12 |

The [six-round follow-up](linear.csv) compares the two ways of combining actions. Sync-11 generated 137,230 states with only 2,049 distinct states. The linear pass saved work on its wide adjacency lists. Some smaller lists cost slightly more.

| Model | States | plain | ext | lin | CPU vs plain | Wins |
|---|---:|---:|---:|---:|---:|---:|
| Readers | 21527 | 233.58 / 234.69 / 16.96 | 119.92 / 120.36 / 16.74 | 121.75 / 121.95 / 16.73 | -47.9% | 6/6 |
| Bridge | 3605 | 86.01 / 86.92 / 10.91 | 34.86 / 36.46 / 10.95 | 35.81 / 36.73 / 10.82 | -58.4% | 6/6 |
| Dining-12 | 12098 | 417.04 / 417.09 / 22.02 | 181.84 / 181.25 / 22.84 | 188.26 / 187.88 / 22.84 | -54.9% | 6/6 |
| Chang-5 | 5455 | 56.29 / 57.16 / 10.08 | 25.55 / 27.08 / 7.76 | 25.82 / 27.23 / 7.79 | -54.1% | 6/6 |
| Prisoners-8 | 17494 | 287.94 / 288.86 / 12.89 | 82.94 / 83.69 / 13.31 | 82.93 / 83.77 / 13.43 | -71.2% | 6/6 |
| Sync-11 | 2049 | 48.93 / 49.79 / 10.20 | 50.50 / 51.34 / 10.45 | 46.84 / 47.77 / 10.30 | -4.3% | 6/6 |

## Inputs and method

Use the [pinned examples](../../../testdata/compatibility/catalog.json) under specifications. Each name below identifies the directory and configuration stem. The module has the same stem except for Elevator.

| Key | Configuration | Enlarged variant |
| --- | --- | --- |
| Elevator, Medium | MultiCarElevator/ElevatorLivenessLarge and ElevatorLivenessMedium, module Elevator | None |
| Readers | ReadersWriters/MC | None |
| Bridge | SingleLaneBridge/MC | None |
| Dining | DiningPhilosophers/DiningPhilosophers | N from 5 to 12 |
| Chang | chang_roberts/MCChangRoberts | N from 3 to 5 |
| Prisoners | Prisoners/Prisoners | Extend p1 through p4 to p1 through p8, keeping p1 as counter |
| Sync | ewd840/SyncTerminationDetection | N from 7 to 11 |

Each process ran in a fresh directory on an Apple M4 Max with one worker. Go 1.27.5 builds used GOMEMLIMIT=2GiB. We rotated tool order and kept the same checks. CPU sums user and system time from wait4. Elapsed time uses a monotonic clock. Peak RSS comes from wait4. Idle readings may be zero over short intervals. Background activity affected some trials. These measurements do not establish [TLA-006 release qualification](../../../docs/product.md#tla-006-performance).

## Why this helps

Graph labeling accounted for 56.9% of the twelve merged Go profiles, including 41.7% for edges. The interpreter evaluated 614,173 concrete occurrences and 373,847 enabledness probes after cache hits. Reusing the binding that generated each edge avoids repeating those checks.

Sampling the Manyan release showed property searches and component checks. A separate instrumented build of [the matching C source](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L23914-L23923) confirmed the path. Its [normal form expansion](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L22768-L22773) encountered 1,024 × 8 terms against a 4,096 limit. It searched eight properties separately with 20 fairness actions.

| Manyan counter | Count |
| --- | ---: |
| State predicate requests / cache misses | 3,784,888 / 810,448 |
| Components examined / with internal edges | 139,660 / 61,558 |
| Concrete action tests / stuttering shortcuts | 329,856 / 321,867 |
| Enabledness probes / nested strong fairness searches | 509,505 / 32 |

Manyan [tests fairness within candidate components](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L21836-L21889). Its counters describe a different search order. Only the release binary contributed timings to the comparisons.

## Correctness and limits

The exhaustive trials matched master’s JSON and Manyan’s distinct state counts wherever we ran both tools. Diagnostic builds matched all predicate, enabledness, edge and stuttering labels. Large matched on 7,439,988 bytes and Medium on 454,050 bytes. A separate Medium variant required arrival at floor 99. Its exit status 1 and 29,384-byte temporal violation output matched master.

A general implementation must prove that each generating branch represents the full fairness action with identical bindings. Filtered successors can hide enabled actions. Multiple actions can reach the same destination. Missing evidence must trigger ordinary evaluation. Preserve diagnostic order and [TLA-013 through TLA-016](../../../docs/product.md#tla-013-progress-under-fairness-assumptions). The measurements cover selected mappings only. The model-specific overlays and instrumented binaries are outside this repository.
