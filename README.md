# gotla

gotla checks finite TLA+ models without Java or Docker. It reads existing `.tla` and `.cfg` files, checks safety and liveness, and reports counterexamples. A temporal violation shows which part of the behavior repeats.

**gotla supports eventuality, leads-to, weak fairness and strong fairness.** The single-worker checker also tests invariants, action properties and deadlocks. See the [supported fragment and limits](docs/development.md#compatibility-limits). Unsupported requests exit 2.

The development build also checks [quantified fairness](experiments/milestone-6.5/fairness/results.md), recurrence and conditional temporal properties. For example, `\A p \in Workers : []<>ready[p]` requires every worker to become ready infinitely often. Build from source to use these features until the next release.

## Try it

[Download gotla v0.1.0](https://github.com/korya/gotla/releases/tag/v0.1.0). The prerelease includes macOS on Apple Silicon and experimental builds for Linux and Windows on x86-64 and ARM64. Compare the ZIP against [the archive checksums](https://github.com/korya/gotla/releases/download/v0.1.0/SHA256SUMS-archives) before extraction.

Use your own model and configuration paths. On Windows, replace `./gotla` with `.\gotla.exe`.

```sh
./gotla validate MyModel.tla
./gotla check MyModel.tla --config MyModel.cfg
```

The macOS build lacks a Developer ID signature and Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445) and [test coverage by platform](experiments/milestone-6/results.md).

### Build from source

Build with Go 1.27 from the repository root.

```sh
go build -o bin/gotla ./cmd/gotla
bin/gotla validate testdata/models/Counter.tla
bin/gotla check testdata/models/Counter.tla --config testdata/models/Bounded.cfg --json
```

Counter starts at zero and increments modulo three. The check passes after visiting all three distinct states. Change the configuration to see a counterexample.

```sh
bin/gotla check testdata/models/Counter.tla --config testdata/models/BelowTwo.cfg
```

The counter reaches 2 along `0 → 1 → 2`. That violates BelowTwo, so the process exits with status 1.

Two more configurations exercise action checks and model output.

```sh
bin/gotla check testdata/models/Counter.tla --config testdata/models/NoWrap.cfg
bin/gotla check testdata/models/Counter.tla --config testdata/models/Report.cfg --json
```

NoWrap fails on `2 → 0` even though the checker has seen zero before. Report passes with three distinct states and `"values":["0","1","2"]`. Each `PrintT` event appears in order. [Output limits and delivery](docs/acceptance.md#provisional-cli-contract) apply to text and JSON.

### Compare weak and strong fairness

Service is available on alternating turns. Run the same progress check with two different assumptions.

```sh
bin/gotla check testdata/models/Progress.tla --config testdata/models/WeakFALSE.cfg
bin/gotla check testdata/models/Progress.tla --config testdata/models/StrongFALSE.cfg --json
```

Weak fairness allows the clock to keep ticking without service. The trace returns to state 1 and the process exits 1. Strong fairness rules out that loop because service becomes available infinitely often. The second command passes with four distinct states.

### Check options

| Option for `check` | Behavior |
| --- | --- |
| `--config FILE` | Select a configuration. The default is the adjacent file with the same stem. |
| `--workers 1` | Use a single worker. This is currently the only supported count. |
| `--no-deadlock` | Disable the built-in deadlock check for this run. |
| `--max-states N` | Stop as incomplete before admitting more than N distinct states. |
| `--output FILE` | Create a new result file. Existing destinations remain unchanged. |
| `--json` | Produce a structured result. Also available on `validate`. |

[Exit codes](docs/acceptance.md#provisional-cli-contract) distinguish pass (0), violation (1), incomplete (2), input error (3) and execution error (4).

## Run the package checks

Use Go 1.27 from the repository root. The checks run without Java or Docker.

```sh
go run ./cmd/checkci
```

## Performance against Manyan

The [v0.1.0 Mac comparison](experiments/milestone-6/results.md#four-tool-comparison-on-the-reference-mac) met both limits on all four workloads. Each metric shows the median of five runs with one worker. Other development work overlapped the run, so these figures are preliminary.

| Workload | gotla ms | Manyan ms | Time difference | gotla MiB | Manyan MiB | RSS difference |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 9.169 | 7.868 | +16.5% | 6.312 | 4.406 | +43.3% |
| MCPaxosTiny | 139.758 | 165.943 | -15.8% | 10.734 | 7.188 | +49.3% |
| Private 1 | 10,063.021 | 8,400.855 | +19.8% | 13.562 | 6.297 | +115.4% |
| Private 2 | 5,657.558 | 5,088.522 | +11.2% | 13.500 | 6.156 | +119.3% |

The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more time than Manyan, capped at two extra seconds per workload. The interim ceiling is 2.5 times Manyan’s median peak RSS per workload. The [earlier safety comparison](experiments/milestone-4.5/interpreter-results.md) covers the interpreter optimizations.

## Roadmap

| Milestone | Scope |
| --- | --- |
| 5 · Complete | [Liveness, fairness and repeating counterexamples](experiments/milestone-5/results.md) |
| 6 · First release | Complete performance and clean-Mac checks for the Apple Silicon release. |
| 6.5 · TLC compatibility | [Measure how many existing models work unchanged](docs/milestones/milestone-6.5.md) and close the highest-impact gaps. |
| 7 · After release | Qualify Linux support and add TLA+ formatting and PlusCal translation. |

## Documents

| Document | What it covers |
| --- | --- |
| [Product requirements](docs/product.md) | Target workflows, acceptance criteria and release limits |
| [Implementation plan](docs/plan.md) | Milestone status and links to the [implementation blueprints](docs/milestones/) |
| [Architecture](docs/architecture.md) | Current execution pipeline, package boundaries and planned components |
| [Development guide](docs/development.md) | Local tests, benchmarks and reference tools |
| [Changelog](CHANGELOG.md) | Unreleased changes and published versions |
| [Publishing releases](docs/release.md) | Prepare release notes, tag a version and publish the binaries |
| [Acceptance suite](docs/acceptance.md) | CLI contract, release scenarios and remaining gaps |
| [Experiment reports](experiments/README.md) | Historical probes and [Milestone 4.5 comparisons](experiments/milestone-4.5/README.md) |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Early design alternatives that predate the approved requirements |
