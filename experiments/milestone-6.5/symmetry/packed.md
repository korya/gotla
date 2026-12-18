# Concrete representatives in blocks

At one million KVS Large states, the [packed store](../../../docs/milestones/packed-representatives.md) cut median peak RSS from 178.80 to 102.94 MiB (42.4%). CPU time changed by 0.1%. Both searches stopped at the state limit with all checks pending.

## Production results

On 2026-12-18 we compared `6229897` with the [packed store](../../../internal/store/representatives.go) and pinned Manyan 0.23.0. The [85 trials](production-trials.csv) ran in five rounds on an Apple M4 Max with Go 1.27.5. We rotated the tools and ran one process at a time with one worker. Use the [same inputs, build flags and measurement commands](renaming.md#reproduction).

Each cell in the two search tables shows median **CPU seconds / elapsed seconds / peak RSS in MiB**. CPU includes user and system time. One million-state trial overlapped a short package test. The Mac was busy during round five.

### Completed searches

All three tools passed and agreed on distinct counts. Both gotla builds returned identical JSON. Manyan used less time and memory on all three inputs. These workloads sit outside the [TLA-006 release suite](../../../docs/product.md#tla-006-performance).

| Input | Distinct | Baseline | Packed | Manyan |
| --- | ---: | ---: | ---: | ---: |
| KVS Large reduced | 36,720 | 0.651 / 0.657 / 14.69 | 0.638 / 0.640 / 12.77 | 0.241 / 0.244 / 5.31 |
| KVS Medium reduced | 65,520 | 1.114 / 1.113 / 18.98 | 1.112 / 1.114 / 14.00 | 0.418 / 0.423 / 6.05 |
| MultiPaxos Small | 343,796 | 7.237 / 7.787 / 82.62 | 7.174 / 7.188 / 59.16 | 4.135 / 4.173 / 39.78 |

### Original configurations at equal limits

The packed store used less peak memory at every tested limit. These comparisons measure the cost of reaching the limit. They establish no verdict on the original configurations. Manyan has no equivalent cap for these runs.

| Input | State limit | Baseline | Packed | RSS reduction |
| --- | ---: | ---: | ---: | ---: |
| KVS Large | 400,000 | 4.690 / 4.728 / 77.06 | 4.648 / 4.670 / 53.31 | 30.8% |
| KVS Medium | 400,000 | 3.683 / 3.831 / 73.02 | 3.690 / 4.218 / 45.14 | 38.2% |
| MultiPaxos | 400,000 | 10.929 / 10.929 / 198.05 | 11.065 / 11.312 / 183.91 | 7.1% |
| KVS Large | 1,000,000 | 13.083 / 13.631 / 178.80 | 13.098 / 13.555 / 102.94 | 42.4% |

All 40 capped runs returned exit 2 with `state-limit` and zero completed checks. The JSON matched byte for byte at each workload and limit. Both KVS configurations left `TypeInvariant`, `TxLifecycle` and `deadlock` pending. MultiPaxos left `TypeOK`, `Linearizability` and `deadlock` pending.

Median CPU changes ranged from −2.0% to +1.2% across the seven comparisons. Excluding round five, the range was −1.4% to +1.3%. Peak RSS still fell on every input and Manyan still led on completed searches. These results support a memory improvement. They do not establish a speedup.

KVS Medium at 400,000 states took 10.1% longer by wall time with only a 0.2% CPU increase. A [separate five-round repeat](production-recheck.csv) alternated the two builds on that input. The Mac ran much more slowly during the repeat. The medians were 21.283 / 21.121 / 74.53 for the baseline and 20.900 / 21.042 / 45.94 for packed. The wall time difference did not recur. Keep these trials separate from the main series.

### Storage costs

The [store benchmarks](../../../internal/store/representatives_test.go) measure batches of 16,384 two-word states. Each admission batch starts with a fresh store. The lookup benchmark reads and checks each row in order after setup. Mixed batches alternate between identity and renamed winners.

The storage tables show baseline → packed medians. Lookups allocated nothing in either build. The Mac was still slow during these [paired benchmarks](production-benchmarks.csv). Use the timings to compare the two layouts within this batch.

| Winners | Admission ms/batch | Bytes allocated/batch | Allocations/batch | Lookup ns/row |
| --- | ---: | ---: | ---: | ---: |
| Identity | 6.555 → 5.237 | 2,334,978 → 678,721 | 68 → 65 | 18.25 → 21.16 |
| Mixed | 7.457 → 6.052 | 2,465,787 → 875,717 | 8,260 → 80 | 18.06 → 25.87 |
| Renamed | 7.977 → 6.616 | 2,596,856 → 1,006,786 | 16,452 → 82 | 18.34 → 29.64 |

Copy only `BenchmarkRepresentatives` and its required imports into the baseline. Compile each layout with `go test -c -o "$OUT/store.test" ./internal/store`. Run the following command five times per layout, alternating the order between rounds.

```sh
"$OUT/store.test" -test.run '^$' -test.bench '^BenchmarkRepresentatives$' -test.benchmem -test.benchtime=250ms
```

Reading the index adds a block calculation. Reading a saved row adds a second one. Admission avoids copying the growing slice of headers and allocating each saved row separately.

The [memory samples](production-memory.csv) use the [diagnostic method](#comparison-method) at 400,000 states. Reserved space includes both representative arrays and their block directories. Allocation counts and live heap cover the whole Go process. We measured them separately from the timing runs.

| Input | Saved rows | Reserved MiB | Allocations | Live heap MiB |
| --- | ---: | ---: | ---: | ---: |
| KVS Large | 326,024 | 22.49 → 14.04 | 328,047 → 2,184 | 50.24 → 39.29 |
| KVS Medium | 218,850 | 18.40 → 9.97 | 220,699 → 1,984 | 43.75 → 33.64 |
| MultiPaxos | 317,111 | 22.15 → 13.73 | 400,467 → 83,526 | 153.33 → 142.49 |

Spare capacity can outweigh the index savings just after a block grows, especially on wide states. In a separate probe, every state needed a saved row. Immediately after allocating the first 4,096-row block at 4,081 states, five-word rows reserved 271 → 352 KiB. With 128 words per row, capacity rose from 4.09 to 8.02 MiB. Once that block filled at 8,176 states, the same wide rows used 8.18 → 8.02 MiB. These figures count reserved capacity, including empty slots.

### Replay and identity

Both builds reproduced the [three forced violations](renaming.md#correctness-and-remaining-costs) byte for byte. Instrumented builds also matched all three [ordered digests](#correctness-evidence) across 102,689 insertions per build, including duplicates. The [growth tests](../../../internal/store/symmetry_test.go) retain old views across scratch resets. The [CLI case](../../../cmd/gotla/finite_test.go) checks a concrete 51-state trace and a 49-state limit.

The [repository checks](../../../AGENTS.md#check-a-change) and store race tests passed. All 82 local trials and all 90 full-suite trials passed. The full suite used a byte-identical rebuild of the measured candidate.

The remaining sections describe the earlier prototypes.

## Matched searches

The [167 prototype trials](packed-trials.csv) record process CPU, elapsed seconds and peak resident memory. Each table cell gives the median CPU seconds, wall seconds and peak MiB in that order. Every capped run stopped incomplete with exit 2 and cause `state-limit`. The trial log records pending and completed checks from gotla JSON. Manyan reports no such lists, so its fields stay empty.

| Original input | Limit | Runs per build | Baseline | Packed |
| --- | ---: | ---: | ---: | ---: |
| KVS Large | 400,000 | 5 | 4.586 / 4.569 / 76.75 | 4.592 / 4.619 / 53.27 |
| KVS Medium | 400,000 | 5 | 3.589 / 3.603 / 72.61 | 3.601 / 3.654 / 45.30 |
| MultiPaxos | 400,000 | 5 | 10.762 / 10.758 / 198.67 | 10.819 / 11.143 / 190.12 |
| KVS Large | 1,000,000 | 3 | 13.055 / 13.282 / 178.84 | 13.247 / 13.833 / 103.75 |
| KVS Large, isolated | 400,000 | 4 | 4.658 / 4.681 / 76.93 | 4.602 / 4.615 / 53.47 |

The smaller inputs finished with matching passes and distinct counts in five trials per build. Manyan has no equivalent state cap in these experiments.

| Completed check | Distinct | Baseline | Packed | Manyan 0.23.0 |
| --- | ---: | ---: | ---: | ---: |
| KVS Large reduced | 36,720 | 0.636 / 0.639 / 14.84 | 0.646 / 0.660 / 12.75 | 0.242 / 0.246 / 5.30 |
| KVS Medium reduced | 65,520 | 1.115 / 1.130 / 18.86 | 1.101 / 1.117 / 14.17 | 0.414 / 0.416 / 6.08 |
| MultiPaxos Small | 343,796 | 7.070 / 7.102 / 83.75 | 7.147 / 7.342 / 61.17 | 4.060 / 4.079 / 39.78 |

## Comparison method

The `baseline` build used PR #50 head `7272d3b`. Its tree matches merged `6229897`. The `12a5e8e` rows measure the previous revision separately. Go overlays replaced only `internal/store/symmetry.go` for the storage prototypes.

- `refs` blocks the slice headers and still allocates individual extra rows.
- `packed` uses a four-byte index per state and flat blocks for extra rows.
- `bitmap` indexes the same flat rows with one bit per state and a cumulative count per 64 IDs.

Use the [inputs, builds and measurement commands](renaming.md#reproduction) with Go 1.27.5 on an Apple M4 Max. Each process used one worker, a 60-second deadline and a 2,048 MiB ceiling. The `cap` and `million` series used original inputs. The `complete` series used smaller inputs. Some batches overlapped, so small timing differences need replication. The `solo` series alternated the two builds after the other batches ended.

The [memory diagnostic](packed-memory.csv) sampled each layout once at the 400,000-state limit. It forced collection with the store reachable and read Go runtime memory statistics. Allocations include all Go heap work since startup. Index and row sizes count backing capacities, including block directories and excluding allocator rounding. These figures measure different quantities from process RSS.

## Correctness evidence

The baseline and all prototypes produced the same ordered SHA-256 digest per workload through 8,193 admitted states. Each successful insertion contributed the ID, freshness flag and rendered values of the candidate, canonical row and first concrete representative. The totals include duplicates.

| Input | Insertions | Digest |
| --- | ---: | --- |
| KVS Large | 41,504 | `2f8a0a14cf8d0341c5b0c412bcfae5bca3f8a7ddd9d2c311c96bb04738dd0dc4` |
| KVS Medium | 43,023 | `16ffc02097a6078c4db01f5de6bf8a993e12a287e69251df960930651505fd60` |
| MultiPaxos | 18,162 | `98271d0bdc0873f3b6cda76bcf9152d92571d1054e21ac56544a47b442f55b39` |

All prototypes reproduced the [three forced safety violations](renaming.md#correctness-and-remaining-costs) byte for byte. These diagnostics add no independent TLC verification or release qualification.

### Growth probe

A separate test held every returned view while adding 16,387 distinct states per pattern. The patterns included all identity winners, all renamed winners, long gaps, boundary positions and mixed winners. The test reset scratch after each insertion. At capacity it rejected a fresh state, then revisited duplicates in reverse order.

Held views and fresh lookups preserved the original atom and nested integer. Each view’s capacity equaled the row width. At selected positions the test checked all six image visits, the identity first and the integer in every image. It sampled zero-based offsets 0 and 1 in each 4,096-state interval and the final offset of each 64-state interval. The packed prototype passed these checks under the race detector on `6229897`.
