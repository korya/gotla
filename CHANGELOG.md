# Changelog

## Unreleased

### Added

- `gotla check` checks recurrence of states and changing actions, conditional temporal properties and finite universal liveness properties. It also accepts independent groups in a single universal fairness clause.
- `gotla check` supports `q \in Seq(S)` and `q \notin Seq(S)` for existing sequences, including checks on sets and functions of sequences. Generating all sequences from `Seq(S)` remains unsupported.
- `gotla check` supports `IsFiniteSet` from `FiniteSets` in model assumptions, actions and properties.
- `gotla check` now accepts `\union` as an alias for `\cup` in set expressions. Both `validate` and `check` accept chains that mix the two spellings.
- `gotla check` supports weak and strong fairness for every member of a finite, state-independent set in specifications and checked properties. Existing `.tla` and `.cfg` files need no changes. Unsupported domains and exceeded expansion limits produce an incomplete result.

### Fixed

- `gotla check` now recognizes a primed variable passed as an operator output, including through a configuration override. Models using calls such as `Send(old, x')` can assign the successor value without an unassigned-variable error.
- `validate` and `check` now accept more structured proofs, including unlabeled steps, optional periods, `USE`, `HIDE`, `CASE`, `SUFFICES` and references to parameterized operators in `DEF` lists. Proof verification remains outside the checker.

### Changed

- One Linux build produces all five downloads. Native checks run separately before release.
- ZIP files now store the executable uncompressed with fixed timestamps and permissions. Downloads are larger, and repeated builds can reproduce the same archive checksums.
- Release notes now come from this changelog.

### Installation

Verify your ZIP against `SHA256SUMS-archives`. The macOS binary has an ad hoc signature without Developer ID or Apple notarization.

## [0.1.0] - 2026-12-15

### Added

- Check finite TLA+ models with a native executable that runs without Java or Docker.
- Validate existing modules and configurations with `gotla validate` and check models with `gotla check`.
- Check invariants, action properties, deadlocks, eventuality, leads-to, weak fairness and strong fairness.
- Inspect finite counterexamples and repeating traces in text or JSON.

The [initial prerelease](https://github.com/korya/gotla/releases/tag/v0.1.0) included a macOS Apple Silicon build and experimental Linux and Windows builds for x86-64 and ARM64.
