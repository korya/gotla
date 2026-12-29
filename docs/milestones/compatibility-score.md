# Compare TLC agreement on every checker PR

Every checker PR must identify individual improvements, regressions and newly missed violations. The comparison command produces the PR table and README result from the same measurements. The PR author owns both updates under the agent instructions.

## Approach summary

The development script runs the candidate binary against frozen TLC expectations. Run that same scorer against the base binary and compare outcomes by case name. Keep the percentage on stdout for routine use.

Give reviewers the changed cases, especially newly missed violations, in the PR description. Update the development result and PR link in the README before merge. This doubles local scoring work but catches regressions that leave all totals unchanged. Keep the public survey, independent replay and release checks separate.

## Out of scope

- Changes to checker semantics, flags, shipped dependencies, release thresholds or GitHub permissions.
- Fixes for issues [#91](https://github.com/korya/gotla/issues/91), [#92](https://github.com/korya/gotla/issues/92), [#93](https://github.com/korya/gotla/issues/93) and [#94](https://github.com/korya/gotla/issues/94). Each fix needs its own regression tests.
- Automatic pushes, PR edits and new mandatory CI checks. The author owns the report.
- A single percentage for all TLC workflows. [TLA-007](../product.md#tla-007-command-line-workflow-coverage) requires separate workflow evidence.

## Plan

The [working procedure](../compatibility.md#compare-a-checker-pr) covers the implemented command and the two versioned suites.

1. **Preserve the reference.** Keep the local `scripts/compatibility.py`, `scripts/test_compatibility.py` and `testdata/compatibility/score-v1/` together. The target branch at `5e5c65c` lacks them.
   - Pin TLC 2.19 and its jar digest from `testdata/tools.json:2–7` alongside the score-v1 digest. A new reference requires a new corpus version.
   - Replay score-v1 against its own pinned jar even when the repository default changes. Update the guide's cache lookup to use the suite pin.
   - Record both digests, the scorer revision, worker count and limits alongside the binary digest in JSON. Use the scoring script's SHA-256 as its revision.
   - Preserve existing output modes and strict exit behavior. Continue to exclude only cases without a conclusive reference verdict.
   - Retain [acceptance checks](../acceptance.md#what-each-scenario-proves) for TLA-001 through TLA-004 and TLA-016. They cover input preservation and diagnostic causes. Keep CI parity checks separate.

2. **Measure both revisions.** Add an optional `--base-candidate PATH` to `scripts/compatibility.py`.
   - Build the target branch separately using the [worktree procedure](../compatibility.md#compare-a-checker-pr). Load the corpus once and call `measure` for each binary with the same cases and limits. Keep the candidate build default and `--candidate` override.
   - Fail setup with exit 2 if either build is unavailable or the reference changes. Keep timeouts and candidate errors in the scored denominator for conclusive TLC inputs.

3. **Validate each result before scoring.** Tighten `classify` and `run_case` in `scripts/compatibility.py`.
   - Determine eligibility solely from TLC. Keep `unscored` as the comparison status when TLC gave no verdict. Record any evidence error separately in JSON, even on excluded cases.
   - Use `internal/conformance/compatibility/score.go:119–133,180–240` as the contract for ordinary results. Validate JSON types, streams and exit status.
   - Read every named `INVARIANT`, `PROPERTY` and `POSTCONDITION` from the frozen configurations. Include the built-in deadlock check. Limit this reader to the fixture syntax.
   - For passes and violations, require the pending and completed lists to cover each requested check exactly once.
   - For diagnostics, follow lines 138–161 of the same decoder. Allow empty lists when checking never started.
   - Require named failures, string values, valid step locations and loop bounds. Keep the stricter Python requirement for action violations. They must show both ends of the failing transition.
   - Reject malformed observations before assigning a match, missed violation or extra violation. Keep every invalid result on a conclusive TLC case in the denominator. Report a malformed pass claim prominently.
   - Update the positive fixture in `scripts/test_compatibility.py:35–48` with the remaining pending checks and step locations. Test the omissions separately as invalid evidence.
   - Use shared fixtures to test both implementations. Keep the Python scorer independent of Go for existing binaries.

4. **Compare by case.** Add a pure comparison function beside `classify`.
   - Require the same scorer revision, corpus and TLC digests, suite and TLC versions, worker counts, limits, expectations and unique case names. Record both binary digests separately. They can differ. Reject missing or duplicate cases.
   - Compare status, observed outcome and exit code, even when two different failures both earn zero credit. Preserve diagnostic kinds and causes in JSON. Exclude diagnostic-only changes from the PR table and state this limit.
   - Apply the [reporting rules](../compatibility.md#report-the-result-in-the-same-pr) in order. List each changed case once with its name and both observations.
   - Put new misses first, including a change from incomplete to pass against a TLC violation. A lost match that becomes a miss belongs here.
   - Distinguish recovered matches, other lost matches and changes between two mismatches. Label improvements and regressions individually. A former false pass that now stops early still earns no credit.
   - Report unscored changes separately. Check state counts, named failures and trace structure under TLA-010 through TLA-016.

5. **Produce the PR evidence.** With `--base-candidate`, print the [PR table](../compatibility.md#report-the-result-in-the-same-pr), changed names and candidate README text in Markdown.
   - With `--json` return both reports and the changes. Reject `--details` in comparison mode with a usage error. Keep `--strict` tied to candidate agreement.
   - Separate setup failures from measured mismatches. Replace the guide's inline Python comparison with the tested command once it exists.

6. **Refresh the same PR.** Follow `AGENTS.md` and `docs/compatibility.md` for every change that can affect checking.
   - Include both measured checker revisions and the report in the PR description. Use the [agent instructions](../../AGENTS.md#compare-checker-results) and author review. Leave CI workflows unchanged.
   - Update the development result under `README.md` → `Compatibility results`. Link the draft PR once GitHub assigns its number, even when the counts stay flat.
   - Repeat after a rebase or checker change. Preserve the release survey and independent verification figures.
   - The guide, README baseline and links in `docs/development.md`, `docs/plan.md` and `docs/README.md` accompany this proposal.

7. **Expand coverage in a separate version.** Start the next corpus with a feature matrix covering overrides, sequences, rendering, typed values and arithmetic.
   - Include positive, negative and boundary cases for each supported operation. Include direct and indirect use in guards and properties.
   - Derive expectations from pinned TLC and review every new mismatch.
   - Keep score-v1 runnable. Compare both versions on one binary before promoting a successor.
   - Keep larger public models in `cmd/reference`. Preserve independent replay for TLA-014 and TLA-015. Reduce new differential failures to deterministic fixtures before adding them.


## Assumptions validated

The [comparison experiment](../../experiments/milestone-6.5/compatibility-score.md) records the builds, conditions and observations behind this design.

| Assumption | Initial assessment | Evidence and result |
| --- | --- | --- |
| The target branch can predate the scorer. | Risky | Confirmed. A detached build of `origin/master` at `5e5c65c` ran all cases through the checkout's scorer. |
| Two local runs fit the PR workflow. | Plausible | Confirmed locally. The base invocation took 3.474 s. The checkout took 2.671 s and 2.515 s on repeat. Base compilation was separate. These are observations, not a timing guarantee. |
| Stable names expose changes hidden by totals. | Risky | Confirmed. The three runs had identical classifications. Swapping two observations in memory kept every total identical. Matching by name exposed both changes below. |
| A matching trace shape proves a valid trace. | Risky | Refuted. Changing the last `x` in `action-excluded` to `9999` still returned `match`. Keep semantic replay separate. |

The comparison would fail if repeated checks changed classifications or the swap escaped detection. Neither happened. The swap used copied observations, leaving the reference inputs unchanged.

| Synthetic change | Before | After |
| --- | --- | --- |
| `action-excluded` | Match | Missed violation |
| `action-literal-first-direct` | Missed violation | Match |
| Matched / scored | 292/353 | 292/353 |
| Missed violations | 30 | 30 |

The score also rose alongside missed violations in a comparison with an older release. I ran both binaries with the same score-v1 script.

| Observed result | v0.2.0 | Checkout at 5e5c65c |
| --- | ---: | ---: |
| Matched / scored | 262/353 | 292/353 |
| Agreement | 74.22% | 82.72% |
| Missed violations | 26 | 30 |
| Extra violations | 7 | 11 |
| No gotla verdict | 58 | 20 |

Grouping the historical changes by the first applicable rule accounted for every changed case exactly once.

| Group | Cases |
| --- | ---: |
| Newly missed violations | 4 |
| Recovered matches | 30 |
| Other lost matches | 0 |
| Other changes between mismatches | 5 |
| Unscored changes | 4 |
| Total | 43 |

The older binary reported `unsupported:ToString` for `render-tuple-range`, `text-guard`, `text-inverse` and `text-record`. The checkout passed each case despite a TLC violation. Counting only lost matches would miss every one.

The original prototype followed a mutable pin. It read the current tool manifest and pinned only the case groups. Step 1 prevents a later tool upgrade from relabeling the historical reference.

The original prototype accepted some malformed results. A Boolean action without a location, a Boolean version and a missing pending list each retained match credit. A malformed pass with exit 3 counted as a missed violation. I passed the decoded results from all 333 scored passes and violations through the existing Go decoder. It accepted all 333, so tighter structural checks fit this baseline.

A single-state action trace passed the Go structural decoder. The Python scorer rejected it as `invalid-trace`. Step 3 retains that additional check for TLA-011.

The prototype's single-property lookup skips unscored cases. Applying it to all inputs would miss four postcondition-only configurations and omit a second check in two more. Reading all three directives matched the check lists on every ordinary candidate verdict in the checkout.

The repository already has two complementary comparison paths. `cmd/reference/compatibility_test.go:194` runs the public survey. The local `scripts/compatibility.py` scores individual audit fixtures. The comparison command uses the same scorer for both revisions. The recent README update at `5e5c65c` reports the release survey. Preserve that history.

## Project conventions to follow

- **`AGENTS.md:50–68` and `.github/workflows/ci.yml:21–35`.** Steps 1 and 2 use Python 3, the pinned Go build and existing package checks. Add no dependencies.
- **`docs/architecture.md:113–119`.** Steps 1, 3 and 7 keep comparison tools outside the runtime. Only reference verification needs Java.
- **`scripts/test_compatibility.py`.** Steps 1 through 5 use `unittest` and mock process failures. Use real binaries for end-to-end checks.
- **`AGENTS.md:70–78` and `docs/README.md:25–31`.** Step 6 keeps raw reports local and gives the procedure one owner. Link it from the documentation index.
- **`AGENTS.md:122–125`.** Step 6 follows the changelog policy. Explain the `skip-changelog` exemption for development tooling. Document user-visible fixes in their own PRs.
- **`.github/workflows/ci.yml:9–10`.** Step 6 preserves read-only CI. No migrations, services, ports, new endpoints or application jobs apply. The repository specifies Go formatting and no Python formatter in this workflow.

## Test plan

| Layer | Scenarios and expected evidence |
| --- | --- |
| Unit | Exercise each classification and exit code. Feed malformed versions, missing locations, duplicate checks and missing pending lists to both decoders. Require the scorer to reject a single-state action trace even if Go accepts it. Test a valid early error with empty check lists. Reject duplicate names, missing cases and incompatible reference metadata. Reordering rows must leave the comparison unchanged. |
| Integration | Swap the two observations above. Require both names and correct directions despite identical totals. Cover a change from incomplete to false pass and a recovery from false pass to incomplete. Give neither incomplete result match credit. Surface incomplete to timeout and unscored pass to violation changes. |
| Unscored inputs | Cover all six postcondition cases. Inject malformed output on an excluded case. Require a separate evidence error, 93 excluded cases and the same 353 scored inputs. |
| End to end | Build a detached base and a checkout. Run the full suite twice. Compare JSON with Markdown counts and the README text. Exercise missing binaries, timeouts, malformed output, wrong property names, bad loop indices and unexpected state counts. |
| Reference | Replay the pinned jar on all cases. Reject a wrong jar, changed suite pin or altered expectation. Allow the historical jar after a global tool upgrade. Reject comparison across scorer revisions. Keep the denominator fixed when the candidate fails. Check independent witnesses separately. |
| Manual | Follow the guide from the repository root. Verify the PR table, README link, unchanged-score case and a rebase. Run package checks and local acceptance before submission. |

## Risks and mitigations

- **The README can fall behind.** Before merge, compare the PR table and README against the final local report. CI does not enforce this step.
- **A rising score can conceal a false pass.** Name every newly missed violation. Investigate it before recommending merge.
- **Both binaries could share the same defect.** Compare each against TLC independently. Retain every existing miss in the candidate totals.
- **A scorer edit can move the baseline.** Recompute both sides with one scorer. Record the scorer revision and disclose scoring changes in the PR.
- **A hanging candidate can multiply the time limit across cases.** Run one candidate process at a time. Cancel an unusable run and publish no partial score.
- **The suite runs executable code.** Use trusted local binaries and isolated fixture directories. Keep CI credentials and private models out of the measurements.

## Counterfactual

**Confirmed.** Steps 1 and 2 make the score repeatable. Step 3 rejects malformed evidence. Step 4 detects offsetting changes. Steps 5 and 6 put both results and the latest README entry in the same PR. Step 7 grows coverage without rewriting history.

## Open questions

None. The approved procedure assigns both updates to the PR author. It adds no CI enforcement.
