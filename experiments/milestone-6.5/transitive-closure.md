# Why TransitiveClosure retained temporary paths

TransitiveClosure used 717 MiB to check two assumptions. Gotla retained each iteration's temporary paths until the entire assumption returned. I recommend reusing scratch storage between Boolean iterations while protecting borrowed values.

## Reproduction and scope

The public TransitiveClosure model defines five equivalent versions of transitive closure. The two assumptions compare them over every binary relation on sets up to size three. TLC and gotla pass with zero explored states. The cost occurs before the search begins.

The clean baseline was `korya-lambda` at `364927a`. Commit `647b96a` introduced the temporary pool and predicate reset. Commit `318f7e9` added a fast quantifier loop with the same lifetime. Support for operator arguments in `618983f` let the checker reach this workload. Earlier builds rejected the model.

Use the [survey inputs](lambda/summary.md) and Go 1.27.5 on macOS arm64. Build each revision with `go build -trimpath -buildvcs=true -o "$BIN" ./cmd/gotla`. Run this command in `specifications/TransitiveClosure` in the pinned Examples checkout.

```sh
GOMEMLIMIT=512MiB /usr/bin/time -l "$BIN" check TransitiveClosure.tla \
  --config TransitiveClosure.cfg --workers 1 --json
```

The first diagnostic run with `GODEBUG=gctrace=1` peaked at 717 MiB.

```text
{"version":1,"outcome":"pass","pending":[],"completed":[],"exhaustive":true,"count":0}
           751697920  maximum resident set size
```

The 512 MiB Go runtime target is soft. Peak RSS measures all resident process memory. A heap profile after forced collection showed that the evaluator still held most of the data.

## How the memory grew

1. **Why did memory stay high after garbage collection?** The worker still owned the allocations. A diagnostic build kept the worker live through a forced GC at the end of `execute`. The heap profile attributed 546.96 of 552.49 MiB in use to `value.Pool.Alloc`.
2. **Why so many pool entries?** Each path is a mapping. The profile attributed 445.90 MiB to `internal/eval/sets.go:260`, which builds mappings for a function space.
3. **Why so many paths?** `TC1` constructs all sequences up to length four for each pair tested. Lines 53–60 of the model define the nested search. A three-element support has 121 possible paths including the empty sequence.
4. **Why did completed iterations still occupy slots?** The general and planned loops advanced without restoring scratch. See `internal/eval/functions.go:121` and `internal/eval/quantifiers.go:32` at `364927a`. The baseline failed the new 1,024-visit regression test on its second visit.
5. **Why did the pool wait so long?** `internal/eval/frame.go:68` restores the mark when the whole predicate returns. Each assumption is one predicate in `internal/safety/safety.go:16–30`. The evaluator lacked a rule for which values could escape a Boolean iteration.

**Symptom.** Peak RSS exceeded 700 MiB on a zero-state model.

**Immediate cause.** The pool held temporary mappings for completed path searches.

**Root cause.** The evaluator gave these temporaries the lifetime of the enclosing predicate.

### Alternative explanations

Both assumptions reproduced the growth separately. Keeping only the first assumption used 169 MiB in a single run. Keeping only the second used 772 MiB. Only the second calls `TC5` with a named operator argument. These isolated peaks vary with GC and cannot be added together.

A single large domain would remain expensive even after recycling scratch between iterations. The prototype kept the same domain enumeration and dropped below 15 MiB. The original model has no state graph to store.

## Other affected paths

- **High.** Both quantifier loops retained temporary values across bindings. Shared bounds also built tuple keys for Boolean scans that never read them.
- **Medium.** Filters, `CHOOSE` and pruned existential guards can repeat expensive tests. The fix covers these paths too.
- **Separate work.** Action backtracking, set images and function constructors can return composites that outlive the iteration. They retain their existing storage rules. Individual large domains can still require substantial memory.

## Options and safety checks

A narrow change in `internal/eval/functions.go` could reset scratch just for general universal quantifiers. This misses optimized scans. Unconditional resets crashed the lazy and primed argument tests and invalidated a cached function in a separate test. Reverting that loop change would restore the original behavior.

The recommended fix covers both loops. It protects current and primed arguments and cached functions before releasing temporary storage. Reverting the evaluator change restores the earlier memory behavior without changing model inputs or stored data.

| Assumption | How checked | Result |
| --- | --- | --- |
| Outer arguments precede bound slots | Checked `compile.bindGroups` and `compile.scoped` and exercised current and primed arguments | Confirmed |
| A cached function can still reference the scratch pool | Disabled the guard in a local build and ran `TestQuantifierBorrow` | Confirmed |
| Domain members must remain usable after the test | Ran filters, choices, nested tuples and function construction through both workers and TLC | Confirmed |
| The model can finish with less memory | Repeated the unchanged CLI workload with identical JSON output | Confirmed |

**Counterfactual confirmed for the reported failure.** Recycling breaks the fifth link. The pool reuses temporary storage before a new iteration can accumulate another complete set of paths.


## Cost of the safety checks

Checking every iteration slowed MCPaxosTiny. Median elapsed time rose from 296.51 ms to 321.16 ms. I repeated the comparison with different thresholds for inspecting borrowed values.

| Maximum entries before checking | MCPaxosTiny elapsed (ms) |
| --- | ---: |
| Original evaluator | 299.62 |
| Every iteration | 328.24 |
| 16 | 326.28 |
| 64 | 317.57 |
| 256 | 301.55 |

The tuned version starts checking when the pool passes 256 live entries or 8,192 reserved payload words. The second condition covers a few large composites. These thresholds control cleanup frequency. They impose no model size limits.

## Five-run comparison

These measurements compare `364927a` with `5d94ecd` on one Apple M4 Max. Both binaries used one worker and `GOMEMLIMIT=512MiB`. I warmed each binary once, then alternated the order of five measured pairs. The table reports medians. CPU time combines user and system time. All paired JSON results matched.

| Model | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| TransitiveClosure | 3,938.77 → 1,011.74 | 1,670.12 → 1,002.19 | 716.47 → 12.88 |
| SlidingPuzzles | 607.67 → 654.84 | 610.30 → 667.62 | 18.11 → 17.91 |
| MCPaxosTiny | 299.85 → 304.15 | 301.67 → 304.85 | 10.98 → 10.78 |
| EWD840 | 6.32 → 6.41 | 7.56 → 7.57 | 6.67 → 6.64 |
| CigaretteSmokers | 2.85 → 2.92 | 3.81 → 4.05 | 5.83 → 5.77 |

### Isolated costs

| Benchmark | Before (ns) | After (ns) |
| --- | ---: | ---: |
| Scalar search, interpreter | 1,232 | 1,367 |
| Scalar search, planned | 1,114 | 1,217 |
| 1,024 temporary tuples | 34,558 | 36,580 |

The baseline used the same benchmark body through a local test overlay. Each scalar search examined 64 pairs. The extra lifetime checks cost time even when there was little storage to reuse.

### Tradeoffs

TransitiveClosure used 98.2% less peak RSS and 74.3% less CPU time. Elapsed time fell by 40.0%. All five peaks were between 12.53 and 13.13 MiB. The warmed baseline ranged from 716.22 to 717.69 MiB.

SlidingPuzzles slowed by 9.4% in elapsed time. MCPaxosTiny slowed by 1.1%. The smaller models showed absolute differences below a quarter millisecond.

I also tried moving both size checks out of the common path so Go could inline the initial comparison. SlidingPuzzles still took 647.49 ms against a fresh 608.26 ms baseline. The committed version took 654.04 ms in that comparison. The change left most of the overhead in place.

### Verification

The [new survey](scratch-survey.md) produced a byte-identical result table for all 188 configurations. The report links to the shared CSV. Gotla still agrees with TLC on 97 of 111 conclusive pairs. Three have completed formal review.

All 90 acceptance trials passed. The full Go suite, vet, targeted race checks and benchmark smoke checks passed. Four new CLI scenarios matched pinned TLC on outcome and state count. The lazy argument case also matched every printed value. Independent replay confirmed both new SlidingPuzzles traces reached the goal in 116 legal moves.

I used a separate local worktree and diagnostic builds for profiling, fault injection and threshold comparisons. The branch contains the guarded evaluator, tests and documentation. The original checkout remains unchanged.

## Prevention

- `TestQuantifierScratch` bounds live scratch across 1,024 visits with shared and independent domains. `TestSelectorScratch` covers filters, choices and pruned existential tests.
- `TestQuantifierBorrow` checks the lifetime of a cached function. The CLI cases cover nested paths, current and primed arguments, output events and retained results.
- The comment on `program.Bound` records the slot order required by the evaluator. A new cache holding borrowed values must protect them at each reset.
- Run `go test -run '^$' -bench '^BenchmarkQuantifier' -count=5 -benchtime=200ms -benchmem ./internal/eval` for the isolated benchmarks.

## Follow-up

The [SlidingPuzzles investigation](sliding-puzzles.md) resolved the slowdown. Direct comparison of identical elements and integer pairs reduced median elapsed time below the original baseline. TransitiveClosure retained its memory savings.
