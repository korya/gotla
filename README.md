# gotla

gotla checks finite TLA+ models on macOS without Java or Docker. It reads existing `.tla` and `.cfg` files, checks safety and liveness, and reports counterexamples. A temporal violation shows which part of the behavior repeats.

**Milestone 5 supports eventuality, leads-to, weak fairness and strong fairness.** The single-worker checker also tests invariants, action properties and deadlocks. See the [supported fragment and limits](docs/development.md#compatibility-limits). Unsupported requests exit 2.

The checker matches [all 86 public acceptance trials](docs/acceptance.md#evidence-available-today). The [first release](docs/plan.md#6-meet-the-performance-limits-and-release-on-macos) still requires lower peak memory and a full comparison across four tools.

## Try it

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

gotla met the wall-time limit on all four workloads. Peak resident memory exceeded the limit on all four. The [Milestone 5 comparison](experiments/milestone-5/results.md#comparison-with-manyan) used Manyan 0.23.0 and one worker on the same Apple M4 Max. Each metric shows the median of five runs.

| Workload | gotla ms | Manyan ms | Time difference | gotla MiB | Manyan MiB | RSS difference |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 7.429 | 6.623 | +12.2% | 6.234 | 4.391 | +42.0% |
| MCPaxosTiny | 140.693 | 162.458 | -13.4% | 10.688 | 7.219 | +48.1% |
| Private 1 | 10,246.646 | 8,392.424 | +22.1% | 13.234 | 6.297 | +110.2% |
| Private 2 | 5,581.547 | 5,150.691 | +8.4% | 13.391 | 6.141 | +118.1% |

The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more time than Manyan, capped at two extra seconds per workload. The memory limit is 110% of Manyan’s peak RSS. The [earlier safety comparison](experiments/milestone-4.5/interpreter-results.md) covers the interpreter optimizations.

## Roadmap

| Milestone | Scope |
| --- | --- |
| 5 · Complete | [Liveness, fairness and repeating counterexamples](experiments/milestone-5/results.md) |
| 6 · First release | Meet the time and memory limits on all four workloads and publish the macOS binary. |
| 7 · After release | Add Linux support, TLA+ formatting and PlusCal translation. |

## Documents

| Document | What it covers |
| --- | --- |
| [Product requirements](docs/product.md) | Target workflows, acceptance criteria and release limits |
| [Implementation plan](docs/plan.md) | Milestone status and links to the [implementation blueprints](docs/milestones/) |
| [Architecture](docs/architecture.md) | Current execution pipeline, package boundaries and planned components |
| [Development guide](docs/development.md) | Local tests, benchmarks and reference tools |
| [Acceptance suite](docs/acceptance.md) | CLI contract, release scenarios and remaining gaps |
| [Experiment reports](experiments/README.md) | Historical probes and [Milestone 4.5 comparisons](experiments/milestone-4.5/README.md) |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Early design alternatives that predate the approved requirements |
