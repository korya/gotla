# Quantified action experiments

See the [implementation results](implementation.md) for the final build and its independent comparisons.

The [blueprint](../../../docs/milestones/quantified-actions.md) separates repeated successor generation from label caching and identity lookups.
On 2026-12-20 a local Go overlay tested the dependency visitor on master `5ec849e`.
The probe collected guard and assignment inputs separately and handled a single key update.
It ran only on the fixtures below and omitted production eligibility checks.
The overlay remains local. These results support the design and do not qualify a release.

## Can the visitor distinguish the two roles?

The [raw trials](trials.csv) report user plus system CPU time from process launch through exit.
Each pair alternated launch order on an Apple M4 Max with Go 1.27.5 and one worker.
The probe printed the offset immediately after the selected `Each` to standard error. Zero means fallback.
Both builds returned identical JSON and exit codes for every pair.

| Case | Model or change to [Dispatch](Dispatch.tla) | Site | Master median ms | Probe median ms |
|---|---|---:|---:|---:|
| 0 | SyncTerminationDetection with N = 11 | 15 | 48.062 | 18.721 |
| 1 | [Bad](Bad.tla), missing second key | 5 | 2.455 | 2.439 |
| 2 | Dispatch unchanged | 6 | 44.834 | 9.170 |
| 3 | Replace `i > 0` with `j > 2` | 0 | 12.551 | 13.063 |
| 4 | Replace the update value `TRUE` with `(i = 2)` | 0 | 47.941 | 48.320 |
| 5 | Replace the update value `TRUE` with `(j > 2)` | 6 | 13.726 | 4.515 |

Each variant starts from the original module with its matching configuration.
Sync uses the [public module and configuration](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/ewd840) with only N changed.
Use `check MODULE.tla --config MODULE.cfg --workers 1 --json` for each binary.
Dispatch adds a third state variable, two guard instructions and a different assignment order.
Bad must report an evaluation error at the second guard lookup. Stopping after the first successful source incorrectly returned a pass.

## How often did the earlier prototypes help?

The earlier prototype recognized only a fixed action shape.
A separate [screen](screen.csv) used the [public pairs](../temporal/pairs.csv), one worker, a 15,000 state cap and a one second timeout per configuration.
Of 188 attempts, 98 passed, 14 reported violations, 67 were incomplete and nine were inconclusive.

Nine completed configurations used a prototype path. Only Sync used successor reduction.
Chang used identity lookup and projected scratch storage. Seven others used projected scratch storage alone.
This screen cannot estimate coverage of the proposed analysis.

The combined prototype used the original narrow reduction, worker scratch reuse, permutation caching and checked identity lookup.
The [combined trials](combined.csv) used one warmup and 15 rotating trials per binary with one worker on the same Mac.
Go used a 2 GiB memory limit. Each cell gives median CPU ms / wall ms / peak RSS MiB.

| Public model | Master | Combined | Manyan v0.23.0 |
|---|---:|---:|---:|
| Sync with N = 11 | 50.73 / 51.29 / 10.08 | 19.05 / 19.81 / 9.53 | 17.61 / 19.30 / 6.70 |
| [ChangRoberts](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/chang_roberts) with N = 5 | 56.92 / 57.85 / 10.20 | 48.98 / 49.92 / 8.48 | 38.87 / 41.04 / 6.64 |

Chang used MCChangRoberts and its matching configuration.
Identity lookup alone took 53.45 ms CPU. The other changes together took 52.11 ms.

An earlier [Chang screening run](chang-screen.csv) separated scratch reuse from caching.
It used the same machine and settings, with 14 measured rounds after one warmup.
The cache probe accepted direct projections. The proposal narrows eligibility to permutations.
The file omits two experimental variants that changed cancellation frequency.

| Variant | Median CPU ms |
|---|---:|
| Master | 56.76 |
| Scratch only | 54.74 |
| Cache only | 52.71 |
| Both | 51.25 |

The host was shared. Repeat small differences before drawing conclusions.

The combined trials use these variant names.

| Variant | Enabled changes |
|---|---|
| base | Merged master |
| g | Narrow reduction |
| i | Identity lookup |
| gfl | Narrow reduction, projected scratch reuse and permutation caching |
| gfli | All changes |
| manyan | Pinned reference binary |

The screen counts executed paths, including work before an incomplete outcome.
A projected cache setup does not imply a cache hit. Blank counters indicate missing results.
