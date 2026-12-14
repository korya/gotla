# gotla

gotla is a native Go CLI for loading and validating TLA+ projects on macOS without Java or Docker. It parses modules, resolves names and instances, and binds a model configuration without editing the project.

**Model exploration is still pending.** A successful `validate` confirms front-end validation. A successful load through `check` reports `incomplete` and exits with status 2. The CLI cannot yet establish safety, liveness or fairness.

## Try it

Build with Go 1.27 from the repository root.

```sh
go build -o bin/gotla ./cmd/gotla
bin/gotla validate testdata/models/Counter.tla
bin/gotla check testdata/models/Counter.tla --config testdata/models/Bounded.cfg --json
```

The second invocation lists `Bounded` and `deadlock` as pending. Without `--config`, the CLI looks beside the module for a configuration with the same stem. Both commands accept `--json`. Input errors return status 3 and execution errors return status 4.

The front end targets the [migration suite](docs/acceptance.md). See the [development guide](docs/development.md#test-the-native-front-end) for comparisons, measurements and compatibility limits.

## Run the package checks

Use Go 1.27 from the repository root. The checks run without Java or Docker.

```sh
go run ./cmd/checkci
```

## First release

The macOS release will check safety and liveness under weak and strong fairness. A violation will include a counterexample that an engineer can replay. CI will distinguish a completed check from a violation, an incomplete run, an input error, or an execution error.

TLC supplies the reference verdicts. On each benchmark, median wall time and median peak resident memory must each stay within 110% of Manyan's result.

## Documents

| Document | What it covers |
| --- | --- |
| [Product requirements](docs/product.md) | The problem, first release, acceptance criteria, and benchmark suite |
| [Implementation plan](docs/plan.md) | Ten milestones and the evidence needed to complete each one |
| [Milestone 1](docs/milestone-1.md) | Reference corpus, replay rules, benchmark methodology and CI |
| [Milestone 2](docs/milestone-2.md) | Native parser, semantic analysis, configuration binding and verification plan |
| [Acceptance suite](docs/acceptance.md) | First-release scenarios, candidate runs and remaining product evidence |
| [Architecture](docs/architecture.md) | Module boundaries, checker and formatter design, independent tests, and benchmarks |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Proposed modules, interfaces, and tradeoffs across nine design decisions |

The illustrated discussion predates the approved requirements. The product requirements govern release scope and the plan sets the sequence of work.
