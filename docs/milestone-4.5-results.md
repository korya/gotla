# Milestone 4.5 results

Paxos finished about 4.26 times faster than Milestone 4 with the same checks. The candidate still missed [both release limits](product.md#tla-006-performance) on every measured model. EWD840 requires fairness and remains outside this development comparison.

## What changed

The [plan](milestone-4.5.md) now covers argument forwarding, field lookup, compiler storage, bounded operator reuse and temporary collection buffers. The earlier [experiments](milestone-4.5-probes.md) measured a smaller prototype.

The checker keeps the original interpreter as a control. A separate optimizer groups equivalent functions and recognizes stable operands. A worker owns all cached results and hints. The CLI, configuration, search order and state identity stay unchanged.

## Whole processes

I measured five fresh processes per build and workload on an Apple M4 Max with Go 1.27.5. Each used one worker. The launch order reversed each round. The table gives separate medians for wall time and peak resident memory. Ratios divide the candidate by Manyan 0.23.0.

| Workload | Milestone 4 ms | Without direct membership ms | Candidate ms | Manyan ms | Time ratio |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 1,439.520 | 335.795 | 337.786 | 162.021 | 2.08 |
| Private 1 | 27,112.992 | 23,109.916 | 20,876.766 | 8,265.863 | 2.53 |
| Private 2 | 13,544.635 | 13,954.287 | 12,664.450 | 5,053.771 | 2.51 |

| Peak RSS in MiB | Milestone 4 | Without direct membership | Candidate | Manyan | RSS ratio |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 11.906 | 10.516 | 10.359 | 7.203 | 1.44 |
| Private 1 | 16.797 | 17.969 | 13.375 | 6.328 | 2.11 |
| Private 2 | 16.703 | 17.672 | 13.969 | 6.125 | 2.28 |

Direct membership helped both private models in all five pairs. Paxos was essentially unchanged with this shortcut. Each test still evaluates the entire explicit set, even if the first element matches.

Private 1 showed substantial timing variation during local development. Other checks overlapped parts of the comparison. Its baseline ranged from 25.54 to 40.59 seconds. Its candidate ranged from 20.51 to 23.15 seconds. The ranges warrant a repeat on an idle machine before release.

All 60 launches passed the reviewed checks. Each series has its own build identity and captures. The driver checked the requested properties, arguments, state counts, verdicts and process exits. The Go builds also agreed byte for byte on complete workload output.

The [development commands](development.md#compare-safety-implementations) reproduce the four-way experiment. I used a temporary driver with the same order and checked the repository test separately on Paxos. That repeat measured 337.65 ms for the candidate and 166.55 ms for Manyan.

## Work avoided

The first prototype still followed several layers of lazy bindings to retrieve simple arguments. The new plan preserves lazy computation where necessary and bypasses redundant slots for stable references. The instruction stream retains the original body ID for diagnostics.

The compiler also grew its instruction and location arrays repeatedly. A fixed reservation improved the private cases but wasted space on smaller programs. The implementation grows the two arrays together at 2,048 and 8,192 instructions. Paxos never reaches either threshold.

The operator cache has a separate lifetime from function reuse. A worker can store 2,048 successful results keyed by call site and available scalar arguments. The cache declines nested collections and flat results exceeding twelve words. This limits how much temporary storage it promotes.

### A correctness control

An experimental cache forced every argument to form its key. The following invariant must pass at zero.

```tla
F(a,b) == \A j \in {1} : IF a THEN TRUE ELSE b = j
OK == F(TRUE, 1 \div x)
```

The eager experiment reported division by zero. The implementation declines reuse when it cannot obtain an argument without evaluation. The [CLI tests](../cmd/gotla/finite_test.go) compare the optimized path and control for this case and check the expected verdict independently.

## Work and allocation profiles

Independent instrumented builds counted calls to `expr`, actual function constructions and operator cache hits. I read `runtime.MemStats` after one complete launch per workload and build. These process totals include startup. Cumulative allocated bytes can exceed peak resident memory because storage becomes available for reuse.

| Workload | Expression visits before | Visits after | Fewer visits | Operator hits | Misses with a key |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 169,812,926 | 24,467,753 | 85.6% | 0 | 0 |
| Private 1 | 2,716,875,299 | 1,668,095,140 | 38.6% | 28,917,033 | 692 |
| Private 2 | 1,582,094,595 | 1,043,868,070 | 34.0% | 13,144,782 | 376 |

Paxos explored 3,921 distinct states. It constructed 50,898 functions instead of 662,359. Each private workload constructed only eleven functions per build. This explains why the earlier function optimization helped Paxos so much more.

| Workload | Allocations before | Allocations after | Allocated MiB before | Allocated MiB after | GC cycles before | GC cycles after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 4,610,528 | 47,900 | 102.06 | 6.40 | 37 | 2 |
| Private 1 | 77,109,753 | 51,642 | 1,007.92 | 10.22 | 288 | 3 |
| Private 2 | 21,417,461 | 61,107 | 313.50 | 10.90 | 90 | 3 |

The new set and quantifier paths use a local twelve-word buffer. A larger result grows into a normal slice. The saved allocations include work avoided by function and operator reuse.

### Remaining costs

Separate CPU profiles still put most execution inside the interpreter. The two private runs spent 35.9% and 35.4% of samples directly in `expr` and `complex` combined. Quantifier callbacks appeared on 90.3% and 84.9% of sampled stacks. Inclusive samples overlap and cannot be added. The short Paxos profile had only 300 ms of samples.

Both private runs now perform only three garbage collections in the diagnostic build. Sampled allocation profiles still show the instruction and location slices among the largest sources of allocated bytes. The optimizer also copies the instruction slice on its first rewrite. Allocation samples include profiler overhead and cannot establish peak live memory.

I recommend testing specialized loops for common quantified predicates next. Compare them against the current interpreter on the same prepared programs. The experiment must preserve cancellation, short-circuit order, effects and error locations. For memory, measure an alternative to copying the entire instruction slice when only a few sites change.

## Independent benchmarks

Five 200 ms samples per benchmark gave these medians. Other local checks ran during the samples. These figures measure individual operations on prepared inputs.

| Operation | Milestone 4 ns | Candidate ns | Candidate bytes per operation |
| --- | ---: | ---: | ---: |
| Lower six instructions | 531.70 | 550.50 | 1,292 |
| Emit the next Counter row | 24.98 | 25.15 | 0 |
| Check a pair of states | 21.09 | 24.41 | 0 |
| Explore prepared Counter rows | 481.50 | 473.20 | 1,000 |

The pair check regressed by 3.32 ns. I isolated the added dispatch and cleanup checks with temporary builds of this benchmark. Its input uses no planned instructions. Removing the forwarding check reduced a separate median from 25.53 to 22.79 ns. Removing only the predicate cleanup check gave 24.22 ns. Removing both gave 22.62 ns.

The extra checks remain in the measured build. Moving the forwarding case out of the common instruction path deserves another benchmark. The Counter process took 3.496 ms and 5.078 MiB against Manyan's 3.963 ms and 3.266 MiB. Counter is a development control.

| Isolated workload | Median ns | Bytes | Allocations |
| --- | ---: | ---: | ---: |
| Group two equivalent functions | 231.10 | 480 | 12 |
| Reject free locals | 109.50 | 96 | 5 |
| Construct, reuse and reset a function | 55.40 | 0 | 0 |
| Test membership in eight elements | 33.28 | 0 | 0 |
| Read a literal field | 4.52 | 0 | 0 |
| Alternate cached argument keys | 15.75 | 0 | 0 |
| Read through two nested bindings | 18.72 | 0 | 0 |
| Read the forwarded operand | 2.89 | 0 | 0 |

Run the package comparisons from the repository root. Repeat the shared benchmarks on `e7dc436` for a baseline.

```sh
go test -run '^$' -bench . -benchmem -count=5 -benchtime=200ms \
    ./internal/compile ./internal/optimize ./internal/eval ./cmd/gotla
```

## Verification

The package checks passed on macOS arm64 and with amd64 emulation. The tests exercised 44 finite CLI scenarios. The focused safety test passed all 58 trials. Formatting, `go vet` and the race detector passed.

| Suite | Front end | Candidate acceptance | Milestone 4 acceptance |
| --- | ---: | ---: | ---: |
| Local | 68/68 | 58/82 | 58/82 |
| Public | 78/78 | 60/86 | 60/86 |
| Full | 88/88 | 64/90 | 64/90 |

The unfiltered acceptance commands still exit 1. The same temporal and fairness checks remain incomplete in both builds. All 258 paired trials matched on exit status, stdout and stderr after normalizing only the random filename digits in the write failure.

I tested three deliberately incorrect builds outside the checkout. Each failed its corresponding CLI regression.

| Safeguard removed | Observed failure |
| --- | --- |
| Distinguish current and successor function reads | The checker passed a violated action property. |
| Evaluate elements after the first membership match | The checker passed a model that should report a later evaluation error. |
| Inspect only available operator arguments | The checker evaluated the unused division and rejected a passing model. |

Statement coverage reached 83.1% across packages. The optimizer and `internal/eval/plan.go` reached 100% statement coverage. This measures executed statements. The negative examples and independent verdicts test observable behavior.

```sh
gofmt -l .
go vet ./...
go run ./cmd/checkci
GOARCH=amd64 go run ./cmd/checkci
go test -race -count=1 ./...
go test -count=1 -coverpkg=./... -coverprofile="$TMPDIR/gotla-coverage.out" ./...
go tool cover -func "$TMPDIR/gotla-coverage.out"
```

Follow the [front-end](development.md#test-the-native-front-end) and [acceptance](acceptance.md#run-a-candidate) instructions with each binary. Private models, filenames and logs stay outside this repository.
