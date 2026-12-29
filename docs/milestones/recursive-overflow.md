# Reuse recursive helper results after a collision

Repeated calls to a pure helper can miss the cache at every recursion level. Add eight replaceable entries per worker while protecting all 512 primary slots. See [the architecture](../architecture.md#3-compile-once-and-enumerate-successors) for the cache boundaries.

## Approach summary

The [recursive cache](recursive-constant-calls.md) keeps the first result in each primary slot. Previously, a second key that mapped to that slot always recomputed its result. Evicting the first result can make a later evaluation exhaust the recursion limit before finding a violation.

Keep the primary table intact and consult the overflow table only on a primary collision. A hit requires the same instruction and the complete tagged argument. The worker stores a scalar or copies up to twelve scalar words from a flat collection. A collection hit copies the words into fresh scratch space. This costs a copy on each collection hit and protects the result when the worker reuses scratch memory.

## Out of scope

Keep the existing optimizer proof, call eligibility, primary hash, ordinary call caches and 256-frame guard. Leave recursive self-calls, indexed functions, nested argument inspection, search, CLI flags, formatting and translation unchanged. Exclude cross-worker sharing, user controls and changes to product thresholds.

## Plan

1. **Pin the boundary behavior.** Add the two cases below to `cmd/gotla/finite_test.go`. Keep the plain evaluator comparison for cases where both workers complete. Use independent expectations at the depth boundary. Extend the pressure controls under `experiments/milestone-6.5/recursive-constant-calls/` with single-use and alternating inputs.
2. **Own eight entries per worker.** In `internal/eval/plan.go`, add an optional `*overflowTable` to `execution`. Allocate on the first eligible collision. Define the fixed array and entry operations in `internal/eval/overflow.go`. Each entry holds `site int`, `arg value.Word`, `kind value.Kind`, `n uint8` and `items [12]value.Word`. Share the twelve-word limit with `Worker.cacheable`.
3. **Route only occupied misses.** In `internal/eval/calls.go`, change the collision branch of `Worker.recursiveCall`. Leave `peek`, primary hits and empty slots untouched. Preserve `site = id + 1` and reserve zero for empty entries. Select the overflow slot as below. Compare both key fields before reuse and call `w.poll()` on every hit.
4. **Keep results independent of scratch.** On a miss, call `w.scope` once. After successful evaluation, require `w.cacheable(y)` before replacing the selected overflow entry. Store scalar results in `items[0]`, including zero. For collections, copy `Pool.Items(y)` immediately and store the word count. Return the original result on a miss. On a collection hit, use `Pool.Alloc(kind, n)` and copy exactly the live prefix.

   Store the kind explicitly, including for empty sets and mappings. Never save a borrowed slice or composite handle, return the entry array, or promote an overflow result with `Pool.Keep`. A completed outer call may replace an inner overflow entry after unwinding. A fault leaves any completed inner entry alone. Preserve the primary vacancy recheck in `fillCall`.
5. **Test and measure.** Cover storage and dispatch in `internal/eval/constant_calls_test.go` and dependencies in `internal/eval/labels_test.go`. Register tests and benchmarks in `internal/testcheck/workloads.json`. Run the matrix below and store reviewed public evidence alongside the controls.
6. **Document the exception.** Update the recursive row in `docs/architecture.md`, the original blueprint, `docs/development.md` and Unreleased in `CHANGELOG.md`. Explain that reuse can allow more checks to finish within the existing frame limit.

The index folds three groups of argument bits. It only selects a candidate.

```go
u := uint64(x)
index := ((u>>2 ^ u>>5 ^ u>>8) + uint64(site)*37) & 7
```

```text
Eligible recursive call
  ├─ Primary hit       → poll and return
  ├─ Primary empty     → existing evaluation and conditional insertion
  └─ Different key     → probe overflow
                           ├─ Hit  → poll and return scalar or fresh collection
                           └─ Miss → evaluate and replace only on cacheable success
```

## Assumptions validated

**Refuted for primary eviction.** Keys 4 and 345 collide under the hash in `internal/eval/calls.go:76`. Replacing even a scalar primary result lost a completed violation in the first example below. The separate prototype preserved it. The guard in `internal/eval/frame.go:133` counts actual recursive entries.

**Confirmed for bounded storage.** `internal/value/pool.go:91` permits reuse after reset. Lines 112 and 121 provide access and fresh allocation. A local overlay alternated keys 4 and 345, reset scratch and reused its first slot for 99. Both keys returned their original singleton sets and the pool retained one entry.

The proposed entry layout measured 120 bytes on arm64, or 960 bytes for eight slots before allocation rounding. Each worker also gains one pointer.

**Confirmed for repeated collisions.** The 25 rotating trials compare the [8,000-input control](../../experiments/milestone-6.5/recursive-constant-calls/pressure.tla.in) with one worker on an Apple M4 Max. Each row below gives whole-process medians. The prototype used a separate scalar field and a kind tag in a word. Step 2 simplifies that representation, so repeat the measurements before adoption.

| Build | CPU ms | Wall ms | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Before recursive caching, f6517b1 | 14.072 | 15.082 | 7.375 |
| Primary only, b6d066c | 14.133 | 15.314 | 7.328 |
| Eight overflow entries | 12.525 | 13.544 | 7.266 |
| Manyan 0.23.0 | 7.658 | 9.267 | 7.281 |

**Partial for general speedups.** A single extra entry helped consecutive repeats but missed alternating keys. Eight entries captured repeats across the tested groups of two, four and eight. Larger tables cost more and still suffer collisions. A single-use control took slightly more CPU with overflow. Require savings on repeated collisions and investigate sustained regressions elsewhere.

## Project conventions to follow

- **AGENTS.md:11,54–68** Use Go 1.27, real evaluator fixtures and registered benchmarks in steps 1 and 5. Run the repository checks below.
- **AGENTS.md:37** Keep mutable state local to one worker in steps 2 through 4. Keep the evaluator and value package interfaces unchanged.
- **AGENTS.md:71–76** Compare equivalent runs in step 5. Keep private inputs and evidence outside the repository.
- **AGENTS.md:118–121** Document the user-visible improvement in step 6.

The change needs no services, ports, URLs, migrations, background jobs or new dependencies.

## Test plan

**Unit.** At the same site, integer keys 4, 345 and 2588 share a primary slot. The last two also share an overflow slot. Insert 4, then 345, then 2588 and verify that only 345 loses its entry. Check different sites, tags, negative integers, scalar zero, false, empty collections and mappings. Exercise twelve words, thirteen words, nested collections, scratch recycling, nested publication, faults, cancellation and separate workers.

**Cancellation.** Warm an overflow entry, cancel the worker context and set `untilPoll = 0` immediately before the hit. Require `context.Canceled` from that lookup. The existing interrupt test in `cmd/gotla/main_test.go:325` covers loading only.

Add a CLI integration case with an injected `Explore` operation running the second walk below on a planned worker. Insert `PrintT(k)` after the helper at `k=250` outside its body. At this point the walk has reused the overflow entry. Have the worker's print callback cancel the context. Propagate the evaluation error through the application and require exit 2, outcome `incomplete` and cause `cancelled`. Avoid sleeps or timing assumptions.

**Integration.** Exercise the expression path in `internal/eval/expression.go:58` and both membership and predicate paths in `internal/eval/dispatch.go:121–127`. On a warm overflow hit, verify that `peek` still records the source read. Change only that variable and compare predicate and fairness labels against ordinary evaluation. Check post-state bypass, lazy failures, effects, ordered output and unchanged ordinary map capacity.

**End to end.** Use this module with `INIT Init`, `NEXT Next` and `INVARIANT Check`. Change only the comparison with 4 in the recursive argument for the second case.

```tla
---- MODULE Probe ----
EXTENDS Integers
VARIABLE x
Init == x=0
Next == x'=(x+1)%4
RECURSIVE Cost(_), Walk(_,_)
Cost(z) == IF z=0 \/ z>10 THEN 0 ELSE 1+Cost(z-1)
Walk(k,u) == IF k=0 THEN x<2 ELSE (Cost(u)>=0 /\ Walk(k-1,IF k=4 THEN 345 ELSE 4))
Check == Walk(256,4)
====
```

| Recursive argument condition | First positive-depth key | Master b6d066c | Replace primary | Overflow |
| --- | ---: | --- | --- | --- |
| `k=4` | 4 | Violation | Incomplete | Violation |
| `k=256` | 345 | Incomplete | Violation | Violation |

TLC confirmed both violations at two. Require exit 1, property `Check` and trace zero, one, two. Keep the existing cold-depth, state-limit and cancellation cases incomplete with exit 2 and the correct cause. Reject changes to completed verdicts, effects or traces. Verify every newly completed outcome independently.

**Performance.** The current collision benchmark in `internal/eval/constant_calls_test.go:224` would warm the overflow slot after one iteration. Separate primary hits, overflow hits, forced misses and alternating replacements. Measure flat copies and retained pool growth independently. Repeat the pressure test, late violation and 80,000-input control. Compare single-use keys and groups of two, four and eight at strides one, two, four and eight.

**Reproduce the inputs.** Start from the pressure control above. For the larger run, change the state modulus from 8,000 to 80,000. For single use, also change `Walk(5)` to `Walk(2)`. Both keep the same set helper. The first call at depth zero uses the ordinary cache.

For alternating keys use a 12,000-state cycle starting at zero. Replace the walk declaration and definitions with the following fragment. Substitute integer literals for group size `N` and stride `S`. Run all combinations of `N` in 2, 4, 8, 16 and `S` in 1, 2, 4, 8.

```tla
RECURSIVE Walk(_,_)
Walk(k,u) == IF k=0 THEN TRUE
             ELSE (F(u)={u,u+1}) /\ Walk(k-1,x*N*S+S*((k-1)%N))
Check == Walk(17,x*N*S)
```

The sixteen recursive keys per state follow `S * (x*N + k%N)` for `k` descending from 16 through 1. For a deterministic replay, start with empty tables and keep them across all states. Use the primary hash in `internal/eval/calls.go:76` with the same site throughout. On a primary collision apply the overflow formula with mask `capacity-1`. Count exact overflow hits and replace on each overflow miss. A constant site offset only permutes slots.

| Group size at stride one | One slot | Eight slots | 64 slots |
| --- | ---: | ---: | ---: |
| 2 | 630 | 164,416 | 164,416 |
| 4 | 108 | 142,464 | 142,464 |
| 8 | 0 | 95,488 | 95,488 |
| 16 | 0 | 0 | 0 |

These counts come from replaying keys, independently of timing. Eight slots match 64 on these sequences. Neither size helps the 16-key cycle with this index. Run seven rotating trials per synthetic variant and 25 for the original pressure comparison.

**Manual qualification.** Compare the baseline and candidate on the 154 generated cases and 188 public configurations with a 1,000-state cap for the public comparison. Count incomplete runs separately. Repeat the seven generators, bounded Huang run and four release controls.

The local manifest `~/.local/share/gotla/recursive-overflow-inputs.json` identifies G1 through G7 and pins their inputs. Verify its digests and use its private runner with five rotating trials. Keep this manifest outside the repository. Cap Huang at 5,000 states.

Report CPU, elapsed time and peak RSS per workload. Apply [TLA-006](../product.md#tla-006-performance) on each release control with the pinned references.

```sh
python3 scripts/release.py check
gofmt -l .
go vet ./...
go run ./cmd/checkci
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
```

## Risks and mitigations

Overflow replacement changes which optional results remain warm. The index cannot guarantee a hit or completion. Keep every real resource stop visible. Copying collections may increase scratch capacity even though overflow storage stays fixed. Measure both scratch and retained words. Reject unbounded promotion, lost dependencies, incorrect completion or a reproducible regression on ordinary workloads.

## Counterfactual

**Confirmed for planning.** Steps 1 through 5 cover existing inputs, verdicts and traces under TLA-001, TLA-002 and TLA-011 through TLA-015. Steps 3 through 6 preserve incomplete runs, diagnostics, events and exit status under TLA-003, TLA-008, TLA-010 and TLA-016. Steps 2, 4 and 5 check bounded storage and performance under TLA-006. No product requirement changes.

## Decision

Approved eight replaceable overflow entries per worker. Keep all primary entries. The [implementation results](../../experiments/milestone-6.5/recursive-constant-calls/README.md#overflow-cache) include workloads where replacement adds overhead.
