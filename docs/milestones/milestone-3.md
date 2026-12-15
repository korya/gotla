# Milestone 3. Check safety and explain failures

Make `gotla check` explore finite models, report invariant violations and deadlocks, and show how to reproduce each failure. Start with Counter and measure a complete check against Manyan before adding language features. See the [approved decisions](#approved-decisions) and [implementation results](../../experiments/milestone-3/results.md).

## Approach summary

At the start of this milestone `check` binds a configuration and reports every check as pending. Keep that binding operation available for independent tests. Compile only the definitions needed by the selected behavior, assumptions and checks into an instruction stream with numbered slots. A single worker enumerates candidates into reusable memory. Breadth-first search keeps one exact copy of each distinct state and records how it got there.

The first examples fit scalar slots, and the current binder preserves the action inside a basic specification. Exact comparisons use more space than fingerprints alone and prevent collisions from hiding violations. Leave validation, source preservation and the future formatter independent of execution.

## Out of scope

- Milestone 4 covers action properties, constraints, model output, general collections, functions, substitutions and broader standard modules. A variable tuple and a literal choice list need no general composite store.
- Milestone 5 covers temporal properties, fairness and graph recording. Defer a mixed request as a whole when any part needs unsupported semantics.
- Milestone 6 owns the four-model release comparison. Parallel exploration, generated code, simulation, translation and formatting stay outside this change.

## Plan

### 3.1 Freeze the expected behavior

Use the existing [acceptance suite](../acceptance.md) and [reviewed cases](../../testdata/expected/public.json) unchanged. Add a focused native test in `cmd/reference`. Select cases by ID in the driver only. Build the actual executable once, stage each scenario twice and fail on missing or duplicate trials.

| Existing cases | Evidence required from the native process |
| --- | --- |
| Counter-Bounded, Counter-BelowTwo | Exhaustive pass with three states. Then an invariant failure with `0 → 1 → 2`. |
| Seeds-Seeds | BelowTwo fails at the seed `n = 2`. The trace has one state. |
| Terminal-Terminal, Terminal-Allow | Deadlock after `FALSE → TRUE`. The configuration override passes with two states. Test the command override separately. |
| Switch-Pass, Switch-Switch | The saved translation passes TypeOK with two states. NeverSet fails on the transition to Done. |
| Inner-Layout, Outer-Layout | Located constant-false error for P. The other grouping passes with two states. |
| Bad-Bad | Located incomplete assignment for y even with deadlock disabled and no requested checks. |
| Syntax-Bounded, Counter-Wrong | Preserve the exact syntax and configuration diagnostics. |
| implicit, implicit-violation, explicit | Select the right Switch file in text and JSON modes. |
| interrupt, limit, unsupported, write-error | Require the exact causes in `cmd/reference/accept.go:90-98` and the corresponding exit codes. |

The focused gate covers 12 model cases and seven CLI scenarios, or 38 trials. Run the first Counter pair during development. Add each group to the required passing set as its behavior ships. Keep the complete release suite and its existing test double. Never mark a pending release case as passing.

**Protect the front-end suite.** `cmd/reference/frontend.go:142-198` currently rejects any checker evidence. Keep `internal/conformance/frontend.Check` for independent binding facts, original bytes, all requested names and SANY comparisons. Run that check even if the executable fails. Preserve process snapshots, deadlines, digests and both streams.

Use a separate, explicit case matrix for process expectations. Require the exact reviewed verdict for each implemented case through `adapter.Native`, `compare.Match` and `replay.Check`. Keep exact file positions for the two original errors. For deferred models require exit 2, a feature-specific cause, the complete pending list and no evidence of completion. Reject unclassified cases. Keep any external expectations outside the repository.

Add native assertions alongside the shared decoder. The text check in `cmd/reference/accept.go:229-239` checks only the exit and property on failure. Parse the displayed Switch states independently and replay them. Repeat that adjacent configuration with JSON and verify both traces. For interrupt, limit and unsupported, require exactly Nonnegative and deadlock pending with no completed checks or witness. Reject contradictory results even when the exit and cause match.

Keep these companion assertions separate from the 38 trials. Mutation tests must remove the text trace, corrupt the displayed pc, drop a pending name and inject a completed check. Each mutation must fail.

Update `cmd/reference/frontend_test.go`, `cmd/gotla/main_test.go` and `internal/cli/cli_test.go` with the changed contract. Preserve all local, public and full process trials. Retire the `LoadOnly` label and exploration banner for new reports. Identify each process outcome and keep its raw metrics separate from release evidence.

**Exit when** the harness rejects a fabricated shortcut, a dropped property, a premature pass and an unwarranted incomplete result.

### 3.2 Define the execution boundary

Keep `internal/app/project.Operations.Check` as the loader and binder. Add `internal/app/check` to orchestrate binding, compilation and execution through injected functions. Wire these functions in `cmd/gotla/main.go`. Change the CLI's check callback to receive a typed request and return a structured result. Keep `validate` on its current path.

```mermaid
flowchart LR
    A["Bind model"] --> B["Compile reachable definitions"]
    B --> C["Program and locations"]
    C --> D["Worker"]
    D -->|"Borrow a candidate"| E["Breadth-first search"]
    E <-->|"Intern and look up"| F["Exact state store"]
    E --> G["Safety predicates"]
    E --> H["Parents and actions"]
    G --> I["Outcome and owned witness"]
    H --> I
    I --> J["Text or JSON"]
```

The arrows show execution. The composition root adapts concrete engines to operations defined by their consumers. Search has no dependency on a concrete evaluator or store.

| Proposed owner | Contract |
| --- | --- |
| `internal/value` and `internal/state` | Tagged scalar words, exact equality, hashing, IDs and borrowed views. `state.Emit` receives an action ID and view. |
| `internal/program` and `internal/compile` | `compile.Lower` takes a bound model and produces immutable instructions, entry points, slot layout and compact locations. |
| `internal/eval` | `Initial` and `Next` enumerate through `state.Emit`. Evaluate predicates separately against supplied slots. |
| `internal/store` | `Intern` returns ID, freshness and error. `Lookup` keeps a read view valid through the current expansion. |
| `internal/safety` and `internal/search` | Safety evaluates named checks through injected predicates. Search owns ordering, the queue, counts and cancellation polling. |
| `internal/trace` | Reconstruct states and source references from parent IDs, incoming actions and supplied lookups. Own every returned value. |
| `internal/result` and `internal/report` | One typed outcome drives text and version 1 JSON. Format actual values for users. Keep internal IDs private. |

Register allowed imports, tests and benchmarks alongside each package. Exercise both real and substitute operations from the start.

**Exit when** a scripted graph can exercise the execution boundary without files, syntax trees or a concrete store. A recording operation must verify CLI requests without starting the checker.

### 3.3 Compile and execute Counter

Implement the first complete path with integers, Boolean predicate results, grouping, addition, positive remainder, comparisons and equality. Assign slots by resolved declaration identity. Use stable declaration order for state rows. Compile only the dependency closure of the chosen configuration. An unused `PrintT` definition in Counter must leave Bounded executable.

Inspect every selected behavior, check, assumption, assignment and constraint before exploration. Follow resolved references and preserve each requested name across split obligations. Reject unsupported semantics with a located incomplete result and all checks pending. Detect recursive expansion and bound compiler work. Never silently discard a directive.

Evaluate supported `ASSUME` expressions after applying all effective bindings and before generating any seeds. Include inherited assumptions. An unsupported substitution or expression stops the check as incomplete. A false assumption produces a located input error. Test true, false and imported assumptions with a counting generator. Require zero generator calls on failure.

Use explicit instructions for current reads, binding an unset candidate slot and testing an already assigned value. Keep assignment bits separate from values. Check arithmetic and index bounds before conversion. Stop on unsupported ranges or detected resource limits. Never wrap values into an existing state.

The program owns its names, literal data and diagnostic positions. Copy retained text out of source buffers. Keep parser nodes, resolution tables and source snapshots outside the execution object. Scope binding and lowering together so the application can release those references before search.

Bind the callback once per worker. Reuse frames, temporary slots and one candidate buffer. Propagate callback errors and cancellation immediately.

A true branch with missing assignments produces a located input error before any filtering. A false guard emits nothing. Report invalid operand types at the offending expression. Test that Boolean TRUE cannot act as integer one.

**Exit when** a prepared Counter program enumerates seed 0 and steps 1, 2, 0. Its predicates distinguish Bounded from BelowTwo. Capture allocation counts per emitted candidate.

### 3.4 Explore exact states and reconstruct failures

Give `internal/store` a flat index of nonzero 32-bit IDs and contiguous fixed-width rows in stable blocks. Hash all tagged words, then compare the complete row at every occupied candidate slot. Copy on first insertion. Rebuild the index on growth without moving borrowed rows. Check ID, byte and capacity arithmetic. Keep a simple map implementation for contract tests and comparisons.

Keep the breadth-first queue and parent table outside the store. Record one parent ID and incoming action per fresh state. Seeds use a reserved marker. Expand a state only once. Retain no full edge graph for safety.

| Event | Required order |
| --- | --- |
| Seed | Validate assignment completeness. Intern the row. Check fresh invariants and seed-only predicates before enqueueing. Give each root its own parent marker. |
| Successor | Validate completeness. Count a generated step before duplicate suppression. Intern the row. Check fresh invariants before enqueueing. |
| Duplicate or self-loop | Count the step as enabled. Preserve the edge callback for future action checks, then skip requeueing. |
| End of expansion | Report deadlock only after successful enumeration with zero generated steps and detection enabled. |
| Failure | Follow parent links back to a seed. Reverse the chain and include the failing state exactly once. Freeze the witness before releasing memory. |
| Exhaustion | Require successful enumeration of all seeds and expansions, an empty frontier and every check complete. |

Preserve the [ordering rules](../architecture.md#4-separate-transition-checks-from-state-discovery) for future constraints and action checks. Exercise them with injected filters and callbacks on scripted graphs. Apply injected constraints before interning. Check invariants on excluded candidates and initial predicates on excluded seeds. Never run action checks on a seed. An edge to a known destination needs its actual predecessor in the witness.

A successfully exhausted empty seed set can pass with an explicit count of zero. A constant `INIT TRUE` is a different case. Report its location as an input error. Test contradictory seed bindings, repeated seeds and failed enumeration separately.

Enforce the state limit on a fresh insertion after exact lookup. A duplicate at capacity remains legal. Stop before retaining the first excess state. Poll cancellation during generation, collision walks, resizing and traversal. An interrupted enumeration cannot prove deadlock or pass.

**Exit when** both stores produce the same counts, verdicts and independently replayable traces on the Counter pair. Include collision, duplicate, mutation and resize tests.

### 3.5 Measure the first working model

Wire the Counter results through the CLI and reporter before expanding the language. Run the focused acceptance command for both Counter configurations. Require a genuine pass and a replayed violation before measuring.

```sh
go build -o bin/gotla ./cmd/gotla
GOTLA="$PWD/bin/gotla"
go run ./cmd/reference accept -candidate "$GOTLA" -case Counter-Bounded
go run ./cmd/reference accept -candidate "$GOTLA" -case Counter-BelowTwo
```

Add a development comparison in `cmd/reference/counter.go` under the proposed interface in [Approved decisions](#approved-decisions). Add dispatch and flag validation in `cmd/reference/main.go`. Require a public Counter-Bounded case and a candidate. Reject other filters, suites, extra arguments and private inputs. Retain the platform and external cache checks.

Use the pinned public Counter-Bounded identity. Check the TLC result first. Rotate the native binary and pinned Manyan across five fresh single-worker launches each on the same Mac.

Reuse `session.one`, `adapter.Prepare`, the process runner, `analyze` and `compare.Summarize`. Filter the resolved public cases once before running. Supply an explicit tool order for this experiment.

Verify build identities, active checks, exact inputs, exit codes and distinct count. Require five valid samples per tool. Save raw evidence outside the checkout. Keep the comparison separate from `measure`, release reports and their four-workload guard.

Add dispatch and failure tests in `cmd/reference/main_test.go`. Inject malformed trials, a changed build and missing samples. Ensure the development report cannot enter `report.evaluate` or satisfy `compare.Release`. Keep the four-slot negative tests in place.

Record independent wall and peak RSS medians, each ratio to Manyan and the distance from each [TLA-006 limit](../product.md#tla-006-performance). A missed planning target requires investigation. Missing or incomparable evidence leaves this step open. Counter cannot qualify a release.

Profile startup, retained source, value allocation, equality probes, queue capacity and parent storage separately. Compare full rows and checked packing under the same checks. Include growth and repeated runs with tool order reversed. Verify report equality before comparing costs. Preserve full rows unless a narrower encoding proves its domain and improves the integrated measurements.

**Exit when** both measurements and the principal costs are recorded. Do this before step 3.6.

### 3.6 Expand the finite fragment

Extend `internal/compile` and `internal/eval` in the following order. Add positive and negative cases for each distinction before expanding further. Preserve the measured Counter path throughout.

| Examples | Additional semantics |
| --- | --- |
| Terminal, Inner and Outer | Boolean negation, membership in BOOLEAN, nested conjunctions and disjunctions, lazy guards and constant predicates. Reject a constant false invariant before exploration. |
| Seeds and Bad | Enumerate a finite literal domain, support multiple variables and implement `UNCHANGED`. Undo each branch's assignments before exploring the next. |
| Switch | Follow named definitions, intern string literals by value and recognize the variable tuple. Check the saved translation unmodified. |
| Growing and Infinite | Support scalar increments until cancellation or a limit. Reject enumeration of Nat before generating a candidate. |

Lower direct `INIT` and `NEXT` separately. For a basic `SPECIFICATION` require one initial term and one boxed next action over the complete variable list. Resolve aliases and compile the action inside the brackets. An explicit `UNCHANGED vars` emits a real self-loop. The implicit temporal stutter never prevents a deadlock.

Use `internal/bind/bind.go:139-150` and its `split` logic to select the predicate role. The bound expression can retain a temporal wrapper. Resolve aliases and remove exactly the recognized wrapper before compiling the predicate.

| Supported request | When to evaluate | Counter regression |
| --- | --- | --- |
| `INVARIANT P` | Every fresh state including seeds | BelowTwo fails at 2. |
| `PROPERTY P` with a state predicate | Seeds only | BelowTwo passes. Positive, defined as `n > 0`, fails at seed 0. |
| `PROPERTY AlwaysBelow` with `AlwaysBelow == []BelowTwo` | Every fresh state including seeds | Fail at 2 under the configured name AlwaysBelow. |

Keep true and false constant invariant cases separate. Defer every other property shape before enumeration. Use new temporary fixtures and independent value checks for these cases. Keep the pinned replay suite unchanged.

Keep variable reads and assignments distinct across steps. Roll back bindings on guards, failed alternatives and callback errors. Compare repeated bindings for equality. Stop before exploring unsupported expression shapes. A model with no checks still needs well-defined successors.

**Exit when** each supported model matches the table in 3.1. The [five additional action probes](../../experiments/milestone-3/probes.md#independent-verdicts) must match TLC. Combined, Report, Clip, Mixed and Switch-Stutter must remain incomplete with every requested check pending.

### 3.7 Complete the CLI contract

Use `internal/result` for typed findings, counts, source references and owned traces. Extend `internal/report` to render the same result in either format. Keep the existing [version 1 contract](../acceptance.md#provisional-cli-contract) independent of the test adapter.

| Exit and outcome | Contract |
| --- | --- |
| 0 pass | Set exhaustive, report the exact distinct count and complete every requested check. Begin text with `Pass`. |
| 1 violation | Identify the failing kind and property. Mark that check complete and leave unresolved checks pending. Include ordered states with TLA+ value spellings and zero loop target. |
| 2 incomplete | Name the cause and affected location when available. Preserve unresolved checks after binding. Include no witness or claim of exhaustion. |
| 3 input error | Identify the kind and any affected file or name. Give one-based positions for offending source tokens. Never invent positions for missing files or bad arguments. Preserve the original syntax and configuration cases. |
| 4 execution error | Identify the operation. A failed output request must surface even when the requested destination cannot carry the error. |

A successful JSON write emits one result to its selected destination. Keep successful output distinct from diagnostics. Quote string values inside trace states as TLA+ strings. Include the action's source in each step where available. Never serialize worker IDs.

Only a pass sets `exhaustive`. Test names as a complete, disjoint partition on passes and violations.

Use typed internal check identities to distinguish named predicates from built-in deadlock detection. `internal/bind/bind.go:189-194` currently appends the literal name after configuration processing. In `internal/bind`, assign the proposed display label after applying the final deadlock override. Propagate that same label to every list, diagnostic and failure. Test the collision with each policy, including a user failure, a built-in failure and a pass.

Keep the collision regression outside the pinned manifest. The independent reader in `internal/conformance/adapter/config.go:79-84` rejects that spelling. Inspect the real CLI directly against reviewed results. Preserve the existing release reader's strictness.

Keep trace states as variable maps. Put source metadata in a parallel `trace.steps` array with exactly one entry per state. Use `action`, `file`, `line` and `column`. Entry zero describes the initial predicate. Each later entry describes the incoming action. Preserve one-based positions and the matching source file.

Test alignment and exact positions on a one-state seed failure and a multi-step violation. Delete, reorder or shift a step in a negative test. The native checks must catch those mutations because `internal/conformance/adapter/native.go:31-42` ignores extra fields.

Support `--max-states N` and `--output` on `check` through `internal/cli` and injected operations. Accept positive decimal limits and reject malformed, zero or repeated flags. Pass cancellation and limits to `internal/app/check`.

Use `internal/files` for the output sink. Handle create, short write, write and close failures. Preserve the primary failure if the fallback stream fails. Document the approved behavior in `docs/product.md`, `docs/acceptance.md` and `README.md`.

**Exit when** all seven CLI scenarios pass, including the real timed SIGINT. The earlier blocked-reader test must still pass. Snapshot inputs across all outcomes.

### 3.8 Close the milestone

Register the focused tests and benchmarks in `internal/testcheck/workloads.json`. Update `internal/archtest/packages.json` with each package's allowed transitive dependencies. Exercise the new negative import paths. Run the offline gate in the existing package job and public comparisons in the existing reference job.

Update `docs/development.md` with the comparison protocol and measured results. Recheck the Counter baseline after the final changes. Record all remaining differences in the unfiltered acceptance suite. Keep deferred scenarios visible. Preserve the four-workload release rule unchanged.

**Exit when** 38 focused trials pass, every safety violation replays and all three front-end suites match expectations. Include component measurements, both Counter comparisons and the remaining performance risks.

## Assumptions validated

**Hypothesis.** Lowering the bound safety fragment once and enumerating exact scalar rows can cover the selected cases with one worker. This fails if binding loses action identity, a required model needs deferred semantics, or exact storage conflates states.

| Initial assessment | Evidence and verdict |
| --- | --- |
| Verified. Binding can stay independent. | `internal/app/project/project.go:37-54` returns a model. `internal/cli/cli.go:85-93` currently synthesizes incomplete. Keep the former and replace the latter. |
| Risky. A scalar program can describe these examples. | Confirmed for the selected inputs. [Tree inspection](../../experiments/milestone-3/probes.md#what-reaches-the-compiler) preserved direct actions, boxed actions, list nesting, names and locations. TLC distinguished a self-loop from a deadlock. |
| Risky. Exact storage and borrowed callbacks are practical. | Confirmed in [isolated probes](../../experiments/milestone-3/probes.md#exact-state-storage). Flat rows survived forced collisions. Retained borrowed slices failed the mutation test. A saved callback avoided 4,096 allocations per batch. |
| Plausible. Existing drivers can accept verdicts and measure Counter unchanged. | Partly refuted. [Replay accepted the legal examples](../../experiments/milestone-3/probes.md#can-the-harness-tell-the-difference). The load assertion rejects them. The release selector excludes Counter. Use the separate paths in 3.1 and 3.5. |

**Falsifier result.** The selected cases retained their required bindings and the forced-collision test kept all rows. The revised design preserves independent binding checks and uses the existing verdict decoder. The scratch comparison accepted five Manyan samples. The permanent command now exercises both tools. End-to-end speed and memory remain empirical questions.

**Repository sweep.** At `af07de3`, the merged changes supplied loading and the reference bridge. No open PR covered exploration. `internal/conformance/frontend/check.go:155-169` already checks the bound names. `cmd/reference/accept.go:214-249` already stages, snapshots and replays the executable.

Reuse both paths. The reviewed pass in `testdata/expected/public.json:62-65` already requires the Counter count. The broader output work stays in Milestone 4.

## Project conventions to follow

Line references use `af07de3`.

- **`go.mod:1-3` and `docs/development.md:3-20`.** Use one Go module, Go 1.27 and the existing package registries in 3.1 through 3.8. No external runtime dependency.
- **`docs/architecture.md:43-62` and `cmd/gotla/main.go:21-27`.** Wire concrete implementations at the executable boundary. Inject operations and test replacements in 3.2 through 3.7.
- **`docs/architecture.md:175-201` and `docs/architecture.md:215-234`.** Preserve callback lifetimes, exact admission and successor ordering in 3.3, 3.4 and 3.6.
- **`docs/acceptance.md:9-37` and `docs/development.md:39-55`.** Use the existing build, focused acceptance and front-end commands in 3.1, 3.5 and 3.8. Keep external measurements outside the checkout.
- **`cmd/reference/main.go:190-209` and `internal/conformance/compare/compare.go:53-91`.** Preserve the release selector. Reuse sample checks for the separate measurement in 3.5.
- **`docs/development.md:15-37` and `docs/architecture.md:392-410`.** Use Go tests, doubles and direct fixtures. Prepare inputs outside `b.Loop`. Compare five samples with allocation counts in 3.2 through 3.8.
- **`.github/workflows/ci.yml:15-53`.** Run `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci` in 3.8. Keep pinned tools out of the offline job.
- **`internal/conformance/runner/run.go:59-78`.** Reuse process timing, SIGINT and deadlines in 3.5 and 3.7. The checker uses synchronous execution. No background service, database migration, port or new URL is involved.

## Test plan

| Layer | Required evidence |
| --- | --- |
| Unit | Hand-built bound models produce stable slots and positions. Prepared programs exercise rollback, duplicate binds, lazy evaluation, unassigned variables, string identity and arithmetic boundaries. |
| Store contract | Run identical inserts and lookups against the map and flat stores. Force collisions, resize during lookup, overwrite borrowed input, repeat at capacity and inject overflow. |
| Search contract | Substitute scripted successors, predicates and stores. Cover multiple seeds, duplicate edges, self-loops, rejected candidates, cancellation, callback failure and a deadlock after a branch. |
| Integration | Load unchanged projects. Vary declaration names, literal values, configuration names and declaration order. Compare execution on equivalent programs to detect fixture-specific logic. |
| End to end | Run 3.1 through the real binary with a restricted path. Check both streams, exact codes and input snapshots. Test successful output outside the input tree and a destination aliasing an input. |
| Negative tests | Reject a skipped Counter state, a false terminal deadlock, missing trace, duplicate or pending pass check, wrong count, malformed JSON and any result after an aborted search claiming success. |
| Manual | Follow the Next location for Terminal, replay the Switch transition and inspect the deadlock override in plain text. Compare the saved measurements with the raw samples. |

Benchmark lowering per instruction, value hashing and equality, emitted candidates, safety predicates and traversal separately. Measure insertions, hits, mixed loads and retained bytes per state. Reconstruct a prepared parent chain independently of rendering. Report work counts, time, allocated bytes and allocations for every critical component. Compare existing workloads with the base revision.

## Risks and mitigations

- **False pass.** Reject unsupported combinations before search. Test a supported invariant alongside an unsupported action property.
- **Memory growth.** Bound compiler expansion and check index arithmetic. Release the front end before traversal. Measure startup independently because early peaks persist in process measurements.
- **Aliasing.** Copy on first retention, poison scratch after every callback and preserve lookups across growth. Freeze witness values before teardown.
- **Ambiguous failure.** Maintain source mappings through lowering. Propagate cancellation, limits and write failures to the final result. Never convert a failed enumeration into deadlock.
- **File writes.** Keep writing opt-in. Reject existing destinations under the proposed policy. Exercise aliases and partial writes in temporary directories.
- **Benchmark bias.** Tiny models emphasize startup. Keep real process costs separate from synthetic store costs and reserve qualification for the agreed four configurations.

## Counterfactual

**Confirmed for the proposed plan.** Each milestone criterion has an observable failure. The [results](../../experiments/milestone-3/results.md) record the evidence for this milestone.

| [Product requirement](../product.md#acceptance-criteria) | Steps and failure evidence |
| --- | --- |
| TLA-001, TLA-004, TLA-008 | 3.1, 3.7 and 3.8. Changed files, runtime dependencies or a lost diagnostic fail acceptance. |
| TLA-002, TLA-011 safety subset, TLA-012 and TLA-014 | 3.3, 3.4 and 3.6. Wrong counts, missed failures, false deadlocks or invalid traces fail independent comparison. |
| TLA-003, TLA-009 and TLA-016 | 3.4 and 3.7. A false pass, wrong exit or unreported interruption, limit, unsupported feature or failed write fails the process tests. |
| TLA-017 safety subset and TLA-018 | 3.6 and 3.7. Wrong configuration selection or changing the saved translation fails Switch. |
| TLA-006 preparation and modularity | 3.2 through 3.5 and 3.8. Missing comparisons, forbidden dependencies or absent isolated measurements block completion. |

TLA-010 and remaining action checks follow in Milestone 4. TLA-013, TLA-015 and temporal behavior follow in Milestone 5. A successful Counter run cannot satisfy TLA-006.

## Approved decisions

1. Create `--output FILE` exclusively for either format. Keep existing files and aliases unchanged. Return exit 4 and report a failed write on stdout in JSON mode or stderr in text mode.
2. Include the parallel `trace.steps` array in version 1. Use `@deadlock` for the built-in check only when a user-defined check has the same name.
3. Provide `reference probe -case Counter-Bounded -candidate PATH` as a development command. Keep its report separate from release qualification.
