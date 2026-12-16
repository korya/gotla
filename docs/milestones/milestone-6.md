# Milestone 6. Qualify and release gotla for macOS

The [v0.1.0 prerelease](../../experiments/milestone-6/results.md) is available on GitHub. Its publication was approved separately while performance and clean-Mac checks were pending. A regular release still requires qualification.

See the [release procedure](../release.md) and [automation blueprint](release-automation.md) for the publication steps.

## Approach summary

Apply the [revised release criteria](../product.md#tla-006-performance) separately to each workload. Prioritize reproducible verification, packaging and the full four-tool comparison. Use the optimization steps only if fresh measurements show a gap. A compact representation can reduce memory while costing time on every instruction.

Keep only changes that preserve behavior and survive a whole-process comparison. Qualify one packaged executable against pinned inputs and publish those same bytes. Keep reference tools and private evidence outside the checker.

## Out of scope

- No native code generation, extra workers, probabilistic state equality or reductions that can discard fair behaviors.
- No changes to the supported TLA+ fragment, input files, output protocol or CLI flags.
- Full Linux and Windows qualification, formatting, PlusCal translation and other authoring workflows remain separate. The prerelease includes experimental Linux and Windows builds.
- No automatic release on merge. Publication and any further change to TLA-006 need separate approval.

## Plan

### 1. Freeze the comparison and establish the baseline

Start from `cfea2d5` and the [diagnostic results](../../experiments/milestone-6/probes.md). The [recalculated limits](../../experiments/milestone-6/probes.md#interim-memory-limit) use unrounded Milestone 5 medians for planning only. A new set of matching Manyan runs determines the actual limits.

| Workload | gotla peak MiB | Interim maximum MiB | gotla / Manyan | Headroom MiB |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 6.234 | 10.977 | 1.42× | 4.742 |
| MCPaxosTiny | 10.688 | 18.047 | 1.48× | 7.359 |
| Private 1 | 13.234 | 15.742 | 2.10× | 2.508 |
| Private 2 | 13.391 | 15.352 | 2.18× | 1.961 |

Freeze the four cases independently of the recorded run. Use the reviewed public suite and the local manifest. Include module and configuration bytes, imports, root, requested checks, fairness, constants, deadlock policy and expected facts. A reviewer retains the approved snapshot and its digest outside the measured directory. Keep private material outside the checkout. Record tool versions, executable digests, Go version, hardware and OS before collecting evidence.

Proceed directly to step 4 after freezing the baseline. If the candidate misses a limit, return to steps 2 and 3 and use the following diagnostic procedure.

In `cmd/reference`, reuse the [comparison harness](../../cmd/reference/comparison_test.go) for development. Allow a separate test to select both public workloads and optionally both private ones. Alternate the base, experiment and Manyan across five rounds with one worker. Record every sample, including cold launches. Report load and outliers. Never select individual rounds to improve the median.

Add external probes under `experiments/milestone-6/` using the overlay pattern in `docs/development.md:112–139`. Stop separate processes after binding, lowering, planning, worker creation and search. Count instruction bytes, locations, argument storage, clone bytes, retained values and graph edges. Compare the unchanged binary separately. Exit this step with repeatable measurements and isolated fixtures for each dominant cost.

Run the complete local acceptance suite after each change. Repeat conformance for each optimization in steps 2 and 3, including combinations. Compare independently lowered programs with sharing off and on, each with both evaluators. Use hand-checked outcomes and TLC to catch shared mistakes. Check diagnostics, effects and expansion-limit failures alongside passing workloads.

### 2. Investigate compiler and planning costs if needed

For a memory regression that starts before search, measure compiler and planning costs separately. First test smaller allocations without changing evaluation semantics. Keep ordinary CLI invocation and runtime settings for qualification.

Measure instruction storage and location storage separately in `internal/compile/lower.go` and `internal/program/program.go`. Test instruction growth separately from variadic argument growth in `internal/compile/expr.go:25–29`. The earlier reservation probe sized instructions and locations only.

Intern file names and encode repeated locations with checked indices. Expose a location lookup to `internal/eval`, `internal/safety` and `internal/search` before replacing the representation. Retain exact file, line and column information. Reject overflow or use a wider representation.

In `internal/optimize/plan.go:13–49`, compare the current first-write clone with sparse replacements on immutable blocks. Keep original instruction IDs stable and retain an independent control evaluator. Check the cost of indirection in the hot path.

Stop adding optimizations once the whole-process comparison meets both limits on all four workloads. Continue with step 4. If a gap remains, use the measured cost by phase to choose between further compiler work and step 3.

Measure repeated operator bodies at `internal/compile/bindings.go:146–205`. Measure only opportunities beyond the existing `Fixed` cache for closed module constants in `internal/compile/expr.go:69–101`. Start with closed, pure, nonrecursive expressions in the same evaluation mode and substitution environment. Count reusable instructions before adding a cache.

Preserve binding identities, source attribution, lazy arguments and expansion limits. Exclude effects, recursive frames, projected actions and any case with uncertain dependencies. Fall back to the current lowering path.

Protect the optimizer’s assumption that each call body occupies a contiguous range. The proof in `internal/optimize/plan.go:116–177` scans only `Code[Start:Site]`. Further reuse in `internal/optimize/dependencies.go:57–68` trusts that proof. Disable this optimization for affected calls and enclosing callers unless all external dependencies remain proven. Test a shared body whose dependency lies outside that interval.

If closed expressions save too little, prototype shared bodies with explicit argument frames in isolation. Compare the cost of passing arguments with the current inlining strategy. Keep distinct execution sites for mutable caches. Stop for a design review before adopting a new call convention.

**Feasibility gate.** Recheck each prefix and the full CLI after each change and after combining the winners. If a prefix still exceeds the limit, show the remaining cost and the largest plausible saving. Stop if no measured path can close the gap. Decide whether to change the design or the requirement before continuing toward release.

### 3. Reduce execution memory where profiles justify it

Test relevant alternatives independently and then combine the winners. Leave public workloads alone unless new measurements show a regression. Use identical checks, trace replay and the same timing rules as step 1.

| Area | Experiment | Reject if |
| --- | --- | --- |
| `internal/eval/sets.go:140–148` | Build a union once in scratch storage through `internal/value/pool.go:86–101,142–159`. | Either input changes, canonical ordering differs or a temporary escapes. |
| `internal/eval/objects.go:11–16,74–98` | Vary cache slots and promotion bounds independently. Measure hits, retained bytes and execution time. | A collision produces a false hit, rollback leaks a value or time exceeds budget. |
| `internal/value/pool.go:225–287` | Measure promotion and allocation growth. Compare smaller blocks for immutable data with the current per-value copies. | Equality, ownership or rollback changes. |
| `internal/temporal/graph.go` | If material, test compact backing blocks with stable adjacency slices. Benchmark repeated reads on a high-degree vertex. | A mark or edge disappears, including a duplicate or stutter. Reject rebuilding a slice on each read. |
| `internal/store/store.go` | Consider packed rows only if retained state bytes explain a remaining gap. | Hash collisions hide states, insertions invalidate a row during its expansion or trace replay changes. |

Run component benchmarks and whole-model checks after combining changes. Record time, peak RSS and regressions against both controls. Reject any optimization that pushes elapsed time beyond its limit. Keep safety runs free of the temporal graph.

Preserve constant-time access to immutable adjacency slices. The monitor calls `Out` repeatedly while advancing through a vertex in `internal/temporal/monitor.go:158–167`. The store has a different lifetime contract in `internal/search/search.go:19–24`. When a lookup can reuse storage, copy the first row before requesting the second.

### 4. Make the release verdict reproducible

Separate a valid report from a qualifying candidate in `cmd/reference/report.go`. Preserve reference-only reports as pending. Keep existing failure signals for incomplete runs. Add an explicit decision to the development evidence, with tests for older records. No new product command or flag is needed.

Preserve `record.Case.Identity` for deduplication and front-end facts. Continue validating checks against the configuration during staging and decoding. The release snapshot adds independent review of the complete request.

- In `cmd/reference/main.go` and `accept.go`, record the snapshot digest, revision and exact executable identity. Pin gotla, Manyan, everystate, the Java runtime and the TLC jar. Verify both Java artifacts for TLC and SANY. Recheck builds before launches. Bind acceptance, verification and measurement to the same approved inputs.
- In `internal/conformance/record/record.go`, version the new evidence separately from legacy records. Give each run a unique ID. Write a separate, ordered receipt during collection with that ID, cases, rounds, executable identities, arguments, host, exit statuses, timings, peak bytes and capture digests. Retain the sealed receipt digest independently of the report.
- In `cmd/reference/report.go`, keep ordinary offline regeneration available. Add a separate qualification check through an opt-in development test using the external path convention in `cmd/reference/comparison_test.go`. Supply the reviewed snapshot and receipt with their independently retained digests. Recompute hashes offline and compare every trial in order, including captures and both Java pins. Reject changed, missing or cross-run evidence. Historical reports without this evidence remain readable but cannot qualify.
- In `internal/conformance/compare`, reuse the existing integer threshold arithmetic and return all eight metric decisions. Keep `Release` as the compatibility wrapper. Compare the common reviewed facts, including counts and output. A tool-specific exception cannot qualify two different computations.
- Require four distinct workloads, four pinned tools and five scheduled rounds per pair. Check invocation, coverage, identity, replay, completion and positive measurements. Missing or invalid gotla or Manyan data blocks qualification. Report TLC and everystate timing gaps separately. A missing TLC correctness verdict still blocks release.
- Keep the decision logic independent of files and processes. Let `cmd/reference` handle evidence and reporting. Use a separate public summary containing only approved labels, numeric measurements and limits, versions, public build identity and platform. Keep all private and full-suite reports, raw errors and receipts local. The existing public-only job may retain its public reports.

A secondary timing gap keeps the report command’s nonzero exit. If every scheduled attempt has a receipt, a TLC or everystate timing failure alone leaves the gotla versus Manyan decision unchanged. Require a recorded explanation for that gap. A missing scheduled attempt leaves the release run incomplete. No report exit code by itself authorizes publication.

The measurement decision covers TLA-006 only. A release also requires the acceptance, native execution and artifact checks below.

### 5. Qualify the exact macOS artifact

Release one Apple Silicon executable and keep the Intel CI package tests. Use a ZIP for the GitHub release. The [Apple notarization workflow](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow) accepts this format. Prepare installation instructions, supported inputs, limitations and exit codes before freezing the release revision.

Build once from a clean revision with the pinned Go version. For v0, package the executable as built. Preserve the toolchain’s ad hoc signature. Record SHA-256 checksums for the packaged binary and ZIP. Verify the extracted executable against the recorded digest. Keep signing credentials outside the repository and pull request jobs.

Explain that v0 lacks a Developer ID signature and Apple notarization. Test a normal download and launch on a clean Apple Silicon Mac. Repeat qualification if the binary or ZIP changes.

Add an isolated artifact job alongside `.github/workflows/ci.yml`. Transfer the same archive to local and CI test environments. Use a clean macOS host or isolated guest where Java and Docker cannot run. Demonstrate their absence with negative controls. An empty search path alone is insufficient. If hosted runners cannot provide isolation, require a dedicated clean runner or leave this gate open.

Run the [local acceptance suite](../acceptance.md#run-a-candidate) against the extracted binary in both environments. Compare all 82 trial outcomes, including the names of failing properties. Use the existing reference job separately for public comparisons. A queued, skipped or cancelled job gives no evidence.

Run full verification against the pinned tools on the reference Mac. Run all 90 acceptance trials against the same candidate digest. Require pinned TLC agreement on all model cases. Run the [front-end suite](../development.md#test-the-native-front-end) and both EWD840 controls. Run the focused safety, temporal and EWD840 assertions against the extracted candidate. Let the tests in `cmd/reference/safety_test.go`, `cmd/reference/ewd_test.go` and `cmd/gotla/temporal_test.go` accept that path during qualification.

Keep the default source-build tests for developers. Check raw event order, duplicate events, aligned source steps, pending names and text traces before normalization. Ordinary acceptance alone loses evidence when the adapter sorts and deduplicates output.

Verify project hashes before and after every invocation. Keep private cases local.

### 6. Measure, decide and publish

Run the existing full `measure -candidate` workflow only after correctness passes. Rotate all four tools over five rounds per model, with one worker on the same idle Mac. Record 80 scheduled invocations, the raw observations and any gaps. Measure the direct child from launch through exit. Use independent medians and unrounded limits.

| Test on every model | Pass condition |
| --- | --- |
| Wall time | gotla ≤ Manyan + min(25% of Manyan, 2 seconds) |
| Peak resident memory | gotla median ≤ 2.5 × Manyan median (interim) |

A single miss blocks the release under the current spec. Return to the measured bottleneck or present the trade-off for an explicit decision. Never compensate with another model or repeat only a losing trial.

Reserve the release tag for the qualified revision. Put the approved summary and tested revision in `experiments/milestone-6/results.md` in a separate documentation commit. Update `README.md`, `docs/development.md`, `docs/acceptance.md`, `docs/architecture.md` and `docs/plan.md` with the actual scope and results. Include installation, verification, supported inputs, known limits and exit codes.

After explicit release approval, publish the qualified archive and checksums on GitHub Releases with a tag for the tested revision. Download the published asset, verify both digests and repeat a pass, a safety failure and a looping violation. Withdraw a mismatched artifact and investigate before replacing it.

## Assumptions validated

| Claim | Verdict and evidence |
| --- | --- |
| The measured models require state storage changes. | **Refuted for the recorded runs.** All four completed checks fit the [interim budget](../../experiments/milestone-6/probes.md#interim-memory-limit). |
| Better sizing and compact locations suffice. | **Partial.** The [exact-capacity control](../../experiments/milestone-6/probes.md#can-allocation-size-alone-solve-compilation) fit both private budgets after lowering. Planning and exploration still need measurement. |
| Reusing scratch space reduces allocations enough to release. | **Partial.** [MCPaxosTiny](../../experiments/milestone-6/probes.md#mcpaxostiny-alternatives) improved with direct union construction. The stock build already fits the new public budget. No private improvement follows from this result. |
| The existing runner can judge the release alone. | **Refuted.** `cmd/reference/report.go:157–181` allows a pending baseline. `internal/conformance/compare/compare.go:26–35,80–86` admits reviewed differences. `record.Case.Identity` omits the check list. |
| One native file can survive packaging. | **Confirmed locally.** The [archive probe](../../experiments/milestone-6/probes.md#release-checks) preserved all bytes and passed 82 trials. Signing and a clean CI run remain unverified. |

The recorded results establish feasibility for the measured build. A miss on the packaged candidate blocks release and triggers a fresh investigation. Recheck every workload after any change.

## Project conventions to follow

- `go.mod:1–3`, `docs/development.md:3–36` and `.github/workflows/ci.yml:12–33`. Steps 1–6 use Go 1.27.5, `gofmt -l .`, `go vet ./...` and `go run ./cmd/checkci`. Use standard Go tests and prepared benchmark inputs.
- `docs/plan.md:22–29` and `docs/architecture.md:451–483`. Steps 2–4 register critical tests and benchmarks in `internal/testcheck/workloads.json`. Update `internal/archtest/packages.json` for dependency changes. Exercise doubles through the same contracts.
- `docs/architecture.md:193–208,254–266,295–301`. Steps 2–3 preserve immutable plans, worker ownership, effects, exact equality and graph lifetime.
- `docs/development.md:159–172,199–223` and `docs/acceptance.md:17–43`. Steps 1 and 4–6 use existing fetch, verify, accept and measure commands. The pinned tool cache and private reports stay external.
- `cmd/reference/main.go:119–120`, `internal/conformance/corpus/tools.go:69–92` and `docs/plan.md:105–109`. Steps 5–6 reuse the Apple Silicon reference host and checksum conventions. Packaging and publication are proposals.
- `docs/architecture.md:449`. The CLI has no server, migrations, ports or background service. CI jobs run outside the product.

The initial sweep at `cfea2d5` found no competing open PR or existing release workflow. Commit `300e450` set the timing rule. The updated comparison accepts equality at 2.5 times Manyan’s median peak RSS and rejects a one-byte excess.

Callers of the metric helpers include `cmd/reference/report.go`, `counter.go`, `comparison_test.go` and the comparison package tests. Keep development probes independent of release decisions. Update all location readers in evaluation, safety and search together. Keep the comparison package dependent only on `record` among internal packages.

## Test plan

| Level | Scenarios and evidence |
| --- | --- |
| Unit | Compile repeated and distinct environments, shadowing, recursion, primes, effects and location overflow. Preserve exact diagnostics on reused sites. Force cache collisions, scratch rollback and cancellation. |
| Contracts | Cross both lowering modes with both evaluators and independent expectations. Interleave workers. Substitute a store that reuses its row buffer and a graph with repeated edges. Run the race detector. |
| Benchmarks | Measure each changed stage with fixed sparse and dense fixtures. Report five samples of ns/op, B/op and allocs/op, useful work and input size. Compare old, individual and combined builds. |
| Reporting | Test equality and one-unit misses at both limits, the eight-second crossover, overflow, absent or swapped candidates, changed checks and mismatched digests. Reject duplicates, stale rounds, wrong counts, timeouts and truncated captures. Exercise secondary gaps and missing TLC correctness separately. |
| Privacy | Inject private names, paths, digests and errors into successful and failed reports. Reject any leak in the public summary, logs or uploaded files. |
| End to end | Keep the [existing scenario matrix](../acceptance.md#what-each-scenario-proves). Add repeated calls under different substitutions, lazy effects, projected fairness and a source error after a cache hit. Check text, JSON, output files, interruption, limits and unchanged projects. |
| Replay | Check every violating edge and loop independently. Retain 4,380 tiny-graph comparisons and both EWD840 negative controls. Check the saved PlusCal translation without regenerating it. |
| Manual | Extract into a path with spaces. Check permissions, a damaged ZIP, both digests, the ad hoc signature, an initial failure, a transition to a known state and a repeating trace. Compare source locations with the input. |

## Risks and mitigations

- Sharing an expression across bindings can silently change a verdict. Reject uncertain reuse and compare against the original interpreter.
- Lower memory can cost time. Private 1 had about 146 ms of headroom in the earlier comparison. Recheck both metrics together.
- Dense graphs can still exhaust memory. Keep existing limits and report detected exhaustion as incomplete. Never issue a pass after cancellation.
- Build substitution or private output could invalidate a release. Bind all evidence to immutable digests and publish only the approved summary.
- Runner capacity can delay evidence. Preserve the pending state until the exact revision and archive complete the required checks.

## Counterfactual

**Confirmed with gaps.** Every first-release criterion has an implementation and test step. Remaining work includes repeating the comparison on a quiet host and obtaining clean-runner evidence.

| Requirement | Steps and decisive evidence |
| --- | --- |
| TLA-001, 002 | 1–5. Unchanged projects and every requested check agree with TLC. |
| TLA-003, 008, 009, 016 | 2–5. Interruptions, limits, unsupported input, malformed projects and failed writes preserve all five outcomes. |
| TLA-004 | 5–6. The same artifact passes local and CI scenarios without Java or Docker. |
| TLA-006 | 1–4 and 6. All eight decisions pass against independent pins. |
| TLA-010, 011, 012, 014 | 2–5. Counts, ordered events, state and action failures, deadlocks and finite traces survive optimization. |
| TLA-013, 015, 017 | 2–5. All six service outcomes, valid loops, both controls and all three Switch checks pass. |
| TLA-018 | 5. Adjacent configurations and explicit overrides select the expected verdicts. |

## Approved decisions

- The interim peak RSS limit is 2.5 times Manyan’s median per workload. Equality passes. Timing limits remain unchanged.
- Release on Apple Silicon first and retain Intel package checks in CI.
- Publish via GitHub Releases with SHA-256 checksums. Defer Developer ID signing and Apple notarization for v0.

A clean Apple Silicon CI runner still needs verification. A regular release requires separate approval for the qualified artifact.
