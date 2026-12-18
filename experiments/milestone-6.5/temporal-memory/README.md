# Memory use in temporal checks

**Recommendation.** Store the graph in blocks of compact records, grow the first blocks on demand and keep labels in separate arrays. This substantially reduced peak memory on large models. The measurements give little reason to expect a large speedup. The experiment used Go build overlays on `b206bde`. It leaves the shipped checker unchanged.

## What changed in memory

The [original profile](../extended/README.md#large-state-spaces) attributed about 86% of allocated bytes to recording transitions during eight seconds of EWD998Chan. That percentage counts replaced backing arrays and says little about how much memory the final graph needs. Two things explain the difference.

1. [Graph.Record](../../../internal/temporal/graph.go) reserves space for three Go slice headers before it knows the labels. Each header takes 24 bytes on this Mac. The labels themselves already live in shared arrays once safety exploration finishes.
2. Appending records to two growing slices periodically allocates larger backing arrays and copies the previous records. Both generations of an array can occupy memory during growth. The garbage collector also has to scan pointers in the headers.

```text
Current, per state                                  Prototype
[first 8 | end 8 | True slice 24 | Enabled slice 24] → [first 8 | end 8]
Current, per edge
[to 4 | action 4 | Taken slice 24]                   → [to 4 | action 4]

After exploration
state index × (predicate count + action count) → truth and enabled labels
edge index  × action count                     → occurrence labels
```

The prototype derives label positions from dense indices. It preserves the sequence of recorded edges, including synthetic stutters, parallel edges, action IDs and the sparse map of concrete VIEW targets. It stores 2,048 records per block. Only the list of block pointers grows by copying. Both record types contain no pointers. There is no change to the property, fairness or search algorithm.

## Whole processes

The combined prototype lowered peak RSS across every measured workload. Arrows show current → combined. Each column uses the median of the indicated number of runs per build. The single runs measure scale and give no reliable ranking for small time differences.

| Model | States | Stored edges | Runs | Peak RSS MiB | Reduction | CPU seconds | Elapsed seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| YoYoAllGraphs | 26,731 | 74,538 | 3 | 26.25 → 19.11 | 27.2% | 0.967 → 0.959 | 0.972 → 0.963 |
| EWD998 | 100,000 | 278,665 | 3 | 58.12 → 19.61 | 66.3% | 0.818 → 0.802 | 0.813 → 0.806 |
| EWD998Chan | 50,000 | 237,939 | 3 | 47.59 → 14.62 | 69.3% | 2.283 → 2.278 | 2.295 → 2.293 |
| SpanTreeTest5Nodes | 410,112 | 3,559,552 | 3 | 461.64 → 75.28 | 83.7% | 13.675 → 13.410 | 13.568 → 13.480 |
| EWD998Chan | 250,000 | 1,529,764 | 1 | 218.12 → 37.98 | 82.6% | 16.460 → 16.384 | 16.481 → 16.443 |
| EWD998Chan | 1,000,000 | 7,478,637 | 1 | 865.81 → 120.66 | 86.1% | 79.066 → 79.149 | 79.141 → 79.247 |

YoYoAllGraphs and SpanTreeTest5Nodes passed exhaustively, including liveness. EWD998 and EWD998Chan stopped at the listed state limits before labeling. They returned exit 2 with checks pending, as required by [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). Each comparison required identical JSON, exit status and graph counts. The edge counts include stuttering. The limits apply to distinct states.

## Which change helped

Both changes independently lowered peak RSS. Compact records kept Go’s growing slices. The blocks-only version retained all slice headers. Both variants and the combined build used indexed access during analysis. Entries are median peak RSS in MiB over three rounds.

| Model | State limit | Current | Compact only | Blocks only | Combined |
| --- | ---: | ---: | ---: | ---: | ---: |
| YoYoAllGraphs | 50,000 | 26.25 | 19.78 | 21.42 | 19.11 |
| EWD998 | 100,000 | 58.12 | 29.00 | 31.08 | 19.61 |
| EWD998Chan | 50,000 | 47.59 | 19.70 | 22.55 | 14.62 |

The records themselves shrink by 75%. Total allocation can fall by more because the old arrays no longer need replacement. The remaining costs include the visited store, predecessor paths, label bytes, and the temporary arrays for cycle analysis.

| Model | States | Used records MiB | Record capacity MiB | Cumulative Go allocations MiB | GC cycles |
| --- | ---: | ---: | ---: | ---: | ---: |
| YoYoAllGraphs | 26,731 | 3.9 → 1.0 | 4.6 → 1.0 | 36.8 → 16.6 | 7 → 4 |
| EWD998 | 100,000 | 14.6 → 3.7 | 15.5 → 3.7 | 87.0 → 15.3 | 9 → 3 |
| EWD998Chan | 50,000 | 10.3 → 2.6 | 12.1 → 2.6 | 66.3 → 10.2 | 9 → 3 |
| SpanTreeTest5Nodes | 410,112 | 133.7 → 33.4 | 152.5 → 33.5 | 810.4 → 84.1 | 16 → 7 |
| EWD998Chan | 250,000 | 61.9 → 15.5 | 68.5 → 15.5 | 364.9 → 40.6 | 13 → 6 |
| EWD998Chan | 1,000,000 | 289.3 → 72.3 | 310.8 → 72.3 | 1640.8 → 162.4 | 21 → 8 |

Used record bytes equal `64 × vertices + 32 × edges` in the current graph and `16 × vertices + 8 × edges` in the compact graph. Capacity includes unused slots. Both exclude labels, roots, VIEW exceptions and block directories. Total allocations cover the entire Go process through return from exploration. Peak RSS comes from the operating system and includes the rest of the process.

## Manyan comparison

We ran five additional rounds on YoYoAllGraphs with one worker and no state cap. The same configuration requests three invariants and liveness. All three builds reported success and 26,731 distinct states. These are separate from the four [TLA-006 release workloads](../../../docs/product.md#tla-006-performance).

| Build | CPU seconds | Elapsed seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Current | 0.9684 | 0.9678 | 29.5600 |
| Combined | 0.9635 | 0.9624 | 18.7500 |
| Manyan 0.23.0 | 0.6036 | 0.6069 | 34.0000 |

Manyan was faster. The combined prototype used about 45% less peak RSS than Manyan on this model. Two controls checked sensitivity to liveness and fairness. In separate scratch copies we changed `Liveness` to `<>FALSE` and removed `WF_vars(Next)` from the original specification. All three builds reported a liveness violation for each control. The two gotla builds returned byte-identical counterexamples in each case.

The Manyan run on SpanTreeTest5Nodes exceeded the 35-second probe deadline. We have no comparable Manyan result there. On a reduced EWD998Chan with `N = 2`, all three completed with 7,150 states. Current gotla, combined and Manyan used 15.25, 11.70 and 8.33 MiB respectively in one run each. These are exploratory observations. Manyan has no equivalent state cap in the pinned CLI, so we omit it from the partial searches.

## Method and checks

[Individual trials](trials.csv) and [uncapped comparison](comparison.csv) were measured on an Apple M4 Max with 128 GB and macOS 26.5.1. The runs used Go 1.27.5, `CGO_ENABLED=0`, `-trimpath`, one worker, `GOMEMLIMIT=512MiB` and Manyan 0.23.0. The memory setting is a soft Go runtime target. Each invocation used a new process. We rotated order across rounds for the four variants and for the uncapped comparison. CPU is user plus system time from `wait4`. Elapsed time includes launch through exit.

Use the [public model inventory](../qualification/probes.csv) and [staging procedure](../reference-gaps/summary.md#reproduction-details) at Examples `e49bb98b42b19f73a9b9f449e6b6563a44156406`. In each model directory run the commands below using the matching module, configuration and state limit from the data. SpanTreeTest5Nodes uses `SpanTreeTest.tla`. For the uncapped runs, omit `--max-states`.

```sh
GOMEMLIMIT=512MiB gotla check "$module.tla" --config "$config.cfg" --workers 1 --max-states "$limit" --json
manyan -workers 1 -config "$config.cfg" "$module"
```

Each experimental build sampled `runtime.MemStats` at the end of exploration and wrote counters to standard error. The trial data include a SHA-256 prefix for standard output. They retain the sampled heap allocation, which can include unreachable objects. We compared the actual output bytes directly. The prototype ran outside the checkout.

The combined layout passed all 82 local acceptance trials, temporal CLI scenarios and the temporal race tests. All four layouts passed the temporal package suite. Additional tests placed the only fair closing transition at indices 2,047, 2,048, 2,049, 4,096 and 4,097. They checked the action and concrete VIEW target, rejected the adjacent transition, and checked stutters for rows without successors. These target [TLA-013](../../../docs/product.md#tla-013-progress-under-fairness-assumptions) and [TLA-015](../../../docs/product.md#tla-015-liveness-traces).

## Small models

Fixed blocks make a one-state graph expensive. A fifth prototype starts each array at four slots and doubles it until the first 2,048 slots are full. Later blocks use fixed sizes. The following microbenchmarks measure bytes allocated per operation. The first creates an initial state and one self-loop. The second records 512 states and 1,024 edges.

| Operation | Current | Fixed blocks with compact records | Growing first block with compact records |
| --- | ---: | ---: | ---: |
| One state | 168 B | 49,176 B | 152 B |
| 512 states | 199,849 B | 49,176 B | 32,728 B |

For one state the growing first block took 51–52 ns per operation versus 44–46 ns on the original. At 512 states it took 6.4 µs versus 15.5 µs. This measures recording alone.

The fifth prototype passed the temporal package and boundary tests. It reproduced the same JSON for YoYoAllGraphs and SpanTreeTest5Nodes. One complete SpanTreeTest5Nodes run used 75.44 MiB peak RSS, 13.477 CPU seconds and 13.484 elapsed seconds. The main tables use fixed blocks throughout.

## Before adopting the change

- Keep the representation behind the temporal reader. The prototype uses a concrete fast path for indexed access. Replace that with a row interface supporting length and indexed reads, and keep fixture readers interchangeable.
- Keep each action ID paired with its concrete target. Add permanent tests for a vertex whose outgoing edges span multiple blocks, a projected closing edge and a terminal vertex with only a stutter. Retain overflow guards and the quantified label budget.
- Grow the first blocks on demand. Compare the small-model cost and whole-process memory again after integration.
- Measure models with many fairness bindings separately. Their labels still scale with the number of predicates and actions. Keep bit packing as a separate decision until those bytes dominate a measured run.
