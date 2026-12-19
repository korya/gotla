# Store retained value metadata in blocks

**Implemented.** Each value pool owns a table of 1,024-entry blocks. This avoids copying millions of records when one more distinct set or function enters the pool. The [shared compact implementation](compact-tables.md) replaced the [original table](https://github.com/korya/gotla/blob/c43a9c6dda1716c5534ed93a6f396f46a43d45c4/internal/value/entries.go).

## Approach summary

The checker stores small composite payloads in shared blocks. Each retained value also needs a record with its payload slice, hash and collision link. At baseline `1c67ea8` one growing slice held all those records. The [BPConProof probe](../../experiments/milestone-6.5/retention/entry-blocks.md) crossed the 2 GiB survey limit during a single append.

The new table starts empty and grows its first block from four slots. Later blocks have a fixed size, and existing handles still identify entries by ordinal position. Rollback clears discarded entries and keeps their slots for reuse. An extra lookup and a live-count check cost time on reads, so the [production comparison](../../experiments/milestone-6.5/retention/entry-blocks.md#production-results) measures both isolated reads and complete searches.

```text
Retained ordinal       0         1023     1024        2047     2048
                       └─ block 0 ─┘      └─ block 1 ──┘      └─ block 2 …
Rollback to 1024       keep all           clear used slots    clear used slots
Next new entry                            reuse slot 0
```

## Out of scope

- Changes to word encoding, payload allocation, hashing, state rows, symmetry, `VIEW`, parent links or search order.
- New CLI options, dependencies, persistence, model edits or release thresholds.
- An exhaustive BPConProof verdict. The change targets the observed allocation spike. The original search can still exceed the memory budget.

## Plan

The approved plan uses `1c67ea8` for source references. Production changes stay inside `internal/value`.

1. **Pin behavior and cost on the baseline.** Add layout-independent cases in `retention_test.go` and `relation_test.go`. Extend `internal/store/composite_test.go` and strengthen the existing growth case in `cmd/gotla/finite_test.go:388–409`. Record the shared benchmarks before changing the table. Register new tests and benchmarks in `internal/testcheck/workloads.json`.
2. **Add a private entry table.** Create `internal/value/entries.go` and `entries_test.go`. Store a directory of entry slices and a live count of type `int`. Provide private operations for checked access, append and removing the last entry. Keep the current `entry` fields intact. Use the rules below.
3. **Switch every reader and writer together.** Replace `Pool.kept` at `pool.go:69`. Return the live count from `Retained` at line 88. Update hash-chain traversal, mask comparisons, handle assignment and append at lines 330–353. Route ordinary reads, mask decoding and relation queries through the same checked access at `relation.go:105–148`. Preserve the reverse rollback sequence at `pool.go:358–385`.
4. **Check the integrated build.** Run the unit, integration, CLI and process comparisons below. Require unchanged behavior, matching ordered digests and lower median peak RSS on both capped workloads. Investigate any repeatable timing regression before accepting the layout.
5. **Record the result.** Update `docs/architecture.md`, `docs/acceptance.md`, `docs/plan.md` and this blueprint. Separate production measurements from [prototype evidence](../../experiments/milestone-6.5/retention/entry-blocks.md). Add the measured user effect to `CHANGELOG.md` under `Unreleased` when shipping the implementation.

### Table rules

| Operation | Required behavior |
| --- | --- |
| First insertion | Allocate four slots only when the directory is empty. A live count of zero after rollback does not imply an empty directory. |
| Growth | Double block zero only when full and smaller than 1,024 entries. At larger sizes, append a block only if the destination block is absent. Directory growth can copy slice headers. Never copy a full 1,024-entry block. |
| Append | Write at the old count using quotient and remainder by 1,024. Increment the live count after writing. The new handle uses the old ordinal. |
| Read | Reject internal indices outside `[0, live)` before addressing physical storage. Preserve the current bounds failure for invalid internal reads. Use the existing tag and relation flag decoding. Never retain an entry pointer across an append. |
| Rollback | Keep the no-op fast path. Undo relation registrations and invalidate scratch handles first. Read the last live entry, restore the hash chain and rewind the active payload where possible. Zero all three entry fields before reducing the count. Repeat down to the mark. |
| Reuse | Keep allocated blocks for the pool lifetime. A later append reuses the vacated ordinal. A previously issued handle for a discarded value must never escape through a cache. |

Only the first block can move its entries. Its doublings copy at most 1,020 records in total. A full block holds 40 KiB of metadata on the measured Mac, compared with 160 KiB for 4,096 entries. The smaller size limits unused capacity and the size of each allocation. Both sizes saved memory in the probes.

## Assumptions validated

| Initial assessment | Result | Evidence |
| --- | --- | --- |
| Verified. The layout is private. | Confirmed | Direct accesses occur in `pool.go:69,88,330–384` and `relation.go:107,113,148`. `internal/eval/objects.go:101–105,154–159` uses the count for cache accounting. `internal/store/composite.go:21–28` rolls back rejected promotions. |
| Risky. Indexing allocated slots alone preserves read behavior. | Refuted, then corrected | After rollback to zero an unchecked prototype returned an empty slice for a discarded handle. The [guarded probe](../../experiments/milestone-6.5/retention/entry-blocks.md#layout-comparison) restored the baseline failure and passed collision, relation and rollback tests. |
| Plausible. Reusing cleared slots avoids allocation churn. | Confirmed on the probe | A repeated 4,097-value rollback batch allocated 34,025 bytes with reuse versus 197,559 when trimming to one spare block. See [pool benchmarks](../../experiments/milestone-6.5/retention/entry-blocks.md#pool-benchmarks). |
| Risky. The layout saves process memory without changing observed outcomes. | Confirmed on the samples | The [guarded trial](../../experiments/milestone-6.5/retention/entry-blocks.md#process-measurements) used 1,644.45 MiB on BPConProof and 300.83 MiB on MCNanoLarge. The [identity audit](../../experiments/milestone-6.5/retention/entry-blocks.md#identity-audit) matched every ordered digest. Three completed controls matched counts across five rounds. |

**Reject this approach if the guarded table changes identity or replay, or fails to remove the observed memory spike.** The prototype survived these checks on sampled inputs. Its isolated read loop cost about 25% more. The three completed controls showed median CPU changes near 1% or less. These samples do not establish a general speedup.

The codebase sweep found no competing production implementation or open PR on 2026-12-18. Commits `6c2d209` and `32a6521` introduced shared payloads and relation indexing. The [earlier Sailfish study](../../experiments/milestone-6.5/retention/README.md#three-round-sailfish) found a timing cost for some layouts. The [production comparison](../../experiments/milestone-6.5/retention/entry-blocks.md#exhaustive-checks) covers both two-round and three-round Sailfish.

## Project conventions to follow

- **`AGENTS.md:32–35` and `internal/archtest/packages.json:94`.** Steps 2–3 keep mutable storage local to the worker's pool. No new package edges, services, ports, URLs, background work or migrations enter this in-memory change.
- **`internal/temporal/blocks.go:3–29` and `internal/store/store.go:36–47`.** Step 2 adapts the first-block growth pattern locally. Temporal blocks assume append-only use. State addressing uses 32-bit IDs. The pool needs rollback and `int` positions.
- **`docs/architecture.md:287–299` and `internal/value/relation.go:8–12,60–103`.** Steps 2–3 preserve exact equality, immutable views, dictionary marks and flag handling.
- **`docs/development.md:3–37` and `docs/architecture.md:545,561,571–573`.** Steps 1 and 4 use Go 1.27, real pools and package-local tests. No interface changes require mocks. Build fixtures outside `b.Loop` and check counts.
- **`AGENTS.md:48–72` and `internal/testcheck/workloads.json:103–105`.** Steps 1 and 4 use the repository checks, benchmark registry and pinned tools. Keep private evidence outside the repository.
- **`docs/README.md:9–17` and `AGENTS.md:100–106`.** Step 5 keeps requirements, implementation decisions and public measurements in their respective files.

## Test plan

**Unit tests must distinguish live entries from reserved capacity.** Exercise zero, first-block doublings and positions immediately before, at and after 1,024, 2,048 and 4,096. Hold payload views through growth. After the first full block, check that earlier entry addresses remain stable.

Roll back repeatedly to zero, a partial block and an exact boundary. Inspect physical slots directly for cleared references, hashes and links. Read a discarded ordinal through checked access before reuse and expect a bounds failure. Refill to the same maximum and require unchanged block count.

Force an existing hash bucket to point to a different value across a block boundary. Verify exact lookup and restoration after rollback. Exercise a packed relation, evict its decoded view, roll back and reuse its ordinal with different pairs. Verify membership, sorted iteration, fallback, the earlier borrowed handle and dictionary positions. Retain the existing oversized payload tests.

**Integration must preserve store and cache behavior.** Keep `internal/store/composite_test.go:14–45` and add a `TestComposite` subtest with a 512-row limit. Admit `nested` inputs 0 through 511 to retain exactly 1,024 entries. Force state hash collisions as in the existing test.

Reject each new input from 512 through 611 with `ErrCapacity`. Require rollback to 1,024 entries and readable borrowed candidates. After each rejection, inputs 0 and 511 must return the same IDs and values. Run the evaluator, store and temporal tests, including symmetry and projected replay.

**CLI checks must exercise real outcomes.** Strengthen `cmd/gotla/finite_test.go:388–409`. Require an exhaustive pass with 1,025 states and both checks complete. At 1,000 require exit 2, `state-limit`, no completed checks and exactly `Valid` and `deadlock` pending. The `NoReturn` violation must exit 1 and replay `Root → <<1024, {0, 1024}>> → Root` with `Init, Next, Next`. Keep input preservation and worker comparisons at lines 37–115.

**Benchmark the same operations on both layouts.** Register `BenchmarkRetainedEntries` subtests `read`, `insert`, `rollback` and `tiny`. Time reads of 16,384 prepared handles and insertion of 16,384 singleton sets into a fresh pool. Separately measure 4,097 insertions followed by rollback to zero in a reused pool. Include one singleton in a fresh pool.

Record time, allocated bytes and allocations per batch. Keep `BenchmarkRetainSets` as a mixed workload.

Measure spare capacity separately at 1, 1,024, 1,025 and 8,193 live entries. Roll back to 1,024, refill to 1,025, clear to zero and refill to 8,193. At each step subtract live count from baseline `cap(kept)` or summed block lengths. Include directory capacity in the [byte comparison](../../experiments/milestone-6.5/retention/entry-blocks.md#reserved-capacity).

Run these checks from the root following `AGENTS.md:55–64`, `docs/development.md:28–37` and `docs/acceptance.md:5`.

```sh
python3 scripts/release.py check
gofmt -l .
go vet ./...
go run ./cmd/checkci
go test -count=1 -run 'TestFiniteCLI|TestTemporalScenarios|TestTemporalViewCLI' ./cmd/gotla
go test -run '^$' -bench . -benchmem -count=5 ./internal/value
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
```

**Manual checks must compare equal work.** Use [the probe procedure](../../experiments/milestone-6.5/retention/entry-blocks.md#reproduction) and `experiments/milestone-6.5/symmetry/renaming.md:59–73`. Rotate builds over five rounds on the same idle Mac. Record process CPU, elapsed time and peak RSS. Use one worker. Keep every trial.

- Compare `1c67ea8` and candidate at 8,117,055 BPConProof states and 1,000,000 MCNanoLarge states. Require identical exit 2 JSON and [ordered pending lists](../../experiments/milestone-6.5/retention/entry-blocks.md#process-measurements). Require every BPConProof candidate run to stay below 2,048 MiB. An external stop fails the comparison.
- Repeat both caps in separate untimed builds. Exit 2 omits the admitted count (`cmd/gotla/main.go:175–177`). At the first refusal after rollback, compare [ordered counts and digests](../../experiments/milestone-6.5/retention/entry-blocks.md#identity-audit) for keys, parents, retained entries and any concrete rows. Require exact matches.
- Compare MCNanoSmall and SlushSmall with both builds and pinned Manyan. Require exhaustive passes with 3,003 and 274,678 distinct states respectively. Match gotla checks and output.
- Run all three tools on both [reduced Sailfish models](../../experiments/milestone-6.5/retention/README.md#reproduction) for five trials each. Change only `R` in separate copies. Require exhaustive passes with 1,143 states for `1..2` and 560,415 for `1..3`. Use `GOMEMLIMIT=512MiB` and a 2,048 MiB guard. Allow 180 seconds for the larger control.
- Keep these diagnostics separate from TLA-006. Investigate any repeatable regression, including small models, before accepting the change.

## Risks and mitigations

- **Silent reuse of an obsolete handle.** Bounds checks only detect invalid indices before reuse. Test scratch invalidation, packed views and collisions after reusing the same ordinal.
- **Retained spare capacity.** Cleared blocks remain allocated up to the pool's high-water mark. Revisit trimming if rejection-heavy models show sustained waste. Compare spare capacity with the baseline after rollback and refill.
- **Slower operations.** The guarded probe took 25.2% longer for reads, 7.0% longer for rollback batches and 5.9% longer for a single insertion. The last case added one allocation. Recheck these costs against whole searches.
- **Continued growth.** The value hash index and state store can still grow. Reverting this private layout requires no migration.

## Counterfactual

**Confirmed on the measured searches.** A single append could copy the entire table. The block layout limits how many entries move during growth. The [production results](../../experiments/milestone-6.5/retention/entry-blocks.md#production-results) cover identity, memory and timing.

| Success criterion | Steps and requirements |
| --- | --- |
| Preserve exact values, existing inputs, output, counts, limits and exit status | 1–4 · TLA-001, TLA-002, TLA-003, TLA-010, TLA-016 |
| Preserve state and action checks, deadlocks, fairness and replay | 1, 3, 4 · TLA-011 through TLA-015 |
| Reduce peak RSS at equal work and measure time costs | 2–5 · TLA-006 measurement discipline, no new release criterion |
| Keep the change private, independently tested and documented | 1–5 · existing component contracts |

## Open questions

No product or architectural decision remains. Whether the original uncapped searches can finish within the survey budget remains open.
