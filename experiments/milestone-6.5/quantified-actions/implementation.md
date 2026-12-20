# Quantified action measurements

The [implementation](../../../docs/milestones/quantified-actions.md) reduces repeated updates in Dispatch and Sync.
Chang benefits from projected fairness checks and identity lookups.

The comparison ran on 2026-12-20 on one Apple M4 Max with Go 1.27.5 and one worker per process.
The baseline was master `5ec849e`. The reference was the pinned Manyan v0.23.0 binary.
We rotated tool order and used identical configurations and properties within each workload.

CPU includes user and system time. Wall time includes startup. Peak RSS comes from wait4.
Each result gives median CPU ms / wall ms / peak RSS MiB.
The host was shared. Treat small differences as uncertain.

## Targets

The [target trials](targets.csv) exclude one warmup per binary.
Dispatch and Sync used twelve measured trials. Chang used twenty-one.
Go used a 2 GiB memory limit. Both checkers passed with matching distinct state counts.
The ordinary and optimized gotla binaries produced identical JSON.

| Model | Master | Combined | Manyan | CPU vs master |
|---|---:|---:|---:|---:|
| Dispatch | 47.63 / 48.91 / 6.68 | 11.21 / 12.77 / 6.70 | 14.87 / 17.01 / 3.92 | -76.5% |
| Sync-11 | 51.38 / 52.21 / 10.21 | 20.17 / 20.77 / 9.53 | 18.20 / 20.05 / 6.77 | -60.7% |
| Chang-5 | 57.31 / 58.16 / 10.22 | 49.15 / 50.40 / 8.50 | 38.91 / 40.83 / 6.61 | -14.2% |

Use [Dispatch](Dispatch.tla) with [its configuration](Dispatch.cfg).
Sync uses SyncTerminationDetection with N set to 11. Chang uses MCChangRoberts with N set to 5.
The [prototype report](README.md) links the pinned public modules.

## Independent changes

Development builds disabled unrelated optimizations through Go build overlays.
The reduction and identity builds kept the baseline fairness evaluator.
The scratch build kept ordinary label eligibility. The cache build allocated each projected frame separately.
The paired build enabled both fairness changes. These variants add no CLI flags.

| Model | Enabled changes | CPU ms / wall ms / RSS MiB |
|---|---|---:|
| Dispatch | reduction | 10.81 / 11.81 / 6.73 |
| Sync-11 | reduction | 20.04 / 20.87 / 9.62 |
| Chang-5 | scratch | 56.10 / 57.40 / 7.72 |
| Chang-5 | cache | 53.22 / 54.08 / 10.28 |
| Chang-5 | scratch and cache | 52.19 / 53.43 / 8.47 |
| Chang-5 | identity | 53.91 / 54.92 / 10.25 |

## Public release controls

The [control trials](controls.csv) use five launches per tool without a Go memory override.
Apply [TLA-006](../../../docs/product.md#tla-006-performance) to unrounded medians on each workload.
Private inputs and evidence stay outside the repository.

| Model | Master | Combined | Manyan | CPU vs master |
|---|---:|---:|---:|---:|
| EWD840 | 6.43 / 7.83 / 6.75 | 6.74 / 8.20 / 6.72 | 5.23 / 6.94 / 4.42 | +4.8% |
| MCPaxosTiny | 150.28 / 151.37 / 10.27 | 149.46 / 151.18 / 10.20 | 160.77 / 163.23 / 7.20 | -0.5% |

## Wider public checks

The [public sweep](sweep.csv) used three rotating launches per tool with a 2 GiB Go memory limit.
The target runs above give more precise estimates for Sync-11 and Chang-5.
All three binaries agreed on passing verdicts and state counts.

| Model | Master | Combined | Manyan | CPU vs master |
|---|---:|---:|---:|---:|
| Large | 535.41 / 536.18 / 38.20 | 529.57 / 529.95 / 37.41 | 596.29 / 604.80 / 36.09 | -1.1% |
| Readers | 127.72 / 127.81 / 16.91 | 128.51 / 138.62 / 17.02 | 183.09 / 185.95 / 14.84 | +0.6% |
| Bridge | 37.50 / 38.55 / 10.84 | 37.46 / 38.67 / 11.06 | 69.84 / 72.54 / 7.61 | -0.1% |
| Dining | 4.71 / 5.70 / 6.38 | 4.29 / 5.49 / 6.44 | 4.93 / 6.74 / 4.52 | -8.8% |
| Chang | 5.82 / 6.22 / 6.45 | 4.61 / 5.67 / 6.53 | 3.95 / 5.59 / 4.20 | -20.7% |
| Prisoners | 5.54 / 6.18 / 6.39 | 5.37 / 5.98 / 6.17 | 4.95 / 6.15 / 4.11 | -3.0% |
| Sync | 5.89 / 6.73 / 6.23 | 5.38 / 6.00 / 6.22 | 3.80 / 5.23 / 3.98 | -8.8% |
| Dining-12 | 426.07 / 425.21 / 22.19 | 425.82 / 426.15 / 22.02 | 1,940.95 / 1,948.96 / 35.17 | -0.1% |
| Chang-5 | 57.65 / 58.39 / 10.09 | 49.38 / 51.02 / 8.36 | 39.38 / 41.21 / 6.72 | -14.4% |
| Prisoners-8 | 92.53 / 93.24 / 13.30 | 93.45 / 94.19 / 13.31 | 117.97 / 120.12 / 11.78 | +1.0% |
| Sync-11 | 50.87 / 51.96 / 10.02 | 19.77 / 20.36 / 9.62 | 18.66 / 20.88 / 6.73 | -61.1% |
| Medium | 43.88 / 44.20 / 12.50 | 43.47 / 43.51 / 12.23 | 76.88 / 78.94 / 14.42 | -0.9% |
| YoYo | 502.73 / 502.33 / 16.67 | 505.02 / 506.56 / 16.73 | 621.28 / 631.94 / 40.05 | +0.5% |
| Substring | 707.42 / 703.34 / 125.70 | 718.23 / 714.36 / 125.27 | 1,268.63 / 1,275.80 / 98.84 | +1.5% |

## Repeated checks

We ran EWD840 another 30 times and [repeated](repeat.csv) Bridge, Dining and Substring nine times each.
These independent trials keep the original settings and leave the first medians intact.

| Model | Master | Combined | Manyan | CPU vs master |
|---|---:|---:|---:|---:|
| EWD840 | 7.75 / 8.27 / 6.75 | 7.71 / 8.31 / 6.80 | 6.39 / 7.72 / 4.42 | -0.5% |
| Bridge | 36.49 / 37.48 / 10.84 | 36.82 / 37.67 / 10.89 | 69.37 / 71.51 / 7.56 | +0.9% |
| Dining | 4.05 / 5.15 / 6.50 | 4.14 / 5.26 / 6.52 | 4.61 / 6.30 / 4.48 | +2.1% |
| Substring | 714.74 / 710.00 / 125.47 | 717.78 / 714.23 / 126.39 | 1,266.88 / 1,277.90 / 98.86 | +0.4% |

The EWD840 increase did not recur. Substring used 0.4% more CPU in the repeat and 1.5% more in the sweep.
Those measurements leave a small slowdown possible. The CLI selects the search adapter only for eligible models.

## Correctness checks

The final binary passed all 90 native acceptance trials.

The differential run compared 52 cases against master, including all 24 variable orders of Chang with N set to 4.
Exit status, diagnostics and JSON matched. On 47 completed graphs, the comparison also checked roots, state labels and ordered edges.
It collapsed repeated identical edges before comparing action IDs, destinations and fairness labels.
Permanent [CLI tests](../../../cmd/gotla/quantified_actions_test.go) cover failure order, limits and permuted fairness with local models.

| Binary | SHA-256 |
|---|---|
| master | `933fb7daa13dba72119a3400dd0e01764f503bf24286e25bbcc9ea848f4b1490` |
| combined | `bdb6605271ba08a0f37c27ec6ec1650432ec287b1f7d6f720296a3fa4f2cccee` |
| Manyan | `b1baebd1a32e9fc489ee3c41263dae5eba22938afe012cdcee82eda4e735ffde` |
