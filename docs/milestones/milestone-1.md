# Milestone 1. Establish reference results and benchmarks

Build a development tool that can explain every expected verdict and reproduce the cost of checking each model. The milestone ends when a second run confirms the verdicts and the report exposes every missing or incomparable measurement.

Follow the [development guide](../development.md) to run the suite.

## Approach

A reviewed manifest describes each model, its dependencies and the checks to run. A Go command runs TLC, Manyan and everystate in separate working directories. TLC supplies reference verdicts. Small, independent replay tests check the evidence behind each violation. A separate comparison checks wall time and peak memory against Manyan. Keeping the tools outside the product lets us change adapters without changing the checker or formatter.

CI checks package boundaries, tests and benchmarks on every pull request. A separate job exercises public models with pinned tools. Only a controlled Mac measures the full suite. This costs an extra local run and keeps private inputs off hosted runners.

## Out of scope

- The `gotla` executable, parser, semantic analyzer, checker and formatter belong to later [milestones](../plan.md).
- Read existing PlusCal translations unchanged. Defer translation and general TLA+ trace replay.
- Defer release certification until the native checker can complete every required comparison.

## Plan

### 1.1 Set up the module and CI

Create `go.mod` for `github.com/korya/gotla`. Start with the standard library and Go 1.27. Pin Go 1.27.5 in CI. Add the first harness tests with the module so CI runs real work. Document local commands and tool setup in `docs/development.md`.

Use two jobs in `.github/workflows/ci.yml` on [macOS runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners). Use `macos-15-intel` for package checks and `macos-15` for the Apple Silicon binaries. Pin actions by commit, grant read access to contents and bound job duration.

| Job | Trigger | Work |
| --- | --- | --- |
| Package checks | Pull request and push to `master` | Check `gofmt`, run `go vet ./...` and execute the tests from 1.2 without reference tools |
| Public comparisons | Push to `master` and manual runs on `master` | From 1.4, verify downloads, run public cases twice and save the comparison report |

**Exit when** a fresh checkout passes local and hosted package checks without Java, Docker or downloaded models.

### 1.2 Enforce package boundaries and runnable benchmarks

Keep the import rules in `internal/archtest`. Classify every local package by role, including development commands and test helpers. Reject unclassified packages. Product packages cannot depend on development tools. Run both queries from the module root containing `go.mod`. Set the working directory explicitly when testing a disposable module.

1. Read direct imports from [Go package metadata](https://pkg.go.dev/cmd/go#hdr-List_packages_or_modules) using `go list -deps -json ./...`.
2. Build a separate test graph with `go list -deps -test -json ./...`. Preserve exact `ImportPath` nodes and import edges. Use `ForTest` only to identify the test context. Classify rebuilt packages, external tests and synthetic test mains separately.
3. Walk both graphs from each local package. Report the shortest forbidden chain and the graph that contains it. Test direct violations such as `search → store` and indirect violations in a disposable module under `internal/archtest/testdata`.

Use `cmd/checkci` to run the following commands and inspect their [JSON events](https://pkg.go.dev/cmd/test2json). Keep the registry and event checks in `internal/testcheck`.

```sh
go test -count=1 -json ./...
go test -count=1 -json -run '^$' -bench . -benchmem -benchtime=1x ./...
```

Mark critical packages in the dependency rules. Require a separate registry entry with test names, benchmark names and workloads for each one. Compare both lists with the base revision and require review for removals.

Require a passing event for each test. Each benchmark must report positive iterations, ns/op, B/op and allocs/op. Zero allocations are valid. Fail on skipped required checks, missing entries, empty matches or failed commands. Allow packages outside the registry to have no test files.

Register graph traversal, event validation, manifest validation, adapter decoding, replay and comparison as each lands. Construct inputs before timing, reset mutable data and verify work counts. Run shared contract tests against each implementation and a test double. Give the runner a fake process for failure tests. Keep end-to-end timings separate.

**Exit when** CI catches `format → helper → cli`, a forbidden test import and a missing benchmark. Removing each fault restores a passing run.

### 1.3 Build a reviewed corpus

Keep small models in `testdata/models` and expectations in `testdata/expected`. Give each case a stable ID. Record its root, configuration, complete import graph, file digests, overrides, enabled checks, fairness assumptions and deadlock policy. Reject duplicate IDs and missing files. The same configuration can serve different roots.

| Cases | Inputs | Evidence to retain |
| --- | --- | --- |
| 21 [architecture examples](../../experiments/architecture/probes.md#tlc-examples) | Inner, Outer, Clip, Counter, Bad, Mixed, Quiet and Progress | Grouping, constraints, assignment errors, property names, model output, state counts and all six fairness cases |
| 2 deadlock settings | Terminal with deadlock detection enabled and disabled | Deadlock in the second state and a pass |
| 3 checks on a saved translation | Switch with its original algorithm and generated region | Boolean invariant passes, flag changes, termination fails by stuttering |
| 2 invalid inputs | Malformed expression and a missing next-state operator | Input error, file and available location |
| 6 additional model cases | Values, Choices, two UseLimit configurations, Counter with combined checks and Seeds | Structured values, set choices, nested instances, overrides, multiple checks and an initial violation |
| 2 public workloads | MCPaxos with `MCPaxosTiny.cfg` and EWD840 with `EWD840.cfg` | Complete verdicts, enabled checks and distinct states |
| 2 private workloads | External manifest with two fixed project configurations | Same evidence, retained locally |

The public correctness suite has 36 cases. The full suite adds the two private cases. Time only the four workloads in the last two rows. The [acceptance suite](../acceptance.md) adds seven CLI scenarios for native candidates.

Pin public sources in `testdata/suites/public.json` at the [TLA-006 revisions](../product.md#tla-006-performance). Fetch the TLAPS modules plus Functions and Folds for Paxos. Check every digest before staging. Reject aliases for the same workload under different IDs.

Keep the private manifest, files, digests, expectations and reports outside the checkout. Use anonymous slots in the public suite definition. Never upload private logs.

Derive expected facts for small fixtures by hand. Cross-check them with pinned TLC and review the example traces. For migration workloads, review TLC observations before recording expected facts. Require an explicit review of any change to those files. No comparison command can rewrite them.

**Exit when** every case resolves to pinned inputs and a reviewed expectation. A missing private configuration leaves the full suite incomplete.

### 1.4 Run tools and compare evidence

Wire the development command in `cmd/reference`. Keep the following packages under `internal/conformance`. The arrows show data flow.

```mermaid
flowchart TD
    Cases["Manifest and pinned files"] --> Run["Stage a fresh copy and run one tool"]
    Tools["Verified tool builds"] --> Run
    Run --> Raw["Logs, exit status, elapsed time and peak memory"]
    Raw --> Decode["Tool adapter"]
    Decode --> Replay["Check verdict and require replay for violations"]
    Expected["Reviewed facts and model rules"] --> Replay
    Replay --> Report["Report agreements, differences and gaps"]
    Raw --> Report
```

| Package | Boundary |
| --- | --- |
| `corpus` | Validate manifests and stage exact copies. Hash originals before and after each run. |
| `record` | Define versioned case, invocation, observation, witness and measurement records. Keep them independent of product types. |
| `adapter` | Implement `Prepare(Case, Tool) (Invocation, error)` and `Decode(Case, Capture) (Observation, error)` per tool. No process or file access. |
| `runner` | Execute an invocation with a context and capture stdout, stderr, exit, duration and resident memory. |
| `replay` | Validate states, transitions, loop targets, fairness and failed properties using hand-written rules for small fixtures. |
| `compare` | Match observations with expectations and calculate eligibility and limits from saved records. |

Keep dependencies one-way. Within the suite, allow corpus, adapters, runner, replay and comparison to import only `record`. Give `record` no local imports. Allow `cmd/checkci` to import `internal/testcheck` and keep `internal/archtest` independent. `cmd/reference` owns orchestration and injects functions into the consuming operations.

Pin binary and archive digests in `testdata/tools.json`. Include the JRE, JVM options and TLC JAR. Invoke tools directly with one worker, an explicit configuration and the root module. Use a fresh directory, bounded logs and a deadline. Terminate and reap cancelled processes. Keep tool failures separate from model verdicts.

Decode output using the pinned tool's completion markers, diagnostics and trace syntax. Keep printed model values separate from checker messages. Associate unnamed diagnostics with a check only when the evidence identifies it uniquely. Preserve ambiguous results as gaps. Record reference rejections such as a constant false invariant separately from witnessed violations.

A violation needs a witness and a replay rule for that model. Missing evidence, an unsupported replay or a failed replay makes the result ineligible. Record a gap and fail required verification. Add a fixture-specific rule if a larger workload exposes a violation.

Replay from a legal initial state and verify every step, including the closing edge. For safety, check the offending state, transition or lack of enabled actions. For liveness, check the named property on the repeating behavior. Accept alternative legal witnesses. Check weak and strong fairness from enabledness and occurrence throughout the loop. Represent terminal stuttering as a self-loop.

```sh
go run ./cmd/reference verify -suite public
go run ./cmd/reference verify -suite full -private "$MANIFEST"
go run ./cmd/reference measure -suite full -private "$MANIFEST"
```

Run verification twice in fresh directories. Compare semantic facts across runs. A consistent expected violation passes verification.

Fail verification on a mismatch with reviewed facts, invalid witness, missing TLC result or unexplained difference. List reviewed secondary differences and timeouts by tool. Keep both original observations.

**Exit when** the second run reproduces the expected verdicts and checks. Corrupting a trace or truncating a success log must fail its verification.

### 1.5 Establish baselines and enforce comparison rules

Store raw captures, versioned JSON and a Markdown summary in a fresh directory per run. Record machine, OS, architecture, build hashes, arguments, environment settings, worker count, input identity, checks and trial order. Keep reports and scratch files outside source directories.

Resolve each slot against a frozen list of four distinct workload identities. Match digests of the root, configuration, dependencies and effective options. Reject substitutions, missing slots and duplicates even when all tools saw the same wrong suite.

Run five rounds on the same idle Mac. Rotate tool order and run one process at a time. Stage files before timing.

Pass open files directly to the child for both output streams. This keeps [output copying](https://pkg.go.dev/os/exec#Cmd.Wait) outside the measured interval. Measure monotonic wall time from launch through wait. Read peak resident bytes from the direct child's [process usage](https://pkg.go.dev/os#ProcessState.SysUsage) on macOS. Include JVM startup and result output. Exclude staging, decoding and replay.

Require five valid samples per tool and configuration before comparing medians. Verify matching inputs, checks, host, worker count and completed verdicts. Track requested, completed and pending checks separately. Require per-check completion from gotla. For pinned reference builds, record aggregate completion separately and verify the requested checks against the configuration snapshot. A manifest alone cannot supply that evidence.

Reject mixed builds within a series, missing metrics, duplicate trials and partial checks. Record the reason for each exclusion.

| Report | Decision |
| --- | --- |
| Milestone 1 | Retain all reference trials. Show missing or incomparable results per metric. Mark gotla as pending. |
| Public CI | Report correctness only. Public results cannot qualify a release. |
| Future release | Require four configurations and eight passing comparisons. Fail on missing Go or Manyan data. Report TLC and everystate gaps separately. |

Apply the [TLA-006 wall-time and memory limits](../product.md#tla-006-performance) to each pair of medians before rounding. A faster model cannot compensate for excess memory.

Run package benchmarks separately on the same host for the base and candidate revisions. Use repeated samples with identical inputs and Go versions. Retain workload size, ns/op, B/op and allocs/op. Investigate regressions before merging.

**Exit when** a reviewer can regenerate the report from saved records without rerunning any checker. Verify the future release rule with synthetic observations until gotla exists.

## Assumptions validated

The design fails if a skipped check can pass or an incomparable trial can qualify a release. The [probe notes](../../experiments/milestone-1/probes.md) give the fixtures, observations and procedures behind these results.

| Assumption | Result and consequence |
| --- | --- |
| The original 30-case public corpus runs twice | Confirmed on macOS arm64 with TLC 2.19, Manyan 0.23.0 and everystate 0.4.6. Across 180 launches the exit codes and leading diagnostic summaries repeated per tool. |
| Exit codes identify failed checks | Refuted. Both NoWrap and temporal failures returned 13. For Inner, TLC and Manyan returned 151 while everystate returned 12. Preserve the distinction in 1.4. |
| Results expose the required facts | Confirmed for sampled cases. All tools printed the set {0, 1, 2} for Report and counted three states. EWD840 reached 302 distinct states and Paxos reached 3,921. |
| Go metadata exposes indirect imports | Confirmed. A temporary module changed from clean to `format -> helper -> cli`. Moving the helper import into an external test left the production graph clean. The test graph retained the path. |
| Go success proves benchmark coverage | Refuted. An unmatched filter passed. A real run emitted a row with iterations, ns/op, B/op and allocs/op. Require that row in 1.2. |
| Peak memory uses bytes on this Mac | Confirmed. For a 32 MiB allocation, Go measured 38,944,768 bytes. A separate macOS `time -l` run measured 38,715,392 bytes. |
| The limits reject incomplete data | A prototype accepted 110% and rejected seven cases including an empty suite, missing trials, one excessive metric and an unknown verdict. |
| Hosted CI can run this design | Partially checked. The draft workflow passed `actionlint`. Verify hosted execution in 1.1 and tool downloads in 1.4. |

TLC and Manyan both showed a two-state loop under weak fairness with alternating service. Everystate showed four, repeating the same two turns twice. Both loops keep ticking and disable service on alternating turns. Both satisfy weak fairness while violating eventual service. A replay probe accepted both lengths and rejected a loop confined to the last state.

The two public rounds test feasibility. The controlled five-round baseline and full private run remain milestone deliverables.

## Project conventions to follow

- **`docs/architecture.md:19-21`** Use one Go module with internal packages. Steps 1.1 and 1.4 keep development commands separate from product wiring.
- **`docs/architecture.md:76-78`** Step 1.2 checks production and test imports separately.
- **`docs/plan.md:11-14`** Steps 1.2 and 1.5 require replacement tests, independent benchmarks and regression review.
- **`docs/architecture.md:93-95`** Steps 1.3 and 1.4 separate fixtures, reviewed results and observations.
- **`docs/architecture.md:394-420`** Step 1.2 uses package-local Go tests and benchmarks. Step 1.5 reserves comparisons for controlled runs.
- **`experiments/architecture/probes.md:317-323`** Steps 1.3 and 1.4 reuse the TLC examples and explicit configuration selection.

At `2657c98` the repository contains only documentation and Git attributes. No existing code, callers, lockfile, workflow or task runner needs migration. Go versions, developer commands, formatting and lint checks are proposals. The harness needs no service, database, listening port or background queue.

## Test plan

- **Unit.** Reject duplicate cases, changed hashes, malformed events, skipped tests, truncated logs and ambiguous diagnostics. Test each decoder against saved output. Reject a missing witness, a duplicated workload under another name and a run that omits a requested property.
- **Contract.** Run adapters against common pass, violation and error cases. Replace the runner with a fake that times out or fails to launch.
- **Integration.** Exercise both dependency graphs, isolated working directories, cancellation, rejected writes and source preservation. Confirm a missing executable leaves a visible gap.
- **End to end.** Replay the counter's return from 2 to 0, the alternating service loop and the saved translation's infinite stutter. Reject a wrong loop target and an unfair cycle.
- **Manual.** Repeat the full suite on one Mac. Recompute medians from raw records and inspect the public report for private data.

## Risks and mitigations

- A tool upgrade can change diagnostics. Pin each build and review captured examples before updating expectations.
- A direct child can delegate work. Mark measurements incomparable if a wrapper or subprocess performs the check.
- A shared runner can distort timings. Reserve release measurements for the controlled Mac and retain individual trials.
- A replay rule can repeat a modeling mistake. Validate each rule with a legal witness and a deliberately corrupted one.

## Counterfactual

**Confirmed for the plan.** Every [milestone criterion](../plan.md#1-establish-reference-results-and-benchmarks) has a test or a deliverable. Product acceptance still requires the native CLI.

| Requirement | Evidence the implementation must produce |
| --- | --- |
| Package isolation and independent benchmarks | 1.1 and 1.2 reject a forbidden path, a skipped test and an empty benchmark. |
| TLA-001 through TLA-004, TLA-008, TLA-009 and TLA-016 | 1.1 through 1.4 prepare unchanged inputs, reference facts, failure cases and isolated CI for later CLI checks. |
| TLA-006 | 1.3 and 1.5 cover all four configurations, both limits and missing comparisons. |
| TLA-010 through TLA-013 | 1.3 and 1.4 reproduce model output, state counts, failures, deadlock settings and fairness verdicts twice. |
| TLA-014, TLA-015 and TLA-017 | 1.4 replays safety and liveness witnesses, including the unchanged PlusCal translation. |

## Open questions

No product or architecture decision remains open. The approved scope covers the Go tooling, CI split and local handling of the full suite.
