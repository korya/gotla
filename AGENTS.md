# Working on gotla

gotla checks finite TLA+ models locally and in CI with one native Go executable. Engineers can keep their existing `.tla` modules and TLC `.cfg` files. The CLI needs neither Java nor Docker.

The goal is to replace the Java TLA+ command-line workflows while preserving project inputs. [TLC compatibility](docs/development.md#compatibility-limits) remains partial. Use [`gotla fmt`](README.md#format-a-module) for formatting. PlusCal translation is [planned](docs/plan.md#subsequent-releases).

`validate` loads modules and resolves names. `check` explores states and reports safety violations, deadlocks and liveness failures under fairness assumptions. Counterexamples show the path to a failure and, for liveness, the repeating loop.

## Build and try a model

Run from the repository root with [Go 1.27](go.mod). The [CI workflow](.github/workflows/ci.yml) pins the patch version.

```sh
go build -o bin/gotla ./cmd/gotla
bin/gotla validate testdata/models/Counter.tla
bin/gotla check testdata/models/Counter.tla --config testdata/models/Bounded.cfg
```

Expect three distinct states. Switch to `BelowTwo.cfg` to reproduce a violation at `n = 2` with exit status 1. See the [CLI examples and exit codes](README.md#use-gotla-in-ci) for JSON output and incomplete runs.

## Architecture in 30 seconds

[cmd/gotla](cmd/gotla/main.go) wires the implementations together. The application packages in [internal/app/](internal/app/) coordinate the stages below.

```text
All commands    .tla → parser
Format only     render → reparse → compare → render again → preview, check or save
Validate/check  syntax → resolve
Check only      resolved project + .cfg → config → bind → compile → optimize
                eval + search → safety checks and optional temporal analysis
Validate/check  result → report (text or JSON) → cli (exit status)
```

- Keep flags, file access, output and exit codes outside the engines. Inject operations through small interfaces or functions at the consumer.
- Keep mutable caches and scratch values local to a worker or run. Preserve the behavior of interchangeable implementations with shared contract tests.
- Check action properties even on transitions to known states. Only temporal checks need the admitted graph to find fair loops.
- Preserve inputs unless the user explicitly requests verified formatting with `fmt --write`. Never silently drop a property, constraint or fairness assumption. A partial search cannot establish a pass.

## Where to work

| Path | Responsibility |
| --- | --- |
| [internal/](internal/) | CLI, application operations, engines and shared data types. See the [package boundaries](docs/architecture.md#module-boundaries). |
| [cmd/checkci/](cmd/checkci/) | Package tests and benchmark checks for CI. |
| [cmd/reference/](cmd/reference/) | Development tools for acceptance, TLC comparisons and measurements. |
| [testdata/](testdata/) | Model fixtures, reviewed expectations and tool pins. |
| [experiments/](experiments/README.md) | Public measurements and evidence behind design decisions. |
| [scripts/](scripts/) and [workflows](.github/workflows/) | Python 3 release tools, shell checks and GitHub Actions. |

## Check a change

1. Read the relevant [product criteria](docs/product.md#acceptance-criteria) and cite their `TLA-NNN` IDs when discussing behavior. Flag conflicts with approved requirements.
2. Reproduce regressions with focused tests. Cover each new user scenario end to end, including the verdict, exit status and relevant trace or diagnostic.
3. Check [allowed dependencies](internal/archtest/packages.json) when adding a package or import. Register independent tests and benchmarks for critical components in [workloads.json](internal/testcheck/workloads.json).
4. Run the [package checks](docs/development.md#check-a-change) and [local acceptance suite](docs/acceptance.md#run-a-candidate) from the root. Rebuild the candidate after edits.

```sh
python3 scripts/release.py check
gofmt -l .
go vet ./...
go run ./cmd/checkci
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
```

`gofmt` should print nothing. `checkci` runs uncached tests and one iteration of each benchmark. Use [repeated benchmarks](docs/development.md#compare-package-benchmarks) to measure performance changes.

## Compare checker results

- Derive expectations from the original inputs and [pinned references](docs/development.md#run-public-references). Never regenerate expected verdicts from gotla output.
- For a [TLC survey](docs/development.md#survey-tlc-compatibility), use a clean committed build on Apple Silicon. Compare each module and configuration against the same reference capture.
- Report matching verdicts separately from independently verified results. Keep [diagnostic retries](docs/development.md#recheck-unresolved-configurations) separate from the [frozen survey](experiments/milestone-6.5/extended/summary.md).
- For performance work, compare the base, candidate and Manyan with identical inputs, checks, hardware and worker count. Report CPU time, elapsed time and peak RSS per workload. Apply [TLA-006](docs/product.md#tla-006-performance) to whole processes.
- Keep private models, logs and evidence outside the repository. Store reviewed public measurements under [experiments/](experiments/README.md).

## Documentation index

| Open this guide | When you need to |
| --- | --- |
| [Product requirements](docs/product.md) | Determine the intended user outcome or release threshold. |
| [Architecture](docs/architecture.md) | Change an interface, add a dependency or replace a component. |
| [Plan](docs/plan.md) | Find current milestones, completion criteria and planned work. |
| [Development](docs/development.md) | Check language support, run focused tests or set up reference tools. |
| [Acceptance](docs/acceptance.md) | Check the CLI contract, scenarios or candidate evidence. |
| [Release procedure](docs/release.md) | Prepare, qualify, publish or recover a release. |
| [Maintaining docs](docs/README.md) | Decide which guide to update or where to add a file. |

### Implementation blueprints

| Area | Open the relevant blueprint |
| --- | --- |
| Inputs and references | [1. Reference verdicts and benchmarks](docs/milestones/milestone-1.md) · [2. Parsing and resolution](docs/milestones/milestone-2.md) |
| Safety | [3. Search and counterexamples](docs/milestones/milestone-3.md) · [4. Actions, values and output](docs/milestones/milestone-4.md) |
| Performance | [4.5. Interpreter optimization](docs/milestones/milestone-4.5.md) |
| Temporal checks | [5. Liveness and fairness](docs/milestones/milestone-5.md) · [Quantified fairness](docs/milestones/quantified-fairness.md) · [Why failed guards cannot replace edge checks](docs/milestones/fairness-guards.md) · [Cache repeated edge checks](docs/milestones/edge-cache.md) · [Reuse generated fairness facts](docs/milestones/fairness-reuse.md) |
| Predicate cache | [When to clear answers between source states](docs/milestones/deferred-predicate-clearing.md) |
| Filter and invariant reuse | [Dependency checks and regression tests](docs/milestones/projection-reuse.md) |
| Quantified actions | [Review when duplicate successors can be skipped](docs/milestones/quantified-actions.md) |
| Trace storage | [Batched pages for safety trace parents](docs/milestones/hybrid-blocks.md) |
| Visited states | [How to reject hash collisions before reading rows](docs/milestones/visited-index.md) |
| Ordinary composite states | [Exact packing and full-width fallback](docs/milestones/compact-rows.md) |
| Shared storage | [Choosing between stable and compact records](docs/milestones/compact-tables.md) |
| Value storage | [Block metadata for retained sets and functions](docs/milestones/value-entry-blocks.md) |
| Symmetry storage | [Pack concrete representatives while preserving replay](docs/milestones/packed-representatives.md) |
| Powerset actions | [Skip impossible subsets while preserving evaluation order](docs/milestones/powerset-actions.md) |
| Finite sets | [Stream initial records, check filtered membership and prune ordered functions](docs/milestones/finite-spaces.md) |
| Distribution | [6. macOS qualification](docs/milestones/milestone-6.md) · [Release automation](docs/milestones/release-automation.md) |
| Compatibility | [6.5. TLC survey and verification](docs/milestones/milestone-6.5.md) · [Review bindings and replay counterexamples](docs/milestones/independent-verification.md) |
| Authoring | [7.2. Deterministic TLA+ formatting](docs/milestones/milestone-7.2.md) |

## Changelog for every pull request

Every PR must update [CHANGELOG.md](CHANGELOG.md) or carry the `skip-changelog` label.

- Add or revise an entry under `## Unreleased` for every user-visible change. Cover features, fixes, performance, breaking changes and distribution changes. Explain the effect on users and any migration steps.
- Use `skip-changelog` for internal refactoring, tests, CI maintenance or documentation with no user-visible effect. Explain the exemption in the PR description. If you cannot apply the label, flag it for a maintainer.
- If the PR includes both kinds of work, document the user-visible parts. Remove the exemption if the scope changes.
- For a release PR, use `make release VERSION=X.Y.Z` to move the notes into a dated section. Leave the new Unreleased section empty.

The label never excuses a missing or malformed changelog. Do not add placeholder notes to satisfy CI.

## Releases

Read [docs/release.md](docs/release.md) before preparing, publishing or retrying a release. Preparing the changelog does not authorize publication.

Run the manual Release rehearsal on `master` before tagging. Check every native result and qualify the Apple Silicon ZIP. Push a version tag only when the user has authorized that release and the tested revision meets the release checks.
