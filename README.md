# gotla

gotla validates TLA+ projects and checks safety on macOS without Java or Docker. It reads existing `.tla` and `.cfg` files. The single-worker checker explores reachable states, tests invariants and action properties, and detects deadlocks. A violation includes the path to the failing state or transition.

**Milestone 4.5 is complete.** The [supported language subset](docs/development.md#compatibility-limits) includes finite sets, functions, records, sequences, substitutions and constraints. A liveness or fairness request leaves the entire check incomplete (exit 2), even if the configuration also requests safety checks.

The checker passes **58 of 58 focused safety trials** and **60 of 86 public acceptance trials**. The [26 remaining trials](docs/acceptance.md#evidence-available-today) require temporal analysis or fairness. [Milestone 5](docs/plan.md#5-check-liveness-and-fairness) addresses those checks and repeating counterexamples.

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

## Safety performance

The integrated interpreter cut median wall time by **53.5–61.2%** compared with the checker in [PR #7](https://github.com/korya/gotla/pull/7). Each cell shows **wall time in milliseconds / peak resident memory in MiB**. We measured each metric separately over five runs per build on the same Apple M4 Max with one worker.

| Workload | Before (`43e96ce`) | Integrated (`318f7e9`) | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| MCPaxosTiny | 365.895 / 10.438 | 141.804 / 10.563 | 165.376 / 7.188 |
| Private 1 | 21,100.003 / 13.359 | 9,812.953 / 13.453 | 8,405.063 / 6.266 |
| Private 2 | 12,414.714 / 13.984 | 5,242.648 / 13.359 | 5,045.727 / 6.141 |

TLC supplies reference verdicts. The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more time than Manyan, capped at two extra seconds per workload. All three workloads met that limit. Each exceeded the peak memory limit of 110% of Manyan’s median. The fourth release workload, EWD840, requires fairness. See the [individual measurements and reproduction steps](experiments/milestone-4.5/interpreter-results.md).

## Roadmap

| Milestone | Scope |
| --- | --- |
| 5 · Next | Check liveness under weak and strong fairness. Show the repeating part of a failing behavior. |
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
