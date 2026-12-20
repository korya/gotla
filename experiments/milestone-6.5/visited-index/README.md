# Visited-state index experiments

Filtering by hash bits reduced the number of full row comparisons on DijkstraMutex by nearly half. The [design](../../../docs/milestones/visited-index.md) keeps exact equality and four bytes per slot.

The [production comparison](production.md) measures the final implementation separately from these prototypes.

## Whole processes

We measured temporary Go overlays on master `ac96033` on 2026-12-19. The [81 trials](trials.csv) used the [same five public configurations](../deferred-predicate-clearing/README.md#whole-processes) on an Apple M4 Max. Each tool ran serially with one worker in a fresh directory. We rotated the starting tool. Go 1.27.5 built gotla and each run used `GOMEMLIMIT=2GiB`. Manyan used the pinned 0.23.0 binary.

Every gotla process matched the saved master JSON exactly. Manyan matched the expected generated and distinct counts with an empty queue and no error. This comparison leaves the [TLC count discrepancy](../recheck-33/dijkstra.md) open. These diagnostics do not qualify a release.

Each row reports medians across the indicated runs. CPU is user plus system time from wait4. Wall time uses a monotonic clock. RSS is peak resident memory per process. Negative changes mean reductions. The last column counts rounds with less CPU than master.

| Model | Build | Runs | CPU s | Wall s | Peak MiB | CPU change | Wall change | RSS change | CPU wins |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Dijkstra | base | 5 | 113.601 | 113.835 | 784.078 | – | – | – | – |
| Dijkstra | combined | 5 | 109.786 | 110.381 | 701.594 | -3.36% | -3.03% | -10.52% | 5 |
| Dijkstra | manyan | 5 | 80.584 | 81.128 | 1201.453 | – | – | – | – |
| Substring | base | 5 | 2.232 | 2.222 | 138.234 | – | – | – | – |
| Substring | combined | 5 | 2.174 | 2.163 | 137.969 | -2.61% | -2.67% | -0.19% | 5 |
| Substring | manyan | 5 | 1.258 | 1.277 | 98.812 | – | – | – | – |
| Elevator | base | 5 | 1.592 | 1.594 | 35.375 | – | – | – | – |
| Elevator | combined | 5 | 1.586 | 1.587 | 35.281 | -0.35% | -0.44% | -0.27% | 3 |
| Elevator | manyan | 5 | 0.576 | 0.581 | 33.719 | – | – | – | – |
| YoYo | base | 5 | 0.658 | 0.658 | 15.922 | – | – | – | – |
| YoYo | combined | 5 | 0.655 | 0.655 | 15.984 | -0.44% | -0.51% | +0.39% | 3 |
| YoYo | manyan | 5 | 0.605 | 0.607 | 32.188 | – | – | – | – |
| bosco | base | 5 | 69.884 | 69.968 | 66.766 | – | – | – | – |
| bosco | combined | 5 | 68.943 | 69.335 | 67.094 | -1.35% | -0.90% | +0.49% | 5 |
| bosco | manyan | 5 | 139.510 | 139.852 | 62.375 | – | – | – | – |

### Matched Dijkstra comparisons

Peak RSS varied substantially on Dijkstra. Both builds use four bytes per index slot. The measured medians do not establish a memory saving.

The first three rounds also tested filtering alone and rebuilding alone. Filtering accounted for most of the improvement. The difference between filtering and the combination was small and changed sign across trials. The combined version avoids decoding old slots during growth. Its probe helper returns the decoded ID directly. The isolated filter stored a pending tag on misses, so the comparison also includes that implementation difference.

| Model | Build | Runs | CPU s | Wall s | Peak MiB | CPU change | Wall change | RSS change | CPU wins |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Dijkstra | base | 3 | 113.448 | 113.835 | 784.078 | – | – | – | – |
| Dijkstra | tag | 3 | 109.590 | 110.121 | 797.141 | -3.40% | -3.26% | +1.67% | 3 |
| Dijkstra | seqvacant | 3 | 112.338 | 112.908 | 723.594 | -0.98% | -0.81% | -7.71% | 3 |
| Dijkstra | combined | 3 | 109.786 | 110.381 | 789.109 | -3.23% | -3.03% | +0.64% | 3 |

## Why lookups matter

The [Dijkstra CPU profile](profile.csv) on master attributed 35.81% of samples to compact interning and 19.48% to Store.find. Inlined row equality accounted for 14.91% and growth for 1.09%. These costs overlap. Samples identify work but cannot establish hardware cache misses.

Each profile covers one complete check. The equality column includes all calls comparing word slices. A zero means the profiler recorded no samples there. Short profiles give only rough estimates.

A separate instrumented build counted occupied probes and equality checks.

| Ordinary Dijkstra lookups | Master | Combined |
| --- | ---: | ---: |
| Occupied slots examined | 215,445,925 | 215,445,925 |
| Full comparisons | 215,445,925 | 113,964,775 |
| Equal rows | 112,869,204 | 112,869,204 |
| Unequal rows compared | 102,576,721 | 1,095,571 |

Sum the wide and one-word lookup rows in [master counters](baseline-probes.csv). The [combined counters](candidate-probes.csv) count comparisons after the tag test. Both include conversion and retries following growth. Rebuilding visits known distinct rows, so the candidate skips equality checks during that phase.

[Manyan checks two high fingerprint bits](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13413-L13481) before retrieving a full fingerprint. It [grows near half occupancy](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13706-L13732). Its [successor path](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L15560-L15574) uses a matching fingerprint to identify a state. Gotla still compares every word of each candidate that survives the filter.

## Isolated replay

We recorded each one-word Intern call during Dijkstra exploration, including conversion. Each record stores the little-endian key, returned ID and insertion flag in 8, 4 and 1 bytes respectively. We replayed 146,018,023 operations against an empty store and verified every ID and flag, ending with 33,288,512 distinct rows. The [75 replays](replay.csv) exclude file reads from CPU time. They include record decoding, comparisons with expected results and table growth.

Each series ran three rotating rounds. Parallel processes shared the machine, so compare only large effects within a series. Replay omits successor evaluation, invariant checks and interleaved graph access. It cannot predict the percentage change for the CLI.

| Series | Layout | CPU s | Change vs series baseline |
| --- | --- | ---: | ---: |
| 1 | base | 11.982 | +0.0% |
| 1 | dense | 13.709 | +14.4% |
| 1 | group | 17.328 | +44.6% |
| 1 | grouptag | 11.129 | -7.1% |
| 1 | inline | 9.200 | -23.2% |
| 1 | low | 11.573 | -3.4% |
| 1 | seq | 11.693 | -2.4% |
| 1 | seqvacant | 11.303 | -5.7% |
| 1 | tag | 9.174 | -23.4% |
| 1 | tag2 | 10.356 | -13.6% |
| 1 | tagseqvacant | 8.250 | -31.1% |
| 1 | vacant | 11.628 | -3.0% |
| 2 | base | 12.213 | +0.0% |
| 2 | grouptagswar | 9.214 | -24.6% |
| 2 | grouptagswarseq | 9.260 | -24.2% |
| 2 | tagdenseseqvacant | 9.548 | -21.8% |
| 2 | tagdirectseqvacant | 8.464 | -30.7% |
| 2 | taglowseqvacant | 8.736 | -28.5% |
| 2 | tagseq | 8.668 | -29.0% |
| 2 | tagseqvacant | 8.637 | -29.3% |
| 2 | tagvacant | 9.138 | -25.2% |
| 3 | base | 12.445 | +0.0% |
| 3 | combined | 8.292 | -33.4% |
| 3 | filtered | 8.688 | -30.2% |
| 3 | tagseqvacant | 8.777 | -29.5% |

The names describe the changes from the baseline. Concatenated names combine those changes.

- **tag2** uses two high hash bits where available. **tag** uses every spare bit. Both require exact row comparison on a tag match.
- **inline** stores a complete one-word key beside the ID. Alignment increases the slot size to 16 bytes.
- **low** grows at three eighths occupancy. **dense** grows at two thirds. Master grows at half occupancy.
- **group** scans groups of eight IDs with one control byte per lane. **grouptag** adds seven hash bits. **swar** tests the eight control bytes together with integer operations.
- **seq** rebuilds in ascending ID order. **vacant** reinserts known distinct rows at the first empty slot. **direct** specializes single-word equality and addressing.
- **filtered** uses the final probe helper and reinserts in old slot order without equality checks. **combined** uses that helper and reinserts in ID order. Neither needs a pending tag field.

The simpler four-byte filter matched the benefit of inline keys without widening the table. Group scanning alone increased CPU. The faster group variant needed more metadata and extra bit operations.

## Correctness

The combined overlay passed the store, search and temporal race tests, the CLI package and all 90 native acceptance trials. Separate tests exercised equal hashes, wraparound, cancellation and ID masks up to 33 address bits. The mask test used arithmetic only for oversized tables. Four violation fixtures matched master JSON for invariants, action properties, deadlock and fair loops across packed storage fallback.
