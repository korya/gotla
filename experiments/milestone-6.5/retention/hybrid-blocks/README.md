# Which checker records benefit from batched pages?

**Trace parents show the clearest benefit.** The [design](../../../../docs/milestones/hybrid-blocks.md) starts with 256 records and doubles new allocations up to 4,096 records. Changing the temporal graph or retained values also increased the cost of small checks.

## Production results

Peak RSS fell 33.5% on the million-state counter and 15.8% on SlushSmall. On both models the repeat confirmed the memory reduction. Elapsed time varied by workload. We kept the change for its memory savings.

The [implemented table](../../../../internal/blocks/table.go) holds only the parent links used for safety witnesses. We compared the [new trace implementation](../../../../internal/trace/trace.go) against `master` at `e73785c` and Manyan 0.23.0. We built both gotla versions with the same Go version and options. See [reproduction](#how-to-reproduce-the-comparison) for inputs and commands.

The [public measurements](production.csv) cover five rotating rounds after a warmup. Each cell gives median **CPU ms / elapsed ms / peak RSS in MiB**. The last column compares the candidate with master in the same order. Negative values indicate reductions. The Mac was shared, so small timing differences are uncertain.

| Input | Master | Candidate | Manyan | Change |
| --- | ---: | ---: | ---: | ---: |
| Counter, 1M | 213.21 / 214.90 / 51.38 | 210.99 / 212.45 / 34.14 | 177.20 / 180.20 / 40.17 | -1.0% / -1.1% / -33.5% |
| Counter, 4M | 1,078.01 / 1,079.11 / 178.36 | 1,063.32 / 1,064.92 / 116.73 | 899.85 / 905.51 / 147.08 | -1.4% / -1.3% / -34.6% |
| SlushSmall | 1,443.09 / 1,444.09 / 33.83 | 1,497.12 / 1,501.16 / 28.50 | 943.23 / 951.58 / 19.72 | +3.7% / +4.0% / -15.8% |
| Ring, 200K | 57.60 / 58.04 / 25.78 | 62.04 / 62.51 / 22.08 | 55.36 / 58.41 / 65.03 | +7.7% / +7.7% / -14.4% |
| YoYoAllGraphs | 683.68 / 694.61 / 16.58 | 687.26 / 693.05 / 15.95 | 621.26 / 630.90 / 33.70 | +0.5% / -0.2% / -3.8% |
| MCPaxosTiny | 154.86 / 157.65 / 10.03 | 158.68 / 160.82 / 10.00 | 162.20 / 164.91 / 7.19 | +2.5% / +2.0% / -0.3% |
| MCNanoSmall | 27.96 / 29.39 / 7.86 | 28.18 / 29.53 / 7.84 | 19.39 / 21.25 / 5.11 | +0.8% / +0.5% / -0.2% |
| EWD840 | 7.12 / 8.92 / 6.47 | 7.17 / 8.31 / 6.61 | 5.77 / 7.95 / 4.44 | +0.6% / -6.8% / +2.2% |
| Counter, 32 | 2.90 / 4.28 / 5.34 | 3.12 / 4.09 / 5.31 | 2.79 / 4.19 / 3.45 | +7.6% / -4.6% / -0.6% |
| BPConProof, 500K limit | 1,591.18 / 1,605.52 / 86.41 | 1,581.42 / 1,594.05 / 76.94 | No equivalent limit | -0.6% / -0.7% / -11.0% |

BPConProof reached the limit in both builds with exit 2. The other checks completed with matching counts. Gotla returned identical JSON within each workload. SlushSmall and MCNanoSmall are additional diagnostics outside the four [release workloads](../../../../docs/product.md#tla-006-performance).

### Timing follow-up

The [separate repeat](production-repeat.csv) kept the same inputs and included six additional SlushSmall rounds and 20 rounds on each shorter workload. Round 10 warmed up each build. The table uses measured rounds starting at 11 and the units above. Both series retain outliers.

| Input | Master | Candidate | Manyan | Change |
| --- | ---: | ---: | ---: | ---: |
| Counter, 1M | 225.14 / 224.68 / 50.31 | 219.04 / 219.16 / 34.17 | 178.59 / 181.39 / 40.17 | -2.7% / -2.5% / -32.1% |
| SlushSmall | 1,423.39 / 1,437.14 / 33.83 | 1,432.01 / 1,442.72 / 28.63 | 941.43 / 963.92 / 19.75 | +0.6% / +0.4% / -15.4% |
| Ring, 200K | 58.36 / 58.08 / 25.88 | 60.39 / 61.33 / 22.13 | 54.50 / 58.00 / 64.36 | +3.5% / +5.6% / -14.5% |
| MCPaxosTiny | 156.15 / 157.66 / 9.97 | 158.50 / 159.59 / 10.08 | 162.18 / 164.33 / 7.23 | +1.5% / +1.2% / +1.1% |
| MCNanoSmall | 28.54 / 29.70 / 7.89 | 28.87 / 30.11 / 7.91 | 19.60 / 21.46 / 5.14 | +1.2% / +1.4% / +0.3% |
| EWD840 | 6.91 / 8.08 / 6.53 | 6.96 / 8.17 / 6.51 | 5.50 / 7.34 / 4.41 | +0.8% / +1.1% / -0.4% |
| Counter, 32 | 3.17 / 4.25 / 5.29 | 3.09 / 4.08 / 5.37 | 2.93 / 4.44 / 3.50 | -2.6% / -4.2% / +1.5% |

### Why was the ring slower?

The ring took 7.7% longer in the main series and 5.6% longer in the repeat. We compared the same 200,000-state ring with and without `PROPERTY Live`. We also varied `GOGC` to test whether garbage collection alone explained the difference. Each configuration ran for 16 rotating rounds after one warmup, with the same state count and verdict.

The [first diagnostic](ring-gc.csv) ran under heavier load. The temporal case took 73.33 ms on master and 70.96 ms on the candidate with `GOGC=100`. The [second diagnostic](ring-gc-repeat.csv) had more idle CPU and reproduced the slowdown. Its medians follow.

| Checks | GOGC | Master CPU / elapsed / MiB | Candidate CPU / elapsed / MiB |
| --- | --- | ---: | ---: |
| Safety and liveness | 100 | 58.18 / 58.34 / 25.82 | 60.43 / 60.95 / 22.14 |
| Safety and liveness | off | 55.82 / 57.23 / 29.55 | 57.32 / 58.69 / 23.16 |
| Safety only | 100 | 39.17 / 39.57 / 18.16 | 38.94 / 39.61 / 12.70 |
| Safety only | off | 37.93 / 39.54 / 19.07 | 37.84 / 39.17 / 12.63 |

The timing gap persisted with `GOGC=off` and nearly vanished when we removed the temporal property. These controls point to an interaction with temporal checking. They leave the exact cause unresolved. Successful runs never reconstruct a safety trace. The ring used less peak memory in both series.

### Safety replay

The [replay comparison](production-replay.csv) alternated the two builds for ten measured rounds after a warmup. Times and memory follow the same order as above. Each pair produced identical JSON, including all states and steps. The return edge adds a final copy of the initial state.

| Case | Master | Candidate | Change |
| --- | ---: | ---: | ---: |
| Invariant failure, 4,098 states | 7.40 / 8.37 / 10.05 | 6.57 / 7.78 / 9.99 | -11.3% / -7.0% / -0.6% |
| Return edge, 4,098 states | 7.27 / 7.44 / 9.95 | 7.46 / 7.65 / 9.76 | +2.6% / +2.8% / -2.0% |
| Return edge, 32,770 states | 29.45 / 22.97 / 34.30 | 30.18 / 23.64 / 34.34 | +2.5% / +2.9% / +0.1% |
| Stop at 3,840 states | 4.95 / 6.22 / 5.74 | 4.19 / 5.20 / 5.54 | -15.4% / -16.4% / -3.5% |

### Verification

The implementation passed all 82 local trials and all 90 full-suite trials. The five-run medians met both [TLA-006 limits](../../../../docs/product.md#tla-006-performance) on each of the four release workloads against Manyan. This comparison excludes TLC and everystate. Private evidence stays outside the repository.

Separate instrumented builds produced the same [ordered digest](#correctness-checks) on all 500,000 BPConProof state rows and parent links. Input hashes were unchanged. The 32,770-state witness took 0.67 ms longer at the median in the replay comparison.

In five 150 ms samples of the [package benchmarks](../../../../internal/blocks/bench_test.go), appending a million parents took 1.25 ms at the median. It used 263 allocations and 7.76 MiB of cumulative allocation. Following a million dependent links took 2.97 ms without allocating. The new package tests cover every statement, including bounds failures and repeated growth after reaching the batch cap.

### Production binary digests

The following SHA-256 digests identify the executables used in these comparisons.

```text
1ed1188fab8817dd9e1a46f35212bd9556473cf3b1ccbf687fdc96ac279b9fed  base
f6f316290e3b23bdfef87cb6f84b9a9d78fbf0c4d1180fc4c741c3953b35f66c  candidate
b1baebd1a32e9fc489ee3c41263dae5eba22938afe012cdcee82eda4e735ffde  manyan
```

## Prototype process results

The [main comparison](processes.csv) used five measured rounds with rotating order after one warmup per executable. Each cell gives independent medians of **CPU ms / elapsed ms / peak RSS in MiB**. All complete checks agreed on the distinct count. Gotla returned identical JSON across builds within each input.

| Input | Distinct states or limit | Base | Parents only | Manyan 0.23.0 |
| --- | ---: | ---: | ---: | ---: |
| Counter | 1,000,000 | 223.33 / 221.85 / 50.19 | 209.39 / 210.00 / 34.13 | 174.16 / 179.74 / 40.17 |
| SlushSmall | 274,678 | 1,434.35 / 1,455.94 / 33.69 | 1,420.81 / 1,424.70 / 28.53 | 929.74 / 933.84 / 19.73 |
| BPConProof | 500,000 limit | 1,571.62 / 1,565.90 / 86.88 | 1,596.48 / 1,588.33 / 79.39 | No equivalent limit |
| YoYoAllGraphs | 26,731 | 683.43 / 687.06 / 16.53 | 680.68 / 685.02 / 16.06 | 629.30 / 677.00 / 38.83 |
| MCPaxosTiny | 3,921 | 155.99 / 159.01 / 10.09 | 157.79 / 162.58 / 10.13 | 161.85 / 163.95 / 7.19 |
| MCNanoSmall | 3,003 | 28.93 / 30.45 / 7.98 | 28.78 / 30.21 / 7.86 | 19.77 / 21.69 / 5.14 |
| EWD840 | 302 | 6.75 / 7.85 / 6.52 | 7.27 / 7.89 / 6.56 | 5.37 / 7.64 / 4.41 |

BPConProof stopped incomplete with exit 2 and both `Inv` and `deadlock` pending. This measures the cost of reaching the same limit under TLA-003. The median elapsed time increased 1.4% with the parent change.

The [follow-up](follow-up.csv) added a synthetic ring and repeated EWD840. The ring completed with 200,000 states. Changing only the parents reduced peak RSS from 25.89 to 22.25 MiB. Changing only the graph raised it to 26.13 MiB.

EWD840 took 13.14 ms on the graph-only build in the first series versus 7.85 ms on the base. Over 20 more rounds those medians were 8.70 and 8.45 ms. Parent-only elapsed time was 8.59 ms in the repeat. We kept both series and all measured outliers.

## Why cap a batch at 16 pages?

A table of one million parents contains 7.63 MiB of records. Growing a slice can allocate several times that amount over the entire build. The [layout benchmark](layouts.csv) isolates construction, tiny tables, dependent reads and reuse. These are five-run medians. Allocated bytes include previous arrays and allocator rounding. They do not measure peak RSS.

| Layout | First 32 records, bytes | Build 1M, ms | Build 1M, MiB allocated | Allocations | Walk 1M, ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Go slice | 504 | 4.99 | 39.75 | 39 | 1.02 |
| Manually double from 256 | 2,048 | 2.46 | 16.00 | 13 | 1.01 |
| Preallocate exact length | 256 | 2.09 | 7.63 | 1 | 1.00 |
| Fixed 256 | 2,056 | 1.55 | 7.73 | 3,922 | 3.55 |
| Fixed 4,096 | 32,776 | 1.15 | 7.66 | 254 | 2.95 |
| 256 per page, cap 16 | 2,056 | 1.26 | 7.76 | 263 | 3.59 |
| 256 per page, cap 64 | 2,056 | 1.19 | 7.85 | 82 | 3.58 |

The 16-page cap trades some allocation calls for less unused space. Just after admitting record 16,129 the 64-page design can leave 16,383 empty records. The 16-page design leaves at most 4,095. The directory and allocator overhead are separate. A fixed 4,096-record page also limits unused space but starts with 32 KiB per nonempty table.

The slow walk follows one predecessor per record in a synthetic chain. Successful searches append parent links and never walk them. For a safety violation, trace construction follows the admitted path twice and formats its states. An excluded seed needs no parent links. A liveness failure uses the temporal walk directly. The [replay runs](replay.csv) measured a median of 22.97 ms on the base and 23.07 ms with batched parents for 32,770 reported states.

## Consumer checks

The [initial package series](packages.csv) timed each revision separately. Timings varied widely, so the [repeat](repeat.csv) alternated order over six rounds for selected operations. The table uses repeat medians.

| Operation | Base ns | Changed ns | Base bytes | Changed bytes |
| --- | ---: | ---: | ---: | ---: |
| Build a 32-state trace | 3,756 | 3,472 | 12,952 | 12,952 |
| Record one graph vertex with its ring edges | 56 | 672 | 152 | 6,168 |
| Record a 4,097-vertex ring | 48,027 | 31,432 | 229,817 | 224,762 |
| Retain one singleton set | 2,400 | 3,062 | 33,120 | 43,824 |
| Retain 16,384 singleton sets | 945,204 | 924,798 | 1,092,598 | 1,206,235 |

Allocation counts in the two tiny cases stayed at five for the graph and six for retained values. Both allocated more bytes. The graph saved work in the larger recording test. Its graph-only build used slightly more peak memory on YoYoAllGraphs and the synthetic ring. Value-only results were mixed on both BPConProof and SlushSmall. These experiments give little reason to replace either existing layout in the first change.

## Correctness checks

- The parent-only prototype passed all 90 native acceptance trials. This is functional evidence. The private inputs and logs stay outside the repository.
- The [replay checks](replay.csv) compare the base, parents, fixed pages, parents plus graph and all three consumers. The chain reaches a failed invariant at `n = 4097`. The two wrap cases violate `NoWrap` on the return to zero after 4,097 and 32,769 distinct states. Each run checked the exit status, every state and incoming action, and the complete JSON. The cap case stops at 3,840 with both checks pending.
- A separate probe hashed all 500,000 BPConProof parent records and state rows in discovery order. Each row starts with the predecessor and action as two little-endian 32-bit integers. The remaining words use little-endian 64-bit encoding. The base, parent-only, value-only, parents plus graph and combined builds matched. This checks traversal identity, not an exhaustive verdict.

```text
SHA-256  2c37fc09e17ab6b29fb07d8cfeb3995f0160b132e22fb567aaa47ae9aac0ea70
```

- The table probe appended 100,000 pointer-bearing records. It checked stable addresses, invalid indices and the spare slot bound. It then popped through several boundaries to zero, checked physical clearing and refilled without allocating. Pop was experimental.
- Temporary package copies adapted tests that assumed the original physical layout. The table probe replaced layout assertions for value metadata. A graph assertion checked logical length instead of first-block capacity. Production changes still need the contract tests in the blueprint.

## Scale and alternatives

The [scale check](scale.csv) used six rotating rounds after warmup. Each cell gives median **CPU ms / elapsed ms / peak RSS in MiB**. The 32-state counter had the same median RSS for the base and parent prototype. The four-million-state counter saved 32.3% peak RSS and took 1.4% longer with batched parents.

| Build | 32 states | 4,000,000 states |
| --- | ---: | ---: |
| Base | 2.89 / 4.09 / 5.33 | 1,086.03 / 1,088.85 / 172.32 |
| Parents | 2.95 / 4.09 / 5.33 | 1,063.42 / 1,103.77 / 116.71 |
| Fixed 256 | 2.90 / 4.10 / 5.38 | 1,075.74 / 1,083.59 / 117.05 |
| Fixed 4,096 | 2.85 / 4.13 / 5.37 | 1,095.14 / 1,098.15 / 116.27 |
| Cap 64 pages | 2.86 / 4.10 / 5.36 | 1,067.44 / 1,089.63 / 116.61 |
| Manyan | 2.83 / 4.44 / 3.48 | 914.45 / 922.85 / 147.09 |

Fixed pages delivered comparable process results. Batching balances two costs. It avoids reserving a large page for tiny tables and reduces allocations compared with the smallest fixed page. Exact preallocation remains appropriate when the caller knows the final count.

### Would a larger initial reservation help?

A [separate counter comparison](hints.csv) measured six rotating rounds after warmup 40. It used the same million-state model. The host ran more slowly during this series, so compare times within this table.

| Build | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Base | 266.60 | 274.01 | 50.25 |
| Parents | 253.67 | 257.17 | 34.15 |
| `largeStart`, allocate 16 pages every time | 244.85 | 245.14 | 34.05 |
| `exact`, reserve one million slice slots | 243.11 | 244.63 | 35.77 |
| `half`, reserve 500,000 slice slots | 247.00 | 248.65 | 57.11 |
| Manyan | 207.44 | 216.24 | 40.20 |

Starting with 16 pages helped elapsed time here but commits 32 KiB on the first append. An exact estimate was useful. An underestimate raised peak RSS above the base. A single synthetic win provides limited support for adding a public hint.

### Could we reuse the state store layout?

The [state store](../../../../internal/store/store.go#L37-L48) and its [representative index](../../../../internal/store/representatives.go#L11-L24) already grow blocks from 16 to 4,096 rows. We tried their `address(uint32)` calculation with a `[][]Parent` directory. This keeps old records in place and starts with 128 bytes of record storage.

The [paired layout test](address-layout.csv) alternated six 120 ms samples per build.

| Layout | First 32 records, bytes | Build 1M, ms | Allocations | Walk 1M, ms |
| --- | ---: | ---: | ---: | ---: |
| Store addressing | 456 | 2.38 | 261 | 1.54 |
| Batched pages | 2,056 | 1.24 | 263 | 2.93 |

The [first four rotating rounds](address-process.csv) had large timing swings. In particular, the counter took 331.23 ms with batched pages versus 236.69 ms with store addressing. We ran [12 additional counter rounds](address-repeat.csv). Both series excluded a warmup. Each cell below gives median **CPU ms / elapsed ms / peak RSS in MiB**.

| Build | Counter, repeat | SlushSmall, first series |
| --- | ---: | ---: |
| Base | 222.80 / 221.42 / 51.83 | 1,433.64 / 1,435.01 / 33.62 |
| Parents | 213.37 / 216.37 / 34.17 | 1,416.10 / 1,440.31 / 28.56 |
| Store addressing | 213.46 / 215.07 / 33.98 | 1,505.44 / 1,508.25 / 28.55 |
| Manyan | 181.74 / 185.55 / 40.17 | 936.30 / 944.44 / 19.73 |

The repeat puts the two block designs within 1% on each counter metric. The data support both designs for memory. We prefer fixed pages for their simpler indexing and lower measured cost to build a large table. The store layout remains a good alternative for tiny tables and frequent reads.

## How to reproduce the comparison

On 2026-12-18 we used a shared Apple M4 Max running macOS and Go 1.27.5. Temporary copies of `e73785c` had the same starting tree as `f15a450`. We built with `CGO_ENABLED=0 go build -trimpath -buildvcs=false`. For production use the implemented table and the same commands below. The prototype variants used disposable source copies. The measurements guide the design and do not qualify a release under [TLA-006](../../../../docs/product.md#tla-006-performance).

1. Use the [pinned public inputs](../../../../docs/development.md#run-public-references) for EWD840 and MCPaxosTiny. Follow the [survey setup](../../../../docs/development.md#survey-tlc-compatibility) for the other four pairs listed below. Keep every configured check. Give BPConProof `--max-states 500000`.
2. For the synthetic runs, copy [Counter](../../../../testdata/models/Counter.tla) and its [configuration](../../../../testdata/models/Bounded.cfg). Use modulus `N` and invariant `n <= N-1` with literal bounds. Use 32, one million and four million for Tiny, Counter and Scale. Ring uses 200,000 and adds `PROPERTY Live` with `Live == []<>(n <= 199999)`.
3. For the prototype comparisons, build the [proposed table](../../../../docs/milestones/hybrid-blocks.md#2-build-the-table) in each consumer separately. Use the build keys below. Keep the same parent and action fields in every build. For value rollback, remove the newest record after restoring its hash chain and zero the slot. Keep the allocated pages.
4. Run `gotla check MODULE.tla --config MODEL.cfg --json --workers 1` and `manyan -workers 1 -config MODEL.cfg MODULE`. Use `GOMEMLIMIT=2GiB` except on EWD840 and MCPaxosTiny. Compare all gotla output bytes. Require a successful Manyan result with the same distinct count on complete checks.
5. Time from launch through exit using a monotonic clock. Capture user plus system CPU time and peak RSS through macOS `wait4`. Rotate the first tool each round. Exclude one warmup per tool. In the EWD840 repeat, trials 11–30 follow warmup 10. Blank idle readings mean the host counters did not advance.
6. For replay, use modulus 4,098 with invariant `n < 4097` for `chain`. Use modulus 4,097 with that model's bound adjusted to `n < 4096` and a 3,840-state cap for `cap`. Check `PROPERTY NoWrap` alone with modulus 4,097 for `wrap` and 32,769 for `late`. Check that state `i` contains `i % N` and each step after `Init` uses `Next`.

### Survey inputs

The module and configuration digests match the [catalog](../../../../testdata/compatibility/catalog.json) under `specifications/` at Examples revision `e49bb98b42b19f73a9b9f449e6b6563a44156406`.

| Directory | Module | Configuration |
| --- | --- | --- |
| `SlushProtocol` | `Slush.tla` | `SlushSmall.cfg` |
| `NanoBlockchain` | `MCNano.tla` | `MCNanoSmall.cfg` |
| `YoYo` | `YoYoAllGraphs.tla` | `YoYoAllGraphs.cfg` |
| `byzpaxos` | `BPConProof.tla` | `BPConProof.cfg` |

For YoYoAllGraphs, place the [pinned additional modules](../../reference-gaps/summary.md#reproduction-details) alongside the specification. The original checkout lacks `UndirectedGraphs.tla`.

### Build keys

| Key | Change from the same base |
| --- | --- |
| `base` | Existing slice of parents and existing graph and value layouts |
| `candidate` | Production implementation with batched pages for parent links |
| `parents` | Only parents use 256-record pages with a 16-page batch limit |
| `address` | Only parents use the state store addressing formula with 16 through 4,096 records per block |
| `smallfixed` and `fixed` | Only parents use one array per allocation of 256 or 4,096 records respectively |
| `big` | Only parents use 256-record pages with a 64-page batch limit |
| `graph` | Only temporal vertices and transitions use the proposed table |
| `values` | Only retained entry metadata uses the proposed table with pop and reuse |
| `pg` | Parents and temporal records use the proposed table |
| `all` | Parents, temporal records and retained entry metadata use the proposed table |
| `manyan` | Manyan 0.23.0 |

The layout test used 80 ms per sample. `F256`, `F1024` and `F4096` use fixed arrays of the indicated length. `H16` and `H256` both start at 256 records and cap batches at 16 and 64 pages respectively. `H64` and `H1024` use 64 and 1,024 records per page with caps of 64 and 16 pages. `Double` starts at 256 and doubles a contiguous slice. `Exact` reserves the known final count.

Each parent contains two 32-bit IDs. Build 32 or one million parents and follow the previous ID back to zero in the walk test. The entry tests use a slice and two 64-bit words. Build one or 65,537 records, or repeatedly append and pop 4,097 records with capacity reuse. The package series used five 120 ms samples and the repeat used six 100 ms samples. See [the benchmark procedure](../../../../docs/development.md#compare-package-benchmarks).
