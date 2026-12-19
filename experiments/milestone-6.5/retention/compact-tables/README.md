# Sharing storage for graph records and retained values

The [implemented table](../../../../internal/blocks/compact.go) replaces separate growth code for graph records and retained value metadata. Trace pointers keep their original lifetime. See the [production results](production.md) for costs and the [blueprint](../../../../docs/milestones/compact-tables.md) for the choice of table.

## Prototype results

The prototype trials showed mixed changes in CPU time and peak memory. We chose `split` to share growth and reuse rules across the two engines.

[All medians and raw samples](measurements.md) · [Executable hashes and code size](code.csv) · [Input hashes](workloads.sha256) · [Traversal hashes](traversals.txt)

## Which design earns its complexity?

The study compares seven changes to [master at c43a9c6](https://github.com/korya/gotla/tree/c43a9c6dda1716c5534ed93a6f396f46a43d45c4). The local baseline `30fb522` has the same Git tree. The line counts exclude blank lines, comments, tests and dependency rules.

| Build | Change from base | Net production lines |
| --- | --- | ---: |
| `config` | One table for trace, graph and values with a runtime shift for addressing | −20 |
| `compact` | Separate trace table plus local wrappers with constant widths of 2,048 and 1,024 | −3 |
| `grow` | Share allocation and copying only | +3 |
| `fixed` | Keep the wrappers, use 1,024 slots for both consumers and extract growth | 0 |
| `control` | Change only the graph width to 1,024 | 0 |
| `direct` | Call a shared 1,024-slot table directly with growth inside `Append` | −17 |
| `split` | Use the same direct calls and move growth into a private method | −12 |

**Runtime addressing made repeated reads slower.** The [read test](measurements.md#read-packages) took 24.3% longer with `config` over 16,384 lookups. The test-only `staticRead` variant changed just the value read width to a constant. The gap fell to 3.4%. The test measures one operation in isolation.

**Smaller blocks cut allocation volume at one boundary.** At 4,097 vertices, the [size control](measurements.md#extra-packages) reduced allocated bytes per operation from 229,817 to 181,240. Allocations rose from 34 to 40. Block width alone explains this result. Peak process memory depends on the workload.

**Separating growth avoided a repeated slowdown when recording 512 vertices.** The `direct` build took 11.2%, 14.1% and 7.8% longer than base in successive comparisons. In the [18-round repeat](measurements.md#label-packages), `split` took 3.4% less time for 512 vertices and 12.3% less for 4,097. Labeling took 11.9% longer in the [earlier series](measurements.md#split-packages) and 0.7% longer in the repeat.

**The whole checker showed no consistent improvement across metrics.** Compare the [eight-round results](measurements.md#split-processes) with the [four-round results](measurements.md#split-long-processes). For example, the million-state ring used slightly more CPU and RSS while elapsed time fell. Short runs and small differences need a repeat on a quiet machine.

## How to compare the builds

We measured on a shared Apple M4 Max running macOS on 2026-12-18. We used Go 1.27.5 and Manyan 0.23.0. We built disposable copies with `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o gotla ./cmd/gotla`. The ledger identifies the measured binaries. For the prototypes we kept the measurements and design descriptions.

1. Follow the [workload and launch instructions](../hybrid-blocks/README.md#how-to-reproduce-the-comparison). RingLarge uses modulus 1,000,000 and bounds of 999,999. Counter visits 1,000,000 states without a temporal check. Verify the input hashes.
2. Use one worker per process and JSON for gotla. Set `GOMEMLIMIT=2GiB` except for MCPaxosTiny and EWD840. Rotate the first build each round after one warmup per build and input.
3. Capture elapsed time with a monotonic clock and user plus system CPU and peak RSS with macOS `wait4`. Compare separate medians within each series. The CSV files retain the measured samples. Some short runs finish before the idle counters advance.
4. Use the same benchmark work counts in every build. Rotate builds between rounds. Use all six orders three times for the labeling repeat. The package samples report nanoseconds, bytes and allocations per operation.

| Series | Rounds | Duration per package sample |
| --- | ---: | ---: |
| main | 5 package, 6 process | 85 ms |
| read | 12 | 120 ms |
| extra | 12 package, 8 process | 95 ms |
| split | 12 package, 8 short or 4 long process | 85 ms |
| label | 18 | 110 ms |

## Correctness and limits

Completed runs required the expected verdict and distinct state count. Each gotla run also had to match the baseline JSON byte for byte, including completed and pending checks. Manyan supplied an independent count for complete runs. Counts alone cannot establish identical transitions.

BPConProof stopped at 500,000 states with exit status 2 and pending checks. We omitted Manyan because the limit lacked a matching comparison. Separate instrumented runs used SHA-256 to hash each row in discovery order across all eight gotla builds. Each row contributed two little-endian 32-bit parent fields followed by the little-endian 64-bit state words. The digests matched.

The `split` prototype passed all 82 local acceptance trials and race tests for blocks, temporal and value. A temporary test accessor let existing tests inspect storage. Timed CLI binaries omitted it. A separate probe checked relocation, bounds, clearing and allocation-free refill through 4,097 records. With five records in an eight-slot block, it rolled back to two and then to zero, refilling after each rollback.

A separate CLI probe combined composite growth and temporal checking on the [existing fixture](../../../../cmd/gotla/finite_test.go#L443-L476). Keep `INVARIANT Valid` and add one temporal property per run. The baseline and `split` produced identical JSON in each case.

| Property | State limit | Exit | Observed result |
| --- | --- | ---: | --- |
| `Live == []<>(x[1] <= 1024)` | None | 0 | 1,025 distinct states with all checks complete |
| `Live == []<>(x[1] <= 1024)` | 1,024 | 2 | `state-limit` with Valid, Live and deadlock pending |
| `Below == []<>(x[1] < 1024)` | None | 1 | Root followed by `<<1024, {0, 1024}>>` with `loop = 2` |

The public timing series cover 718 measured processes and 1,289 package samples. It excludes private inputs, TLC and everystate. Production builds still need the [TLA-006 comparison](../../../../docs/product.md#tla-006-performance).
