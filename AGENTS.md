# Working on gotla

## Changelog for every pull request

Every PR must update [CHANGELOG.md](CHANGELOG.md) or carry the `skip-changelog` label.

- For a user-visible change, add or revise an entry under `## Unreleased`. Cover features, fixes, performance, breaking changes and distribution changes. Explain the effect on users and any migration steps.
- For internal refactoring, tests, CI maintenance or documentation with no user-visible effect, use `skip-changelog`. Explain the exemption in the PR description. If you cannot apply the label, flag it for a maintainer.
- If the PR includes both kinds of work, document the user-visible parts. Remove the exemption if the scope changes.
- For a release PR, use `make release VERSION=X.Y.Z` to move the notes into a dated section. Leave the new Unreleased section empty.

The label never excuses a missing or malformed changelog. Do not add placeholder notes to satisfy CI.

## Releases

Before preparing, publishing or retrying a release, read [docs/release.md](docs/release.md). Preparing the changelog does not authorize publication. Run the manual Release rehearsal on `master` before tagging. Check every native result and qualify its Apple Silicon ZIP. Push a version tag only when the user has authorized that release and the tested revision meets the release checks. Keep private models, logs and evidence outside the repository.
