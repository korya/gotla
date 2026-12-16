# Releasing gotla

A new `vX.Y.Z` tag requests a regular GitHub release, including for 0.x versions. Merging to `master` does not publish. The existing [v0.1.0 prerelease](https://github.com/korya/gotla/releases/tag/v0.1.0) stays unchanged.

The [release workflow](../.github/workflows/release.yml) uses one Ubuntu builder for all five targets. The [native workflow](../.github/workflows/native.yml) tests its output during a manual rehearsal. The publisher has its own Ubuntu job with write access.

| Trigger | Build and test on Linux x86-64 | Additional native checks | Publish |
| --- | --- | --- | --- |
| PR changing release tooling | All targets with placeholder version `v0.0.0` | None | Never |
| Manual rehearsal on `master` | All targets with the proposed version | Mac ARM64, Linux ARM64, Windows x86-64 and ARM64 | Never |
| New version tag | All targets with the pushed version | Use the pre-tag qualification | Regular release |

**Before the first regular release**, resolve the [approval gap](milestones/release-automation.md#open-questions). The publisher verifies the files against the current build. It cannot yet compare them automatically with the earlier qualified Mac files. A tag push authorizes publication immediately, even if someone skipped the rehearsal.

## 1. Prepare the notes

Each user-facing PR adds a short entry under `## Unreleased` in [CHANGELOG.md](../CHANGELOG.md). Explain the effect on users and any migration steps. Use `### Added`, `### Changed`, `### Fixed` or `### Removed` as needed. Reserve level-two headings for Unreleased and dated versions. Use absolute links for GitHub.

Every PR must update Unreleased or carry the `skip-changelog` label. Use the label only for work with no user-visible effect. Explain why in the PR description. A label change reruns the [changelog check](../.github/workflows/changelog.yml). The label never bypasses validation of the file.

Release preparation counts as an update when it moves pending entries to a new dated section. Leave Unreleased empty for the next cycle. See [the contributor instructions](../AGENTS.md#changelog-for-every-pull-request).

Choose an unused version with the maintainer. Run from a clean release branch with Make and Python 3. Replace the example version throughout.

```sh
VERSION=0.2.0
TAG="v$VERSION"
python3 scripts/release.py check
make release VERSION="$VERSION"
git diff -- CHANGELOG.md
python3 scripts/release.py notes "$TAG"
```

Preparation changes only the changelog. It creates an empty Unreleased section and dates the previous notes under `## [0.2.0] - YYYY-MM-DD` using the local date. Missing content or a duplicate version stops preparation. If the entry already exists, preview it without rerunning preparation.

Before freezing the candidate, reserve a version-specific heading in [the results file](../experiments/milestone-6/results.md). Add its absolute GitHub link on master to the dated notes. List supported workflows there. Preparation does not insert these details.

Review the date, download instructions, platform limitations and macOS signing disclosure. For v0, disclose the absence of Developer ID signing and Apple notarization. Merge the reviewed changelog through a PR. The release body comes solely from the matching dated section in the tagged commit.

## 2. Qualify one revision

Record the full commit ID from the merged, tested revision. Verify that it includes the workflow, scripts and dated entry. Confirm the same commit passed CI, including Intel package checks. Recheck the notes at that commit. Stop on a missing workflow, tag conflict, failed check or unverified artifact.

Start a read-only rehearsal from the approved `master` revision. The version must have dated notes and no existing tag. Select **Release → Run workflow** on GitHub or use the command below.

```sh
gh workflow run release.yml --ref master -f tag="$TAG"
```

Record the run ID as `RUN_ID`. Verify the run's event, branch and full commit before using any files. A newer commit on master requires a fresh review.

```sh
gh run view "$RUN_ID" --json event,headBranch,headSha,conclusion,url
gh run watch "$RUN_ID" --exit-status
```

The builder creates the future tag only in its disposable checkout. Full Git history and consistent line endings keep Go version metadata and source bytes reproducible. The build uses Go 1.27.5, `CGO_ENABLED=0`, `GOOS` and `GOARCH`. It checks each executable's target, revision and clean build before packaging. Fixed ZIP metadata and uncompressed entries make archives larger but avoid timestamp and compressor differences.

Require all five native results. Ubuntu x86-64 tests the Linux executable during the build. The other four runners download the same seven files and verify them against the builder's manifest digest.

All targets run four smoke cases. Linux x86-64 and Apple Silicon also run the offline acceptance suite. The Mac verifies the ad hoc signature. Missing or cancelled checks leave qualification open.

- Follow the [Mac artifact checks](development.md#verify-a-packaged-mac-build) on the same ZIP locally and in clean Apple Silicon CI without Java or Docker.
- Set `GOTLA="$GOTLA_CANDIDATE"` to the verified extracted CLI. Skip the source rebuild in the front-end guide. Run [acceptance](acceptance.md#run-a-candidate), [front-end checks](development.md#test-the-native-front-end), fairness controls and [full comparison replay](development.md#replay-full-comparison-evidence). Apply the [performance limits](product.md#tla-006-performance) on a quiet Mac.
- Record the revision, tag, approved ZIP and executable SHA-256 values, checks and any outstanding gaps. Keep private inputs, logs and receipts outside the repository and public CI.

Record approved measurements and supported workflows in a separate documentation commit. Verify the results link from the dated notes. Keep the original tested revision as the release target.

## 3. Publish only the approved release

Push only after the user authorizes publication of the tested version and revision. Check the remote tag and [existing releases](https://github.com/korya/gotla/releases), including drafts. Never move a published tag. Use the approved commit ID explicitly when creating the local tag. Check its target before pushing.

```sh
git rev-parse "refs/tags/$TAG^{commit}"
git ls-remote --tags origin "refs/tags/$TAG"
```

For an annotated tag, also record its object ID with `git rev-parse "refs/tags/$TAG"`. The first command above must print the approved commit. The second must succeed with no matching tag. Push only that approved local tag with `git push origin "refs/tags/$TAG"`. Watch [Release](https://github.com/korya/gotla/actions/workflows/release.yml) for the exact tag and revision.

The Ubuntu job builds a fresh set and runs the Linux checks. The publisher verifies the exact filenames, both checksum files and the manifest digest from that job before upload. It never executes downloaded code. The hosted build cannot establish private performance results or clean-Mac qualification.

Save both run IDs, the tag object and the tested revision outside the repository. Keep both manifest digests and both sets of checksum files. Retain the `gotla-archives` artifacts before they expire after seven days. Confirm the release and rehearsal manifests match. Report any difference immediately.

## 4. Verify and report

Check that the public release has the intended tag, commit, notes and regular release status. Download its seven assets into a fresh directory.

```sh
out=$(mktemp -d)
gh release download "$TAG" --repo korya/gotla --dir "$out"
(cd "$out" && shasum -a 256 -c SHA256SUMS-archives)
```

Expect five ZIPs for macOS ARM64, Linux AMD64 and ARM64, and Windows AMD64 and ARM64. Check the archive names and both checksum files. On the Mac, extract the verified Apple Silicon ZIP and check the executable.

```sh
(cd "$out" && ditto -x -k "gotla_${VERSION}_darwin_arm64.zip" . && shasum -a 256 -c SHA256SUMS)
```

Compare both macOS digests with the independently approved values. Stop on any mismatch. Repeat the [CLI examples](../README.md#build-from-source) with the downloaded binary. Expect Bounded to pass, BelowTwo to fail and WeakFALSE to repeat from state one.

Also download normally in a browser on a clean Apple Silicon Mac. Check first launch without changing macOS protections. Report the release URL, revision, checksums, test results, warnings and remaining limitations.

## Recover from a failure

Check the remote tag object, target commit, Actions run and release state before retrying. Never move the tag or silently replace assets.

| Remote state | Action |
| --- | --- |
| No release or draft | Retry only failed jobs if approval, tag and inputs match and prior artifacts remain available. If artifacts expired, rerun the full build and checks against the original approval before publishing. |
| Draft | Preserve its URL, asset list and failure details. Get user approval before removing the incomplete draft. Keep the tag. Recheck remote state before retrying the publisher with the original verified build set. If that set expired, use the no-release procedure. |
| Already public | Repeat verification only against the retained build records. If it passes, report the existing release. Do not rerun publication. |
| Confirmed mismatch | Stop distribution and notify the user. Preserve the expected and observed digests. Request explicit approval to withdraw the release while retaining the tag. If withdrawal is unavailable, escalate to a repository administrator and request a public warning. Qualify a new version for the fix. |

Run `python3 -B -m unittest discover -s scripts -p 'test_*.py'` and `actionlint` to check changes to the release tooling locally.
