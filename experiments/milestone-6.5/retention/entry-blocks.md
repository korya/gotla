# Retained value metadata on large searches

The [value pool](../../../docs/milestones/value-entry-blocks.md) now stores metadata in blocks of 1,024 entries. Growth no longer needs a second copy of the full table. The cost is an additional lookup when reading a retained value.

## Production results

On 2026-12-18 we compared master `1c67ea8` with the implementation in [entries.go](https://github.com/korya/gotla/blob/c43a9c6dda1716c5534ed93a6f396f46a43d45c4/internal/value/entries.go) on the same Apple M4 Max. Both builds used Go 1.27.5, `CGO_ENABLED=0`, `-trimpath` and `-buildvcs=true`. See [reproduction](#reproduction) for inputs, worker count and process limits.

Each cell shows median CPU seconds / elapsed seconds / peak RSS in MiB. The [80 process trials](entry-production.csv) used five rounds per configuration, rotating the build order. CPU includes user and system time. Elapsed time includes launch. We measured one checker process at a time with `wait4`.

### Equal state limits

| Configuration | State limit | Master | Blocks |
| --- | ---: | ---: | ---: |
| BPConProof | 8,117,055 | 33.9935 / 33.8737 / 2,276.31 | 34.1930 / 34.3799 / 1,569.59 |
| MCNanoLarge | 1,000,000 | 10.1326 / 10.0614 / 348.22 | 10.1648 / 10.1722 / 305.73 |

**Median peak RSS fell 31.0% on BPConProof and 12.2% on MCNanoLarge.** All five BPConProof runs with blocks peaked between 1,559 and 1,645 MiB. Master peaked between 2,211 and 2,290 MiB. Median CPU rose 0.6% and 0.3% respectively.

Both builds returned byte-identical JSON within each model. Every run stopped incomplete with exit 2 and `state-limit`. Neither model has an exhaustive verdict here. Manyan has no equivalent cap.

### Exhaustive checks

| Configuration | Distinct states | Master | Blocks | Manyan 0.23.0 |
| --- | ---: | ---: | ---: | ---: |
| MCNanoSmall | 3,003 | 0.0294 / 0.0316 / 9.42 | 0.0289 / 0.0293 / 9.27 | 0.0197 / 0.0214 / 5.09 |
| SlushSmall | 274,678 | 1.3699 / 1.3709 / 36.19 | 1.3848 / 1.3855 / 35.53 | 0.9300 / 0.9342 / 19.73 |
| TLCSailfish2 R=1..2 | 1,143 | 0.0291 / 0.0306 / 7.53 | 0.0295 / 0.0302 / 7.56 | 0.0307 / 0.0326 / 4.70 |
| TLCSailfish2 R=1..3 | 560,415 | 28.0310 / 28.1449 / 160.69 | 28.3883 / 28.4449 / 121.30 | 29.7936 / 29.9388 / 90.16 |

All tools passed with matching state counts. The two gotla builds produced identical JSON. The larger Sailfish control used 24.5% less resident memory with blocks. It took 1.3% more CPU and 1.1% more elapsed time than master.

Both Sailfish controls finished faster than Manyan on median elapsed time. Manyan finished faster on MCNanoSmall and SlushSmall and used less memory on all four controls. These diagnostics do not qualify a release under [TLA-006](../../../docs/product.md#tla-006-performance).

We used a separate copy of `TLCSailfish2.tla` for each range of `R` and preserved the original configuration and checks. Both copies used `GOMEMLIMIT=512MiB` and a 2,048 MiB guard. The larger control had a 180-second deadline.

### Cost of the extra lookup

The [package trials](entry-production-benchmarks.csv) used the same benchmark functions on both layouts. Each cell shows median ns / allocated bytes / allocations per batch. We alternated builds over five rounds with one second per benchmark.

| Benchmark | Master | Blocks |
| --- | ---: | ---: |
| `RetainedEntries/read` | 23,914 / 0 / 0 | 30,245 / 0 / 0 |
| `RetainedEntries/insert` | 1,260,383 / 4,475,683 / 173 | 1,095,636 / 2,013,312 / 181 |
| `RetainedEntries/rollback` | 247,355 / 32,984 / 1 | 264,742 / 32,893 / 1 |
| `RetainedEntries/tiny` | 1,911 / 33,048 / 6 | 1,977 / 33,184 / 7 |
| `RetainSets` | 1,665,201 / 1,961,555 / 126 | 1,639,793 / 1,464,890 / 127 |

Inserting 16,384 singletons took 13.1% less time and allocated 55.0% fewer bytes. Rolling back batches of 4,097 took 7.0% longer. The single insertion took 3.5% longer and added one allocation. A separate capacity probe reproduced the [reserved slot counts](#reserved-capacity) through every rollback and refill.

Reading 16,384 singleton sets took 26.5% longer, about 0.39 ns extra per read. The arm64 code checks the live count and loads the block before accessing the slot. The old code indexed a single slice.

To measure how often this matters, separate untimed builds counted ordinary reads in `Pool.stableItems` before the block lookup. Both checks still produced identical JSON.

| Workload | Ordinary reads | Estimated extra read time | Observed median CPU increase |
| --- | ---: | ---: | ---: |
| SlushSmall | 37,731,048 | 14.6 ms | 14.9 ms |
| TLCSailfish2 `R=1..3` | 1,178,802,078 | 455.5 ms | 357.3 ms |

The estimate multiplies the count by the unrounded per-read difference. It shows the scale of the overhead. Access patterns, allocation savings and collection costs differ between whole searches and the benchmark.

### Verification

Separate instrumented runs reproduced all seven [ordered digests](#identity-audit) on master and the integrated build. This includes 8,113,311 retained entries on BPConProof and 1,426,271 on MCNanoLarge. The incomplete JSON alone cannot establish equal work.

The [package checks](../../../AGENTS.md#check-a-change), focused CLI scenarios and race tests for value, store and evaluator passed. The local suite passed 82 of 82 trials. The full suite passed 90 of 90 with the measured candidate. A fresh build with the same flags produced an identical binary.

The [entry table tests](https://github.com/korya/gotla/blob/c43a9c6dda1716c5534ed93a6f396f46a43d45c4/internal/value/entries_test.go) exercise growth, removal and reuse. The [store test](../../../internal/store/composite_test.go) rejects 100 fresh rows while allowing duplicates at capacity. The [CLI case](../../../cmd/gotla/finite_test.go#L388-L417) verifies the complete search, the pending checks and the exact counterexample.

## Prototype evidence

The following sections describe the earlier probes. They used Go overlays outside the checkout at `1c67ea8`.

## Why revisit metadata?

The [earlier Sailfish experiment](README.md#three-round-sailfish) favored direct metadata access and shared payload blocks. BPConProof puts more pressure on metadata. The [survey](../reassessment/README.md#where-exploration-stops) saw the process exceed 2 GiB with 8,117,055 states at the last sample.

A diagnostic run at that cap found 8,113,311 retained composites. The checker stored six words per state. Five variables matched the initial state in 8,089,995 rows. The remaining variable stores a set of messages.

| Sampled live heap after forced collection | MiB |
| --- | ---: |
| Entry array | 385.55 |
| Value hash index | 294.62 |
| Value payloads | 168.15 |
| State rows and their index | 433.95 |
| Parent links | 75.19 |

The peak crossed the threshold during a single append. Immediately before retained entry 8,085,505, the backing array reserved 308.44 MiB. The next array reserved 385.55 MiB. The process high-water mark rose from 1,979.47 to 2,209.88 MiB without a collection.

These numbers come from a separate instrumented run. To repeat it, sample `getrusage` before and after that append in `Pool.Keep`. For the heap profile, force collection at the rejected insertion and keep search data reachable through the snapshot.

A preliminary fixed-block probe used 4,096 slots even in the first block. At the same cap, ordered digests matched for rows, parents and retained values. Without a cap the monitor still stopped that probe above 2 GiB. Manyan reached the 180-second deadline. Neither stop established a verdict.

## Layout comparison

Each layout preserves the payload blocks and the value hash index. The [process trials](entry-trials.csv) and [package benchmarks](entry-benchmarks.csv) use these names.

| Build | Entry storage |
| --- | --- |
| `base` | Single growing metadata slice from `1c67ea8`. |
| `b1024` and `b4096` | Start with four slots. Double the first block to the indicated size. Add fixed blocks thereafter. Reuse cleared blocks after rollback. |
| `trim` | As `b1024`, but release all except one unused block after rollback. Package probes only. |
| `guarded` | As `b1024`, with an explicit read check against the live count. The implementation follows this design. |

**A logical bounds check matters.** A negative probe saved a singleton set handle, rolled back to zero and read the invalid handle before reuse. The baseline rejected the index. The unchecked 1,024-slot prototype returned an empty slice. The guarded prototype rejected the index.

This internal misuse probe does not change the CLI error contract. After reuse, only correct cache invalidation prevents stale reads.

The guarded layout passed the value, store and evaluator package tests. The value and store tests also passed under the race detector. A separate probe forced collision chains and packed relations around positions 1,024, 2,048 and 4,096. It held an earlier tuple view, rolled back, reassigned a packed handle and checked the original borrowed value. Further probes grew through 8,193 entries and checked cleared slots, stable full blocks and reuse after rollback to zero.

The [existing CLI case](../../../cmd/gotla/finite_test.go#L388-L417) gave identical JSON on the baseline and all three process prototypes. It passed at 1,025 states, stopped incomplete at 1,000 and reproduced the three-state `NoReturn` violation.

A store probe forced all state hashes into one bucket. It filled 512 rows with 1,024 entries and rejected 100 new nested rows. Both builds preserved the borrowed candidates, retained count and first and last rows after each refusal.

## Identity audit

**The baseline and guarded prototype reached the same ordered data at each cap.** The incomplete JSON omits the admitted count. Separate instrumented runs captured these SHA-256 digests after the first capacity refusal and rollback. Both builds produced every digest below. The process measurements exclude this instrumentation.

| Model | Stream | Count | Shared SHA-256 |
| --- | --- | ---: | --- |
| BPConProof | parents | 8,117,055 | `3ce9c403b906280ccdc56e1485482ef78366e88018220adbc13a80313e0bf26a` |
| BPConProof | keys | 8,117,055 | `cd6142de78af282730280bcf2ba3e563a2c0f4a76b2f638c66efca6311f3a4d0` |
| BPConProof | entries | 8,113,311 | `65d30d82d96eb6831a3e83b70db79d879dee366527060402ef0eb564432eb717` |
| MCNanoLarge | parents | 1,000,000 | `b7f33535ecf46fa92a2113d0e9e2953ed89c48d054def9b2f266f31905b7384e` |
| MCNanoLarge | concrete | 1,000,000 | `737a79899f518f2bdca7a03b9d3062b7711506aedb2f774d1c84f95f4e472c39` |
| MCNanoLarge | keys | 1,000,000 | `68086aad31195f79078aa27a29a8f49904dfa0d2481c84ca5da695ff08b54d45` |
| MCNanoLarge | entries | 1,426,271 | `30afc20568d72034199d6b13947ed3416454974d65fae12609150a05bb6efda4` |

To reproduce, sample immediately after `Intern` returns the capacity error in `internal/search/search.go`. Use a separate hash per stream and little-endian integers throughout. Hash keys and projected concrete rows in state ID order, using 64 bits per word. Hash each parent as `From` then `Action`, both 32 bits. In ordinal order, hash each retained entry's hash, collision link, payload length and payload words as 64-bit integers.

## Process measurements

Each cell gives CPU seconds / elapsed seconds / peak RSS in MiB. The first capped series ran once per layout. All tools in this table are gotla builds.

| Configuration | Limit | Base | 1,024 | 4,096 | Guarded |
| --- | ---: | ---: | ---: | ---: | ---: |
| BPConProof | 8,117,055 | 33.826 / 34.798 / 2,235.30 | 35.393 / 41.471 / 1,608.55 | 34.206 / 34.854 / 1,624.50 | 34.418 / 34.651 / 1,644.45 |
| MCNanoLarge | 1,000,000 | 10.016 / 9.973 / 346.50 | 9.875 / 9.820 / 307.70 | 10.037 / 10.170 / 305.39 | 10.199 / 10.527 / 300.83 |

The slow first 1,024-slot BPConProof run prompted a repeat in reverse order. Base measured 33.071 / 32.922 / 2,359.91 and `b1024` measured 33.973 / 34.767 / 1,580.36. The repeat preserved the memory benefit. CPU rose slightly on both attempts. The single guarded samples need replication.

Every capped run returned identical JSON within its workload, exit 2 and `state-limit`. No check completed. BPConProof left `Inv` and `deadlock` pending. MCNanoLarge left `TypeInvariant`, `SafetyInvariant` and `deadlock` pending. Manyan lacks an equivalent state cap here.

All three tools matched the [original small counts](../qualification/pairs.csv) and the [reduced Sailfish result](README.md#two-round-tlcsailfish2). The cells below give medians of five trials per tool.

| Configuration | Distinct | Base | Guarded | Manyan 0.23.0 |
| --- | ---: | ---: | ---: | ---: |
| MCNanoSmall | 3,003 | 0.0293 / 0.0298 / 9.45 | 0.0291 / 0.0296 / 9.36 | 0.0197 / 0.0215 / 5.12 |
| SlushSmall | 274,678 | 1.3735 / 1.3754 / 35.69 | 1.3875 / 1.3881 / 35.12 | 0.9276 / 0.9312 / 19.75 |
| TLCSailfish2 R=1..2 | 1,143 | 0.0308 / 0.0314 / 7.45 | 0.0307 / 0.0319 / 7.58 | 0.0312 / 0.0336 / 4.70 |

## Pool benchmarks

Inserting 16,384 singleton sets allocated about 55% fewer bytes. The read loop took about 25% longer. Each cell shows median ns / allocated bytes / allocations per batch across five 100 ms samples.

| Operation | Base | Guarded |
| --- | ---: | ---: |
| Read 16,384 saved singletons and check each element | 24,091 / 0 / 0 | 30,166 / 0 / 0 |
| Insert 16,384 distinct singletons into a fresh pool | 1,308,790 / 4,475,811 / 173 | 1,162,840 / 2,013,314 / 181 |
| Insert 4,097 singletons then roll back to zero in a reused pool | 248,616 / 34,987 / 1 | 266,035 / 34,028 / 1 |
| Retain one singleton in a fresh pool | 2,185 / 33,048 / 6 | 2,313 / 33,184 / 7 |

The guarded read cost increased by 0.37 ns per handle. The rollback batch took 7.0% longer. Retaining a single value took 5.9% longer and added one allocation.

Retaining cleared blocks avoids rebuilding them after repeated rejection. The unchecked 1,024-slot layout allocated 34,025 bytes per rollback batch. Trimming to one spare allocated 197,559 bytes. The reuse policy keeps capacity near the largest previous population until the worker releases the pool.

## Reserved capacity

The guarded layout can reserve more space at small sizes. A separate probe counted slots after each operation. Byte estimates cover entry arrays and the directory only. They exclude allocator rounding, payloads and indexes.

| Operation | Live | Base slots | Guarded slots | Directory capacity | Base bytes | Guarded bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Insert first | 1 | 1 | 4 | 1 | 40 | 184 |
| Fill first block | 1,024 | 1,024 | 1,024 | 1 | 40,960 | 40,984 |
| Cross boundary | 1,025 | 1,638 | 2,048 | 2 | 65,520 | 81,968 |
| Grow | 8,193 | 9,011 | 9,216 | 16 | 360,440 | 369,024 |
| Roll back | 1,024 | 9,011 | 9,216 | 16 | 360,440 | 369,024 |
| Refill | 1,025 | 9,011 | 9,216 | 16 | 360,440 | 369,024 |
| Roll back | 0 | 9,011 | 9,216 | 16 | 360,440 | 369,024 |
| Refill | 8,193 | 9,011 | 9,216 | 16 | 360,440 | 369,024 |

Use consecutive singleton sets in one pool per layout. Compare `cap(kept)` with the sum of allocated block lengths. Count 40 bytes per slot and 24 bytes per directory slot on this Mac. Both layouts kept their maximum capacity through rollback and refill.

## Reproduction

Use [survey staging](../reassessment/README.md#reproduction) and the [build and process commands](../symmetry/renaming.md#reproduction) with Go 1.27.5 on Apple M4 Max. Use `byzpaxos/BPConProof`, `NanoBlockchain/MCNano` and `SlushProtocol/Slush` under `specifications`. Select the named configuration with its `.cfg` extension. Use one worker and `GOMEMLIMIT=2GiB` for these inputs. Apply the layout changes only in `internal/value`.

For the separate [Sailfish control](README.md#reproduction), use a copy of `dag-consensus/TLCSailfish2.tla` with `R == 1..2`. Keep `TLCSailfish2.cfg` unchanged and use `GOMEMLIMIT=512MiB` with one worker.

The monitor allowed 180 seconds for capped searches. Use 2,600 MiB for baseline and exploratory layouts to let the baseline return JSON. The guarded probe used the original 2,048 MiB guard. The smaller controls used 60 seconds and 2,048 MiB. Rotate the tools across rounds. Measure one process at a time.

For package probes, construct singleton sets of consecutive integers starting at zero. Call `Keep` and reset scratch between insertions. Preload all handles before timing reads. Rotate the first four layouts between rounds. The guarded benchmark ran separately after the negative probe. Investigate timing differences on the final build before drawing conclusions.
