# Verify TLC agreements and replay counterexamples

Verify that both checkers addressed the requested properties and that each counterexample follows the model. The [first implementation](../../experiments/milestone-6.5/results.md#independent-replay) requalified the three previous cases and verified three more violations. The [second implementation](../../experiments/milestone-6.5/results.md#deterministic-configurations) verified the other eight violations and 96 of the 97 remaining passes. The sampled graph model lacks evidence of the draws.

## Approach summary

The [previous survey](../../experiments/milestone-6.5/temporal-symmetry/summary.md) recorded 111 agreements, including three with independent verification. A matching verdict can hide a missing check or an impossible transition. Review each configuration against its pinned sources and compare both tools with those expectations. Replay their traces separately using small Go rules derived from each model.

A shared reader handles the finite values printed by both tools. This requires maintaining model rules but avoids asking the checker under test to validate its own behavior. Reuse the frozen TLC evidence and collect fresh gotla evidence for each published review set. Keep the native CLI and release suite unchanged.

## Out of scope

- Changes to model semantics, public JSON, flags, runtime dependencies or release gates.
- A second general TLA+ interpreter, automated proof of equivalence or a claim that equal counts imply equal reachable graphs.
- Adding the 31 diagnostic retries to the frozen score, resolving the other 46 inconclusive references or certifying projected loops as concrete.
- Automatic credit for sampling, unresolved dependencies, ambiguous output or an unsupported trace representation.

## Plan

### 1. Make each review explicit

Use `cmd/reference/survey_reviews_test.go` to register reviews under `testdata/compatibility/`. Keep the existing DieHard, EWD840 and MCPaxosTiny expectations. Apply one strict survey manifest to every reviewed entry. Supplement the original three with binding identities, output rules, expected partitions and applicable source ranges. Keep their release fixtures intact.

Index by the pinned catalog revision and both relative paths. Reject duplicate keys, unknown fields, missing mandatory fields, stale hashes and unknown rule IDs.

Requalify the three original cases first. Require all three to meet the same standard before expanding the score. If a case loses credit, report the regression and investigate it. Never carry credit forward automatically.

Each entry names the following evidence.

| Evidence | Independent source |
| --- | --- |
| Input identity | Hash the root, configuration and all imported source files, including external libraries. Record built-in names against pinned checker distributions. Record model values, effective constants and substitutions. |
| Requested work | Read the configuration and definitions. Record behavior, constraints, assumptions, deadlock policy, reductions and every component of each named obligation. |
| Expected result | Record the outcome, named property or count basis, gotla’s completed and pending sets, output policy and any required temporal completion evidence. |
| Replay | Record the variables, value domains, valid source ranges, rule ID and version. Bind the rule to these inputs. |

Require a reviewer to derive expectations from the source and TLC evidence before comparing gotla results. Keep exact empty lists distinct from absent expectations. Extend `TestSurveyReviews` in `cmd/reference/survey_contract_test.go` to check the exact reviewed keys instead of a hardcoded size.

### 2. Verify both invocations and the effective configuration

For each round, compare the sealed command and environment with the expected invocation for that stage. Check root, configuration, classpath, tool digests, worker count and overrides. Account for the original temporary directories.

Match SANY and TLC parsing diagnostics to the reviewed file closure and built-ins. Use the catalog hashes, local module precedence and the original staging checks. A conflicting path is a discrepancy. Missing evidence leaves the case unverified.

Keep requested work separate from observed completion as in `internal/conformance/record/record.go:70–76`.

- For a TLC pass, require the reviewed configuration, matching diagnostics, explicit exhaustion and applicable temporal completion markers. Reject skipped work. Record aggregate coverage only where these signals support it.
- For a TLC failure, require the reported failure and its independent mapping and witness. The other configured properties have no implied completion status.
- For gotla, check the actual completed and pending lists against the reviewed expectations. Never synthesize a TLC list from gotla output or the manifest.

Add a survey inspection function beside `internal/conformance/frontend/check.go`. Reuse the existing project loader and inspect `internal/model/model.go` before execution. Compare the actual module graph and settings with step 1. Check resolved targets, substitution arguments, expression locations, quantifier domains, fairness strength and subscripts. Check `ConstantsOnly`, effective deadlock policy, `VIEW`, `SYMMETRY` and `ALIAS` explicitly.

Allow a root that only imports definitions. Require reviewed source identities for its inherited obligations. Keep the existing fixture checks intact. A matching role name alone cannot establish which action a fairness clause selected.

Record the inspection result during each candidate check in `cmd/reference/compatibility_test.go`. Include the new expectations and rule versions in the review digest. Require the existing clean build check. Old candidate receipts lack these observations and cannot gain new credit.

### 3. Decode the witnesses without executing them

Keep the existing package boundaries. The test harness supplies both witnesses to the same reviewed rule through separate calls.

```text
TLC capture   → adapter reads numbered states ──┐
                                               ├→ record.Witness → replay checks one path
gotla capture → compatibility checks JSON ──────┘
                cmd/reference combines both results with the binding review
```

- Add a survey reader beside `internal/conformance/adapter/decode.go`. Handle bare assignments, conjunctions, multiline values and the end of a trace. Require consecutive state numbers. Translate a terminal stutter into a one-based loop to the preceding state. Validate explicit loop targets. Leave the scalar release reader unchanged.
- Tighten `internal/conformance/compatibility/score.go` for reviewed cases. Check version, exit status, required fields, exact completed and pending sets, ordered events and one incoming step per state. Reject duplicate JSON keys and invalid source locations. Validate the property location and action locations against the reviewed modules. Preserve scope information and reject projected evidence for concrete replay.
- Add a bounded value reader in `internal/conformance/replay/`. Parse integers, booleans, quoted strings, model values, tuples, sets, records and finite maps printed with `:>` and `@@`. Compare sets and mappings without order. Preserve tuple order and distinguish strings from model values. Reject duplicate keys, truncated values, trailing input and variables outside the reviewed schema.

Classify validation and checking separately before comparison. Replace the validation Boolean as the only evidence with a typed outcome and reason. Keep the existing CSV acceptance flags as summaries. Require `validated` on a successful validation and follow `docs/acceptance.md:77–82` for check results.

Preserve legitimate incomplete, input and execution errors with their causes or diagnostics. An execution error requires exit 4 and the failed operation. Treat inconsistent exits or malformed payloads as contradictions.

Add a separate TLC event reader to the survey adapter. Use the reviewed output sites, phase and balanced delimiters to separate model events from diagnostics, including during initialization. Decode one value for `PrintT` and two for `Print` within a single event.

Apply the same grouping to each JSON `values` entry. Preserve event order and multiplicity. The PrintValues capture includes a multiline record followed by `TRUE` in the same event. Leave ambiguous boundaries unverified.

Return distinct results for valid evidence, missing support and a contradiction. Include the tool, round, state or edge index and reason. Never execute expressions from a trace.

### 4. Deliver one case per failure kind

Add independent rules next to `internal/conformance/replay/diehard.go`. Each rule checks initialization, every transition, unchanged variables and the actual failure. Enforce all relevant constraints. Verify source attribution separately. Never select a legal move solely from an action label.

| Configuration | Required proof | Negative control |
| --- | --- | --- |
| `DieHard/MCDieHarder.cfg` | Check empty jugs, capacities 3 and 5, fills, drains and maximal pours. Only the last state reaches four units. | Remove the first move or change a capacity. |
| `SpecificationRefinement/bad.cfg` | Replay both threads. Map `inc` to abstract `start`. Each earlier abstract step must stutter or increment correctly. Only the last concrete step breaks `Refinement`. | Reject an impossible concrete increment even if it breaks refinement. Reject a legal trace ending before the lost update. |
| `SpecifyingSystems/RealTime/MCRealTimeHourClock.cfg` | Check `BigInit`, `BigNext` and legal stutters, including the closing edge. A violation needs some `now # 4` and infinitely many visits to `now = 4`. | Reject a backward jump in time or a loop without four. The configuration comments out fairness. |

Preserve the hash guards in `mapReferenceProperty` for the unnamed clock failure and abstract source range. Never infer the reference property from gotla. For future fair loops, require independent enabledness and occurrence rules. Weak fairness requires occurrence under continuous enabledness. Strong fairness requires occurrence under recurring enabledness. Without those rules, withhold credit.

Include the scoring changes in step 6 with the first case. The first delivery targets six verified rows including the three existing reviews. Investigate every disagreement before claiming a gain.

### 5. Cover the other eight violations

Share rules only where parameters and independently reviewed definitions justify reuse. Keep separate entries even when filenames or property names coincide.

| Family | Pairs | Replay and mutation |
| --- | ---: | --- |
| MissionariesAndCannibals | 1 | Check boat direction, one or two passengers, both banks and the first empty east bank. Accept different legal crossings. Reject a third passenger. |
| N-Queens | 2 | Review both FourQueens configurations. Check the work set and solutions after each placement. Check the PlusCal program counter separately. Reject a silently dropped partial solution. |
| SlidingPuzzles | 1 | Check each piece, legal displacement, bounds, occupancy and the first `KlotskiGoal` failure. Reject a jump through an occupied cell. |
| StaleViewShrink | 2 | Check announcements, snapshots, decisions and time. Apply the distinct rules and waits in V3Cascade and V6TooShort. Reject a premature decision. |
| ACP_NB_WRONG_TLC | 1 | Check coordinator and participant updates, message maps, faults and the first inconsistent decisions under `AC1`. Reject a forged vote. |
| MC_spanning | 1 | Check directed neighbors, message delivery, parent updates and the first `TypeOK` failure. Reject an update without a message. |

All 11 new reviews would bring verified coverage to 14/111. This is a target. A genuine discrepancy takes priority over the count.

### 6. Score both tools in both rounds

Replace the case switch in `cmd/reference/survey_report_test.go` with reviewed dispatch. Retain the original rules with the supplemental checks in step 1. Require both front ends, matching obligations and independently valid evidence in both rounds. Keep `compatibility.Compare` independent of model code.

Evaluate the reference review even when gotla fails to run. Collect independent findings for both sides and rounds before classifying the pair. Apply the first matching row below. Retain secondary findings in the reviewed report without changing its denominator.

| Evidence in priority order | Disposition |
| --- | --- |
| Missing, altered or mismatched receipt, profile, inventory or review digest | Abort report generation. |
| Inconclusive or inconsistent TLC verdicts | Preserve `reference-gap` and its reason. |
| Malformed evidence, illegal trace, binding contradiction, inconsistent rounds or conflicting conclusive results | Report `discrepancy` and identify the failing side. Hold suspected false passes for investigation. |
| Conclusive TLC result and gotla cannot run the requested model | Preserve `candidate-gap` with the specific blocker, including genuine execution errors. |
| Matching result with incomplete review or unsupported replay | Keep `unverified` with a reason. |
| Complete matching review in both rounds | Award `verified`. |

Inspect both rounds before choosing a review outcome. A missing first review must never hide a second-round contradiction. Preserve the fixed reference denominator when a review finds a suspect TLC witness. Record that dispute explicitly. Do not silently reclassify it as a gotla bug.

### 7. Review the 97 passes

Use the same registry and binding inspection. Start with deterministic, positive counts and explicit checks. Follow with temporal completion, symmetry and output cases. Review constant-only and empty-check configurations separately. These categories overlap.

The captured passes include 12 empty check lists, ten zero-state results and five with output. The two nonzero cases with empty lists are `abstract.cfg` and `ACP_SB_TLC.cfg`. Both disable deadlock checking. Verify their active directives before awarding credit.

- Require successful exhaustive completion, no pending checks and comparable distinct counts in both rounds. Derive the counting basis from the configured model. Document any symmetry or projection and withhold credit for incomparable reductions.
- Require independent confirmation of the requested checks. For temporal goals require TLC completion evidence. Check ordered output including duplicates. Normalize only the representation of individual values.
- Review each zero-state or empty-check case against its actual assumptions and deadlock policy. A sampled `RandomElement` result stays unverified without evidence of identical draws and coverage. Never describe sampled execution as exhaustive verification of all inputs.

Publish a disposition for every row. Record the evidence still missing for each unverified result. Independent verification here covers requested work and observable outcomes. It cannot prove the absence of every checker bug.

### 8. Publish reproducible evidence

Follow [the survey procedure](../development.md#survey-tlc-compatibility) with the [frozen reference receipt](../../experiments/milestone-6.5/temporal-symmetry/summary.md). Capture a clean candidate for each published review set. Regenerate the report offline twice and compare the files. Preserve the original reports and receipts.

Publish reviewed `summary.md` and `pairs.csv` under a new directory in `experiments/milestone-6.5/`. Compare by both paths. Report agreements, independent verifications, disputes and missing evidence separately. Keep all 188 pairs, the 111 conclusive references and the separate retry profiles visible. Update the guide and roadmap with measured results only.

## Assumptions validated

The following probes used the [published baseline](../../experiments/milestone-6.5/temporal-symmetry/pairs.csv) and its external captures. These diagnostics award no verified credit.

| Assumption | Evidence and verdict |
| --- | --- |
| The captures contain enough state data to try replay. | **Confirmed for decoding.** A scratch reader decoded 784 states across 44 traces from both tools and rounds. It excluded the clock’s stutter marker. SlidingPuzzles alone has 117 states per trace. |
| A textual or path comparison would suffice. | **Refuted.** The two river crossings differed after normalizing set order. Both satisfied the reviewed boat and bank rules. |
| Model rules can catch corrupt evidence. | **Confirmed in four pilots.** Jug, crossing, refinement and clock rules accepted 16 originals. They rejected 16 mutations after deleting state two or redirecting the clock loop to state one. Other families still need their own controls. |
| The existing candidate can supply expanded reviews. | **Refuted.** Only six of 374 executions recorded verified bindings. Two of 376 scheduled checks were dependency placeholders. `cmd/reference/survey_report_test.go:178–186` requires the current review digest for the candidate alone. The original offline report reproduced byte for byte. |

The first river crossing illustrates why the paths can differ. TLC transported `c1` and `m1`. Gotla transported `c1` and `c2`. Both choices kept the banks safe. The clock recorded `(hr, now, t)` as `(2,1,0) → (2,4,3) → (3,4,0)` before stuttering. Redirecting that loop to the initial state would move time backward.

**Falsifier.** If the preserved traces lacked full state data or the reference required a new run per review, this design would fail. The probes found neither obstacle. If a future rule cannot distinguish a legal trace from its corrupt control, stop credit for that case.

## Project conventions to follow

- `AGENTS.md:48–64` and `go.mod:3` govern steps 1–8. Use the pinned Go toolchain, formatting, vet, package checks and native acceptance procedure.
- `AGENTS.md:66–72` and `docs/development.md:295–329` govern steps 1, 2 and 8. Keep evidence external and use the pinned reference on Apple Silicon.
- `docs/architecture.md:114–116` and `internal/archtest/packages.json:3–38` govern steps 2–6. Use `cmd/reference` as the bridge. The adapter, compatibility and replay packages may independently import only `record` among project packages.
- `internal/testcheck/workloads.json:2–53` and `docs/architecture.md:505` govern steps 1–7. Register critical tests and benchmarks, including the existing `TestSurveyReviews`.
- `AGENTS.md:97–106` governs submission. Use `skip-changelog` for this internal work when it has no user-visible effect. Explain the exemption in the PR.
- No database, service, port, migration, network protocol or new dependency enters this plan. The harness uses local files and existing command adapters.

Before implementation, the codebase sweep found one survey dispatch path in `cmd/reference/survey_report_test.go:68–145`. The registry and `TestSurveyReviews` originally assumed three entries. `internal/conformance/adapter/decode.go:139–179` handles scalar fixtures. `internal/conformance/replay/replay.go:28–43` serves the release checks. Preserve those callers and their tests. The recent clock mapping already handles the ambiguous reference diagnostic.

## Test plan

| Layer | Scenarios and exit criteria |
| --- | --- |
| Unit | Exercise malformed JSON, duplicate variables, reordered sets, nested maps, invalid escapes, loop bounds and truncated multiline output. Test every rule with valid and deliberately corrupted traces. |
| Integration | Use the existing survey contract tests with synthetic captures. Change a bound target, invocation, import, pending list, source location or receipt. Combine an illegal TLC witness with two candidate timeouts. Reverse round order. Require a discrepancy either way. |
| End to end | Reuse both frozen reference rounds. Schedule both candidate stages twice per pair. Preserve the Hanoi dependency placeholders without launching either command. Check actual exit codes, source steps, checks and verdicts. Verify all four traces per reviewed failure. Retain the three existing verified cases. |
| Manual | Review the changed rows against the pinned modules and configurations. Inspect any unexpected gain or loss. Regenerate offline from recorded receipts. |
| Error paths | Contrast a valid exit 4 with a missing cause. Reject malformed validation output. Change a deadlock override and a fairness subscript. |
| Pass controls | Reorder, duplicate, split or remove output events. Remove a count or change it to zero. Present sampling as exhaustive. Reject unwarranted credit. |
| Fairness controls | Use the alternating loop in `internal/conformance/replay/replay_test.go:56–73`. Separate weak from strong fairness. Reject an unfair loop even when its closing edge is legal. |
| Benchmarks | Measure decoding, replay and scoring independently. Include the long puzzle path and nested ACP maps. Record time and allocations using synthetic fixtures in CI. |

## Risks and mitigations

- **Shared mistakes.** Derive rules from pinned source. Keep production parsing, evaluation and search outside replay. Require both valid alternatives and invalid mutations.
- **Malformed or large inputs.** Enforce limits before reading whole files, including offline verification. Stream survey hashes and cap metadata and stream reads before decoding. Cover `cmd/reference/receipt.go:24–30`, `cmd/reference/report.go:56–67` and `internal/conformance/corpus/corpus.go:26–33` on the survey path. Preserve the existing digest format. Use the capture limit from `internal/conformance/runner/run.go:18` for each stream. Bound nesting, elements and states. Test boundary sizes and reject excess without accepting a prefix.
- **Review drift.** Bind rule versions and inputs to review digests. Reject stale evidence. Require a new candidate after any review change.
- **False confidence.** Separate missing support from contradictions. Keep the reference population fixed. A verified pass establishes agreement on the reviewed obligations and observations only.

## Counterfactual

**Confirmed.** The steps below cover each criterion. If two checkers reported the same property with an illegal transition, steps 3–6 would reject the apparent agreement.

| Criterion | Steps and evidence |
| --- | --- |
| Unchanged inputs and correct binding, TLA-001, TLA-002 and TLA-012 | 1–2 and 6 compare hashes, effective policy and configured requests. |
| No credit for incomplete runs or invalid evidence, TLA-003, TLA-008, TLA-009 and TLA-016 | 3 and 6 check status, structure and both rounds. |
| Legal violations, TLA-011 and TLA-014 | 3–6 replay both witnesses, including the final edge. |
| Progress and fair loops, TLA-013 and TLA-015 | 4 and 6 check the closing edge, active assumptions and actual violation. |
| Output and distinct counts, TLA-010 | 6–7 check completion, count basis and ordered events. |
| Auditable coverage under [Milestone 6.5](milestone-6.5.md#3-decide-each-case-independently) | 6–8 retain all rows and reproduce the score offline. |

## Open questions

No product or architecture change needs a separate decision. The frozen survey has one unverified agreement. A future experiment could record graph samples from both tools or exhaust the full input domain. A change to the inputs or reference profile needs a separate report.
