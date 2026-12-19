# Retaining composite values

The candidate allocates small permanent sets and functions from shared 4,096-word blocks. It keeps direct slice access, compares stable values by identity within a pool and compares borrowed values structurally. This reduced heap allocations by **87.8%** in a fixed-work Sailfish probe. Total allocated bytes fell by only 0.6%. Whole-model checking time changed much less than allocation count.

The [metadata follow-up](entry-blocks.md#production-results) measures separate blocks for the entries that refer to those payloads. The [trace comparison](hybrid-blocks/README.md#production-results) explains why only parent links use the generic page table.

The [compact table study](compact-tables/README.md) compares seven ways to share block storage or change graph block size.

## Where the work goes

A counter build of the [previous implementation](../powersets/README.md) followed the full three-round TLCSailfish2 search. Its 21,954,646 attempts to retain temporary composites broke down as follows.

| Outcome | Count |
| --- | ---: |
| Temporary already had a stable handle | 6,445,235 |
| Existing value found by hash and exact equality | 14,948,663 |
| New immutable value | 560,748 |

Among 1,631,944 duplicate rows, zero new values needed rollback. The 560,748 retained composites included just 111 mappings. Together the composites contained 15,333,394 words. Deduplication already works. The expensive part is allocating and storing the contents of the distinct sets.

The worker now copies each new small payload into free space at the end of its current block. A bounded slice keeps other values out of reach. Large values keep a dedicated allocation. Rejecting a state restores hash chains, invalidates scratch references and rewinds the current block where possible. All hash matches still require exact comparison before interning.

## Three-round Sailfish

Each build ran once on the same reduced model. All passed with 560,415 distinct states. Gotla returned identical JSON across builds. The baseline includes the preceding powerset and union improvements on top of `d91121c`. The [earlier master comparison](../powersets/README.md#smaller-exhaustive-controls) used the same inputs.

| Build | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Baseline | 46,302.029 | 46,432.500 | 233.391 |
| Identity | 45,777.442 | 45,816.251 | 246.203 |
| Both blocks | 47,390.299 | 47,705.464 | 202.641 |
| Packed | 47,554.601 | 47,662.109 | 185.359 |
| Packed with buckets | 48,644.772 | 48,934.443 | 193.469 |
| Packed with identity | 47,544.200 | 48,437.384 | 146.578 |
| Candidate | 45,477.649 | 46,072.640 | 230.234 |
| Manyan | 29,483.998 | 29,746.272 | 90.047 |

- **Identity** compares stable handles directly. **Candidate** combines this with shared payload blocks.
- **Both blocks** puts both metadata and payloads in separate fixed-size blocks. **Packed** puts metadata and payloads in a single array per page. **Packed with buckets** replaces the Go map with a resizable array of hash chains. **Packed with identity** keeps the Go map.
- The packed builds reduced reported peak RSS but took longer. The candidate kept the simpler representation and finished within 1% of baseline elapsed time. The measurements do not establish a repeatable speedup at this size.
- Memory pressure varied. In particular 146.578 MiB for packed storage with identity is unusually low given the payload volume, metadata and visited states. Use the fixed-work allocation counts below to assess heap changes. RSS measures resident memory only.

## Repeated comparisons

Each row reports independent medians of five runs, rotating the order of the three builds. **Identity** accounts for most of the timing improvement. The shared blocks mainly reduce allocation count.

### Original TLCSailfish2 at 25,000 states

All runs stopped at the cap with identical pending checks and exit 2. This measures throughput under [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). The original five-round model remains open. Manyan has no equivalent state cap.

| Build | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Baseline | 1,117.191 | 1,121.210 | 18.125 |
| Identity | 1,083.223 | 1,091.598 | 18.250 |
| Candidate | 1,084.454 | 1,090.922 | 17.984 |

### Two-round TLCSailfish2

All runs passed with 1,143 distinct states.

| Build | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Baseline | 41.033 | 42.791 | 7.703 |
| Identity | 38.913 | 40.115 | 7.812 |
| Candidate | 39.172 | 40.352 | 7.734 |

### Original MCInnerSerial

All runs passed with 195 distinct states.

| Build | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Baseline | 589.869 | 595.402 | 11.250 |
| Identity | 585.642 | 588.241 | 11.359 |
| Candidate | 590.862 | 592.921 | 11.422 |

## Allocation checks

We read Go runtime counters after checking the original TLCSailfish2 up to 100,000 distinct states. These single instrumented runs include startup and the full search. Each retained 100,563 composite values. The cap rejected one additional value.

| Build | Heap allocations | Total bytes allocated | GC cycles |
| --- | ---: | ---: | ---: |
| Baseline | 113,883 | 58,543,912 | 7 |
| Packed with identity | 13,944 | 38,455,888 | 5 |
| Candidate | 13,895 | 58,220,624 | 7 |

The candidate still copies each distinct payload once. A small pool may reserve more memory because it acquires a whole block. Four 250 ms Go benchmark runs per build produced the following medians, rounded to whole units.

| Operation | Build | ns/op | B/op | Allocations/op |
| --- | --- | ---: | ---: | ---: |
| Retain 4,096 sets of 27 members | Baseline | 2,034,302 | 1,961,982 | 4,221 |
| | Candidate | 1,499,687 | 1,961,550 | 126 |
| Admit 256 nested rows | Baseline | 48,549 | 112,112 | 562 |
| | Candidate | 48,363 | 132,593 | 51 |
| Duplicate row | Baseline | 58 | 0 | 0 |
| | Candidate | 59 | 0 | 0 |

## Reproduction

[Raw trials](trials.csv) include the exploratory runs. The pilot isolated payload and metadata blocks. Additional probes tried caches for order comparisons and interned values, linear scans and recursive equality. Their results did not justify those extra paths. Compare rows within each series. The large-model table combines the sequential `big`, `confirm` and `finalbig` runs.

Use the [same staging and commands](../powersets/README.md#reproduction-and-controls). Set `R` to `1..3` or `1..2` for the reduced Sailfish checks. Keep all configured checks and one worker. The original TLCSailfish2 trials use `--max-states` with the cap in the CSV.

The machine was an Apple M4 Max running macOS 26.5.1. Go 1.27.5 built both versions with `CGO_ENABLED=0` and `-trimpath`. The runs used `GOMEMLIMIT=512MiB` and the pinned Manyan 0.23.0. CPU is user plus system time, elapsed includes launch and peak RSS comes from `wait4`.

The [negative controls](../powersets/README.md#reproduction-and-controls) reproduced both counterexamples byte for byte against master. The CLI tests exercise a 1,025-state model, a state cap and an action violation returning to an earlier state. Pool tests cover collisions, growth, oversized records, nested values and rollback.

```sh
go test ./internal/value ./internal/store -run '^$' \
  -bench '^Benchmark(RetainSets|Promotion|CompositeHit|TupleCompare)$' \
  -benchmem -count=4 -benchtime=250ms
```
