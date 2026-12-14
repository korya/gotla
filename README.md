# gotla

gotla is a planned native Go CLI for checking existing TLA+ projects without installing Java or Docker. The goal is to change the command you run while keeping your TLA+ modules, imports, and model configurations intact.

The product requirements are approved. This repository contains planning documents. There is no runnable checker yet.

## First release

The macOS release will check safety and liveness under weak and strong fairness. A violation will include a counterexample that an engineer can replay. CI will distinguish a completed check from a violation, an incomplete run, an input error, or an execution error.

TLC supplies the reference verdicts. On each benchmark, median wall time and median peak resident memory must each stay within 110% of Manyan's result.

## Documents

| Document | What it covers |
| --- | --- |
| [Product requirements](docs/product.md) | The problem, first release, acceptance criteria, and benchmark suite |
| [Implementation plan](docs/plan.md) | Ten milestones and the evidence needed to complete each one |
| [Architecture proposal](docs/architecture.md) | Module boundaries, checker and formatter design, independent tests, and benchmarks |
| [Illustrated architecture discussion](go-tla-architecture.pdf) | Proposed modules, interfaces, and tradeoffs across nine design decisions |

The illustrated discussion predates the approved requirements. The product requirements govern release scope and the plan sets the sequence of work.
