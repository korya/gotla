# Shared blocks for retained values and the temporal graph

**Implemented.** The value pool and temporal graph now share [compact storage](../../internal/blocks/compact.go). The [comparison](../../experiments/milestone-6.5/retention/compact-tables/production.md) reports the results and links to the prototype alternatives.

## Approach summary

The value pool and graph previously had separate storage code with different rules for reading spare slots. Both now use `blocks.Compact[T]` for records that can move when the first block grows. Trace parents keep `blocks.Table[T]` because its pointers remain valid across appends. The value pool owns rollback and hash chains, while the graph owns edge order and fairness labels. Each owner keeps indices across mutations and borrows pointers only within a single operation.

A fixed width of 1,024 preserves value addressing and halves the graph block width. The [prototype study](../../experiments/milestone-6.5/retention/compact-tables/README.md) found more graph allocations at one boundary and mixed process results. The payoff is one implementation to maintain, with a modest reduction in code size.

## Out of scope

- Leave trace batching, variable-width state rows, symmetry representatives and value payload arrays unchanged.
- Keep the CLI, input formats, output, search order, temporal algorithms and release thresholds unchanged.
- Avoid runtime layout options, capacity hints, pooling across workers, public storage interfaces and changes to Go dependencies.

## Plan

### 1. Establish the storage contract

Add `internal/blocks/compact.go` and update the package comment in `internal/blocks/table.go`. Keep both types concrete, single-owner and usable from their zero value. Records must be safe to copy. Never copy either table after first use.

| Caller needs | Use | Pointer lifetime |
| --- | --- | --- |
| Append-only records with stable addresses | `blocks.Table[T]` | Across appends |
| Small initial allocation or tail removal, with stable live indices | `blocks.Compact[T]` | Until the next append or pop on that table |
| Runtime row width or separate payload lifetimes | Existing owner-specific storage | Follow that owner's rules |

| Method on `*Compact[T]` | Contract |
| --- | --- |
| `Len() int` | Return the live count. |
| `At(i int) *T` | Return a mutable pointer. Panic on negative, removed or unwritten indices. |
| `Append(v T)` | Write at the old length, then increment it. Preserve earlier values and indices. |
| `Pop()` | Panic if empty. Zero the entire last record before decrementing the count. Retain storage for refill. |

Use a private slice of blocks, a live count and a compile-time width. Start with the addressing in `internal/value/entries.go`. Write the next slot directly because `At(Len())` must panic. Call a private growth method only for a missing block or the end of a short first block.

```text
live count before append       action when first reaching this count
0                              allocate 4 slots
4, 8, …, 512                   double and copy the first block
1,024, 2,048, …                append another 1,024-slot block
after Pop                      reuse the slot if storage already exists
```

Test for absent storage independently of the live count. A rollback to zero can leave several full blocks available. Add `internal/blocks/compact_test.go` and register its tests and benchmarks in `internal/testcheck/workloads.json`.

### 2. Move retained entry metadata

Define `type entryTable = blocks.Compact[entry]` in `internal/value/pool.go`. Replace direct counts and old methods in `pool.go`, `index.go`, `relation.go` and `index_test.go` under `internal/value/`. Delete `internal/value/entries.go`. Keep handles, payload slices, equality and bucket selection in the value package.

Preserve the rollback sequence in `Pool.Rollback`. Roll back the relation dictionary and invalidate decoded views first. Clear only cached canonical handles that refer to discarded ordinals. Preserve borrowed handles, scratch slots and their contents across rollback. For each discarded entry, restore its bucket head, rewind the active payload when applicable, then call `Pop`. Finish rewiring collision chains before any append.

Move physical assertions from `internal/value/entries_test.go` into the new blocks tests. Remove the old file and replace its `TestEntryTable` registration only after preserving that coverage. Keep tests for discarded handles, collisions, relation reuse and splits in `value`.

Update the production `Allow` lists in `internal/archtest/packages.json` with this migration. Add `internal/blocks` for the following packages under `internal/`. Only `value` and, in step 3, `temporal` need direct imports.

```text
app/check   cli     compile   eval    optimize   program
safety      state   store     temporal           value
```

### 3. Move the two graph collections

Replace the fields in `internal/temporal/graph.go` with independent `blocks.Compact[vertex]` and `blocks.Compact[transition]` values. Use `Len`, `At` and `Append` and delete `internal/temporal/blocks.go`. Preserve the conversion from one-based state IDs to zero-based vertex indices.

Append a fresh vertex before borrowing the source vertex. Appending edges while editing that vertex is safe because the two tables own separate storage. Preserve root order, outgoing ranges, stutters, action IDs, projected destinations and label rows.

Keep graph behavior tests in `internal/temporal/blocks_test.go` and `graph_test.go`. Move the first-allocation assertion to `blocks`. Replace width-derived test sizes with explicit cases and fix `BenchmarkBlockRecord` at 4,097 vertices. Keep the temporary prototype accessor out of production.

### 4. Verify both consumers and measure the final build

Run the affected unit and integration tests after each migration. Run the CLI cases and local acceptance on the final build. Follow the full verification and acceptance sequence below before timing that build.

Compare the final executable with the current master and pinned Manyan on the same Mac. Check for repeatable regressions against master even when Manyan's limits allow them. Investigate any repeatable slowdown or memory increase before merging.

Record public comparisons under `experiments/milestone-6.5/retention/compact-tables/`. Keep prototype results separate. Update `docs/architecture.md` at the entry, trace and graph descriptions and mark the result in `docs/plan.md`.

Extend the retained value section of `docs/acceptance.md` with the three joint CLI cases below. Keep those cases separate from the counted acceptance trials. Pin historical links to deleted files in `docs/milestones/value-entry-blocks.md` and `experiments/milestone-6.5/retention/entry-blocks.md` to the pre-migration revision.

## Assumptions validated

The code review and prototype checks used the [baseline tree](https://github.com/korya/gotla/tree/c43a9c6dda1716c5534ed93a6f396f46a43d45c4). Source locations below refer to that tree.

| Assumption and falsifier | Evidence and result |
| --- | --- |
| One representation works unless either owner needs stable pointers across its own mutations. | `internal/value/index.go:31–68` finishes the split before insertion. `internal/temporal/graph.go:88–114,208–250` grows edges while holding vertex pointers. Neither needs a stable pointer into the growing table. |
| Other stores can remain independent. | `internal/blocks/table.go:38–45` promises stable addresses. `internal/store/store.go:37–49` maps variable-width rows. Both contracts remain intact. |
| Clearing must release references without allocating on refill. | `internal/value/pool.go:356–377` reads the outgoing entry before removal. The [prototype probe](../../experiments/milestone-6.5/retention/compact-tables/README.md#correctness-and-limits) checked full and partial rollback, including a short first block. |
| Both copies must disappear without consumer-specific storage branches. | The [build ledger](../../experiments/milestone-6.5/retention/compact-tables/code.csv) records seven production files and 12 fewer lines for `split`. Sharing growth alone added three lines. |
| The import change must stay within the stated packages. | `internal/archtest/imports_test.go:72–101,118–123` checks transitive imports. The prototype failed on the 11 paths in step 2 and passed after those rule changes. |
| A changed verdict, witness or traversal would rule out the design. | The prototype passed 82 local trials. All measured gotla outputs matched the baseline. The [limited traversal hashes](../../experiments/milestone-6.5/retention/compact-tables/traversals.txt) also matched. |
| Repeated performance losses would undermine the maintenance benefit. | The [comparison](../../experiments/milestone-6.5/retention/compact-tables/README.md#which-design-earns-its-complexity) ruled out runtime addressing and growth inside `Append`. The split version needs another comparison on the production build. |

## Project conventions to follow

- **Go and builds.** `go.mod:3`, `.github/workflows/ci.yml:23` and `AGENTS.md:9–19` pin the module, CI toolchain and native entry point. Step 4 uses Go 1.27.5.
- **Boundaries.** `docs/architecture.md:68–70,97` and `AGENTS.md:32–35` assign each representation one owner. Steps 1–3 keep mutable data local and the shared package independent of both engines.
- **Tests and benchmarks.** `docs/development.md:15–35` and `AGENTS.md:50–52` require independent workloads and dependency checks. Steps 1–3 use Go tests with real storage. The two pointer contracts differ, so no interchangeable service or mock is needed.
- **Format and verification.** `AGENTS.md:54–64,71–72` gives the checks and evidence rules for step 4. Keep private inputs and results outside the checkout.
- **Documentation.** `docs/README.md:9–17` and `AGENTS.md:103–106` govern step 4. Explain `skip-changelog` for an internal refactor. Document any user-visible effect under Unreleased instead.
- **Deployment.** All changes concern run-local memory. No persistent data migration, service port, URL, background work or new external input applies.

## Test plan

| Layer | Scenarios and expected results |
| --- | --- |
| Unit, step 1 | Test empty bounds, spare slots, empty pop, every doubling and growth through 8,193 records. Separately append five records, pop to two, refill to five, pop to zero and refill to five again. Check field clearing, retained block identity after full growth, partial rollback and refill from zero. Require zero allocations on reads and refill within previous capacity. Retain the stable-pointer tests for `Table`. |
| Integration, step 2 | Run `TestRetainedCollisionRollback`, `TestSplitRollback`, `TestDiscardedHandle` and `TestRelationBlockReuse`. Confirm exact equality, live handles, newest-first bucket chains and invalidation before ordinal reuse. |
| Integration, step 3 | Check vertex counts immediately below, at and above 1,024, 2,048 and 4,096 in `TestGraphBlocks`. In `TestProjectedEdges` retain the one-vertex case with two explicit edges and the separate two-state fixture. For each boundary `B` use `B−2` through `B+1` explicit edges. One synthetic stutter brings the total to `n+1`. Verify synthetic stutters, terminal vertices, labels, projected edges and allocation-free graph reads. |
| End to end, steps 2–4 | Preserve `cmd/gotla/finite_test.go:443–476` and `cmd/gotla/temporal_test.go:46–54,109–110`. Check the 1,025-state composite pass, limits, return to a known state, 4,098-state fair pass and last-branch loop. Run `TestTemporalViewCLI` with and without opt-in. |
| Joint scenario, step 4 | Extend the composite fixture with `Live == []<>(x[1] <= 1024)` under `PROPERTY Live`. Keep `INVARIANT Valid`. Expect exit 0 with 1,025 states and `Valid`, `Live` and `deadlock` complete. At a 1,024-state limit expect exit 2, `state-limit`, all three pending and none complete. Keep the original exit 1 action trace unchanged. |
| Joint counterexample, step 4 | In a separate run use `Below == []<>(x[1] < 1024)`. Expect exit 1 with `Valid`, `Below` and `deadlock` complete and none pending. Require property `Below`, the root followed by `<<1024, {0, 1024}>>` and `loop = 2`. Verify that stuttering there violates recurrence. |
| Manual, step 4 | Run the [root checks](../../AGENTS.md#check-a-change), including a fresh build and local acceptance. Compare pass, limit and violation JSON with base. Inspect the closing transition of the fair loop. |

Benchmark compact append, indexed reads and pop/refill separately. Keep setup outside `b.Loop` and verify work counts. Repeat the [package comparison](../development.md#compare-package-benchmarks) for blocks, value, temporal and trace. Include graph sizes 1, 512 and 4,097, labeling and retained entry operations. Report time, bytes and allocations per operation.

Before timing BPConProof, compare two untimed instrumented builds at the 500,000-state cap. Require the same admitted count and [ordered SHA-256 digest](../../experiments/milestone-6.5/retention/compact-tables/README.md#correctness-and-limits) of parent fields and state words. Matching `state-limit` JSON alone cannot prove equal work. Keep instrumentation out of timed executables.

Verify the [pinned references](../development.md#run-the-full-suite-locally) and run [full acceptance](../acceptance.md#run-a-candidate) before measuring the four release workloads. Set `GOTLA` to the candidate path. Use the same private manifest throughout. Require all 90 candidate trials and agreement on all four workloads. Missing or invalid required comparisons block adoption. Record gaps in TLC and everystate separately.

```sh
go run ./cmd/reference verify -suite full -private "$MANIFEST"
go run ./cmd/reference accept -candidate "$GOTLA" -suite full -private "$MANIFEST"
go run ./cmd/reference measure -candidate "$GOTLA" -suite full -private "$MANIFEST"
```

Measure whole processes on the four [TLA-006 workloads](../product.md#tla-006-performance) and the public study inputs. Use five runs per release configuration and one worker. Match inputs, checks and exclusions across tools. Report CPU, elapsed time and peak RSS separately.

Compare unrounded median wall time against `M + min(M/4, 2 s)` and median peak RSS against `2.5 × Manyan` per release configuration. Here `M` is Manyan's median wall time. Keep capped results separate.

## Risks and mitigations

- **Stale pointers can silently corrupt records.** Keep indices across mutations. Test relocation during early growth and replay witnesses after crossing blocks.
- **Smaller blocks increase directory entries.** Memory still grows with the maximum record count. Measure large graphs and retained capacity after rollback. The table adds no concurrency or limits on exploration.
- **Whole-process noise can mask a regression.** Repeat suspect results with rotated order on a quiet Mac. Stop on any correctness mismatch or failed performance limit. Keep both original implementations if shared storage causes a reproducible regression.
- **The import permissions extend beyond two direct callers.** Verify each dependency path and reject unrelated imports. If one owner must revert, restore its adapter and tests together, then recompute transitive permissions.

## Counterfactual

**Confirmed.** The implementation passed the scenario checks and both performance limits on every release workload. See the [measurements](../../experiments/milestone-6.5/retention/compact-tables/production.md).

| Success criterion | Plan coverage |
| --- | --- |
| Remove duplicate storage and test its contract independently | Steps 1–3 replace both implementations and register shared tests. |
| Keep inputs and native execution unchanged | Step 4 checks TLA-001 and TLA-004 with the existing CLI and fixtures. |
| Preserve results, limits, output, action checks, deadlocks and exit codes | Steps 2–4 cover TLA-002, TLA-003, TLA-010 through TLA-012 and TLA-016. |
| Preserve fairness, safety paths, loops and stuttering | Steps 2–4 cover TLA-013 through TLA-015 and the stuttering part of TLA-017. |
| Keep per-workload time and memory within limits | Step 4 measures TLA-006 without changing its thresholds. |

## Open questions

None. The approved design uses 1,024-slot blocks for both consumers. Trace storage retains its stable addresses. No product requirement changed.
