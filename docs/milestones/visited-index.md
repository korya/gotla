# Filter visited-state lookups before reading rows

Use spare bits in each index slot to skip rows whose hashes cannot match. Keep exact comparison for every possible match. Rebuild the index in discovery order when the table doubles.

## Approach summary

The original store reads a row for every occupied slot it probes. A short hash tag beside the state ID lets the store reject most collisions without reading another memory location. The table starts with 16 slots, doubles on growth and stays at most half full. Dense IDs therefore fit in the low bits selected by the table mask. Growth recomputes tags from the original rows, so fewer bits remain available as the table grows.

The store still returns the original ID to search, trace reconstruction and temporal labeling. The trade-off is extra masking on hits and less filtering on very large tables. The [experiments](../../experiments/milestone-6.5/visited-index/README.md) measure the change in isolation and across complete CLI runs.

## Out of scope

Keep the hash function, load threshold, row layout, capacity limits, CLI and model semantics unchanged. Skip grouped probing and wider inline keys. A hash match alone can never establish state identity.

## Plan

1. Extend `internal/store/store_test.go:12,134` with forced collisions, wraparound, mask boundaries and interruption during growth. Extend `internal/store/compact_test.go:93` with nonzero tags and a lookup across the packed prefix boundary. Keep the shared store contract.
2. Change only the private index in `internal/store/store.go` to a slice of 32-bit unsigned words. Reserve zero for empty slots. Keep raw slots private. Make `find` return the position, decoded ID or zero, and error. Update `Intern` and the prefix lookup in `internal/store/compact.go:143` together. Preserve the existing hash injection and use the same hash through a retry.
3. Rebuild in `Store.grow` by visiting IDs from one through the current count. Iterate with a zero-based counter below the count to avoid wrapping the last ID. Hash the original row and insert it at the first vacancy under the new mask. Existing IDs already represent distinct rows. Poll cancellation during both traversal and long probe chains. Publish the replacement only after successful completion.
4. Add a benchmark for repeated collisions between distinct rows with different tags. Keep the existing hit, insert and mixed benchmarks. Register new cases in `internal/testcheck/workloads.json:160`. Run the validation below before adopting the change.
5. Update `docs/architecture.md:321` with the mask invariant and the fallback when all bits hold IDs. Record the measured impact under Unreleased in `CHANGELOG.md`. Keep the final measurements separate from the prototype report.

### Slot format

For a table of length N, use the following operations on the hash of the entire row.

```text
bucket  = int(hash) & (N - 1)
mask    = uint32(N - 1)
tag     = uint32(hash >> 32) &^ mask
slot    = uint32(id) | tag
id      = state.ID(slot & mask)

empty slot     → missing
different tag  → next slot
same tag       → compare the complete row → equal returns the decoded ID
                                        → unequal continues probing
```

The bucket uses the full machine-sized mask even when all slot bits hold IDs. Only narrow the mask for encoding and decoding the slot. Preserve the duplicate lookup before the capacity check and retry after growth using the new mask.

| Slots | Maximum IDs in use | ID bits | Tag bits |
| ---: | ---: | ---: | ---: |
| 16 | 8 | 4 | 28 |
| 32 | 16 | 5 | 27 |
| 67,108,864 | 33,554,432 | 26 | 6 |
| 4,294,967,296 | 2,147,483,648 | 32 | 0 |

## Assumptions validated

- **IDs fit without truncation.** `internal/state/state.go:6` reserves zero. `internal/store/store.go:115–137` grows at half occupancy and assigns consecutive IDs. The overlay tested masks from four through 33 address bits. The largest cases used arithmetic without allocating those tables.
- **Only one external caller reads an index word.** The packed prefix probe in `internal/store/compact.go:143–148` must use the decoded ID. The slots in `internal/store/view.go:27` are variable positions. Commit `aaa5125` added the packed lookup. The separate value index in `internal/value/index.go` uses chains and handles rollback. Its layout does not apply here.
- **The filter removes work.** The combined prototype avoided 101,481,150 full comparisons during ordinary Dijkstra lookups. Filtering alone captured most of the CPU improvement. Choose discovery order because it avoids decoding obsolete slot masks and comparing known distinct rows during growth.
- **The change can fail silently.** Any wrong ID, insertion flag, verdict or trace would disprove the design. The recorded Dijkstra replay matched every ID and insertion flag. The combined build also passed the [correctness probes](../../experiments/milestone-6.5/visited-index/README.md#correctness).

## Project conventions to follow

- **`AGENTS.md:32–35`, `docs/architecture.md:321–325`**. Steps 2 and 3 preserve exact equality, borrowed rows and the existing interfaces outside the store.
- **`go.mod:3`, `AGENTS.md:48–64`**. Steps 1 and 4 use Go 1.27, existing tests, formatting, vet, checkci, the native build and acceptance suite.
- **`internal/store/store_test.go:16,102`, `docs/development.md:33–34`**. Steps 1 and 4 use injected hashes, four-byte accounting and repeated Go benchmarks with allocation counts.
- **`AGENTS.md:68–72,106–109`**. Steps 4 and 5 use reference expectations, report per-model measurements and document the user-visible effect.
- No new package, migration, port, URL, background job or dependency is necessary for this in-memory index.

## Test plan

- **Unit, steps 1–3.** Force equal full hashes, equal tags with different rows and different tags in one bucket. Start at the last bucket and wrap. Exercise a tag bit that becomes an ID bit after doubling. Check zero tags, the last ID, duplicates at capacity and cancellation before publication. Verify the original index after interrupted growth.
- **Integration, step 4.** Reuse store contracts, composite rollback, packed prefix and suffix, VIEW and symmetry tests. Hold a borrowed row across growth. Check that repeated transitions to existing IDs still reach safety checks and temporal recording.
- **End to end, step 4.** Run the packed overflow cases in `cmd/gotla/finite_test.go:992–1046`, including the transition back to the prefix at capacity. Run `cmd/gotla/temporal_test.go:25,520,612` and the acceptance suite. Compare complete JSON, exit status, completed checks, state counts and counterexamples. Include invariant, action, deadlock, liveness and incomplete searches.
- **Manual, step 4.** Repeat five serial rounds per workload with one worker on the same Mac. Compare master, the candidate and pinned Manyan on identical inputs. Record CPU, elapsed time and peak RSS. Require lower median CPU and a majority of paired wins on DijkstraMutex. Investigate repeatable regressions elsewhere before adoption.

## Risks and mitigations

A leaked tag can corrupt a parent ID or a fairness loop without crashing. Keep decoding inside the index and return only validated IDs. Never store tags in retained rows. Keep the cancellation check at entry to `Intern` and the overflow check before allocating the replacement. Continue polling during probing and reinsertion.

The filter loses selectivity as the index grows. With no spare bits, every occupied slot requires full comparison. Slot size stays fixed. No new external input, unbounded queue or asynchronous failure path appears.

Revert the private representation and both lookup callers together if verification fails. The store has no persistent index to migrate.

## Counterfactual

**Confirmed for the prototype.** Steps 1–3 protect state identity and capacity behavior. Step 4 can reject an incorrect or slower implementation. Step 5 records the outcome.

| Product criteria in `docs/product.md` | Evidence required |
| --- | --- |
| TLA-002, TLA-010 through TLA-015 | Steps 1–4 preserve states, action and fairness checks, traces, loops and model output |
| TLA-003, TLA-009, TLA-016 | Steps 1–4 preserve limits, cancellation, diagnostics and exit codes |
| TLA-006 | Step 4 measures whole processes. The four-model release gate remains separate. |

## Decision

Approved on 2026-12-19. Keep exact equality and rebuild the filtered four-byte index in discovery order. The [implementation results](../../experiments/milestone-6.5/visited-index/production.md) cover the five workloads and the Elevator follow-up.
