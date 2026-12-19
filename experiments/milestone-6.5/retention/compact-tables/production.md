# Compact table measurements

The value pool and the graph now share [one implementation](../../../../internal/blocks/compact.go). Trace parents keep [stable addresses](../../../../internal/blocks/table.go). The [prototype study](README.md) explains the choice.

The five-round comparison met [TLA-006](../../../../docs/product.md#tla-006-performance) on all four release workloads. The reason to share storage is maintenance. The whole checker showed mixed changes in CPU time and memory.

## Comparing with master

Each cell gives median CPU milliseconds, elapsed milliseconds and peak RSS in MiB. The last column shows changes from master in the same order. Lower values indicate lower cost. The BPConProof row measures a capped search separately from completed models.

| Workload | Master | Candidate | Manyan | Change from master |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 6.51 / 7.84 / 6.48 | 6.41 / 7.49 / 6.52 | 5.13 / 6.37 / 4.39 | -1.6% / -4.4% / +0.5% |
| MCPaxosTiny | 152.75 / 154.80 / 9.83 | 152.16 / 153.04 / 10.05 | 158.35 / 161.26 / 7.16 | -0.4% / -1.1% / +2.2% |
| Ring | 55.90 / 56.10 / 22.12 | 58.18 / 62.34 / 22.17 | 52.95 / 57.00 / 64.53 | +4.1% / +11.1% / +0.2% |
| RingLarge | 305.62 / 308.59 / 86.23 | 287.71 / 287.37 / 86.58 | 277.54 / 283.57 / 213.03 | -5.9% / -6.9% / +0.4% |
| Counter | 198.27 / 198.90 / 34.11 | 192.57 / 193.26 / 34.11 | 160.94 / 163.41 / 40.16 | -2.9% / -2.8% / +0.0% |
| MCNanoSmall | 28.06 / 29.30 / 7.97 | 28.20 / 29.95 / 7.81 | 19.02 / 20.72 / 5.09 | +0.5% / +2.2% / -2.0% |
| BPConProof | 1,540.28 / 1,532.13 / 76.72 | 1,551.97 / 1,547.84 / 76.53 | No matching cap | +0.8% / +1.0% / -0.2% |
| SlushSmall | 1,382.64 / 1,383.14 / 28.47 | 1,387.00 / 1,388.64 / 28.42 | 919.60 / 923.38 / 19.73 | +0.3% / +0.4% / -0.2% |
| YoYoAllGraphs | 669.98 / 669.41 / 16.00 | 665.20 / 666.07 / 16.06 | 609.56 / 612.65 / 32.91 | -0.7% / -0.5% / +0.4% |

[Individual process samples](production-processes.csv)

## Repeat on short workloads

The 11.1% increase in elapsed time on Ring did not repeat. During the first measured round, the machine had under 4% idle CPU for both gotla runs on Ring. We kept those samples. A separate comparison used all six orders of the three tools four times each after warmup. On Ring the candidate used 1.6% more CPU and finished 0.2% sooner than master.

| Workload | Master | Candidate | Manyan | Change from master |
| --- | ---: | ---: | ---: | ---: |
| Ring | 57.26 / 58.34 / 22.08 | 58.18 / 58.25 / 22.16 | 51.84 / 54.95 / 64.52 | +1.6% / -0.2% / +0.4% |
| RingLarge | 305.21 / 305.06 / 86.22 | 299.48 / 300.13 / 86.53 | 284.00 / 291.88 / 209.30 | -1.9% / -1.6% / +0.4% |
| EWD840 | 6.54 / 7.51 / 6.55 | 6.42 / 7.43 / 6.54 | 5.05 / 6.64 / 4.41 | -1.8% / -1.1% / -0.2% |
| MCPaxosTiny | 153.77 / 154.57 / 10.08 | 152.53 / 153.51 / 10.03 | 159.61 / 161.52 / 7.18 | -0.8% / -0.7% / -0.5% |
| MCNanoSmall | 28.18 / 29.33 / 7.90 | 27.91 / 28.93 / 7.89 | 19.05 / 20.72 / 5.09 | -1.0% / -1.4% / -0.1% |

[Individual repeat samples](repeat-processes.csv)

## Full reference comparison

The release harness verified 228 reference trials and validated all 80 timed runs without gaps. The candidate also passed all 82 local and 90 full acceptance trials. Private measurements stay outside this repository.

These are the public workloads from the separate four-tool comparison. The three numbers per tool use the same units as above. Margins show how far the candidate stayed below the wall time and memory ceilings for each workload. We applied both limits before rounding. The narrow wall margin on EWD840 warrants caution on a shared machine.

| Workload | Candidate | Manyan | everystate | TLC | Wall margin, ms | RSS margin, MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 8.26 / 9.24 / 6.62 | 5.83 / 7.51 / 4.41 | 8.30 / 9.36 / 12.50 | 1,109.58 / 785.58 / 262.52 | 0.141 | 4.391 |
| MCPaxosTiny | 152.78 / 153.36 / 10.02 | 161.11 / 164.65 / 7.22 | 346.23 / 348.47 / 14.73 | 3,002.62 / 1,895.10 / 890.70 | 52.450 | 8.031 |

## Package comparisons

The 4,097-vertex graph needed about 21% fewer allocated bytes and six more allocations. Its 8,194 edges include a synthetic stutter at every vertex. Smaller final blocks account for the reduction in allocation volume at this size. The [size control](measurements.md#extra-packages) showed the same effect before sharing code. Total allocated bytes and peak process RSS measure different costs.

Each cell gives median nanoseconds, allocated bytes and allocations per operation. The percentage tracks time only. We alternated the order of the two builds over 12 rounds using 120 ms per benchmark sample.

| Benchmark | Master | Candidate | Change from master |
| --- | ---: | ---: | ---: |
| Walk | 6,557.00 / 22,968 / 24 | 6,528.00 / 22,968 / 24 | -0.4% |
| TinyRecord | 53.42 / 152 / 5 | 55.99 / 152 / 5 | +4.8% |
| Record | 6,445.00 / 32,728 / 20 | 6,265.50 / 32,728 / 20 | -2.8% |
| BlockRecord | 43,473.00 / 229,817 / 34 | 39,766.50 / 181,241.5 / 40 | -8.5% |
| Label | 7,783.00 / 1,552 / 4 | 7,891.00 / 1,552 / 4 | +1.4% |
| RetainedLookup | 486,493.00 / 0 / 0 | 488,114.00 / 0 / 0 | +0.3% |
| RetainedEntries/read | 30,510.50 / 0 / 0 | 30,211.00 / 0 / 0 | -1.0% |
| RetainedEntries/insert | 924,384.50 / 1,092,575.5 / 46 | 912,931.50 / 1,092,567 / 46 | -1.2% |
| RetainedEntries/rollback | 102,548.50 / 33,022 / 1 | 100,530.00 / 33,010.5 / 1 | -2.0% |
| RetainedEntries/tiny | 2,122.00 / 33,120 / 6 | 2,097.50 / 33,120 / 6 | -1.2% |
| Trace | 2,972.00 / 12,952 / 68 | 2,973.00 / 12,952 / 68 | +0.0% |
| CompactAppend | New | 22,296.00 / 82,634 / 22 | New |
| CompactRead | New | 4,741.50 / 0 / 0 | New |
| CompactRefill | New | 20,326.50 / 0 / 0 | New |

[Individual package samples](production-packages.csv) · [Repeat for the smallest graph and labeling](small.csv)

The smallest graph takes about two extra nanoseconds to construct. A separate 20-round repeat at 150 ms per sample gave 52.59 ns on master and 54.69 ns with shared storage. Labeling went from 7,729 to 7,792 ns in the repeat. The smallest graph still takes five allocations and 152 bytes. Keep this trade-off visible alongside the gains on larger graphs.

The three compact table benchmarks each operate on 8,193 records. Reads and refill after popping every record needed zero heap allocations. The graph workloads record 1, 512 and 4,097 vertices. The value benchmarks use 16,384 sets for reading, insertion and lookup, 4,097 for rollback and one for the smallest case.

## Method and checks

We built the [master tree](https://github.com/korya/gotla/tree/c43a9c6dda1716c5534ed93a6f396f46a43d45c4) and working tree on the same Apple M4 Max on 2026-12-18. Both builds used Go 1.27.5 and `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o gotla ./cmd/gotla`. Manyan was version 0.23.0. The host ran other workloads during the comparison.

| Executable | SHA-256 |
| --- | --- |
| Master | `f6f316290e3b23bdfef87cb6f84b9a9d78fbf0c4d1180fc4c741c3953b35f66c` |
| Candidate | `b162144523f561f76d43bb0404ffe4ac858a8a673355088ee0fab5e13210671b` |
| Manyan | `b1baebd1a32e9fc489ee3c41263dae5eba22938afe012cdcee82eda4e735ffde` |

Use the [same inputs and launch options](README.md#how-to-compare-the-builds). After one warmup per executable and model, we rotated the starting tool over five measured rounds with one worker. The process comparison records user plus system CPU time, elapsed time from launch through exit and peak RSS. Small differences on a shared machine need a repeat before drawing conclusions.

Both builds returned identical JSON on the public runs. We also compared the [joint CLI cases](../../../../docs/acceptance.md) for a pass, a limit, an action violation and a temporal violation. The temporal witness reaches `<<1024, {0, 1024}>>` and stutters there. Both builds reported `loop = 2`.

The BPConProof check stops at 500,000 states with exit 2. The pending checks alone cannot establish equivalent work. Two untimed builds produced the [same ordered digest](production-digests.txt) over parent links and state words at that count. Manyan has no matching limit for this comparison.\n