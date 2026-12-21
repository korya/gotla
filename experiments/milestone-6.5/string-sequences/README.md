# String sequences

gotla used less CPU than TLC in every completed string workload.
It also beat Manyan on long concatenation chains and the string state cycle.
Manyan used less CPU on the shorter joins and recursive output.
Manyan 0.23.0 rejected the string argument to `SelectSeq` on every trial.

## How to read the comparison

Each cell gives median **CPU ms / wall ms / peak RSS MiB** across five processes.
The [first run](samples.jsonl) rotated the tool order. The [repeat](reverse.jsonl) reversed that rotation.

Each process used one worker on the same Apple M4 Max. Other tests ran concurrently, especially during the first run.
Treat small differences as inconclusive. These diagnostics do not qualify a release.

The base is `9b6621b`. It cannot evaluate the new string operations.
Both Go executables used Go 1.27.5. The references were Manyan 0.23.0 and TLC 2.19 on Temurin 21.0.13.1+2.
The Java process used parallel GC, a 512 MiB heap ceiling and two visible processors.

The [driver](measure.go) checks completion, exit status and distinct states before recording times.
It checks each recursive output event separately. Raw CPU and wall times use nanoseconds. RSS uses bytes.

### First run

| Model | Base | Candidate | Manyan | TLC |
| --- | ---: | ---: | ---: | ---: |
| cycle | 19.626 / 20.483 / 10.547 | 19.728 / 21.090 / 10.328 | 16.128 / 18.249 / 8.125 | 742.531 / 752.713 / 139.547 |
| tuplechain | 29.927 / 30.836 / 10.797 | 30.161 / 31.489 / 10.719 | 19.764 / 22.333 / 8.156 | 783.709 / 762.008 / 166.672 |
| tuple | 26.895 / 28.357 / 10.781 | 26.739 / 28.294 / 10.547 | 19.075 / 23.988 / 8.141 | 775.615 / 776.539 / 148.484 |
| binary | Unsupported | 77.354 / 72.991 / 30.891 | 55.642 / 59.111 / 47.531 | 904.178 / 843.942 / 222.109 |
| nested | Unsupported | 78.551 / 73.284 / 30.984 | 75.840 / 79.563 / 62.672 | 941.233 / 881.339 / 229.328 |
| association | Unsupported | 109.216 / 95.945 / 45.328 | 102.647 / 105.188 / 77.656 | 909.919 / 887.453 / 235.172 |
| state | Unsupported | 52.136 / 48.673 / 22.688 | 52.705 / 56.572 / 27.438 | 945.670 / 850.171 / 218.984 |
| filter | Unsupported | 304.565 / 309.975 / 10.906 | Unsupported | 1200.070 / 1099.055 / 253.031 |
| output | Unsupported | 16.115 / 17.285 / 6.672 | 14.108 / 16.320 / 3.750 | 671.683 / 711.682 / 115.297 |
| chain32 | Unsupported | 9.274 / 9.616 / 11.031 | 21.845 / 24.661 / 31.359 | 675.167 / 711.106 / 132.906 |
| chain192 | Unsupported | 26.068 / 24.622 / 12.938 | 314.143 / 323.411 / 230.922 | 864.878 / 868.816 / 257.266 |

### Reverse order

| Model | Base | Candidate | Manyan | TLC |
| --- | ---: | ---: | ---: | ---: |
| cycle | 19.932 / 20.781 / 10.344 | 19.628 / 21.044 / 10.469 | 15.878 / 18.157 / 7.922 | 705.847 / 739.646 / 134.672 |
| tuplechain | 30.122 / 31.057 / 10.625 | 30.063 / 31.711 / 10.781 | 18.632 / 20.673 / 8.141 | 764.187 / 756.677 / 168.203 |
| tuple | 26.530 / 27.075 / 10.391 | 26.685 / 27.338 / 10.750 | 17.618 / 19.736 / 8.125 | 713.813 / 731.777 / 149.234 |
| binary | Unsupported | 73.041 / 66.064 / 30.734 | 50.670 / 53.382 / 47.766 | 860.519 / 788.419 / 216.281 |
| nested | Unsupported | 76.618 / 69.260 / 31.141 | 72.958 / 76.629 / 61.906 | 896.486 / 837.977 / 225.531 |
| association | Unsupported | 112.245 / 96.872 / 45.594 | 102.244 / 106.828 / 77.141 | 947.437 / 859.906 / 236.531 |
| state | Unsupported | 51.249 / 47.861 / 22.828 | 52.931 / 56.923 / 27.469 | 932.218 / 839.641 / 219.562 |
| filter | Unsupported | 302.146 / 306.889 / 10.859 | Unsupported | 1227.861 / 1115.227 / 253.688 |
| output | Unsupported | 15.628 / 16.802 / 6.656 | 14.586 / 16.356 / 3.750 | 680.548 / 702.960 / 115.703 |
| chain32 | Unsupported | 9.365 / 10.432 / 11.188 | 20.868 / 23.556 / 31.328 | 659.833 / 705.964 / 128.938 |
| chain192 | Unsupported | 26.764 / 23.583 / 12.734 | 305.621 / 312.900 / 230.672 | 863.983 / 888.031 / 258.688 |

## Workloads

The counter cycles through 100,001 states. The tuple controls append an element or concatenate three singletons.
The binary and nested invariants check decimal lengths independently.
The association model compares two groupings of the same string.
The state model stores a decimal string alongside the counter.
The filter keeps the 32 occurrences of one character chosen by state parity.

The shorter cycle visits 4,096 four-digit counters.
Recursive output prints one eight-character string per state.
The chains add 31 or 191 single-character suffixes and compare each result with a single literal suffix.

## What changed

The first implementation collected operands even for a chain beginning with three tuple literals.
In 15 paired trials this cost 41.12 ms of CPU against 31.45 ms on the base.
The final implementation skips that collection and reuses the indices of the tuple prefix.
The paired repeat measured 33.45 ms against 33.21 ms.

A 64-character filter initially allocated 67 times per operation.
Sharing slices of already retained strings and buffering 32 IDs locally reduced the warm benchmark to zero allocations.
Longer results can still allocate. Only retained matches count against the tuple size limit.

Interning consumed 44% of CPU samples including callees across 20 profiled binary checks.
A diagnostic reserved 210,000 entries up front in both the string map and the slice.
This reduced median CPU from 72.97 to 63.53 ms for 100,001 states across seven paired runs.
For 100 states it raised CPU from 3.44 to 6.07 ms and RSS from 6.33 to 14.41 MiB.
The implementation keeps demand-driven allocation.

## Reproduce

Build the base and candidate separately with `go build -o /path/to/binary ./cmd/gotla`.
Set the five paths below to absolute paths. Use the [pinned references](../../../testdata/tools.json).
Run from the repository root. Add `-reverse` after the jar path to repeat in reverse order.

```sh
JAVA_TOOL_OPTIONS='-Xmx512m -XX:ActiveProcessorCount=2' \
  go run experiments/milestone-6.5/string-sequences/measure.go \
  "$CANDIDATE" "$BASE" "$MANYAN" "$JAVA" "$TLC_JAR"
```

Run `go test ./internal/eval -run '^$' -bench BenchmarkTextSequences -benchmem` for the worker benchmarks.
