# Pack ordinary composite states into one word

Keep the compact store for large searches whose state variables fit into 64 bits together. The candidate saves memory on several public models. The shared tests check identity and witnesses across the storage boundary.

## Approach summary

The checker learns a layout from the first 65,536 distinct states. Each column stores the bits that differ from a fixed base, with room for growth. The store checks every omitted bit before using a packed key. The first outlier freezes the packed prefix and starts a full-width suffix. This choice bounds conversion work but can require two index probes per candidate.

Search still receives consecutive IDs and full rows. Trace reconstruction saves the rows it needs across lookups.

## Out of scope

Keep the CLI, inputs, JSON, search order, evaluation rules and property semantics unchanged. Keep scalar-only, VIEW and symmetry stores on their current paths. Exclude dictionaries, repeated repacking, native code generation and general throughput targets.

## Plan

Steps 1 through 3 describe the store and its callers. Steps 4 through 7 describe the permanent tests and verification.

1. Select `store.WithPacking` in `cmd/gotla/main.go:105` for ordinary composite exploration. Leave the overrides at lines 106 through 124 intact. Use `internal/store/composite.go` to promote candidate words into the local pool. Roll back promotions on duplicates and errors.
2. Keep the layout and both indexes in `internal/store/compact.go`. Try once on the next insertion after the threshold, for two through eight variables and a higher state limit. XOR each column against its first word. Skip at most four constant low bits and divide spare bits across columns. Keep full rows if the fields exceed 64 bits. Reinsert in discovery order and verify every ID before switching.

   Check each difference against its field mask before shifting. On overflow, start the suffix with the remaining capacity. Probe the prefix first for fitting rows, even at capacity. Offset suffix IDs by the prefix count. Never change the decoded source during insertion.
3. Preserve borrowed rows across the calls that need them. In `internal/trace/trace.go:85`, save the successor for safety projections. At line 191, save the previous state and loop target for projected transitions or aliases. Keep the source copy in `internal/temporal/graph.go:225`. Leave action checks on repeated destinations in `internal/search/search.go:109`.
4. Extend `TestStoreContract` in `internal/store/store_test.go:134` for the map, flat and compact stores. Use an unlimited store and the same two-column input for each. Encode all integers with `value.Int`, including −1. Insert 0 through 65,536 with TRUE in the second column. Keep the original borrowed row readable through conversion. Then borrow ID 2 and keep it through the following insertions without another lookup.

   | First column | Expected ID | Fresh | Purpose |
   | ---: | ---: | --- | --- |
   | −1 | 65,538 | Yes | Freeze the prefix |
   | 65,537 | 65,539 | Yes | Add a fitting row to the suffix |
   | 1 | 2 | No | Find a prefix duplicate |
   | −1 | 65,538 | No | Find an outlier duplicate |
   | 65,537 | 65,539 | No | Find a fitting suffix duplicate |

   Check the borrowed row before looking up any ID again. Replay all distinct rows in reverse and verify both columns, IDs, duplicate flags and errors. Separately assert that Compact holds 65,537 packed rows and two full rows. Keep capacity, rollback and cancellation checks in `internal/store/compact_test.go`.
5. Split operation measurements in `internal/store/compact_test.go:149`. Keep `BenchmarkCompact` as the combined control. Add `BenchmarkCompactHit` and `BenchmarkCompactLookup` to that file and register both in `internal/testcheck/workloads.json:160`.

   Share setup outside the timed loops. Populate the existing five-column fixture through the first packed insertion and reject an inactive layout or suffix. Each hit or lookup iteration processes IDs 1 through 4,096. Check the returned ID, duplicate flag and error on hits. Check the first word and error on reads. Report allocations for each batch.

   Add fresh and mixed benchmarks under `BenchmarkCompactInsert` and `BenchmarkCompactMixed`. Register flat, packed and spill subcases for each. Time creation and growth of a fresh five-column store through 131,072 distinct rows. Use the ordinary composite store for flat. Use Compact for the other two. Vary only the first column from zero upwards.

   In spill, replace the first word at zero-based index 65,537 with −1. For mixed loads, follow each odd index i with a hit on the row for integer floor(i/2). Verify consecutive IDs and duplicate flags. Assert the expected storage path before reporting results.

   Follow `internal/store/store_test.go:101` for payload accounting. Sum eight bytes per allocated row word and four per index slot across both stores. Divide by distinct states. Exclude scratch, block headers, pool data and allocator overhead. Report process RSS separately.
6. Add four table cases to `TestFiniteCLI` in `cmd/gotla/finite_test.go:957`. Reuse the existing project and check helpers with the [Mixed module and expected transitions](../../experiments/milestone-6.5/compact-rows/validation.md#counterexamples-across-the-storage-boundary). Pass only the module body to `project`. Replace `Probe.cfg` for the specification case to avoid extra INIT and NEXT directives. Preserve the packed-only cases.

   The action, loop and exhaustive checks attempt a return at capacity. Invariant failure and deadlock stop earlier and check the forward trace.

   | Scenario | Expected result | Last transition or state |
   | --- | --- | --- |
   | Invariant Safe | Exit 1, invariant | 65537 |
   | Action NoReturn | Exit 1, action | 65537 to 65536 |
   | Deadlock | Exit 1, deadlock | 65537 |
   | Fair loop Bad | Exit 1, temporal | 65537 to state 1 |

   Set `--max-states 65539`. Check every state, Init and Next step, alias, property name and loop index. For finite traces the terminal alias reads the final state twice. For Bad it reads the loop target as successor. Run the existing fallback pass at exact capacity too. Keep the lower limit of 65,538 as an incomplete result without a trace.
7. Run the package and acceptance checks below. Inspect separate benchmark rows and the combined control. Keep the existing architecture and changelog entries unless behavior changes. Stop for review on a mismatch. No further production changes form part of this test plan.

## Assumptions validated

- **Exact identity, confirmed.** The mask check in `internal/store/compact.go:54` rejects changes outside disjoint fields. XOR reverses each accepted field. The index compares complete keys at `internal/store/store.go:65`. The [store tests](../../internal/store/compact_test.go) force collisions and exercise bit 63.
- **Borrowed rows, confirmed after a correction.** The initial prototype lost successor values in `ALIAS`. The [CLI tests](../../cmd/gotla/finite_test.go#L957) cover safety and fair loops. The mixed examples test a return across the storage boundary.
- **Memory savings, partial.** The [original comparison](../../experiments/milestone-6.5/compact-rows/README.md) shows a 61.8% reduction on DijkstraMutex. The [wider survey](../../experiments/milestone-6.5/compact-rows/survey.csv) found 15 configurations still packing at the cap and three that switched. Some searches never convert.
- **Universal speedup, refuted.** CounterSpill used 11.7% more CPU. Expanding the prefix recovered some time but lost the memory saving. SlushLarge also used 4.9% more CPU at the 500,000-state cap. A repeat confirmed the slowdown.

Reject this design on any reproducible change in verdict, trace, exit status or admitted IDs. Also reject it if no other large model saves memory. The additional comparisons found no output difference among 36 comparable configurations. LeastCircularSubstring used 132.59 MiB against 144.94 MiB on master.

The [survey](../../experiments/milestone-6.5/compact-rows/survey.csv) records exit and JSON equality plus three output digests. All 18 survey cases that packed reached the cap. The comparison cannot establish independent TLC agreement.

### Validation of the test design

Temporary Go overlays exercised the proposed shared sequence and separate loops without changing the candidate. All three stores returned the expected IDs and flags. The compact store reached both representations. Both loops reported zero allocations per batch over ten iterations. The existing combined benchmark cannot attribute costs to either operation.

A missing prefix lookup must fail the exhaustive and fair-loop checks at capacity. A temporary build skipped the fitting-row probe at `internal/store/compact.go:142` after overflow. With the Mixed module and a 65,539-state limit, it returned exit 2 and `state-limit` for both checks below.

| Configuration | Master and candidate | Faulty overlay |
| --- | --- | --- |
| INIT Init and NEXT Next | Pass, 65,539 states | Incomplete |
| SPECIFICATION Spec, PROPERTY Bad and ALIAS Display | Violation, loop at state 1 | Incomplete |

A second overlay exercised the mixed workload across conversion and overflow. Flat, packed and spill used 49.25, 16.25 and 37.49 payload bytes per distinct state respectively. This single iteration validates the accounting method only.

The four mixed examples matched master with and without the exact cap. The shared test checks internal conversion because identical CLI output alone cannot detect disabled packing. The faulty overlay failed this test by assigning ID 65,540 to an existing row with ID 2.

The [store benchmarks](../../experiments/milestone-6.5/compact-rows/validation.md#store-benchmarks) separate insertion, lookup and mixed loads. The [CLI scenarios](../../cmd/gotla/finite_test.go#L991) check all four failures at exact capacity.

## Project conventions to follow

- `AGENTS.md:33` keeps caches local. Steps 1 and 2 use the existing worker pool and store. The recent parent and value storage changes use separate tables with different lifetimes.
- `docs/architecture.md:92` isolates store replacement. Steps 1 through 3 retain the search interface. The trace reader now documents how long it borrows a row.
- `docs/architecture.md:586` requires separate insertion, lookup and mixed measurements alongside retained bytes per state. Step 5 covers each workload.
- `AGENTS.md:51` requires scenarios and independent benchmarks. Steps 4 through 6 use Go tests with real store instances and the compiled CLI. No mocks or new dependencies are necessary.
- `AGENTS.md:56` lists formatting, vet, build and acceptance commands. Step 7 uses the existing Go module and CI runner. The change introduces no migrations, network endpoints or background jobs.
- `AGENTS.md:69–72` separates TLC evidence from performance measurements. Step 7 uses one worker per process and keeps private inputs outside the repository.

## Test plan

- **Unit.** Exercise all 65,536 historical IDs, exact duplicates at capacity, low and high bit overflow, cancellation, pool rollback and layouts wider than one word. Benchmark repeated inserts and decoding independently.
- **Integration.** Check source lifetime through expansion, temporal labeling, action checks on repeated destinations and projection across successive lookups.
- **End to end.** Require exact states, steps, aliases, property names, loop targets and exit status for the mixed cases. Check both an exhaustive pass and a state limit after overflow.
- **Manual.** Run the commands in `AGENTS.md:56–61`. Repeat the store benchmarks using `docs/development.md:28–34` with the store package. Compare complete JSON with master. Record CPU time, elapsed time and peak RSS for master, the candidate and pinned Manyan on comparable inputs.
- **Reference gaps.** We measured Manyan only on LeastCircularSubstring among the seven additional workloads. Keep missing comparisons explicit, including the two capped runs. Separate capped searches from completed verdicts.

## Risks and mitigations

Conversion temporarily holds two indexes and two sets of rows. The threshold bounds that work. A wide layout stays on full rows. A late outlier can leave two indexes live for the remaining search. A process can use more memory even when the rows shrink.

A reused buffer can silently corrupt a witness. Keep the mixed trace checks and reject any mismatch. To disable packing, select the ordinary composite store at the wiring point. No persistent data needs conversion.

## Counterfactual

**Confirmed with gaps.** Steps 1 and 2 preserve input handling, exact identity and limits under TLA-001, TLA-003 and TLA-010. Step 3 preserves checks and witnesses under TLA-002 and TLA-011 through TLA-015. Step 4 checks identity across stores. Step 5 isolates costs.

Step 6 verifies limits, witnesses and exit behavior under TLA-003 and TLA-011 through TLA-016. Step 7 checks the candidate and separates diagnostics from TLA-006 release qualification. The [product criteria](../product.md#acceptance-criteria) remain unchanged. The extra models provide diagnostic evidence only. Full release qualification and the three survey timeouts remain open.

## Decision on early overflow

Keep the frozen prefix after an early outlier. The [direct comparison](../../experiments/milestone-6.5/compact-rows/validation.md#should-an-early-outlier-trigger-expansion) recovered 75 ms of CPU time on capped SlushLarge with expansion. Expansion cost 14.73 MiB on the complete LeastCircularSubstring search. Keeping the prefix also avoids another index rebuild.
