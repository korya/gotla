# Checking large filtered sets

On 2026-12-18 the [three optimizations](../../../docs/milestones/finite-spaces.md) let gotla complete both large CoffeeCan configurations and CarTalkPuzzle Model_3 unchanged. Three runs per input produced byte-identical JSON. All nine exited 0 with exhaustive checks and nothing pending.

The [earlier probes](README.md) used a changed initializer or a special generator. These measurements use the original specifications, configurations and dependencies. These runs left [33 comparisons](../reassessment/README.md) open. A [later survey](../recheck-33/refresh.md#repeatable-comparisons) confirmed CoffeeCan1000Beans twice with TLC.

## Original inputs

| Configuration | Distinct states | CPU seconds | Elapsed seconds | Peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: |
| CoffeeCan1000Beans | 501,500 | 2.012 / 1.997 / 2.001 | 2.068 / 2.003 / 1.991 | 159.39 / 156.56 / 156.45 |
| CoffeeCan3000Beans | 4,504,500 | 19.464 / 20.064 / 19.101 | 19.443 / 20.054 / 19.096 | 1,494.70 / 1,495.88 / 1,498.08 |
| CarTalkPuzzle Model_3 | 0 | 61.504 / 60.919 / 60.204 | 62.306 / 62.261 / 60.799 | 42.33 / 39.12 / 39.14 |

CoffeeCan completed all four properties, the invariant and deadlock checking. Streaming removes the need to store the entire filtered input. The state store and temporal graph still grow with the reachable state count.

CarTalkPuzzle runs during assumption evaluation. The generator visits 166,755 prefixes, constructs 80,631 complete mappings and charges 403,155 retained keys. The raw space contains 25,937,424,601 functions. The outer filter and model output run normally. Each run emitted exactly one event.

```text
<<"$!@$!@$!@$!@$!", {<<1, 3, 9, 27, 81>>}>>
```

The [independent calculation](oracle.py) gives the same state counts and solution. The four-key CI variant exercised the production limit and matched two TLC 2.19 runs, including the exact printed event.

## Stops on the same inputs

| Configuration | Tool | Exit or stop | CPU seconds | Elapsed seconds | Peak RSS (MiB) |
| --- | --- | --- | ---: | ---: | ---: |
| CoffeeCan1000Beans | gotla `cfe2e34` | 2 | 0.005 | 0.238 | 5.98 |
| CoffeeCan3000Beans | gotla `cfe2e34` | 2 | 0.003 | 0.005 | 6.03 |
| CarTalkPuzzle Model_3 | gotla `cfe2e34` | 2 | 0.004 | 0.005 | 5.92 |
| CoffeeCan1000Beans | Manyan 0.23.0 | 75 | 0.004 | 0.012 | 3.20 |
| CoffeeCan3000Beans | Manyan 0.23.0 | 75 | 0.003 | 0.005 | 3.84 |
| CarTalkPuzzle Model_3 | Manyan 0.23.0 | Timeout | 154.110 | 160.389 | 4.84 |

The base reported `unsupported:function space size` in each case. Manyan stopped at its one-million-element limit for both CoffeeCan inputs. These runs ended without a verdict, so no speed or memory ratio is meaningful.

## Isolated changes

Each row represents one diagnostic run with just the relevant optimization enabled. The CoffeeCan runs overlapped the Manyan timeout trial. Launch overhead dominates the tiny membership case.

| Change | Input | CPU seconds | Elapsed seconds | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| Stream records | CoffeeCan1000Beans | 1.929 | 2.110 | 156.22 |
| Stream records | CoffeeCan3000Beans | 19.038 | 20.382 | 1,504.64 |
| Direct membership | Named function filter | 0.004 | 0.208 | 5.61 |
| Ordered functions | CarTalkPuzzle Model_3 | 59.792 | 60.044 | 39.08 |

The [named membership control](README.md#controls) uses `x = <<1,2,3,4,5>>` and `f[1] = 1` over `[1..5 -> 1..121]`. The base stopped before a verdict. Both the isolated and combined builds checked the single state. The combined run took 0.003 CPU seconds, 0.004 elapsed seconds and 5.53 MiB peak RSS.

## Component measurements

The median of five single-threaded benchmark runs on an Apple M4 Max is shown below. The record controls use the same predicate and callback. Narrowing the bounds reduced time by 49% while preserving all 5,150 accepted records in order.

| Operation | Time | Bytes per operation | Allocations |
| --- | ---: | ---: | ---: |
| Recognize a cached record filter | 29.02 ns | 0 | 0 |
| Stream and test all 10,201 records | 511.260 µs | 0 | 0 |
| Stream and test only feasible records | 260.287 µs | 0 | 0 |
| Check membership in the large record filter | 70.68 ns | 0 | 0 |
| Visit all 80,631 ordered partitions | 694.337 µs | 48 | 1 |

The last measurement covers candidate generation alone. The full run also constructs mappings, rechecks the predicate and evaluates the outer solution filter. The record measurements reuse the worker and its scratch storage. They exclude search and graph storage.

```sh
go test -count=5 -run '^$' -bench 'Benchmark(FiniteProof|InitialFilter|FilteredMember|Partitions)$' \
  -benchmem -benchtime=300ms -cpu 1 ./internal/compile ./internal/eval
```

## Release workloads

Each cell shows median CPU milliseconds / elapsed milliseconds / peak RSS in MiB. The base is `cfe2e34`. The first two original-input runs used the first build. The third used the second build, which removed a blank line. Both builds use the same production logic.

### First five rounds

| Workload | Base | Candidate | Manyan |
| --- | ---: | ---: | ---: |
| EWD840 | 9.258 / 11.971 / 6.484 | 6.662 / 8.195 / 6.562 | 5.594 / 6.930 / 4.375 |
| MCPaxosTiny | 148.936 / 150.039 / 10.578 | 150.107 / 151.043 / 10.422 | 159.213 / 161.500 / 7.188 |
| Private 1 | 9,715.046 / 9,770.574 / 13.938 | 9,624.738 / 9,659.100 / 14.031 | 8,308.036 / 8,357.155 / 6.250 |
| Private 2 | 5,535.618 / 5,554.757 / 14.078 | 5,503.762 / 5,529.527 / 14.000 | 4,949.485 / 5,030.995 / 6.125 |

All four medians met both limits. The first series included a 50.36-second launch on Private 1 with 17.26 CPU seconds. We repeated the complete series because that gap indicates interference.

### Second five rounds

| Workload | Base | Candidate | Manyan |
| --- | ---: | ---: | ---: |
| EWD840 | 7.980 / 10.170 / 6.641 | 9.049 / 19.115 / 6.531 | 5.635 / 8.725 / 4.422 |
| MCPaxosTiny | 148.337 / 149.391 / 10.391 | 152.464 / 155.018 / 9.906 | 161.555 / 164.027 / 7.203 |
| Private 1 | 9,840.294 / 9,912.216 / 14.141 | 9,784.099 / 9,848.785 / 14.312 | 8,205.844 / 8,282.655 / 6.266 |
| Private 2 | 5,557.039 / 5,594.540 / 14.062 | 5,556.917 / 5,580.138 / 14.281 | 4,995.080 / 5,032.009 / 6.141 |

All four workloads met the memory limit. Three met the elapsed limit. EWD840 needed 19.115 ms against a limit of 10.907 ms. The five candidate launches ranged from 7.285 to 267.148 ms.

The two series disagree on this short workload. A release performance pass remains unconfirmed.

### EWD840 follow-up

We ran one warm-up per tool followed by 25 rotated launches each, using the same inputs and commands. The median elapsed times for the base and the candidate differed by 0.006 ms. The candidate took 12.6% longer than Manyan. This diagnostic leaves both five-round results intact.

| Workload | Base | Candidate | Manyan |
| --- | ---: | ---: | ---: |
| EWD840 | 6.821 / 7.778 / 6.547 | 6.686 / 7.783 / 6.594 | 5.171 / 6.910 / 4.391 |

## Verification

All 82 local acceptance trials passed. The package checks, registered benchmarks and focused race tests for compilation and evaluation also passed. The CLI tests cover a safety violation, a repeating fair loop, an exact state cap, an error after an earlier match, effects, and unrecognized formulas.

An additional differential check compared the base and candidate on 60 small signed record intervals and 20 small function domains. All 80 produced identical exit codes and complete JSON. The record checks printed each visited state to expose traversal order. The function checks compared filtered membership with direct entry equality.

## Reproduction

Use the [survey staging procedure](../reassessment/README.md#reproduction) with Go 1.27.5 on Apple Silicon. Build the base from `cfe2e34` and the candidate from this change. Check the staged files with `--workers 1 --json` and `GOMEMLIMIT=2GiB`.

Use the pinned Manyan executable with `-workers 1 -config FILE.cfg MODULE`. Stop a run above 2,048 MiB RSS or after 160 seconds. Allow 240 seconds for a gotla repeat. Compare the complete JSON and exit status between runs.

Isolate the three changes at the compiler and evaluator boundaries. For streaming, keep only record descriptions and the initial assignment path. For membership, disable streaming and ordered-function recognition. For ordered functions, retain only descriptions with `Ordered` set. Run the [CLI scenarios](../../../docs/acceptance.md) for the reduced cases.

Use the [four release workloads](../../../docs/development.md#run-the-full-suite-locally) with the pinned commands and inputs. Rotate base, candidate and Manyan over five launches each on the same Mac with one worker. Require completed checks and matching verdicts and counts.

Record CPU as user plus system time, elapsed time from a monotonic clock and peak RSS from macOS `wait4`. Compare unrounded medians under [TLA-006](../../../docs/product.md#tla-006-performance). These are development comparisons. Release qualification additionally covers everystate and TLC.
