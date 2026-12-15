# Milestone 4. Check actions, finite values and model output

Run the existing safety projects unchanged and show the actual transition when a check fails. Keep the single-worker search and extend the evaluator to handle substitutions, finite collections and observable output. See the [implementation results](../../experiments/milestone-4/results.md) and the [approved output contract](#approved-output-contract).

## Approach summary

Milestone 3 could explore scalar states. It stopped before executing any of the ten additional local safety cases. The binder already separates initial, state and action obligations. Compile those obligations in their instance environments and evaluate each transition with explicit before and after states.

Reuse the search callbacks for constraints and action properties, including steps that never enter the queue. Give the existing store canonical words so equivalent collections share one state identity. This spends work on normalization to avoid retaining duplicate states. Keep model events separate from diagnostics and render them through the existing result boundary. Validation, source preservation and the future formatter remain independent of execution.

## Out of scope

- Milestone 5 owns liveness, fairness, implicit temporal stuttering and graph recording. Defer each request that needs them in full.
- Milestone 6 owns performance qualification on all four workloads. Continue measuring safety costs here.
- Leave translation, formatting, new platform support, parallel execution, custom Java operators and unbounded enumeration for separate work.

## Plan

### 4.1 Establish the safety gates

Start from `5740144` on PR #4. Recheck that base when the PR merges. The [experiments](../../experiments/milestone-4/probes.md) reproduce 38/82 passing local trials. Keep the reviewed inputs and expected outcomes unchanged.

In `cmd/reference/safety_test.go`, make the expected IDs independent of the implementation list in `cmd/reference/frontend.go`. Require exactly two launches per case, with fresh inputs and a restricted path. Promote each group when its behavior ships. An unknown ID, duplicate trial, missing name or unexpected incomplete result must fail.

| Stage | Additional local cases | Required native evidence |
| --- | --- | --- |
| 4.2 | Counter-NoWrap, Counter-Combined | NoWrap fails on `0 → 1 → 2 → 0`. Combined leaves Bounded and deadlock pending. |
| 4.2 | Clip-Clip, Clip-Invariant, Clip-Action | Pass with one state. Small and Stay fail separately on the excluded step `0 → 1`. |
| 4.3 | Counter-Report | Three distinct states. Observe `0, 1, 2` on each run. |
| 4.4 | UseLimit-UseLimit, UseLimit-Override | Three and four states through two nested instances. |
| 4.6 | Choices-Choices, Values-Values | Four and three states. Complete both named invariants on each model. |

Replace the Combined deferral in `cmd/gotla/main_test.go:123` with a violation test. Retain a mixed unsupported request to prove preflight never drops a property. Move the pending-list mutation in `cmd/reference/frontend_test.go:35-37` to a genuinely deferred model. Show that its original response passes before mutating it.

Rework `internal/compile/lower_test.go:67-81` as each feature ships. Replace blanket rejection of instance environments, constraints and assignments with valid examples and malformed counterparts. Keep `TestLower` registered.

### 4.2 Check every actual edge

In `internal/compile/lower.go` and `internal/program/program.go`, group obligations by configured request. Allow several compiled rules under one name. Preflight all roles before effects or enumeration. Report unsupported fairness first when present, then other temporal obligations. Preserve all requested names as pending.

Add an explicit state-pair evaluation mode in `internal/eval/eval.go`. Read unprimed expressions from the predecessor and primed expressions from the successor. Keep candidate assignment exclusive to generation. Evaluate `[A]_v` as `A` first, then compare the two evaluations of `v` only if needed. A projection can stay equal while other variables change.

In a read-only action, `UNCHANGED e` compares the full expression in both states, including substitutions. A bounded existential stops at the first true witness. In generation, the same syntactic forms can bind slots or enumerate multiple successors. Test both modes on the same prepared expressions.

Wire `safety.Checks` into `search.Checks.Admit` and `Edge` in `cmd/gotla/main.go`. Keep `State` for seed predicates and invariants. Reuse the generator's completion checks and the ordering in `internal/search/search.go:61-114`.

```mermaid
flowchart TD
    A["Complete candidate"] --> B["Apply state constraint and, on edges, action constraint"]
    B -->|"Admitted"| C["Look up exact row"]
    C -->|"Fresh"| D["Check invariant and any seed predicate"]
    B -->|"Excluded"| D
    C -->|"Known"| E["Check action on every real edge"]
    D -->|"Passed"| E
    E -->|"Passed"| F["Queue only fresh admitted rows"]
    D -->|"Failed"| G["Build actual witness"]
    E -->|"Failed"| G
```

Any complete successor prevents deadlock, even if excluded. Seeds skip action checks and action constraints. When both checks fail, report the invariant first. Use `trace.Table.Build` with the predecessor and actual final candidate for a failed edge. Following the destination's parent can produce an unrelated witness.

Carry a failed rule's index from `safety.Checks` through the `State` and `Edge` callbacks in `internal/search/search.go:26-30`. Resolve its configured name and source location once in `traversal.fail`. Use the existing result location fields and render them in text and JSON. Keep `trace.steps` for the generating action. Update the scripted callbacks and test two action conjuncts under one name, failing each in turn without reevaluation.

Mark a request complete once on exhaustion or identify the failed request on a violation. Report the configured name even when TLC identifies an inner conjunct by source range. Keep the location of that conjunct for diagnosis. Prove this with a property combining a seed and an action, including a failing variant for each part.

### 4.3 Preserve model output

Track effects through calls, aliases and substitutions in `internal/compile`. Lower `PrintT` as an expression that emits a value and returns TRUE. Inject a per-run callback through `internal/app/check` and `cmd/gotla`. The evaluator never writes to a stream. Freeze each printed value before scratch reuse.

Add an ordered event collection to `internal/result.Result`. Update both encoders in `internal/report/report.go`. Emit one version 1 JSON object with `values` containing TLA+ spellings, including quotes around string values. Omit the field when there were no events.

In text mode put a labeled section after the verdict. Keep diagnostics separate. Apply the same format to `--output`.

Use a [compact buffer](../../experiments/milestone-4/probes.md#memory-cost-of-output) of single-line spellings with escaped control characters. Allocate blocks only on demand. Let the application inject the encoded-size calculation from the reporter. Reuse bounded scratch and roll back partial events across block boundaries. Have `report.Write` iterate the collection without expanding it into a string slice or a second full output buffer.

Install the collector before `safety.Checks.Before`. A printing assumption must precede invariant output. If the assumption fails, preserve its events and location and generate no seeds.

Split text delivery in `internal/cli/cli.go:105-123`. Inject a separate event writer from `internal/report` alongside the verdict writer. Route model events to stdout even when the diagnostic goes to stderr. A requested file receives both sections through one exclusive write. JSON always uses one writer.

If file creation or publication fails, emit the existing exit 4 write diagnostic with no model events. Do not redirect potentially large file contents to stdout. A failing output stream can already contain partial bytes. Never retry a partial write. Capture both streams independently for assumption failures and failed destinations.

Return earlier complete events on violations, cancellation and detected limits. Preserve them when `Operations.Run` turns an evaluation error into a diagnostic. Check the event budget before appending and stop on the first excess event. Never count events as states. Preserve exit 4 on destination failure without repeating the model.

Test the last fitting event, an oversized first value, escaping, cancellation mid-value and a short writer. Test raw process output before `adapter.Native` sorts and compacts values. Keep the normalized TLA-010 comparison separately. Require correct order, multiplicity, escaping and empty diagnostic streams on ordinary JSON runs.

A preflight rejection produces no events. An unsupported operation detected during execution keeps the complete prefix. Exercise `PrintT` followed by integer overflow (`internal/eval/eval.go:87-92`). Require incomplete, the original cause, all checks pending and no witness.

### 4.4 Bind constants, calls and instances

Extend `internal/config/config.go` and `internal/settings` to preserve typed literal structure alongside original spans and the existing assignment spelling. Reuse the configuration parser for nested sets. Resolve Boolean, integer, string and model values distinctly. Keep the existing override and cycle checks in `internal/bind`.

Resolve effective assignments before classifying any configured root. In `internal/bind/bind.go:89-150` collect and validate all settings first, regardless of directive order. Then follow replacements when selecting roots and expanding temporal aliases in `split`. Preserve the original request name. Test both direct and nested [override cases](../../experiments/milestone-4/probes.md#overrides-and-projections).

Compile against declaration identity plus the composed instance environment. Honor explicit substitutions, implicit same-name bindings and module-scoped overrides. Implicit substitutions may reference a declaration node directly.

Resolve replacement expressions in their defining scope. Preflight only effective bodies. For Paxos the assigned model value None replaces an unbounded choice, and both Ballot overrides replace Nat. Apply effective bindings to assumptions before generating seeds.

Add call frames and bound slots to `internal/program` and `internal/eval`. Evaluate a demanded argument once per binding and evaluation context. Preserve separate named calls and lazy `LET` bindings. Undo choices, bound variables and pending evaluations together on backtracking. Keep recursion and expansion guards. Retain no source graph after lowering.

Test UseLimit with direct and overridden constants, renamed declarations and independent instances of one module. Include cycles, unassigned constants, false imported assumptions and wrong arity. Repeat the effect tests for unused, shared and reversed arguments.

### 4.5 Give composite values exact identity

Extend `internal/value` with a check-local pool and reusable scratch space. Reserve disjoint representations for model values, provisional values and immutable handles. Keep integer, Boolean and string fast paths. Never compare raw handles across pools.

| Boundary | Proposed contract |
| --- | --- |
| Evaluation | Compare by meaning, including scratch versus retained values. A hash match always requires exact comparison. |
| State admission | A wrapper around `Visited.Intern` in `internal/store` converts an admitted row to canonical words. Keep the existing `Lookup` lifetime and consecutive IDs. |
| Retention | Intern children before parents. Probe existing entries before copying. Roll back provisional insertions on limit or error. Excluded rows never populate the retained index. |
| Output and traces | Inject a value renderer into trace reconstruction and the event sink. Return owned text for retained and borrowed rows before releasing the pool. |

Deduplicate sets independent of insertion order. Give equivalent functions, tuples and records the same identity when their domains and pointwise values match. Keep sets distinct from functions. Normalize nested keys and handle empty domains. Render a deterministic valid TLA+ spelling. Replace the scalar-only assumptions in `internal/value/value.go`, `internal/eval/eval.go` and `internal/trace/trace.go:43`.

Retain the direct scalar path when no composite can occur. Measure the wrapper against the current Counter benchmark. Require a constant retained footprint after repeated duplicates or exclusions, including forced hash collisions. Check that a duplicate at capacity still succeeds.

### 4.6 Execute finite collection operations

Implement the following groups in `internal/compile`, `internal/program` and `internal/eval`. Use resolved standard symbols from `internal/resolve/standard.go`. Test each group on prepared instructions and then through the CLI.

1. Add finite ranges, membership, set operations, structural membership in `SUBSET`, cardinality, bounded existential choices and universal checks. Run Choices with different enumeration orders and duplicate destinations.
2. Add sequences, tuples, records, field selection, indexing, functions, `DOMAIN`, `Len`, `Append`, lazy conditionals and nested `EXCEPT`. Bind `@` to the selected prior value for each successive update. Run Values and a deliberate failure with a composite witness.
3. Cover images, filters, products, `UNION`, function and record spaces, general `SUBSET` enumeration, bounded `CHOOSE`, `CASE`, signed arithmetic, implication and equivalence. Include model values and the operator spellings found in the workload inventory.

Use structural membership for large spaces. For example, test each key and result for function membership without constructing every possible mapping. Enumerate finite domains on demand. Check cancellation inside loops and guard cardinality, indices, growth and arithmetic before allocation. Permit membership in Nat while rejecting unbounded enumeration. Return a located incomplete outcome for unsupported operations.

### 4.7 Run the unchanged projects

The [inventory](../../experiments/milestone-4/probes.md#which-workloads-belong-here) makes Paxos and both external configurations part of safety acceptance. Run them as soon as assignments bind. Keep an external list of the first unsupported operation per request. Reduce each gap to a small independent public example before extending the engine. Never dispatch on a filename in product code.

For MCPaxosTiny, resolve both Ballot overrides and the Voting instance. Evaluate the derived `votes` function separately in the pre-state and post-state. Require Inv and both parts of the refinement property to finish. Test a reduced balance increase where the derived votes remain unchanged and a second where an illicit vote changes. Require the latter to fail on its actual edge. A pass on the unchanged input alone cannot detect a skipped action.

Change `cmd/reference/frontend.go:207-239` to require reference matches for these three workloads outside the local case list. Use external expectations from `cmd/reference/main.go:241-270`. Keep binding checks independent of process results. Update the exact deferred causes for Progress, Mixed and EWD840 after preflight changes. Reject a partial pass on EWD840.

### 4.8 Measure and document the result

Register new critical workloads and boundary tests in `internal/testcheck/workloads.json` and `internal/archtest/packages.json`. Add benchmarks for pair predicates, nested substitutions, collection construction and lookup, promotion, duplicate hits, output and composite traces. Record work counts, allocations, retained bytes per state and peak scratch usage.

Compare five samples with the [Milestone 3 baseline](../../experiments/milestone-3/results.md) on the same Mac. Recheck Counter with the existing probe. Use the pinned one-worker process runner for five alternating gotla and Manyan launches per completed safety workload. Compare identical checks, input identities, verdicts, counts and outputs before either median. Report gaps separately. Keep these development captures outside release reports.

Update `docs/architecture.md:201` and `docs/product.md` before wiring output in 4.3. Keep model events logically separate while delivering them in one result envelope. Distinguish first use of one binding from caching effects across independent calls. Update `README.md`, `docs/development.md` and `docs/acceptance.md`. Record workload results, remaining limitations and regressions in `experiments/milestone-4/results.md`. Keep private details local.

## Assumptions validated

**Falsifier.** If a required safety verdict depends on history beyond one edge, the current search boundary is insufficient. The [TLC experiments](../../experiments/milestone-4/probes.md#differential-examples) preserved the current pair even on exclusions, repeats and projected stutters. No tested safety case required path history beyond witness reconstruction. Temporal requests stay deferred.

| Initial assumption | Result and consequence |
| --- | --- |
| Existing callbacks suffice for order | Confirmed by the Clip trials and `internal/search/search.go:61-114`. Supply concrete checks and explicit pair evaluation. |
| Ordinary handle equality suffices | Refuted for fresh handles. The [two-state probe](../../experiments/milestone-4/probes.md#value-and-substitution-checks) recovered correct counts after exact canonicalization. |
| Local inputs cover the safety language | Refuted. `testdata/frontend/public.json:650-684` and the workload scan require derived substitutions, grouped obligations and more finite operators. |
| The existing output comparison detects lost effects | Refuted. `internal/conformance/adapter/native.go:57-68` normalizes pass values. The [argument experiments](../../experiments/milestone-4/probes.md#what-counts-as-a-model-event) distinguish sharing from repeated calls. Test the raw stream separately. |

The code sweep found the Milestone 3 checker and reference changes at `f198d45` and `5a291fa` on the same base. Reuse `resolved.Compose`, the existing search callbacks and `internal/conformance/replay/replay.go:28-62`. Keep test doubles in `cmd/reference/e2e_test.go` independent. Apply stricter metadata assertions to real native trials because the older cassettes omit step locations.

## Project conventions to follow

- **`go.mod:1-3` and `docs/development.md:3-14`.** Steps 4.1–4.8 use Go 1.27, `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci`. No runtime dependencies.
- **`docs/architecture.md:21-51` and `docs/development.md:16-25`.** Steps 4.2–4.6 inject complete operations and test doubles. Register allowed imports, negative boundary tests and independent workloads with each change.
- **`docs/architecture.md:191-211`.** Steps 4.2–4.6 preserve borrowed candidates, effect order and exact comparisons. Search never imports the concrete store or evaluator.
- **`docs/acceptance.md:5-41` and `docs/development.md:39-59`.** Steps 4.1 and 4.7 use the existing build, candidate and reference commands. Keep external evidence local.
- **`docs/development.md:28-37` and `cmd/reference/counter.go:35-69`.** Step 4.8 uses prepared fixtures and separate process measurements. Reuse `session.one`, `analyze` and `compare.Summarize` in a local experiment. Keep the shipped probe restricted to Counter.
- No database migrations, services, ports, new URLs or asynchronous jobs apply. Execution stays inside the existing CLI and reference processes.

## Test plan

| Layer | Required cases |
| --- | --- |
| Unit | Substitute a scripted graph and alternate store. Check known destinations, rejected seeds, stuttering, missing assignments, expression errors, cancellation, nested rollback and collisions. |
| Value contracts | Compare against an independent small map implementation. Vary order and representation, mutate scratch immediately, exercise growth and test limits on new and repeated rows. |
| Integration | Pair nested substitutions with a primed expression. Test model values versus strings, unused effectful arguments, repeated calls, lazy branches and successive updates. |
| End to end | Run all cases in 4.1 twice. Check both streams, exit status, file snapshots, complete names and source steps. Repeat with output destinations, failed writes and interruption. |
| Negative evidence | Drop the wraparound edge, report a filtered deadlock, skip one part of the refinement, corrupt a location, duplicate or omit a model event and fabricate a completed check. Each mutation must fail. |
| Manual | Follow the NoWrap source step from state 2 back to 0. Compare Report in text, JSON and a new file. Inspect peak memory and trial identities. |

For composite witnesses, add a tiny independent replay test using known mathematical states. Check the actual update and offending transition. A product renderer round trip alone cannot establish correctness. For a split property instrument the predicate calls and fail the action part deliberately.

### Completion gates

Use `go test -count=1 -run TestSafetyCLI ./cmd/reference` for local safety. Run the [candidate suites](../acceptance.md#run-a-candidate) separately. The unfiltered release runs must still fail on the exact temporal cases. Check every identity and cause before interpreting these totals.

| Suite | Expected after Milestone 4 | Remaining incomplete |
| --- | ---: | --- |
| Focused safety | 58/58 | None. 22 model cases and seven CLI scenarios, twice each |
| Local release | 58/82 | Mixed (4), Progress (6), Quiet and Switch-Stutter, twice each |
| Public release | 60/86 | Same plus EWD840, twice |
| Full release | 64/90 | Same as public. Both external configurations pass twice |
| Front end | 68/68 local, 78/78 public, 88/88 full | Zero gaps. Includes expected deferrals and binding facts |

## Risks and mitigations

- A finite domain can still exceed memory. Avoid eager powersets, poll cancellation and fail explicitly on detected limits. Profile scratch and retained values independently.
- A duplicated or skipped effect can survive normalized comparison. Assert raw events even when the final verdict is a violation.
- A large input could hide an unsupported branch. Compile the selected closure before execution. Keep requests with temporal parts entirely pending.
- A public pass could hide a missing private check. Require exact names and external expectations for both private configurations. Publish no identifying inputs or captures.

## Counterfactual

**Confirmed for the proposed scope.** The following failures prevent completion under the [product requirements](../product.md#acceptance-criteria). The release performance verdict and temporal criteria remain in their assigned milestones.

| Criteria | Steps and evidence that would fail |
| --- | --- |
| TLA-001, 008, 017 safety subset and 018 | 4.1, 4.4, 4.7. Input mutation, changed diagnostics or a lost Switch check fails the existing gates. |
| TLA-004 preparation | 4.1 and 4.7. Restricted PATH detects ordinary runtime lookups. Verify again on a clean Mac without Java or Docker for release (`docs/acceptance.md:53`). |
| TLA-002, 011, 012 and 014 | 4.2, 4.5–4.7. Wrong action, filtered deadlock, invalid path, missed property or wrong distinct count fails replay or comparison. |
| TLA-003, 009 and 016 | 4.1–4.3, 4.6. Partial success, an unreported limit or incorrect write failure fails process tests. |
| TLA-010 | 4.3 and 4.6. Wrong raw events, normalized values or count fail independently. |
| TLA-006 preparation | 4.8. Missing measurements or unverified checks invalidate a comparison. Only Milestone 6 can qualify all four workloads. |

## Approved output contract

1. Include ordered `values` in version 1 JSON and a labeled text section, preserving complete events before an early stop. A destination failure reports only the write error.
2. Limit the encoded JSON array to 8 MiB including delimiters. Stop before the first event that would exceed the budget. Keep the complete prefix and return exit 2 with `output-limit`. The harness independently limits each captured stream to 16 MiB (`internal/conformance/runner/run.go:18`).
