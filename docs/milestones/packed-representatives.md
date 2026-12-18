# Pack concrete representatives for symmetric states

**Implemented.** The [store](../../internal/store/representatives.go) packs extra concrete rows into blocks with a four-byte index per admitted state. See the [production results](../../experiments/milestone-6.5/symmetry/packed.md#production-results).

## Approach summary

The symmetry store compares canonical keys but expands the first concrete state that reached each key. At baseline `6229897` the store appended a slice header for every state and allocated each extra row separately. Growth copied earlier headers and left spare capacity.

Each state now has a direct index into stable blocks of retained words. Zero means the canonical row already represents the first arrival. A positive entry selects the saved original row. Each lookup of a valid ID adds one block calculation for the index. Saved rows need a second calculation. Search, replay and temporal checks keep their current interfaces.

```text
State ID       Canonical key      Index       Lookup returns
1              A                  0           canonical row 1
2              B                  1 ────────► saved row 1
3              C                  0           canonical row 3
4              D                  2 ────────► saved row 2
Revisit ID 2                                  saved row 1, unchanged
```

## Out of scope

- Changing canonicalization, permutation choice, the rename cache, value encoding or the ordinary state store.
- Changing `VIEW`, temporal proofs, CLI behavior, input files or trace formats.
- Claiming CPU acceleration, full-model completion, new TLC agreement or a change to release thresholds.

## Plan

The approved plan uses `6229897` for source line numbers and baseline measurements.

1. **Pin first arrivals.** Extend `internal/store/symmetry_test.go` with mixed arrivals and growth tests against the current store. Add the long replay case to `cmd/gotla/finite_test.go`. Establish expected states from the model before changing storage. Add and register the shared benchmarks below. Record baseline measurements with the original layout.
2. **Pack the rows.** Add a private helper in `internal/store/representatives.go` owned by each `Symmetric`. Keep blocks of `uint32` entries, blocks of `value.Word` and a `uint32` saved count. Reuse `address` in `internal/store/store.go:36–47` for both sequences. They grow independently.
3. **Integrate admission and lookup.** Replace `Symmetric.concrete` in `internal/store/symmetry.go:16`. Update only the storage paths at lines 71–76 and 168–179. Preserve the current cancellation, duplicate, rollback and image traversal paths.
4. **Verify behavior and measure cost.** Repeat the unchanged benchmarks. Measure capacities separately for each layout. Register new tests in `internal/testcheck/workloads.json`. Run the checks below against the baseline, candidate and applicable references.
5. **Record the result.** Update the symmetry section of `docs/architecture.md`, the scenario in `docs/acceptance.md` and the status here and in `docs/plan.md`. Append production comparisons to [the experiment](../../experiments/milestone-6.5/symmetry/packed.md). Describe the measured effect under `Unreleased` in `CHANGELOG.md`.

### Admission rules for steps 2 and 3

| Event | Required behavior |
| --- | --- |
| `Composite.Intern` returns an error or an existing ID | Return its result. Leave both representative sequences untouched. |
| Every fresh ID | Ensure the index block for `id - 1` exists before branching on the winner. The first saved row can occur after several index blocks. |
| Identity winner | Leave the new index entry zero. Allocate no saved row. |
| Fresh ID with another winner | Address the next row using the old saved count. Retain each original word with `pool.Keep` before scratch reset. Increment the count and publish it in the new index slot. |
| Lookup | Call `Composite.Lookup` first and propagate errors before subtracting one. Return its result for zero. Otherwise address `entry - 1` and clip both length and capacity to the row width. |

Only block-local offsets multiply by the row width. Existing blocks never move or grow. The helper must introduce no recoverable failure after canonical admission.

## Assumptions validated

**The design survives the prototype checks.** Reject it if the same key returns another first arrival, if indexing can overflow after admission, or if matched KVS searches lose the memory benefit.

| Initial assessment | Result | Evidence |
| --- | --- | --- |
| Verified. A fresh admission owns the next ID. | Confirmed | `internal/store/store.go:93–130` checks duplicates before capacity and assigns consecutive IDs. `internal/store/composite.go:17–29` rolls back rejected promotions. |
| Risky. Lookup and borrowed images survive growth. | Confirmed on tested inputs | The [growth probe](../../experiments/milestone-6.5/symmetry/packed.md#growth-probe) validated retained views and image enumeration after 16,387 insertions per pattern. A separate audit matched 102,689 insertions per layout. |
| Plausible. The index and row offsets fit. | Confirmed | `internal/state/state.go:6` uses 32-bit IDs. The saved count after insertion cannot exceed the new ID. The capacity argument below covers block arithmetic. |
| Plausible. Memory falls on matched workloads. | Confirmed on the samples | [Five-run medians](../../experiments/milestone-6.5/symmetry/packed.md#matched-searches) show peak RSS reductions of 30.6%, 37.6% and 4.3% at 400,000 states. The timing evidence supports no speed claim. |

**The canonical store already checks the maximum allocation size needed for each admission.** Before a fresh insertion, the saved count cannot exceed the previous state count. Block sizes never decrease. The saved block therefore uses at most the current canonical block size and the same width. That block passed the multiplication guard in `internal/store/store.go:119–129` when allocated.

The largest ID maps to zero-based position `4,294,967,294`. An arithmetic probe returned block `1,048,583`, offset `14` and size `4,096`. The probe checked the first million positions and the terminal position without allocating billions of states. Physical memory exhaustion remains possible.

**Direct indexing offers most of the measured savings with simple lookup.** The [trial log](../../experiments/milestone-6.5/symmetry/packed-trials.csv) compares all three prototypes. At one million states the bitmap saved another 0.44 MiB on KVS Large. On MultiPaxos at 400,000 states it saved another 8.45 MiB of process RSS. Separate index accounting shows about 1.46 MiB less reserved index space there. Blocking headers alone still allocates one object per saved row.

**The sweep found no competing implementation.** The latest store change at `6229897` was `a827d84`. No open PR appeared during the 2026-12-18 sweep. The temporal blocks copy their first block (`internal/temporal/blocks.go:3–18`). The projected store tracks different merge semantics (`internal/store/view.go:56–103`). Neither supplies the required storage contract.

## Project conventions to follow

- **`AGENTS.md:32–35` and `internal/archtest/packages.json:100`.** Steps 2–3 keep mutable storage local to the store. Use only existing state and value dependencies.
- **`docs/architecture.md:291–299,313–335`.** Steps 1–3 retain immutable values, exact identity and first arrivals. Preserve progress checks over every image.
- **`docs/development.md:15–37` and `internal/testcheck/workloads.json:149–151`.** Steps 1 and 4 use Go tests with real stores and deterministic fixtures. Prepare fixtures outside `b.Loop` and measure fresh stores for insertion.
- **`AGENTS.md:48–72` and `go.mod:3`.** Step 4 uses Go 1.27 and the root checks below. Keep private models and logs outside the repository.
- **`docs/README.md:9–17` and `AGENTS.md:98–105`.** Step 5 separates public evidence from architecture and updates the changelog for the implementation.
- **`AGENTS.md:21–35`.** No service, migration, network endpoint, background job, new package, mock framework or UI enters this in-memory change.

## Test plan

**Unit tests must cross boundaries in both sequences.** Exercise zero-based positions 15/16, 47/48, 4079/4080 and 8175/8176. Reuse the terminal case in `internal/store/store_test.go:57–71`. Mix identity-only, all-renamed, alternating and widely separated saved rows. Include 16 identity winners followed by the first saved row at ID 17. Retain old views across growth and verify their contents and capacity after scratch reuse.

**Integration tests must preserve the first arrival.** Repeat equivalent candidates in opposite orders under forced hash collisions. Check nested sets and functions, reverse lookups, invalid IDs, cancellation, width errors, duplicates at capacity and rejection of the next fresh state. Assert unchanged index and saved counts on every rejection. Verify identity first and every expected image, including callback failure.

**CLI tests must preserve concrete IDs along the entire trace.** Extend the owner example at `cmd/gotla/finite_test.go:2062–2082` with `OK == phase < 50`. Both baseline and prototype returned exit 1 with 51 states and 51 steps.

The owner stays `a`. Copies start empty and become `<<b, b>>`. Verify every phase, the initial `Init` step and all 50 `Next` steps. With `--max-states 49` both returned exit 2 with `state-limit`. Both left `OK` and `deadlock` pending.

Rerun the existing four-orbit pass, action on a known destination, fair progress and concrete loop scenarios. Safety expansion reads `Lookup` at `internal/search/search.go:151–156`, replay at `internal/trace/trace.go:80–94,163` and progress uses `Images` at `cmd/gotla/main.go:190–200`.

**Measure insertion separately from lookup.** In step 1 add both benchmarks to `internal/store/representatives_test.go` and register them in `internal/testcheck/workloads.json`. Use only `WithSymmetry`, `Intern` and `Lookup` for store operations. Run the same benchmark source on both layouts. Existing hit benchmarks revisit a single state (`internal/store/symmetry_test.go:129–140`).

Cover identity-only, mixed and all-saved workloads beyond two full blocks. Build a fresh store for each admission batch. For lookup, populate once outside the timed loop. Check work counts and compare time, bytes and allocations per operation.

**Measure layout-specific capacity separately.** Use separate diagnostic builds for each revision as in the [memory diagnostic](../../experiments/milestone-6.5/symmetry/packed.md#comparison-method). Count index, directory and payload capacities. Include wide rows just after growth. Keep these probes outside the shared benchmark source.

**Run the repository checks from the root** (`AGENTS.md:55–64` and `docs/development.md:28–37`).

```sh
python3 scripts/release.py check
gofmt -l .
go vet ./...
go run ./cmd/checkci
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
go test -run '^$' -bench . -benchmem -count=5 ./internal/store
```

**Manual comparison must use matched work.** Use `6229897` with the step 1 benchmarks as the storage baseline. Use `experiments/milestone-6.5/symmetry/renaming.md:59–73` only for staging, flags and measurement procedure. Follow the [prototype series](../../experiments/milestone-6.5/symmetry/packed.md#comparison-method) for workloads.

Run each completed input five times per tool on the same quiet Mac. Rotate the baseline, candidate and Manyan with one worker each. Record CPU, elapsed time and peak RSS. Require matching verdicts, checks and distinct counts.

Compare both gotla builds over five rounds at 400,000 states on each original input. Repeat at one million for KVS Large. Require identical JSON, exit 2, `state-limit` and no completed checks. Record the cause and ordered pending checks for each trial. Both KVS inputs must leave `TypeInvariant`, `TxLifecycle` and `deadlock` pending. MultiPaxos must leave `TypeOK`, `Linearizability` and `deadlock` pending.

Require lower median peak RSS on both KVS inputs at each tested cap. Investigate repeatable timing or memory regressions before merging. These are engineering comparisons outside the TLA-006 release suite.

## Risks and mitigations

- **Silent replay corruption.** Verify both independent offsets and first arrivals. Retain original words before releasing scratch. Reject any change in state IDs, traces or verdicts.
- **Spare capacity.** A partly filled block can cost more on wide rows. Measure block capacities separately from live heap and RSS. Reconsider block sizing if slack dominates.
- **Slower expansion.** Every successful lookup addresses the index. Saved rows add a second block calculation. Repeat noisy comparisons in isolation. Revert the private storage change if costs outweigh savings. No persisted data needs conversion.

## Counterfactual

**Confirmed for planning.** Keeping the current slice preserves behavior but retains the header copies and individual row allocations.

| Success criterion | Steps and requirements |
| --- | --- |
| Preserve input files, outcomes, counts, limits and exit codes | 1, 3, 4 · TLA-001, TLA-002, TLA-003, TLA-010, TLA-016 |
| Preserve action checks, deadlocks, fairness and replayable witnesses | 1–4 · TLA-011 through TLA-015 |
| Reduce memory at equal distinct-state limits and report runtime costs | 2–5 · TLA-006 measurement discipline |
| Keep the change replaceable, independently tested and documented | 2–5 · existing store boundary and benchmark registry |

## Open questions

None. The approved design uses the direct index. Model inputs, CLI flags and trace formats stay unchanged.
