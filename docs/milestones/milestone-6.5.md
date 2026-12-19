# Milestone 6.5. Measure and improve TLC compatibility

Measure how often gotla can check an existing TLC model without editing it. Start with the public [Examples snapshot](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406) already used by the project. Use the results to fix the most consequential gaps before Milestone 7.

## Outcome

The [original survey](../../experiments/milestone-6.5/extended/summary.md) covered 188 module and configuration pairs. Gotla matched all 111 conclusive TLC verdicts. Independent review verified 110 of them.

The [milestone closeout](../../experiments/milestone-6.5/qualification/README.md) added 33 separate comparisons. [Subsequent retries](../../experiments/milestone-6.5/recheck-33/refresh.md) brought that total to 47 across development builds. Gotla matches 46 by default. The last match requires [`--temporal-view`](../../experiments/milestone-6.5/temporal-view.md) on MCDistributedReplicatedLog and applies only to the projection.

[Thirty pairs remain open](../../experiments/milestone-6.5/recheck-33/refresh.md#what-remains-open). Ten of them passed twice in gotla without a completed TLC verdict. The milestone measures compatibility on this collection. It does not establish full TLC compatibility.

## First implementation

The [baseline and first fix](../../experiments/milestone-6.5/results.md) cover all 188 exhaustive model pairs. The [development procedure](../development.md#survey-tlc-compatibility) records and replays evidence. The [latest independent review](../../experiments/milestone-6.5/results.md#deterministic-configurations) verifies 98 passes, ten invariant violations, one action violation and one temporal violation. The sampled graph result remains unverified. The [quantified fairness implementation](quantified-fairness.md) preserves a separate obligation for each binding. It added [two matching passes](../../experiments/milestone-6.5/fairness/results.md) to the survey.

## Approach summary

Treat a model as a root module paired with a specific configuration. The [pilot](../../experiments/milestone-6.5/results.md) found 188 exhaustive models across 160 distinct roots. Compare SANY and TLC with the released interface of gotla on independent copies of the same inputs.

Keep discovery and comparison in the development harness. The curated acceptance suite already has reviewed expectations. The new survey must also handle models whose expected results or dependencies are unknown. It will distinguish a matching headline verdict from evidence that both tools performed the requested checks. That distinction costs coverage until we can verify more traces.

## Out of scope

- Keep Milestone 6 release qualification, performance limits and existing acceptance expectations unchanged.
- Keep formatting, PlusCal translation and Linux qualification in Milestone 7. Use existing translations as written.
- Exclude simulation, generation, symbolic checking, proof verification and Java CLI flag emulation from this score. Keep their inventory visible.
- No claim of general TLC equivalence or language coverage from a single collection.

## Plan

### 1. Freeze the population

Add a development-only catalog under `testdata/compatibility/`. Pin the Examples revision and record hashes for each manifest, root, configuration, imported file and external dependency. Store third-party files in the external reference cache. Never execute upstream scripts or bundled classes.

Read each project manifest according to the [upstream schema](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/manifest-schema.json) through a dedicated importer in `internal/conformance/compatibility/`. Key each row by the upstream revision and both repository-relative paths. Preserve paths, repeated basenames and configurations shared across roots. Stop on duplicate keys or unsafe paths. Retain missing files and ambiguous imports as unresolved rows with diagnostics. Never infer a pairing from filenames.

Reconcile every manifest entry with tracked files. Record excluded modes, unmatched files, ignored paths and uninitialized submodules separately. Keep declared exhaustive entries with unresolved dependencies in the inventory.

Review catalog changes separately from checker improvements. Across revisions, join on both relative paths without the revision. Report additions, removals and changed input or dependency hashes separately. Only unchanged pairs support direct comparisons.

### 2. Collect comparable evidence

Add an opt-in integration test in `cmd/reference/compatibility_test.go`. Use the existing external cache, pinned Java and TLC binaries, and an explicit gotla executable. Keep the public CLI, the release suites and the report schema unchanged.

Use a recursive hash inventory for nested project trees. The flat snapshot in `cmd/reference/accept.go:162–178` rejects directories. Stage identical trees in isolated directories for each pair. Give each JVM a separate temporary directory.

Preserve the relative layout, existing translations, model values, overrides, constraints and deadlock policy. Resolve reviewed library files for both sides without shadowing local modules. A required Java override or unknown dependency leaves a visible reference gap. Recheck every original input and staged source after every outcome.

Reject unexpected entries in the candidate tree. For reference runs compare only the immutable inputs, following `cmd/reference/accept.go:183–191`. Keep TLC scratch files separate from inputs and preserve the original timeout or failure when collecting them.

| Stage | Reference | Candidate | Evidence |
| --- | --- | --- | --- |
| Load | SANY diagnostics | `gotla validate --json` | Acceptance, parse or semantic phase, source span and missing imports |
| Bind | Independently reviewed configuration and TLC diagnostics | Revision-matched binding inspection plus `gotla check` with explicit configuration | Requested check identities, settings and configuration errors |
| Explore | TLC with one worker | `gotla check --workers 1 --json` | Exit, coverage, outcome, distinct states, violations and raw streams |
| Verify | Independent obligations and replay | Retained trial | Match, discrepancy or specific missing evidence |

JSON names alone cannot establish how gotla bound a configuration. Adapt the inspection in `internal/conformance/frontend/check.go:116–169` in the development harness. Build it from the same clean source as the candidate. Verify that revision before using its observations. Compare constants, substitutions, constraints, behavior, deadlock policy and individual obligation components against independently reviewed expectations. Missing facts or a mismatched build prevent verified credit.

Run the configured check even if standalone validation fails. Binding and exploration share that invocation. Capture raw stdout and stderr separately. Record tool digests, environment, arguments, deadline, input hashes and exit status for every attempt. Pin the same resource policy per comparison and log upstream worker overrides. Label a harness timeout separately from an incomplete checker result.

Freeze one primary profile before starting a survey. Record the dependency mapping for every pair, tool pins, worker count, deadlines and resource limits. Schedule two primary trials per pair with those settings. Only these trials supply N, T and M in the official report. A reference disagreement or missing reference trial excludes the pair from T. When TLC agrees, a candidate disagreement stays in T and outside M.

Retain every attempt and give retries distinct profiles. Apply the same retry policy to both checkers. Publish retries as diagnostic results only. Changing the primary profile requires a new, separately identified baseline for the entire population.

### 3. Decide each case independently

Follow the [independent verification blueprint](independent-verification.md) to review bindings, replay both tools’ witnesses and assess passing runs.

Add pure comparison functions and typed case results in `internal/conformance/compatibility/`. Keep reference qualification independent of gotla. Extend the development adapters only behind contracts that retain all existing fixture results.

Validate the raw result before normalizing it, following `cmd/reference/safety_test.go:160–177`. Check the JSON version, exit status, required fields, source steps, value sequence and completed and pending lists. For terminal verdicts the lists must partition all requests. Distinguish the two deadlock names. A pass needs an explicit count even when zero. Independently confirm zero-state and empty-check cases.

The fixture decoder in `internal/conformance/adapter/native.go:15–68` collapses repeated values and cannot distinguish an absent count from zero.

- **Pass.** Require both front ends to accept the model and both checkers to exhaust the same independently established obligations. Verify all requested checks, no pending work, comparable distinct state counts and any required model output. Preserve output order and duplicates. Never compare generated transitions with distinct states. If reductions change counting semantics, flag the comparison for review.
- **Violation.** Require both front ends to accept the model and confirm the same configured obligations. Match the kind and configured property. Map source ranges to named obligations only when unambiguous. Distinguish built-in deadlocks, initial failures, invariants, action failures and temporal failures. A different first failing property goes to review. Counts at early termination need not agree.
- **Witness.** Check both traces against independently reviewed transition rules. Start with a model-specific replay for DieHard in `internal/conformance/replay/`. Verify initialization, each step and the failing condition independently of action labels. For temporal failures also verify loop closure, stuttering, fairness and the violated property. Accept different legal traces. Missing replay support leaves the row unverified.
- **Other outcomes.** Preserve unsupported features, malformed input, execution failures, resource stops and inconsistent evidence separately. A valid reference model rejected by gotla stays in the denominator. A reference failure cannot establish a gotla pass or rejection.

Keep release replay strict. The existing scalar trace decoder and model-specific rules cannot certify arbitrary Examples witnesses. A bare exit code, a shared error or the upstream expected result never earns a match.

### 4. Publish an auditable baseline

Write machine-readable rows and a Markdown summary under `experiments/milestone-6.5/`. Keep large logs and machine-specific paths in the external cache. Regenerate summaries offline from retained evidence. Check input and tool digests, uniqueness, coverage and consistency before scoring.

Use the receipt pattern in `internal/conformance/record/record.go:110–120` and `cmd/reference/qualification_test.go:228–245`. Bind the profile, reviewed requests, run ID, ordered trials and both raw streams to an independently retained receipt digest. Reject altered, omitted, reordered or cross-run evidence before regenerating the survey. A recorded timeout is evidence. A missing capture invalidates the report.

| Measure | Definition |
| --- | --- |
| Inventory N | All declared exhaustive model pairs in the frozen snapshot |
| Reference coverage T/N | Pairs with a conclusive pinned TLC result on resolved inputs, independent of gotla |
| **Verified compatibility M/T** | Reference pairs that also pass the load, obligation, verdict and applicable count, output and witness checks |
| Verified reach M/N | Verified matches across the entire inventory, including unresolved rows in the denominator |

Show the integer counts beside each rate. Report an empty denominator as unavailable. Keep reference verdicts with ambiguous property mappings in T and out of M. Partition T into verified matches, unverified agreements, candidate gaps and discrepancies. Report non-reference rows separately. Include counts by distinct root to expose families with many configurations.

A smaller T must never masquerade as improved compatibility. Freeze reference evidence, input hashes and budgets when comparing candidate builds. Show gained, lost and unchanged pairs. Report reference drift separately and re-establish the baseline after a tool or library upgrade.

### 5. Fix and protect the highest-impact gaps

Investigate contradictory verdicts, skipped obligations and illegal witnesses first. Minimize each discrepancy while preserving the original model. Then rank confirmed causes by affected reference pairs and distinct roots. Record one first blocker per pair and secondary observations separately. An error message can hide multiple causes.

Start by splitting the temporal component diagnostics in `internal/bind/bind.go`. DiningPhilosophers contains quantified strong fairness. Prove which syntax and semantics are missing before changing the binder or compiler. Never drop fairness, symmetry or another directive to increase the score.

Deliver one isolated fix at a time. Include a failing and passing control, an independent engine test and benchmark, and a permanent CLI regression for each resolved gap. Rerun the unchanged upstream pairs and report actual gains. A model that reaches another blocker has advanced a stage but has not become compatible.

**Done when** every pair has a reproducible disposition and the team has reviewed the score and ranked causes. Ship a tested fix for at least one confirmed blocker. Every prior verified match must remain verified. Resolve any observed false pass before closing the milestone. Keep the survey separate from release qualification.

## Assumptions validated

| Assumption | Result |
| --- | --- |
| Existing fixture reports can absorb the survey | **Refuted.** `cmd/reference/main.go:177–216` and `cmd/reference/report.go:104–125` enforce fixed counts and reviewed suites. Use a separate catalog and report. |
| Configuration filenames identify roots | **Refuted.** The [pilot inventory](../../experiments/milestone-6.5/results.md) found 38 different stems. The manifests give explicit pairings. |
| The corpus supports meaningful comparisons | **Confirmed with gaps.** The first pass yielded 89 reference verdicts. Separate retry profiles yielded another 34. Report reference coverage beside every score. |
| Matching names or exit codes establish correctness | **Refuted.** The pilot found an action failure reported by source range. DieHard replay rejected a mutated transition despite the unchanged property name. |

The approach would fail if the manifests could not identify stable pairs or if independent comparison required changing model files. The pilot found distinct pairs and reproduced both exhaustive passes and a legal violation on unchanged sources. External dependencies and unsupported witnesses still limit what we can certify.

## Project conventions to follow

- `docs/product.md:50–62,104–175` governs unedited inputs, outcomes, counts and witnesses in steps 1–5. Keep TLA-001 through TLA-003, TLA-008 through TLA-018 intact.
- `docs/architecture.md:34–38,108–112,487–500` keeps the oracle outside the product. Steps 2–3 use independent checks and replay. No new product commands or dependencies.
- `testdata/suites/public.json:123–137` and `testdata/tools.json:2–16` supply the source and tool pins in steps 1–2. `internal/conformance/corpus/corpus.go:44–85` assumes flat fixtures. Preserve nested paths separately.
- `cmd/reference/comparison_test.go:16–24` and `cmd/reference/frontend.go:223–247` provide the opt-in pattern and SANY invocation. Reuse `internal/conformance/adapter/prepare.go:12–33` and `internal/conformance/runner/run.go:18–106` for invocation and capture in step 2.
- `internal/conformance/adapter/config.go:12–14,40–94`, `decode.go:43–72,139–141` and `internal/conformance/replay/replay.go:28–45` limit fixture decoding. Step 3 must avoid hardcoded root names and new unchecked defaults.
- `go.mod:1–3`, `docs/development.md:5–13` and `.github/workflows/ci.yml:25–51` define Go checks, formatting and the separate reference job. Steps 1–5 use ordinary Go tests and deterministic doubles locally. Keep downloads and Java outside package checks.
- `internal/archtest/packages.json:3–18` and `internal/testcheck/workloads.json:2–19` require explicit package boundaries and workloads. Register the new critical package and benchmarks in steps 1 and 3. Limit its project imports to the record package. Let `cmd/reference` orchestrate the adapters, front end and replay. Follow [AGENTS.md](../../AGENTS.md#changelog-for-every-pull-request) for each fix.
- No service, port, database migration or background worker changes. The repository sweep found no competing open PR or existing general survey.

## Test plan

| Level | Scenarios |
| --- | --- |
| Unit | Repeated basenames, multiple configurations, missing and conflicting imports, duplicate keys, path escapes, empty denominators, absent and zero counts, empty obligations, invalid evidence and overlap between retries |
| Contract | Pass a fake process and `runner.Run` through the same caller as in `cmd/reference/main_test.go:17–36`. Test adapters separately with captured results. Exercise missing temporal completion, output order, false passes, contradictory exits and changed files. |
| Integration | Test capability gaps, cancellation, reference scratch files, swapped logs, reordered receipts, wrong tool pins, source-range mapping and offline regeneration. A failed run must preserve its case row. |
| End to end | Cover Chameneos counts, DieHard finite witnesses, SpecificationRefinement action failures, a stuttering temporal counterexample and an unsupported directive. Mutate one transition and one loop to prove rejection. |
| Regression | Run the existing acceptance and front-end suites, component benchmarks and the frozen survey before and after each fix. Retain the separate TLA-006 limits. |
| Manual | Audit a sample of matches, every mismatch and every excluded dependency against the original files. Recompute summary totals from the case table. |

## Risks and mitigations

- Missing libraries can dominate the results. Version dependency profiles and show the reference gaps.
- Large models can monopolize a machine. Bound process time, output, disk and parallelism. Keep partial results and classify interruptions.
- A shared comparison bug can create false confidence. Use hand-checked positive and negative controls and independent witness rules.
- A better percentage can hide regressions. Keep the same reference population and publish case-level changes.

## Counterfactual

**Confirmed with gaps.** Step 1 inventories existing models. Steps 2–3 compare the front end, checks, states and witnesses. Step 4 reports reproducible coverage. Step 5 ranks gaps and protects each fix. Unsupported witnesses and unresolved dependencies earn no credit.

## Open questions

No product decision blocks the survey. Set a numerical compatibility target only after reviewing the first verified baseline. The pilot is exploratory and sets no release threshold.
