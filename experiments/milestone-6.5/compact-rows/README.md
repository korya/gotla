# Compact state rows

On DijkstraMutex, gotla stored each five-word state in eight bytes. That saves 32 bytes per state, or about 1,016 MiB of row payload over 33,288,512 states. The index, parent links, canonical values and any temporal graph have separate costs.

See the [additional models and counterexamples](validation.md) for the limits of these savings.

## Whole-process measurements

Each cell gives the median of five fresh processes in the order **master / compact / Manyan**. The [individual trials](trials.csv) include CPU and elapsed seconds plus peak RSS in MiB. Each tool exhausted the same number of states and reported a pass on every run. Both gotla builds printed identical JSON, including the completed checks.

| Model | States | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 302 | 0.006414 / 0.006191 / 0.005112 | 0.007521 / 0.007140 / 0.006779 | 6.47 / 6.50 / 4.39 |
| MCPaxosTiny | 3,921 | 0.152648 / 0.153297 / 0.161739 | 0.153556 / 0.153975 / 0.163693 | 10.08 / 9.91 / 7.23 |
| ElevatorLivenessMedium | 4,122 | 0.116608 / 0.116153 / 0.078929 | 0.116718 / 0.116290 / 0.080601 | 11.30 / 11.23 / 14.48 |
| ElevatorLivenessLarge | 50,653 | 1.630774 / 1.622553 / 0.598474 | 1.631216 / 1.623288 / 0.602037 | 35.25 / 35.27 / 37.81 |
| YoYoAllGraphs | 26,731 | 0.679257 / 0.676027 / 0.614047 | 0.678806 / 0.676003 / 0.617440 | 16.02 / 16.14 / 35.55 |
| CounterFit | 1,000,000 | 0.282291 / 0.266971 / 0.237552 | 0.282428 / 0.267070 / 0.240618 | 64.94 / 34.58 / 47.70 |
| CounterSpill | 1,000,001 | 0.318486 / 0.355837 / 0.254056 | 0.321003 / 0.356120 / 0.256942 | 64.95 / 60.25 / 47.67 |
| bosco | 1,072,452 | 70.567635 / 70.931784 / 141.059487 | 70.850751 / 71.225829 / 141.765739 | 75.83 / 62.05 / 55.58 |
| DijkstraMutex | 33,288,512 | 121.891985 / 119.917043 / 80.114008 | 122.314128 / 120.578834 / 80.457319 | 1,627.20 / 621.36 / 1,162.06 |

Peak RSS fell **61.8% on DijkstraMutex** and **18.2% on bosco** relative to master. Median CPU time fell 1.6% on DijkstraMutex and rose 0.5% on bosco. The overlapping trials give little evidence of a general speedup. DijkstraMutex still needs about 50% more CPU time than Manyan while using 47% less peak memory.

The five smallest models never reached the packing threshold. Their results measure the overhead of selecting the store in the CLI. The synthetic counters isolate a useful case and a costly fallback. These comparisons are diagnostic. [TLA-006](../../../docs/product.md#tla-006-performance) defines a separate four-model release check. The [open TLC questions](../recheck-33/refresh.md#what-remains-open) still apply, including conflicting counts on DijkstraMutex.

## Choosing a representation

The [earlier experiment](../cpu-gap/README.md) fixed the layout for one model. A layout based on the first few states can quickly go stale. One DijkstraMutex column grew from 117 distinct words at 256 states to 14,281 at 524,288 states.

We screened four prototypes against master on DijkstraMutex. Each sampled 4,096 distinct states. The [25 capped runs](screen.csv) all stopped at the one-million-state limit with the same incomplete result. A cap gives a comparable workload without establishing a verdict.

| Prototype | Encoding of the five columns | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| Master | Five full words | 2.839 | 2.841 | 64.23 |
| Byte widths | 8, 8, 8, 16, 24 bits | 2.816 | 2.834 | 37.73 |
| Direct bits | 12, 10, 8, 17, 17 bits | 2.819 | 2.834 | 37.83 |
| Dictionary | Five 16-bit indices in two words | 2.959 | 2.965 | 42.86 |
| Packed dictionary | 11, 10, 9, 18, 16 bits | 2.958 | 2.964 | 39.33 |

Direct bits and byte widths performed similarly. Direct fields fit more layouts into 64 bits because they need no byte padding. The two dictionary variants assigned consecutive codes to distinct canonical words in each column. They added map lookups on every candidate and used more memory on this model.

## How the checker preserves identity

The [store](../../../internal/store/compact.go) waits until the next insertion after 65,536 distinct states. This choice keeps the five smaller controls on the original representation and bounds the one-time conversion. The store considers ordinary composite rows with two to eight variables. Scalar-only, VIEW and symmetry stores keep their existing paths.

1. Use the first canonical word in each column as its base. XOR the other words against the base. Reserve the span of changing bits, omitting at most four constant low bits. Distribute spare space across the columns for growth. Keep full rows if the fields need more than 64 bits in total.
2. Reinsert the packed keys in discovery order into a new store. Verify each ID before switching. The index checks exact equality after hashing. The store retains every bit needed to recover the original words.
3. Check every incoming canonical word against its field mask. If any omitted bit differs, freeze the packed prefix and append subsequent new states to a full-width store. Its IDs start just after the last packed ID. A fitting candidate still probes the prefix first. A non-fitting candidate cannot match a packed state.

A diagnostic build observed this layout on DijkstraMutex after the larger sample.

```text
bit 0          11        20     26                  45                  64
    |     b     |    c    |  k   |        pc         |       temp        |
    |  11 bits  | 9 bits  |6 bits|      19 bits      |      19 bits      |
```

A lookup lends its decoded buffer until the next lookup. Inserts leave that buffer intact. The first prototype overwrote the successor used by `ALIAS` while reconstructing a trace. The [trace builder](../../../internal/trace/trace.go) now saves adjacent rows and the loop target where needed. [CLI scenarios](../../../cmd/gotla/finite_test.go) check safety, a fair loop, a return from the full-width suffix to a packed state and a state limit after overflow. [Store tests](../../../internal/store/compact_test.go) exercise collisions, the top bit, capacity, cancellation, value rollback and historical IDs. These checks protect TLA-003, TLA-014 and TLA-015.

## Cost of a late outlier

CounterFit increments `x` from 0 through 999,999 and wraps to 0. CounterSpill takes one extra step from 65,536 to −1 and then resumes at 65,537. The negative number falls outside the packed field. Most later candidates fit, so the store probes both indexes before admitting them. This cost can outweigh the memory savings.

We also tried expanding the prefix into full rows when overflow came before 131,073 states. In a [separate five-run comparison](rebuild.csv) on CounterSpill, median CPU time was 0.320 s on master, 0.359 s with the frozen prefix and 0.335 s with expansion. Median peak RSS was 64.98, 60.23 and 65.22 MiB respectively. Expansion recovered about 24 ms, gave up the memory saving and required another index rebuild. We kept the simpler frozen prefix. A workload with frequent early overflows warrants a separate investigation.

## Reproduction

Use an Apple M4 Max, macOS 26.5.1 and Go 1.27.5. Build `ac542a0760e03fbf5dc6070d391ea0cf532ed613` and the candidate with `go build -o gotla ./cmd/gotla`. The measured candidate had SHA-256 `78a482aabef136cc9ece7a43629180b921dc7dedd58ae6c203456ae4cdb9a079`. Use [Manyan 0.23.0](../../../testdata/tools.json) and the [public inputs and staging instructions](../cpu-gap/README.md#how-to-repeat-the-measurements). Use the medium and large Elevator liveness configurations, YoYoAllGraphs, EWD840 and MCPaxosTiny for the smaller controls.

Run each tool in a fresh working directory with one worker. Set `GOMEMLIMIT=2GiB` for gotla except on EWD840 and MCPaxosTiny. Record monotonic wall time, child user plus system CPU time and Darwin peak RSS from `wait4`. The large model trials and some other jobs overlapped on the same Mac. Average host CPU idle ranged from 29.68% to 69.79% on the two large public workloads. Treat small timing differences as noise. For a quieter repeat, run one process at a time and rotate the starting tool each round.

```sh
gotla check "$module" --config "$config" --workers 1 --json
manyan -workers 1 -config "$config" "${module%.tla}"
go test ./internal/store -run TestCompact -bench '^BenchmarkCompact$' -benchmem -count=5
go test ./cmd/gotla -run 'TestFiniteCLI/compact'
```

The synthetic cases use `Counter.cfg` containing `INIT Init` and `NEXT Next` on separate lines. For CounterSpill replace `x + 1` with `IF x = 65536 THEN -1 ELSE IF x = -1 THEN 65537 ELSE x + 1`.

```tla
---- MODULE Counter ----
EXTENDS Integers
VARIABLES x, y, z, a, b
Init == /\ x = 0 /\ y = <<1>> /\ z = 0 /\ a = TRUE /\ b = 2
Next == /\ x' = (IF x = 999999 THEN 0 ELSE x + 1)
        /\ UNCHANGED <<y, z, a, b>>
====
```
