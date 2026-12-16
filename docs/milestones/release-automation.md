# Release automation for gotla

A release should publish the reviewed notes and five tested downloads automatically when a maintainer pushes a version tag. The current workflow can publish different macOS bytes from those that passed qualification. I recommend an annotated tag carrying both approved macOS checksums, protected against replacement.

## Approach summary

Every PR updates Unreleased or carries the `skip-changelog` label. The changelog supplies the entire release body. A maintainer prepares the version, merges the notes and qualifies a clean revision with the future tag in an isolated local clone. The proposed tag annotation records only the SHA-256 values of the qualified Apple Silicon ZIP and executable.

GitHub Actions builds and tests all five targets, then compares the macOS files with those values before publication. A mismatch stops the release. This preserves automatic publication after the push but changes how maintainers create release tags. The checker, CLI, inputs and reference tools stay unchanged.

## Out of scope

- No new release, live tag, automatic version choice or release on merge during this work.
- No changes to v0.1.0, the performance limits, platform support promises, signing policy or checker semantics.
- No private inputs, machine reports, configuration names or evidence receipts in tags, public CI or release notes.

## Plan

### 1. Make the changelog the release contract

Keep `CHANGELOG.md`, `Makefile`, `scripts/release.py`, `scripts/test_release.py`, and their documentation together. Include all four workflows in `.github/workflows/` and the changelog check and tests in `scripts/`. The checkout contains the draft implementation. At `cfea2d5` only the existing CI workflow was tracked among those automation files. Land the local qualification dependencies before the first regular release.

#### Enforce the changelog policy on every PR

Follow [AGENTS.md](../../AGENTS.md#changelog-for-every-pull-request) for every PR, including drafts. For features, fixes, performance changes, breaking changes and distribution changes, describe the effect on users under `## Unreleased`. Include migration instructions where needed. Mixed PRs document their user-facing changes.

| PR contents | Required action | Expected check |
| --- | --- | --- |
| User-visible change | Add or revise an Unreleased entry. | Pass |
| Internal refactor, tests, CI or docs without user impact | Explain the exemption in the PR description and apply `skip-changelog`. | Pass |
| No new entry and no exemption | Add the missing entry or justify an exemption. | Fail |
| Release preparation | Move pending notes into a new dated section and reset Unreleased. | Pass without a label |
| Missing or invalid changelog | Repair the file even if the label is present. | Fail |

Run the dedicated `Changelog policy` job in `.github/workflows/changelog.yml` without path filters or write access. Use [pull request events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request) for opening, reopening, updating commits, editing and adding or removing labels. Cancel stale runs for the same PR. A label change must refresh the decision without rerunning the platform builds.

In `scripts/check_changelog.py`, compare the tested merge against its first parent using a two-commit-deep checkout. This excludes changes made only on the base branch. Allow the initial addition of the file. Reuse `scripts/release.py` to validate the current changelog before checking the exact label. Keep the ordinary CI validation on master.

Ignore cosmetic edits, headings, comments, standalone link definitions and historical corrections when checking for an Unreleased entry. Recognize the release rollover separately. CI checks the change mechanically. Reviewers judge whether an entry explains the impact and whether a label is appropriate. The label never changes the published notes.

Create `skip-changelog` in the repository before rollout. Confirm a failing PR, apply the label and remove it again. After the check has run on GitHub, require `Changelog policy` for merges into `master`. Keep this branch setting separate from the proposed release tag protections. Until the required check is active, a failed job signals a problem without preventing a merge.

#### Prepare the release

Keep preparation local. `make release VERSION=0.2.0` moves the notes into a dated section and leaves an empty Unreleased section. Validate structure in CI. Reject malformed versions, duplicate headings, impossible dates and missing or empty release bodies.

Require level-two headings in column one. Reject indented duplicates and entries containing only headings, comments or link definitions. Preserve the reviewed Markdown when extracting the matching section. The publisher must ignore PR labels, tag messages and subsequent branch changes.

Include supported workflows and an absolute link to a version-specific results section in each dated entry. Reserve the heading in `experiments/milestone-6/results.md` before freezing the revision. Review macOS signing limitations in every release entry. A previous version's disclosure does not carry forward. Keep the agent instructions in [AGENTS.md](../../AGENTS.md) and the operating procedure in [docs/release.md](../release.md).

### 2. Qualify the versioned Apple Silicon build

Use the same build and packaging functions in `scripts/release.py` for the reference Mac and Actions. Replace the separate manual build recipe in `docs/development.md` after approval. Prepare a disposable clone of the approved merge commit without a push remote. Create a local tag with the intended name there before building. The checkout must stay clean.

Use full Git history in the candidate clone and all hosted builds, including rehearsals. Set `fetch-depth: 0` in the matrix checkout. Compare the visible version tags and their target commits with the candidate record. Match the intended version by its name and peeled commit so both local and annotated tags work. Stop on differences that affect version selection.

Use the pinned Go toolchain, the existing build flags and a fixed ZIP format on macOS. Store one regular executable named `gotla`, with mode 0755, a fixed 1980-01-01 timestamp, Unix attributes and no compression. Verify the executable's target, clean revision and ad hoc signature.

Compare the embedded Go version metadata with the qualified build. For compatible v0 and v1 tags, require the expected module version too. For later major versions, use the tag for release naming and the approved digests for identity. The current module path can produce a different embedded version. Record both SHA-256 values outside the checkout. Expect a larger ZIP in exchange for repeatable bytes across compression libraries.

Pass those exact files through the [Mac checks](../development.md#verify-a-packaged-mac-build) and [evidence replay](../development.md#replay-full-comparison-evidence). Pin the clean runner to the tested commit. Keep the independent full comparison on a quiet reference Mac. Stop if any required result is unavailable. A matching checksum identifies the bytes. Qualification never authorizes an agent to publish.

Add a full candidate commit input to `.github/workflows/macos-artifact.yml` alongside both checksums. Dispatch the workflow from master but check out that exact reviewed commit. Verify its ancestry on master and compare HEAD with the supplied ID before running the harness. Record all three values even if the results PR has advanced master.

Set `GOTLA="$GOTLA_CANDIDATE"` to the verified extracted path. Skip source rebuilds in `docs/development.md:39–54`. Use that path for full front-end, acceptance and measurement runs. Check the reported candidate digest against the approved executable, including the separate front-end report. Run the EWD840 controls against that executable too.

After measurement, publish only user-approved aggregate results and the tested commit in a separate documentation PR. Follow `docs/milestones/milestone-6.md:127`. Verify the release entry's link on master and keep the tested commit unchanged. If a change affects the candidate, repeat qualification. The documentation commit never becomes the release target by default.

### 3. Bind the approved bytes to the tag

The user must explicitly authorize publication of the tested version and full revision. Require this before the agent creates or pushes the release tag. The agent reports any missing evidence and stops. The disposable tag in step 2 has no remote and cannot publish.

Create the annotated tag at the authorized commit in the publishing checkout. Propose two fields named `gotla-binary-sha256` and `gotla-zip-sha256`. Each carries one lowercase 64-digit SHA-256 value. Generate the annotation from the qualified files, compare it with the independently recorded values and review the target commit before pushing. Never replace an existing tag.

Before enabling publication, require an active [GitHub tag ruleset](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets). Block updates and deletions of version tags without a bypass. Limit creation to authorized publishers separately. Verify the rules on a disposable test repository before rollout. No ruleset change is authorized by this plan.

Record the approved tag object ID and commit before pushing. Check protection before the push and keep it active throughout upload and all retries. Compare the pushed object with the local record. Preserve the first run's identity independently of subsequent attempts. If protection lapses or the original identity is unavailable, stop and investigate.

Add a read-only preflight to `.github/workflows/release.yml` and parsing to `scripts/release.py`. For a new exact `vX.Y.Z` tag, read the full tag object and its target. Reject missing, duplicate or malformed fields and a mismatched commit. Record the tag object ID and both digests for the publisher. Check the remote object ID and commit again immediately before creating the release. A tag message change at the same commit must also stop publication.

For the PR rehearsal, create the same temporary version tag locally in each disposable runner checkout before building. Use an unused placeholder such as `v0.0.0`. Never push that tag. Exercise annotation parsing with fixtures and give PRs no publication rights.

Before rollout, use a read-only manual rehearsal in `.github/workflows/release.yml` against a pinned, merged revision. On a separate Mac, create the same local tag at that revision and retain the two digests from step 2. Supply these as independent inputs to the rehearsal along with the version and revision.

In disposable hosted checkouts, create only local tags at that exact revision. Compare hosted Mac output with the supplied pins. Reject a changed digest in a second negative run. A PR fixture alone cannot prove reproducibility.

Restrict real publication to new version tags. Review who can create release tags before enabling write access. The annotation carries a maintainer decision and does not authenticate a person.

### 4. Test and transfer the five archives

Keep the native matrix in `.github/workflows/release.yml`. Each read-only job checks its host, build metadata and archive contents. Run the four existing smoke cases against the extracted executable. Keep the additional Mac package and acceptance checks. A failed, skipped or cancelled target cannot satisfy the matrix.

| Target | Native runner | Executable |
| --- | --- | --- |
| macOS ARM64 | `macos-15` | `gotla` |
| Linux AMD64 | `ubuntu-24.04` | `gotla` |
| Linux ARM64 | `ubuntu-24.04-arm` | `gotla` |
| Windows AMD64 | `windows-2025` | `gotla.exe` |
| Windows ARM64 | `windows-11-arm` | `gotla.exe` |

Record the target, version, revision and ZIP and executable digests immediately after the native checks. Transfer this record beside its ZIP in a separate artifact directory per target. Validate the expected directory, filename, record and both digests during assembly. Reject missing, duplicate, unexpected or swapped entries before flattening the set. Compare the two Mac values independently with the approved tag fields.

Keep the approved tag ID, commit, run ID, five build records and checksum files beyond the seven-day artifact lifetime. The publisher should expose the verified records in the job summary before upload. The releasing agent saves that summary in the maintainer’s external release records before closing the task. Verify the saved copy against the build outputs while they are available. Keep raw logs and private evidence separate. If the original records disappear, report incomplete verification and never substitute rebuilt hashes.

Use the same assembly checks during PR rehearsals with fixture approvals. Never execute a downloaded binary in the write-enabled publisher. Generate `SHA256SUMS-archives` for all five downloads and retain `SHA256SUMS` for the Apple Silicon ZIP and binary. Keep intermediate records out of the published assets.

### 5. Publish and verify

Keep the GitHub CLI call in `scripts/release.py` with tag verification and the reviewed notes on standard input. Only the publish job requests write access. Require a new tag push for that job. Manual and PR rehearsals must never publish.

Treat every future version, including 0.x, as a regular release. Refuse existing releases and drafts. Use the [GitHub CLI upload sequence](https://cli.github.com/manual/gh_release_create) to stage all seven assets before publication.

Add a read-only check after publication. Compare the release status, remote tag object ID, target commit, body and exact asset names against the approved run. Download the assets and verify their hashes against the build records and the two approved Mac digests. Repeat the smoke tests from the public Apple Silicon download on a Mac.

Separately download through a browser on a clean Apple Silicon Mac and test first launch with normal macOS protections. Record any warning, required user interaction or blocked launch. Report the release URL and the verification outcome separately.

A failed job can leave a visible release. Inspect GitHub before retrying. Follow the [recovery table](../release.md#recover-from-a-failure) for absent releases, drafts, live releases and confirmed mismatches. Keep the original tag and evidence. Obtain explicit user approval before any withdrawal or draft removal.

### 6. Rehearse and hand over

Update `docs/release.md` with results preparation, the approved tag command, record retention and recovery steps when the implementation lands. Keep the PR rule and release procedure link in `AGENTS.md`. Confirm the required PR check on master.

Run the five-target rehearsal on the PR and require evidence from each native runner. Record clean-Mac and full-suite qualification separately. Confirm the workflow on the first authorized regular release. Do not create a public test release.

## Assumptions validated

The PR policy passed five offline test methods and 15 local merge scenarios. Each of five fixtures ran without the label, with the label and after removal. Initial addition, edited notes and release rollover passed. Unchanged PRs and changes made only on master failed without the label. The repository had no `skip-changelog` label and reported `master` as unprotected during review. Hosted enforcement remains unverified.

The first approach assumed that rebuilding a tested commit preserved the qualified files. A single differing digest would disprove it. The local rehearsal disproved it twice.

| Local rehearsal on commit `8331a97` | Executable SHA-256 prefix | ZIP SHA-256 prefix |
| --- | --- | --- |
| Before the temporary tag | `00b9de351359` | `582a76acb4a0` |
| After tagging the same commit | `bcafa30b1cd2` | `5a4f10b3a731` |
| Repeat with the same tag | `bcafa30b1cd2` | `0e55178135e7` |

The temporary clone contained the draft scripts and a sample changelog entry. Go recorded a development version before tagging and `v0.2.0` afterwards. The two tagged ZIP timestamps differed by two seconds. All three builds passed the 82 local acceptance trials. The temporary commit and tag exist only in the rehearsal.

The prefixes identify this experiment. Fresh commits produce different hashes. Use the [reproduction steps](../../experiments/milestone-6/release-rehearsal.md) to compare equality and timestamps.

| Assumption | Verdict and evidence |
| --- | --- |
| Notes survive preparation and extraction | **Confirmed.** Nine offline tests passed. A mocked publication received the previewed Markdown. See `scripts/test_release.py:37–139`. |
| A correctly named ZIP proves the tested target | **Refuted.** A Linux ZIP renamed for macOS passed `scripts/release.py:100–119`. The mocked publisher accepted the set. The approved digest rejected it. |
| A tagged rebuild can match the qualified bytes | **Partial.** Separate local clones with lightweight and annotated tags produced matching binary and fixed-format ZIP prefixes `bcafa30b1cd2` and `bc96d5242e4e`. A one-byte mutation failed comparison. Repeat on hosted macOS before rollout. |
| A commit identifies one approval | **Refuted.** Two local tag objects `be1dc9e3` and `1a79cf7e` pointed at commit `8331a97`. The repository ruleset query returned zero rulesets. |
| The Git tag always equals the Go module version | **Refuted.** A local `v2.0.0` tag alone on the rehearsal commit produced a Go version starting with `v0.1.1-0.`. See `go.mod:1`. |
| The depth of checkout is irrelevant | **Refuted.** At `v2.0.0`, the shallow binary hash started with `4d36cc93c742`. Both full clones produced `00b9de351359` on the same commit. |
| The tag can carry both digests | **Confirmed locally.** Both fields survived an annotated tag round trip. Test remote tag fetching and object identity in an isolated repository with publication disabled. |
| All required runners are available | **Partial.** GitHub lists the [native runner labels](https://docs.github.com/en/actions/reference/runners/github-hosted-runners). The repository reported zero registered self-hosted runners. The clean-Mac check remains open. |

The revised design fails if the hosted build cannot reproduce the approved bytes. Stop the rollout in that case. Evaluate transferring the qualified Mac archive unchanged before considering another design. Never waive a failed comparison.

## Project conventions to follow

- `AGENTS.md:3–16` and `docs/release.md:7–28` guide steps 1 and 6. Use one changelog, explicit publication authority and a single release procedure.
- `go.mod:1–3`, `docs/development.md:3–18` and `.github/workflows/ci.yml:13–35` guide steps 1, 2 and 4. Retain the pinned Go version, formatting, vet, package checks and Intel CI.
- `.github/workflows/changelog.yml:3–25`, `scripts/check_changelog.py:13–50` and `scripts/test_changelog.py:8–43` guide step 1. Run the PR check separately from release builds.
- `Makefile:1–4` and `scripts/test_release.py:1–139` guide steps 1–5. Use Make, Python's standard library, temporary files and mocked writes. No new package manager or dependency is needed.
- `docs/architecture.md:451,528` and `.github/workflows/release.yml:13–85` guide steps 2–5. Use Actions for orchestration and pinned actions for transfers. No CLI command, service, port or migration changes.
- `docs/development.md:227–289`, `cmd/reference/qualification_test.go:65–107,311–329` and `scripts/verify-macos.sh:9–31` guide step 2. Reuse the existing evidence checks and keep full reports private.
- `scripts/release.py:38–119,184–197` and `docs/release.md:42–69` guide steps 4 and 5. Reuse the smoke tests, checksum conventions and GitHub CLI.

The sweep found no competing open PR. The repository listed only CI on GitHub. The changelog, Makefile, release scripts, qualification additions and new workflows are local changes. The manual Mac packaging recipe and the Actions builder are the two producers to consolidate. The README now links to the singular release procedure.

## Test plan

| Level | Required evidence |
| --- | --- |
| PR policy | Check initial creation, edits, unchanged notes, label addition and removal, near-match labels, malformed files, cosmetic edits and release rollover. |
| PR integration | Advance the base branch independently. Check an actual PR with and without the exemption. Verify the required check blocks a merge while failing. |
| Unit | Preserve Markdown, reject empty notes and duplicate headings, verify tag parsing, fixed ZIP bytes, Mac permissions and corrupted archives. |
| Integration | Prepare a version in a disposable clone. Compare two tagged builds. Include a later major tag with shallow and full history. Advance master and check that clean CI tests the earlier revision. Reject wrong architecture, missing files, duplicate targets, moved tags and changed annotations. Mock all GitHub writes. |
| End to end | Rehearse all five native builds and assembly on a PR. Test the tag event in an isolated fixture without publication rights. Force a job failure and confirm the publisher stays idle. |
| Qualification | Run the full front-end comparison with the qualified digest, the existing [acceptance matrix](../acceptance.md#what-each-scenario-proves), both clean-Mac checks, full reference comparison and evidence replay. Include the EWD840 controls. |
| Manual | Inspect the rendered notes, published filenames and verified downloads on the first authorized release. Exercise interrupted uploads, draft recovery and verification after temporary artifacts expire. Test browser download on a clean Mac. |

## Risks and mitigations

- A stale exemption can hide missing notes. Review labels after scope changes and remove `skip-changelog` when a PR starts affecting users.
- A new tag exposes a write-enabled workflow. Limit the token to the publisher and isolate private qualification from public Actions.
- An unavailable runner can delay a release. Keep timeouts and report the exact missing job. Do not silently drop a platform.
- A partial upload can leave a draft. Inspect the draft before retrying and obtain approval for destructive cleanup.
- Different toolchains can change the Mac digest. Pin versions and fail before publication on any difference.

## Counterfactual

**Confirmed with gaps.** Hosted reproducibility, clean-runner capacity and protected tag approval remain open.

| Success criterion | Steps |
| --- | --- |
| Every PR supplies a user-facing entry, a release rollover or an explicit exemption. Changelog validation stays mandatory. | 1, 6 |
| Agents prepare and verify releases, require explicit user authorization and recover failed runs | 1, 3, 5, 6 |
| Exact changelog body, regular version tags and no publication from PRs | 1, 3, 5 |
| All five tested downloads, two checksum files and macOS signing disclosure under `docs/product.md:25–27` | 1, 2, 4, 5 |
| TLA-004 native use, TLA-006 performance and the remaining [first-release criteria](../product.md#acceptance-criteria) | 2, 4, 6 |
| Tested bytes survive publication, with no private evidence uploaded | 2–5 |
| No silent overwrite or partial success | 3–6 |

## Open questions

**May we require an annotated version tag containing the two approved macOS SHA-256 values?** I recommend this change to the draft's support for lightweight tags. It keeps the push as the only publication action. Until approval, the tag contract stays unchanged and the release remains unqualified.

**May we protect release tags against updates and deletion on GitHub?** I recommend enabling this protection before rollout. Without it, a replacement can arrive before preflight or during upload. A changed tag should require a new version.
