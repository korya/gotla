# gotla

gotla is a native Go CLI for validating TLA+ projects and checking safety on macOS without Java or Docker. The single-worker checker explores reachable states, tests invariants and action properties, and detects deadlocks. A violation includes the path to the failing state or transition.

**Language support is partial.** The [supported fragment](docs/development.md#compatibility-limits) includes finite sets, functions, records, sequences, substitutions and constraints. Liveness or fairness requests leave the entire check incomplete.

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

The front end targets the [migration suite](docs/acceptance.md). See the [development guide](docs/development.md#test-the-native-front-end) for comparisons, measurements and compatibility limits.

## Run the package checks

Use Go 1.27 from the repository root. The checks run without Java or Docker.

```sh
go run ./cmd/checkci
```

## First release

The macOS release will check safety and liveness under weak and strong fairness. A violation will include a counterexample that an engineer can replay. CI will distinguish a completed check from a violation, an incomplete run, an input error, or an execution error.

TLC supplies the reference verdicts. On each benchmark, gotla's median wall time may exceed Manyan's by at most 25% or 2 seconds, whichever is smaller. Median peak resident memory must stay at or below 110% of Manyan's. See the [performance criteria](docs/product.md#tla-006-performance).

## Documents

| Document | What it covers |
| --- | --- |
| [Product requirements](docs/product.md) | The problem, first release, acceptance criteria, and benchmark suite |
| [Implementation plan](docs/plan.md) | Milestones and the evidence needed to complete each one |
| [Milestone 1](docs/milestones/milestone-1.md) | Reference corpus, replay rules, benchmark methodology and CI |
| [Milestone 2](docs/milestones/milestone-2.md) | Native parser, semantic analysis, configuration binding and verification plan |
| [Milestone 3](docs/milestones/milestone-3.md) | Safety checking, replay and [Counter measurements](experiments/milestone-3/results.md) |
| [Milestone 4](docs/milestones/milestone-4.md) | Action checking, finite values, model output and [safety comparisons](experiments/milestone-4/results.md) |
| [Milestone 4.5](docs/milestones/milestone-4.5.md) | Evaluator optimizations, compatibility tests and [experiments and comparisons with Manyan](experiments/milestone-4.5/README.md) |
| [Acceptance suite](docs/acceptance.md) | First-release scenarios, candidate runs and remaining product evidence |
| [Architecture](docs/architecture.md) | Module boundaries, checker and formatter design, independent tests, and benchmarks |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Proposed modules, interfaces, and tradeoffs across nine design decisions |

The illustrated discussion predates the approved requirements. The product requirements govern release scope and the plan sets the sequence of work.
