# Grow trace parents in batches of fixed pages

**Approved scope.** Search uses a reusable append-only table to reduce peak memory when the final state count is unknown. Only trace parents use this layout. See the [production results](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#production-results).

## Approach summary

In the baseline each fresh state adds a parent link to a growing slice. When a larger array replaces the slice, copying millions of links can raise peak memory. Keep records in fixed pages and double the number of new pages per allocation up to a limit. Only the directory of page pointers moves as it grows. Search still records one link per fresh ID, and trace reconstruction keeps its existing order.

The design assumes that search appends much more often than it follows parent links. It adds a pointer lookup to each read and reserves some unused space at the end. The [measurements](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md) show lower peak memory on large searches and mixed timing changes.

## Out of scope

- Keep graph vertices, transitions, value metadata, payloads, state rows, hash indexes and symmetry storage unchanged.
- Keep existing CLI flags, JSON, dependencies outside the module, worker ownership and state limits. A limit is an upper bound, even if the search stops after one state.
- Omit capacity hints, rollback, recycling across runs and byte-based tuning. Keep ordinary slices for known final sizes and short, read-heavy lists.

## Plan

### 1. Capture the current behavior

Add layout-independent scenarios in `cmd/gotla/finite_test.go` before changing storage. Extend `internal/search/search_test.go` to cover first discovery, excluded seeds, duplicate edges and cancellation across growth. Record the base executable, input hashes and [comparison workloads](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#how-to-reproduce-the-comparison). Compare the same model files and requested checks throughout.

**Success** requires unchanged inputs, counters, completed and pending checks, outcomes, exit codes and replayable traces. Keep the slice build as the control. Use model-derived expectations for correctness.

### 2. Build the table

Add `internal/blocks/table.go` as a dependency-free leaf. Give each traversal one zero-value `blocks.Table[trace.Parent]` through the trace wrapper in step 3. Keep exactly three operations.

| Operation | Contract |
| --- | --- |
| `Len() int` | Count live records. An empty table needs no backing storage. |
| `Append(v T)` | Copy the record into the next slot. Existing records stay in place. |
| `At(i int) *T` | Return the live record at zero-based position `i`. Panic on a negative, unallocated or spare index. |

Store a directory of type `[]*[256]T` and a live count. When all allocated record slots are full, allocate one batch with `make([][256]T, min(1 + len(pages), 16))`. Append one pointer per array to the directory. Address record `i` through page `i / 256` and offset `i % 256`. No growth counter or per-record header is necessary.

```text
First record     Add pages      Total pages      Total record slots
           1             1                1                     256
         257             2                3                     768
         769             4                7                   1,792
       1,793             8               15                   3,840
       3,841            16               31                   7,936
       7,937            16               47                  12,032
```

Use pointer receivers and never copy a live table. Each record must support copying by value. Keep returned pointers inside the owning traversal. Never share mutation between workers. Compare page numbers directly to avoid multiplying capacity by record width. The existing 32-bit state ID bound fits an `int` on supported 64-bit builds.

Add `internal/blocks/table_test.go` and `internal/blocks/bench_test.go`. Register the package as critical in `internal/archtest/packages.json` and register each test and benchmark in `internal/testcheck/workloads.json`. Grant access to `internal/blocks` only through the rules for `internal/trace`, `internal/search` and `cmd/gotla`. The last two reach it indirectly.

### 3. Move only the parent links

Replace `type Table []Parent` in `internal/trace/trace.go` with a wrapper holding a private `blocks.Table[Parent]`. Expose `Append(Parent)` and `Len() int` to search. Make `Build` a pointer method, retain both passes and read each parent at `int(id-1)`. Check zero, live bounds, cycles and cancellation before following links. Keep the optional rejected or repeated destination separate.

Update the count checks, append and completion calls in `internal/search/search.go`. Reject a fresh ID when `int(id) != t.parents.Len()+1` and record the parent before checking a fresh state. Keep the BFS frontier independent. Execute action checks on repeated transitions at capacity. Adapt direct slice construction and cycle injection in `internal/trace/trace_test.go`.

```text
Admitted fresh state → 1-based ID → append {predecessor, action}
Known state          → check transition → keep original parent
Safety failure       → walk admitted path twice → add separate final step if needed
Excluded first seed  → report the seed alone, with no parent links
Liveness failure     → use the temporal walk and loop, bypassing parents
```

### 4. Verify the result and record the decision

Run the tests below and compare the candidate with its unchanged base and Manyan. Report per-model CPU, elapsed time and peak RSS. Publish public measurements under `experiments/milestone-6.5/retention/hybrid-blocks/` and link them from `docs/architecture.md`. Update `docs/acceptance.md`, `docs/plan.md` and the Unreleased performance notes in `CHANGELOG.md` when shipping.

**Acceptance gate.** Require matching outcomes and traces, lower median peak RSS on the million-state counter and SlushSmall, and preserved TLA-006 compliance on each release workload. Investigate any repeatable slowdown before adoption. If the memory benefit disappears or replay differs, retain the slice. No other consumer migrates automatically.

## Assumptions validated

**The original proposal to standardize all three layouts failed its test.** Small graph and value tests allocated more bytes with unchanged allocation counts and the process comparisons showed no consistent additional memory benefit. The narrower proposal keeps storage reusable while limiting the first adoption to a single owner.

| Starting confidence and claim | Result and evidence |
| --- | --- |
| Verified. Parent ordinals follow discovery order. | Confirmed by `internal/search/search.go:84–126` and `internal/trace/trace.go:53–97`. A successful search never walks the parent chain. |
| Plausible. Batching balances small starts with large allocation counts. | Confirmed in the [layout comparison](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#why-cap-a-batch-at-16-pages). Fixed 256-record pages needed 3,922 allocations per million records. Batching needed 263. Fixed 4,096-record pages started at 32 KiB. |
| Risky. Indirection might erase the savings or break replay. | Partial on speed, confirmed on sampled behavior. A million dependent reads took 3.59 ms versus 1.02 ms. A full 32,770-state violation took 23.07 ms versus 22.97 ms. The [replay checks](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#correctness-checks) matched. |
| Risky. Existing graph and value tables would benefit equally. | Refuted by [consumer checks](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#consumer-checks). The existing layouts start at four records. The value pool also needs rollback, clearing and slot reuse. |

**Why avoid a reserve hint?** A [500,000-slot guess](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#would-a-larger-initial-reservation-help) raised peak RSS on the million-state model from 50.25 to 57.11 MiB. Starting at 4,096 records helped time in that trial but committed 32 KiB on the first append.

**Why fixed pages?** The [state store comparison](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#could-we-reuse-the-state-store-layout) found similar whole-process costs on the repeated counter. The store layout saved space on tiny tables and walked links faster. Fixed pages use integer division and remainder. They built a million links in 1.24 ms versus 2.38 ms. We favor appends because every discovered state needs one. Reconsider this choice if frequent replay becomes a requirement.

**Falsifier.** Reject batching if a simpler fixed layout matches its small-start footprint and allocation count, or parent storage fails the acceptance gate. Neither fixed extreme matched both costs. Peak RSS fell 32.0% on the million-state counter and 15.3% on SlushSmall. The [production comparison](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#production-results) met both memory targets and the four Manyan limits for each metric. The [ring follow-up](../../experiments/milestone-6.5/retention/hybrid-blocks/README.md#why-was-the-ring-slower) records the remaining timing risk.

The sweep found no competing open PR on 2026-12-18. At `e73785c` only search owns a production `trace.Table`. Commit `ed501ef` introduced graph blocks and `bba6f55` introduced value blocks. The existing state store already doubles row blocks and caps growth at 4,096 rows. It uses the same addressing for variable-width rows and one-word representative indices in `internal/store/store.go:37–48` and `internal/store/representatives.go:11–24`.

## Project conventions to follow

- **`AGENTS.md:32–35,48–72`.** Steps 1–4 preserve run-local ownership, test each scenario and keep private evidence outside the repository.
- **`go.mod:1–3` and `.github/workflows/ci.yml:13–35`.** Step 4 uses the Go toolchain and existing Intel CI checks. No added module dependency.
- **`docs/development.md:15–37` and `internal/archtest/imports_test.go:72–123`.** Step 2 registers benchmarks and every indirect dependency. The experimental import check confirmed three existing rules for parents, four with the graph and fourteen with values.
- **`docs/architecture.md:269,352–375,549–565`.** Steps 1–3 keep direct calls inside hot loops. Use Go tests, a slice control and scripted search fixtures. Keep domain behavior in trace and search.
- **`docs/acceptance.md:28–52` and `AGENTS.md:55–64`.** Step 4 uses the existing formatting, lint, package and native acceptance commands.
- **`docs/architecture.md:547`.** This in-memory change adds no service, migration, port, URL, background work or external input.

## Test plan

| Layer | Required scenarios |
| --- | --- |
| Unit, step 2 | Compare every value with a slice. Test empty reads, negative indices, one past the live end, spare slots, first and last slots around every illustrated boundary. Assert the page totals in step 2 and spare slots before and after each boundary. Continue through several capped batches and require 0–4,095 spare slots after every append. Hold the first pointer through directory growth. Check zero allocations for reads. |
| Integration, steps 1 and 3 | Exercise multiple initial states, an excluded first state, an invalid ID, a cycle, cancellation during both passes, and a repeated destination with a different incoming action. Add a scripted `Steps` fixture with two edge actions and matching entries in `p.Steps`. Check aliases, source locations, final states and actions. |
| CLI, steps 1 and 3 | Use the chain, wrap and cap cases in the report. Assert exits 1, 1 and 2 respectively. Repeat the wrap at exact capacity and require the offending edge. Test a 32,769-state return cycle and the existing 4,097-branch temporal case. Verify unchanged input bytes. |
| Manual and performance, step 4 | Run `python3 scripts/release.py check`, `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci`. Rebuild before local and full acceptance. Benchmark small and million-record appends, dependent reads and complete traces against the same fixtures. |

Step 4 runs five one-worker trials per release configuration on the same Mac with the pinned tools. Compare unrounded medians under [TLA-006](../product.md#tla-006-performance). Keep capped results separate and compare ordered digests. Repeat noisy cases without dropping inconvenient samples.

## Risks and mitigations

- **Slow replay.** Require a complete long counterexample measurement alongside isolated reads. Investigate a reproducible slowdown against the slice control.
- **Incorrect indexing.** Validate IDs in trace before table access. Invalid parent chains must return errors.
- **Growth and retention.** Each eight-byte parent batch holds at most 32 KiB of records. The pointer directory still grows, and total storage remains linear with discovered states. Release it with the traversal.
- **Silent scope expansion.** Require a measured caller before adding rollback or capacity tuning. Value adoption would require independent collision, rollback and borrowed-handle tests.
- **Recovery.** Revert the trace adapter and search calls together. Remove the unused leaf and its registrations. No persisted format changes.

## Counterfactual

**Confirmed for planning.** Each success criterion has a verification step. The production results and remaining tradeoffs are recorded above.

| Criterion | Where the plan establishes it |
| --- | --- |
| Existing inputs, native execution and CI outcomes, TLA-001, TLA-004 and TLA-016 | Steps 1 and 4 compare bytes and run the existing suites. |
| Verdicts, limits, counts, repeated transitions and deadlock, TLA-002, TLA-003 and TLA-010 through TLA-012 | Steps 1 and 3 preserve the admission order. Step 4 checks complete and incomplete results. |
| Fairness, stuttering and safety and liveness replay, TLA-013 through TLA-015 and TLA-017 | Steps 1, 3 and 4 verify traces and retain the temporal and translated PlusCal scenarios. |
| Reuse and bounded spare capacity | Step 2 tests the small API, stable pages, exact page counts and spare slots through repeated capped batches. |
| Memory savings and release limits, TLA-006 | Step 4 compares like-for-like executions and enforces both per-model thresholds. |

## Open questions

None. The approved design adds `internal/blocks` with a 16-page cap for trace parents. It preserves the product requirements and CLI.
