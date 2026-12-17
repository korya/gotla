# SlidingPuzzles comparison cost

The scratch storage change slowed SlidingPuzzles by about 8% in a repeat run. A code layout change affected a workload that recursively compared millions of tuple elements. I recommend keeping scratch reuse and comparing identical words and integer pairs directly.

## Scope and reproduction

The [first comparison](transitive-closure.md) measured a 9.4% increase in elapsed time. A fresh seven-run comparison reproduced the slowdown. Median elapsed time rose from 582.88 to 629.67 ms. Both builds found the same `KlotskiGoal` violation.

The original checkout stayed clean on `korya-lambda` at `364927a`. I investigated in a clean worktree on `korya-quantifier-scratch` at `2b8d192`. Commit `f82db84` introduced scratch reuse. Commit `5d94ecd` added capacity tracking and deferred cleanup for small predicates. Commit `ef8da57` changes comparison inside the value pool.

Use the [pinned example](lambda/summary.md) on an Apple M4 Max with Go 1.27.5. Build each revision from the repository root. Run from a fresh copy of the model directory with the survey library inputs.

```sh
go build -trimpath -buildvcs=true -o "$BIN" ./cmd/gotla
cd "$MODEL"
GOMEMLIMIT=512MiB "$BIN" check SlidingPuzzles.tla \
  --config SlidingPuzzles.cfg --workers 1 --json
```

Expect exit status 1 and a trace with 117 states. Replay the trace using the [board and move checks](results.md#lambda-and-operator-arguments).

## Why the change mattered

1. **Was the delay in the checker?** CPU time rose with elapsed time. The seven-run medians were 586.86 ms of CPU before the memory work and 633.30 ms after it.
2. **Did releasing scratch cause it?** The evaluator never released scratch inside a Boolean loop on this input. Local counters recorded 2,504,544 checks, at most 118 live slots and 1,819 reserved words. Both measures stayed below the thresholds in `internal/eval/quantifiers.go`.
3. **What reproduced it?** I added just the pool changes to the baseline. Median elapsed time rose from 585.33 to 630.82 milliseconds. Disabling cleanup on the scratch branch still took 638.44 milliseconds in that three-run experiment.
4. **Why could bookkeeping matter so much?** Capacity grew only 377 times in 2,411,012 allocations. Disassembly showed `Pool.Alloc` grew by 16 bytes, moving `Pool.Compare` and later code. Shifting the original build by 16 bytes reproduced the slowdown without any scratch changes.
5. **Why was the workload sensitive?** Both CPU profiles placed `Pool.Compare` first by direct sample count. The original loop called itself for all 77,453,160 visited element pairs. Of those, 47,752,696 were identical words and 24,747,961 were unequal integers. The new loop handles those 93.6% directly in `internal/value/pool.go`.

**Symptom.** The same 116 moves took longer to find.

**Immediate cause.** A small change in executable layout slowed this arm64 build. The experiments establish sensitivity to code placement. They do not identify the exact processor mechanism or isolate a single instruction.

**Root cause addressed.** The shared comparator paid for recursive dispatch on identical elements and integer coordinates. This made the checker sensitive to small changes in the cost of that path.

## Controls and other callers

I added one or two empty functions in local diagnostic builds. Each ran once at startup. The original comparator had identical disassembled instructions after removing addresses in the first two builds. The shifted builds moved later code too.

| Build | Comparator start | Median elapsed (ms) |
| --- | --- | ---: |
| Original | `0x1000b0fd0` | 598.88 |
| Original plus 16 bytes | `0x1000b0fe0` | 644.37 |
| Original plus 32 bytes | `0x1000b0ff0` | 616.64 |
| Scratch reuse | `0x1000b0fe0` | 645.45 |
| Scratch reuse plus 16 bytes | `0x1000b0ff0` | 623.12 |
| Direct comparisons, prototype | `0x1000b0fe0` | 496.32 |
| Prototype plus 16 bytes | `0x1000b0ff0` | 487.89 |

Each row uses four measured runs after warmup. The local builds changed no model inputs. The committed code contains no artificial padding.

- **High correctness impact.** Set sorting, duplicate removal, membership and function key ordering use the same comparator. An ordering change could alter reachable states or witnesses.
- **High performance impact.** TransitiveClosure also compares many nested values. Its elapsed time fell by a further 33% compared with scratch reuse alone.
- **Small observed costs.** EWD840 took 0.44 ms longer than the scratch build. The isolated collection benchmark rose from 32.98 to 34.08 ns per operation.

## Decision

Changing source order to move instructions could recover some time in a particular build. The layout trials show that another build could lose the benefit. Reverting that change would restore the original placement for the same toolchain.

The recommended change keeps the existing length and kind ordering. Equal words skip recursion. Integer pairs compare as signed words because both low tag bits are zero. Other pairs still use structural comparison, including equal values held at distinct addresses. Reverting `ef8da57` restores the original comparator while keeping the memory improvement.

| Assumption | Check | Result |
| --- | --- | --- |
| Equal handles identify equal values within a pool | Compared retained and temporary nested values with shared prefixes | Confirmed |
| Tagged integers preserve signed order | Tested minimum and maximum encodings, negative numbers, zero and mixed kinds | Confirmed |
| The new loop preserves structural order | A local comparison against the old routine covered 1,079,521 ordered pairs of generated values up to four levels deep | No differences |
| The improvement survives a layout change | Shifted the prototype by 16 bytes | Both placements beat the original |

**Counterfactual confirmed for this model.** The new loop removes the recursive calls identified in step five. Both prototype placements and the final binary beat the original build. Other workloads and processors can respond differently.

## End-to-end measurements

I warmed up each binary once and measured six rounds on the same Mac. The rounds covered all six orders of the three binaries. Each check ran with one worker and `GOMEMLIMIT=512MiB`. The table shows medians and combines user and system CPU time. Parsed JSON matched for every run.

| Model | Build | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| SlidingPuzzles | Original `364927a` | 597.84 | 595.17 | 17.98 |
| SlidingPuzzles | Scratch reuse `2b8d192` | 645.28 | 642.95 | 17.71 |
| SlidingPuzzles | Both changes `ef8da57` | 498.18 | 496.04 | 17.71 |
| TransitiveClosure | Original `364927a` | 3,990.26 | 1,675.41 | 716.91 |
| TransitiveClosure | Scratch reuse `2b8d192` | 1,011.11 | 997.32 | 12.72 |
| TransitiveClosure | Both changes `ef8da57` | 681.10 | 668.07 | 12.84 |
| MCPaxosTiny | Original `364927a` | 299.97 | 301.78 | 10.92 |
| MCPaxosTiny | Scratch reuse `2b8d192` | 303.67 | 304.44 | 10.85 |
| MCPaxosTiny | Both changes `ef8da57` | 297.87 | 298.51 | 10.94 |
| EWD840 | Original `364927a` | 6.29 | 7.22 | 6.57 |
| EWD840 | Scratch reuse `2b8d192` | 6.31 | 7.01 | 6.55 |
| EWD840 | Both changes `ef8da57` | 6.56 | 7.45 | 6.66 |
| CigaretteSmokers | Original `364927a` | 2.54 | 3.34 | 5.79 |
| CigaretteSmokers | Scratch reuse `2b8d192` | 2.60 | 3.40 | 5.82 |
| CigaretteSmokers | Both changes `ef8da57` | 2.51 | 3.33 | 5.70 |

## Prevention and verification

`TestCompositeOrder` checks nested prefixes, signed boundaries and mixed types. The new CLI scenario checks repeated signed tuple keys and function lookup. TLC and both evaluator paths passed with three states.

`BenchmarkTupleCompare` fell from 9.885 to 4.527 ns per operation with zero heap allocations. These are seven-sample medians. I used the same test code with the old and new implementations of `pool.go`.

```sh
go test -run '^TestCompositeOrder$' -bench '^Benchmark(TupleCompare|Collections)$' \
  -count=7 -benchtime=250ms -benchmem ./internal/value
```

The [survey](comparison-survey.md) reproduced all 188 rows exactly. The report links to the shared CSV. All 90 acceptance trials, the full Go suite, vet, targeted race checks and benchmark smoke tests passed. An independent replay checked both TLC witnesses, both survey traces and the measured puzzle trace. Each reached the goal in 116 legal moves.

## Open questions

No compatibility decision is outstanding for this change. Performance evidence covers one Apple Silicon machine. Repeat the comparison before drawing conclusions for other architectures.
