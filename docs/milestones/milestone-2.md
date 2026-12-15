# Milestone 2. Load existing TLA+ projects

Build a native Go front end that loads unchanged modules and configurations into a model ready for compilation. Keep the original source available to the future formatter. Successful loading establishes no safety or liveness verdict.

## Approach summary

Parse each file once per project and keep its bytes, tokens and layout together. The loader discovers imports through injected readers, then the resolver binds names in the assembled graph. Two instances can share a declaration while giving it different meanings through separate substitutions. The configuration parser reads settings independently, and the binder selects operators and records every obligation. This lets the formatter work on one file and lets the checker reuse a resolved project across configurations.

Keeping syntax increases peak memory, so measure the first integrated load before expanding language coverage. Use pinned SANY and TLC during development and keep them outside the executable.

## Out of scope

- Milestones 3 through 5 own evaluation, search, verdicts, counterexamples and fairness checking. Milestone 6 owns release qualification.
- Milestone 7 owns rendering, translation and source replacement. Preserve proof structure and existing translations now. Proof verification and custom Java operators stay outside this milestone.
- Target the pinned projects and focused regressions on macOS. Record unsupported features explicitly. Make no claim of complete TLA+ compatibility.

## Plan

### 2.1 Freeze the front-end expectations

Add reviewed public facts under `testdata/frontend/` keyed by existing case ID. Reuse the [public inputs](../../testdata/suites/public.json) unchanged. Keep additional positive and negative fixtures in their own directory. Leave the Milestone 1 verdict count and its expectations intact.

Keep private facts in a separate external file beside the private manifest. Use the same fact schema, keyed by the two anonymous case IDs and tied to the pinned input identities. Require an explicit path for the full comparison. Reject missing, changed or extra entries. Leave the strict Milestone 1 manifest schema unchanged.

| Independent evidence | Facts to compare |
| --- | --- |
| Pinned SANY | Imported modules, rejection phase, reported locations, grouping, declaration targets, arity, levels and substitution examples |
| Source review | Exact bytes, comments, proof steps, protected regions and import spans when SANY gives no position |
| Configuration review and pinned TLC | Selected file, settings, overrides, requested checks, constraints, fairness roles and errors |
| Native run | The same facts from actual inputs. Never generate expected results from gotla. |

Add a development comparison under `internal/conformance/` and wire it through `cmd/reference`. Reuse staging, digests, deadlines, isolated processes and separate logs. Keep SANY decoding independent of Go syntax types. Run one root per process. Parse diagnostics on both streams before trusting success. Require positive evidence of the expected root and reject malformed or missing results.

Use offline XML only for the selected semantic facts in the [probe notes](../../experiments/milestone-2/probes.md). Follow references within each document. Compare qualified names, scopes, spans and ordered child structure across runs. Numeric IDs are local to each run. Require review for any new exception or changed expectation.

**Exit when** the reference comparison reproduces the selected SANY facts twice. Review the remaining expectations independently. Inject a zero-exit semantic error, missing result and changed substitution. Each must fail comparison against a valid expectation.

### 2.2 Prove a vertical slice on Counter

Start with `Counter.tla` and `Bounded.cfg`. Carry one model through the real stages below before expanding the grammar. Add packages and their dependency rules, tests and benchmarks together. Keep unfinished forms explicit and reject any partially constructed model.

```mermaid
flowchart LR
    Files["File adapter"] --> Load["app/load"]
    Load --> Parse["parser.Parse"]
    Parse --> Tree["syntax.Tree + source.File"]
    Tree --> Resolve["resolve.Project"]
    Tree -. prepared input .-> Future["Future formatter"]
    Resolve --> Project["resolved.Project"]
    Cfg["config.Parse"] --> Settings["settings.Config"]
    Settings --> Bind["bind.Model"]
    Project --> Bind
    Bind --> Model["model.Model"]
```

The arrows show calls or data flow. The product wires its implementations in `cmd/gotla`. Consumers define typed functions for individual operations. Keep file access, flags, writers and process exits outside the engines.

| Proposed boundary | Input and result | Ownership rule |
| --- | --- | --- |
| `internal/source` and `internal/syntax` | File ID, path and immutable bytes. Tree with token, node and comment ranges. | One owner per snapshot. Ranges are half-open byte offsets. |
| `internal/parser` | `Parse(file)` returns a tree and diagnostics. | The scanner and parser share token definitions. Neither follows imports. |
| `internal/app/load` | Root, context, injected reader and parser yield parsed modules. | Own the per-load file cache and discovery queue. |
| `internal/resolve` | `Project(modules)` yields `internal/resolved.Project` and diagnostics. | Pure in-memory resolution. Keep declaration and instance identities separate. |
| `internal/config` | `Parse(file)` yields `internal/settings.Config` and diagnostics. | Preserve ordered directives and spans without looking up names. |
| `internal/bind` | `Model(project, settings)` yields `internal/model.Model` and diagnostics. | Keep configuration-specific bindings separate from the resolved graph. |

Use shared diagnostics carrying phase, category, message, primary range and optional related ranges. Keep paths for read failures that have no range. Pass cancellation through the application and check it during long traversals. Any fatal diagnostic blocks downstream use of that result.

**Exit when** a test reads the staged counter from disk and observes Init, Next, Bounded and enabled deadlock checking. Run with a fake reader too. Capture a first memory baseline for this path.

### 2.3 Preserve syntax for checking and formatting

Store ordered tokens and nodes in contiguous arrays. Retain the original spellings, delimiters, comments, anchors, preamble, trailing text and final gap. Index line starts once. Derive diagnostic and layout columns separately from byte offsets. Exercise CRLF, tab stops, accented text, supplementary characters and invalid input.

Implement expression parsing with [precedence ranges and associativity](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tla2sany/parser/Operator.java#L70-L91). Track the column of each open conjunction or disjunction list. Reject conflicting operators and test explicit parentheses. Maintain a grammar inventory against the corpus.

| Increment | Required cases |
| --- | --- |
| Module structure and lists | Inner, Outer, Syntax, nested comments, LET, labels, nested modules and named instances |
| Values and expressions | Values, Choices, records, sequences, sets, functions, quantifiers, CHOOSE, EXCEPT and `@` |
| Actions and temporal syntax | Prime, UNCHANGED, stuttering, temporal operators, WF and SF in Mixed, Progress and Switch |
| Proofs and libraries | UseLimit, [Scopes](../../experiments/milestone-2/probes.md), EWD840, Paxos and imports. Include theorem steps, references, operator parameters and LAMBDA. |

Parse generated TLA+ normally. Track the original PlusCal comment, translation boundaries, generated bytes and checksums as protected ranges. Preserve ambiguous markers and report uncertainty to authoring callers. Never repair source during loading.

**Exit when** tokens and gaps reconstruct every source byte in order, including malformed input. Assert token kinds, exact spans, tree shape and anchors separately. Returning the original buffer alone cannot satisfy this test. Run the suite with no configuration or resolver.

### 2.4 Discover modules and resolve names

Use a filesystem adapter under `internal/` for project files and a native catalog for standard declarations. Start beside the root with the staged project dependencies. Include the required standard operators, signatures and level rules. Test the five built-in modules currently skipped by the reference manifest. Load TLAPS, Functions, Folds and other supplied dependencies from their actual files.

Discover `EXTENDS` and `INSTANCE` from syntax, including nested declarations. Resolve in-scope modules before external references. Track file identity and declared module identity separately. Detect name mismatches, ambiguous sources and missing files.

Retain edge spans for cycle diagnostics. Parse a shared dependency once. The resolver validates the graph from memory and reports the cycle path.

Compare project file closures and direct standard imports separately. Record transitive standard dependencies in the SANY evidence. Counter imports Naturals and TLC directly. SANY also processes Sequences and FiniteSets. A native catalog can provide those declarations without staging extra source files.

Resolve declarations, local scopes, bound variables, operator parameters, qualified names, proof references and substitutions. Validate visibility, arity and expression levels from constant through temporal. Preserve the distinction between legal reuse in separate scopes and conflicting declarations. Key instantiated references by declaration and substitution environment. Compose nested substitutions without duplicating whole trees.

Test implicit substitution alongside explicit `WITH`. EWD840 instantiates SyncTerminationDetection without a substitution list. Inspect all three substitutions on `TD!Spec`. Verify that the abstract variable `terminationDetected` resolves to the concrete state expression of the same name. Mutate the expression to an illegal level and require a located error.

**Exit when** the discovered closures agree with the pinned inputs, and two instances of Envelope retain distinct bounds. Test missing substitutions, cycles, invalid levels, illegal shadowing and conflicting module names. Verify the inferred target of every selected operator.

### 2.5 Bind the exact requested model

Select an explicit configuration first. Otherwise use the root's sibling with the same stem. A missing explicit file must fail even when the sibling exists. Keep path selection in the application and parse only the selected settings. Bare module validation skips this step.

Handle grouped and repeated directives, comments, model values, sets, assignments and [module-specific overrides](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/ModelConfig.java#L285-L321). Preserve every source range. Diagnose missing or conflicting assignments, undefined names, wrong arities and incompatible behavior selections. Distinguish malformed input from legal unsupported features. Never drop an unknown setting silently.

| Fixture | Inspect the bound model without evaluating it |
| --- | --- |
| UseLimit and Override | Bind Bound to 2 or to Ceiling. Repeat the first binding after the second and verify isolation. |
| MCPaxosTiny | Keep the general Ballot override and the Voting override distinct. Preserve model values and operator references. |
| Clip and Terminal | Preserve constraints and effective deadlock policy, including the CLI override. |
| Mixed and Progress | Keep initial, state, action and temporal obligations separate. Carry the configured property name and both source locations. |
| EWD840 | Retain ASSUME clauses for later evaluation. Separate the model's fairness assumptions from fairness obligations inside TDSpec. |
| Counter-Wrong | Report Missing at line 2, column 6 of Wrong.cfg. Changing the location must move the diagnostic. |

Support `INIT` with `NEXT` and the corpus forms of `SPECIFICATION`. Preserve permitted stuttering and the subscript expression. Keep each configured check linked to its obligations. Unsupported decomposition produces an explicit incomplete result. No property counts as completed during binding.

**Exit when** every supported configuration binds with all reviewed settings and obligations. Resolve once and bind multiple configurations in different orders. A negative case must fail in its expected phase.

### 2.6 Exercise the real CLI and close the milestone

Wire `internal/cli` and `internal/report` to separate validation and checking operations under `internal/app/`. Both use the same loader and resolver. Render source locations from the owning snapshot. Keep the product independent of the comparison driver.

| Invocation | Observable behavior during Milestone 2 |
| --- | --- |
| `gotla validate Spec.tla` | Resolve the module graph without a configuration. Report diagnostics or successful validation. |
| `gotla check Spec.tla` | Select and bind the adjacent configuration. A valid model still returns incomplete while exploration is unavailable. |
| `gotla check Spec.tla --config Large.cfg` | Bind only the selected file. Report an input error for invalid syntax or settings. |

Use the [provisional result contract](../acceptance.md#provisional-cli-contract) for checker diagnostics. Support its JSON and single-worker forms. Exercise the real executable through `accept -case Syntax-Bounded` and `accept -case Counter-Wrong`. For valid cases, inspect selected bindings in integration tests and require incomplete at the CLI. Keep the full verdict suite pending.

Test the exact pending names in real JSON output before exploration exists. A successful bind must report an incomplete outcome with a cause and no completed checks. Inspect the pending names directly in process tests. The Milestone 1 decoder only checks the cause for this outcome.

| Executable test | Expected evidence |
| --- | --- |
| Switch with Pass.cfg staged as Switch.cfg | TypeOK and deadlock remain pending. |
| Same project with `--config Never.cfg` selecting the original Switch.cfg | NeverSet and deadlock remain pending. |
| Valid sibling and invalid explicit file, then the reverse | Only the selected file determines the result. Verify the error location in the first run. |
| Terminal.cfg with and without `--no-deadlock` | Only BooleanState remains pending with the flag. Without it, deadlock also remains pending. Allow.cfg tests the file setting independently. |

Put the development bridge in `internal/conformance/frontend`. It calls the product's load, resolve and bind functions on staged files. Only this bridge converts product results into the independent fact types from 2.1. Store a separate comparison report. Keep the existing checker adapter restricted to `record`.

In `internal/archtest/packages.json`, allow the bridge to reach only the required front-end packages and fact types. Add the bridge and its transitive dependencies to `cmd/reference`. Test that importing the bridge from a product package fails. Keep the reference decoder independent of product types.

Add the native comparison to the reference job in `.github/workflows/ci.yml`. Retain reviewed offline checks in the package job. Measure the actual load path on every benchmark as soon as it works. Use the same Mac, one worker and five launches per input. Record wall time, peak RSS, build, input identity and load outcome separately from release measurements.

**Exit when** the three correctness suites pass twice with unchanged files. For cost, collect one series of five fresh launches per workload. Compare median wall time and median peak RSS independently with the corresponding Manyan budgets for planning only. Report any missing evidence as a gap. Keep external project data local.

| Scope | Required evidence |
| --- | --- |
| Offline | All 34 local cases, focused regressions and isolated benchmarks pass without Java, Docker or network access. |
| Public | All 36 cases match their front-end expectations. Both invalid inputs produce located errors. The remaining 34 bind, including Bad and Inner. |
| Full local | All 38 cases match, including the two external configurations. A missing external run leaves this criterion open. |
| Cost | Record all four load profiles. Investigate any load that already exceeds the corresponding whole-check budget before expanding the implementation. |

## Assumptions validated

**Hypothesis.** One lossless tree per source can serve both authoring and checking. Separate resolution and binding tables can represent the differences between instances and configurations.

**Falsifier.** If changing only a binding requires a different parse, the proposed sharing boundary fails. Pair needed different substitutions for the same declaration. UseLimit and Override share source but select different constants. The [experiments](../../experiments/milestone-2/probes.md) support separate environments. A native implementation must still demonstrate reuse and isolation in steps 2.4 and 2.5.

| Initial risk | Evidence and verdict | Consequence |
| --- | --- | --- |
| Risky. SANY status or XML can establish complete agreement. | **Refuted.** Semantic errors returned zero. XML distinguished list nesting but omitted comments and proof detail. | Use diagnostics, normalized semantic facts and independent source tests in 2.1 and 2.3. |
| Risky. Declaration identity determines every reference. | **Refuted.** Pair's two substitutions made the same call produce different results. TLC validated the distinguishing invariant. | Use instance environments in 2.4. |
| Plausible. The pinned graphs are available without changing project files. | **Confirmed for the samples.** SANY processed the staged closures and rejected only the malformed public root. | Compare syntax-driven discovery with independent staging in 2.4. |
| Risky. Compact records leave enough memory for checking. | **Partial.** The scratch EWD840 process reached 4,669,440 bytes before real parsing. The initial whole-process allowance was about 5.08 MB. | Measure in 2.2 and 2.6. Revisit representation and lifetimes if actual profiles exceed the budget. |

## Project conventions to follow

- **`go.mod:1-3` and `docs/development.md:3-13`.** Keep the Go module and existing formatting, vet and package checks throughout. Use `go run ./cmd/checkci` from the root.
- **`docs/architecture.md:43-62` and `internal/archtest/imports_test.go:73-108`.** Register every new package in `internal/archtest/packages.json`. Allow only required transitive imports. Check test imports separately in 2.2 through 2.6.
- **`docs/development.md:15-25` and `internal/testcheck/check.go:21-73`.** Mark critical stages and register exact test and benchmark names in `internal/testcheck/workloads.json` with each implementation. Use Go tests and injected doubles.
- **`docs/architecture.md:134-167,310-319`.** Steps 2.2 through 2.6 share source representations and keep the formatter independent. Keep command names and operation boundaries consistent.
- **`testdata/tools.json:1-16` and `.github/workflows/ci.yml:13-57`.** Steps 2.1 and 2.6 use existing pins and the Apple Silicon reference job. Keep Intel package checks offline.
- **`cmd/reference/main.go:161-219` and `cmd/reference/accept.go:131-207`.** Reuse staged inputs and unchanged-file checks for comparison only. Keep all private evidence outside the checkout.
- **`docs/architecture.md:18-22`.** This change adds local packages and a CLI. It needs no service, database migration, port, public endpoint or background job.

**Sweep at `3b3c821`.** The merged tree contains the development driver and package checks. No product parser, binder, SANY comparison or competing open PR surfaced. Keep `corpus.Manifest.Resolve` on the manifest side and `adapter.ConfiguredChecks` as an independent check. Neither implements the product grammar.

The existing `adapter.Native` assumes a root syntax error and one fixed configuration position. Add independent comparisons for moved and imported diagnostics. Preserve the existing measurement and acceptance formats.

## Test plan

| Layer | Required coverage |
| --- | --- |
| Unit and contracts | Scan, parse, discover, resolve, parse configurations and bind independently. Use prepared inputs, replay the same contract against replacements, and test callers with injected doubles. |
| Source integrity | Reconstruct bytes from ordered ranges. Compare grouping and comment anchors. Test malformed delimiters, nested comments, protected regions, CRLF, Unicode, empty files and deep nesting. |
| Integration | Load a diamond graph, nested instances and both public workloads. Test shared dependencies, missing imports, cycles, aliases, name conflicts, operator substitution and level errors. |
| Configuration selection | Stage Pass.cfg as Switch.cfg and the original Switch.cfg as Never.cfg. Assert TypeOK by default and NeverSet when selected explicitly. Test missing files and a broken unselected sibling. |
| End to end | Build the real executable. Run from another directory with spaces in paths. Check both located errors, incomplete runs, read failures and cancellation. Compare input snapshots for every outcome. |
| Manual | Follow TDSpec to its instantiated declaration and inspect its fairness role. Open a moved error in an imported file and compare the highlighted token with the source. |

Use a blocked fake reader for deterministic cancellation tests. In a test subprocess, have that reader signal readiness after signal handling starts. Send SIGINT only after readiness. Require a clean incomplete result and unchanged files. Treat a harness deadline as a failure. Reserve the existing timed interrupt scenario for unbounded exploration.

Measure scanning by bytes and parsing from prepared tokens. Measure discovery with fake reads and resolution on prebuilt trees. Measure configuration parsing separately from binding a prepared project. Benchmark `internal/report` with prepared results and spans, separate from parsing and execution.

Register each critical workload. Record time, allocations, allocated bytes and work counts with the Go version, hardware, revision and input size. Establish baselines for new packages. Compare repeated samples on the base revision for existing workloads and investigate regressions. Keep complete process measurements separate.

## Risks and mitigations

- **False agreement.** Shared parser mistakes can survive round trips. Use independent reference facts and negative mutations. Review changes to expectations separately.
- **Unbounded work.** Deep nesting, import cycles and repeated instances can exhaust resources. Test cancellation and depth handling. Share immutable structures and reject index overflow before truncation.
- **File access.** Resolve only declared dependencies through the reader. Avoid ambient network lookups and accidental writes. Record which file each import selected.
- **Wrong phase.** A valid unsupported feature must remain distinguishable from invalid input. Preserve all pending checks and resist converting successful loading into a verdict.
- **Memory pressure.** Keep syntax and resolution data per project. Avoid process-wide caches. Plan for compilation to release them while retaining locations and names.

## Counterfactual

**Confirmed for the plan.** Each success criterion has a step and an observable failure. Product acceptance still depends on running the implementation.

| Requirement | Steps and failure signal |
| --- | --- |
| TLA-001, TLA-004 | 2.2 through 2.6. A changed file, missing dependency or required Java runtime fails native loading. |
| TLA-008, TLA-018 | 2.4 through 2.6. A wrong span or selected configuration fails now. Full Switch verdicts follow in the checker milestones. |
| TLA-002, TLA-003, TLA-009 through TLA-017 | 2.5 and 2.6 preserve obligations, error categories and model output expressions. Dropped checks or a premature pass fail now. Runtime evidence follows in milestones 3 through 6. |
| TLA-006 and modularity | 2.2 through 2.6. Missing isolated measurements, forbidden imports or missing workload profiles leave the milestone open. |
| TLA-005 and TLA-019 prerequisites | 2.3. Any changed byte, lost comment or changed grouping fails before formatter work starts. |

## Approved CLI decision

Milestone 2 exposes both `gotla validate` and `gotla check` as described in [step 2.6](#26-exercise-the-real-cli-and-close-the-milestone). This lets the acceptance suite exercise configuration selection and errors through the real executable. Until exploration is available, a successful bind leaves every requested check pending and returns `incomplete`.
