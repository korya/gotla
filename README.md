# gotla

gotla is a planned native Go CLI for checking existing TLA+ projects without installing Java or Docker. The goal is to change the command you run while keeping your TLA+ modules, imports, and model configurations intact.

The repository includes a development harness for comparing TLC, Manyan and everystate. The native checker and formatter are planned. See the [development guide](docs/development.md) for setup and verification.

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
| [Acceptance suite](docs/acceptance.md) | First-release scenarios, candidate runs and remaining product evidence |
| [Architecture](docs/architecture.md) | Module boundaries, checker and formatter design, independent tests, and benchmarks |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Proposed modules, interfaces, and tradeoffs across nine design decisions |

The illustrated discussion predates the approved requirements. The product requirements govern release scope and the plan sets the sequence of work.
