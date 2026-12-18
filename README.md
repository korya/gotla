# gotla

gotla is a TLA+ model checker written in Go. It runs as a single executable without Java or Docker. Give it a `.tla` module and a TLC `.cfg` file to check a finite model for invariant violations, deadlocks and progress failures.

When a check fails, gotla shows the steps that led to the violation. For a liveness failure, it identifies where the loop starts. If you opt into [checking a projected model](#check-liveness-with-view), the loop may repeat only in that view.

[Download v0.2.0](https://github.com/korya/gotla/releases/tag/v0.2.0) · [Build from source](#build-from-source) · [TLC compatibility](#tlc-compatibility) · [CLI options](#check-options)

## Try it

[Version 0.2.0](CHANGELOG.md#020---2026-12-17) adds quantified fairness, recurrence, eventual stability, `ENABLED`, symmetry reduction for safety checks, recursive functions and `LAMBDA` arguments.

[Build from `master`](#build-from-source) for the [unreleased changes](CHANGELOG.md#unreleased), including action composition, `ALIAS` and `--temporal-view`. These features are unavailable in the v0.2.0 download.

### Check your own model

Download the ZIP for your platform. macOS supports Apple Silicon. Linux and Windows builds for x86-64 and ARM64 are experimental. Verify the ZIP against the [archive checksums](https://github.com/korya/gotla/releases/download/v0.2.0/SHA256SUMS-archives) before extracting it.

Run these commands from the directory containing the executable. Replace the example paths with yours. On Windows, use `.\gotla.exe` in place of `./gotla`.

```sh
./gotla validate MyModel.tla
./gotla check MyModel.tla --config MyModel.cfg
```

`validate` loads the module and resolves names without exploring states. `check` reads the configuration and explores the model. You can omit `--config` when `MyModel.cfg` sits beside `MyModel.tla`.

The macOS binary lacks a Developer ID signature and Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445) and [platform test coverage](experiments/milestone-6/results.md).

### Build from source

From the repository root, build gotla with Go 1.27. The examples below use the models in [testdata/models](testdata/models/).

```sh
go build -o bin/gotla ./cmd/gotla
bin/gotla validate testdata/models/Counter.tla
bin/gotla check testdata/models/Counter.tla --config testdata/models/Bounded.cfg
```

[Counter](testdata/models/Counter.tla) starts at zero and increments modulo three. The [Bounded configuration](testdata/models/Bounded.cfg) checks that `n <= 2` in every reachable state.

```text
Pass: 3 distinct states
Completed: Bounded, deadlock
```

### Read a counterexample

Keep the module and switch to [BelowTwo](testdata/models/BelowTwo.cfg). This configuration requires `n < 2`.

```sh
bin/gotla check testdata/models/Counter.tla --config testdata/models/BelowTwo.cfg
```

The third state violates the invariant. The command exits with status 1 and reports the source location of each step.

```text
Violation: BelowTwo (invariant) at Counter.tla:7:15
Init at Counter.tla:4:11
State 1: n = 0
Next at Counter.tla:5:12
State 2: n = 1
Next at Counter.tla:5:12
State 3: n = 2
```

Two more configurations illustrate how gotla checks transitions and reports model output.

```sh
bin/gotla check testdata/models/Counter.tla --config testdata/models/NoWrap.cfg
bin/gotla check testdata/models/Counter.tla --config testdata/models/Report.cfg --json
```

| Configuration | Expected result |
| --- | --- |
| [NoWrap.cfg](testdata/models/NoWrap.cfg) | The action property fails on `2 → 0` even though the checker has already visited zero. |
| [Report.cfg](testdata/models/Report.cfg) | The check passes. With `--json`, the result includes the three `PrintT` events in order as `"values":["0","1","2"]`. |

### Compare weak and strong fairness

In [Progress](testdata/models/Progress.tla), the clock ticks and service becomes available on alternating turns. Both configurations ask whether service eventually completes.

```sh
bin/gotla check testdata/models/Progress.tla --config testdata/models/WeakFALSE.cfg
bin/gotla check testdata/models/Progress.tla --config testdata/models/StrongFALSE.cfg --json
```

**Weak fairness** requires service only if it stays enabled continuously. The clock can keep ticking without service. The first command exits 1 and ends the trace with `Back to state 1`.

**Strong fairness** requires service if it becomes enabled infinitely often. That rules out the loop. The second command passes with four distinct states.

## Check options

| Option for `check` | Behavior |
| --- | --- |
| `--config FILE` | Select a configuration. The default is the adjacent file with the same stem. |
| `--workers 1` | Use a single worker. This is currently the only supported count. |
| `--no-deadlock` | Disable the built-in deadlock check for this run. |
| `--temporal-view` | On `master`, allow [liveness checks on a projected graph](#check-liveness-with-view) when `VIEW` merges states. |
| `--max-states N` | Stop as incomplete before admitting more than N distinct states. |
| `--output FILE` | Create a new result file. Existing destinations remain unchanged. |
| `--json` | Produce a structured result. Also available on `validate`. |

### Check liveness with `VIEW`

A TLC configuration can use `VIEW` to group states that differ only in details you want to ignore. By default, gotla stops a liveness check with exit 2 if two distinct states share a view. If every state has a unique view, no extra flag is needed.

Use `--temporal-view` when you want a verdict for the projected graph. [Build from source](#build-from-source) and substitute your own module and configuration paths.

```sh
bin/gotla check MyModel.tla --config MyModel.cfg --temporal-view --json
```

For example, a counter that keeps increasing can revisit the same parity without repeating a value.

```text
Counter    0   →   1   →   2   →   3   →  …
VIEW      even →  odd  →  even →  odd  →  …
```

**A projected pass can hide a real violation.** When states merge, JSON marks the verdict with `"scope":"view"`. A trace that crosses a merge shows each actual successor in `trace.successors` and the one-based loop entry in `trace.viewLoop`. The ordinary `trace.loop` stays zero.

See [when to use this option](docs/development.md#temporal-checks-with-view) and [a model where projection changes the verdict](experiments/milestone-6.5/temporal-view.md#why-the-default-is-strict).

### Use gotla in CI

Use the exit status to decide whether a check passed. If CI requires a verdict on concrete states, leave `--temporal-view` off. Treat exit 2 as incomplete even if gotla found no violation.

| Exit | Meaning |
| ---: | --- |
| 0 | Validation succeeded or the configured checks passed. |
| 1 | A property failed or gotla found a deadlock. |
| 2 | The run stopped at a limit, encountered an unsupported feature or was cancelled. |
| 3 | The input or command was invalid. |
| 4 | Execution failed, for example when writing a result file. |

For example, a two-state limit stops Counter before the third state. The JSON result names the pending checks.

```sh
bin/gotla check testdata/models/Counter.tla --config testdata/models/Bounded.cfg --max-states 2 --json
```

```json
{"version":1,"outcome":"incomplete","cause":"state-limit","pending":["Bounded","deadlock"],"completed":[]}
```

See the [CLI contract](docs/acceptance.md#provisional-cli-contract) for result fields, output limits and error handling.

## TLC compatibility

gotla can run many existing TLC models unchanged. It supports a subset of TLA+ and uses its own command line. Check your model with both tools before replacing TLC in CI.

### Supported features

| Area | v0.2.0 | Additions on `master` |
| --- | --- | --- |
| State exploration | Finite models, invariant and action checks, deadlocks, symmetry reduction for safety | Compose two complete actions with `A \cdot B`. Only the final state enters the search. Use [symmetry for temporal progress](docs/development.md#symmetry-and-liveness) with automatic fallback to concrete exploration. |
| Liveness | Weak and strong fairness, recurrence and eventual stability | Assume `<>[][A]_v`, including under finite universal quantifiers. After a finite prefix, every step must satisfy `A` or leave `v` unchanged. |
| Configuration and traces | TLC configuration files and step-by-step counterexamples | Use `ALIAS` for display fields, computed `VIEW` expressions for state identity and [`--temporal-view`](#check-liveness-with-view) for projected checks. |
| Expressions | Recursive functions, `LAMBDA` and membership tests such as `x \in Nat` | Use `SelectSeq` on sequences and define infix operators such as `\prec`. |

Some models still need TLC. For example, gotla cannot enumerate `Nat` to generate successors, evaluate `SortSeq` or check fairness directly on a composed action. It can check existing PlusCal translations. PlusCal translation, source formatting and proof verification remain outside the CLI. See the [compatibility limits](docs/development.md#compatibility-limits).

### Compatibility results

The [original survey](experiments/milestone-6.5/results.md) covers 188 module and configuration pairs. TLC gave a conclusive result for 111 of them.

| Comparison | Agreements with TLC |
| --- | ---: |
| [v0.2.0, original survey](experiments/milestone-6.5/lambda/pairs.csv) | 97/111 |
| [Development build, same survey](experiments/milestone-6.5/extended/pairs.csv) | **111/111** |
| [Development build, separate retries](experiments/milestone-6.5/powersets/README.md#original-mcinnerserial) | **35/36** by default |

We [independently verified 110 of the 111 agreements](experiments/milestone-6.5/results.md#deterministic-configurations). That includes 98 passes and all 12 violations. One model samples random graphs. Both tools reported a pass, but neither recorded which graphs it checked. A [separate control](experiments/milestone-6.5/extended/README.md#graph-control) checks identical inputs in both tools. Across all 188 pairs, verified coverage is **110/188 (58.5%)**.

Of the 77 pairs without a conclusive result in the original survey, [separate retries](experiments/milestone-6.5/extended/README.md#separate-retries) recovered 35 repeatable TLC results. [MCInnerSerial](experiments/milestone-6.5/powersets/README.md#original-mcinnerserial) brings the total to 36. Both tools passed the original two-process configuration with 195 states. Another 41 pairs still lack a reliable comparison.

**MCDistributedReplicatedLog** returns incomplete by default. [With `--temporal-view`](experiments/milestone-6.5/temporal-view.md), gotla reproduces TLC’s `InSync` violation on the projected graph, bringing the separate comparison to 36/36. This verdict applies only to the projection.

## Performance against Manyan

The [development build](experiments/milestone-6.5/extended/README.md#performance) met both targets on all four safety workloads. It finished MCPaxosTiny faster than Manyan and used more peak memory on every workload. The largest slowdown was 17.3% on Private 1.

Each figure is the median of five runs on an Apple M4 Max with one worker. CPU time combines user and system time. Elapsed time includes startup. Peak RSS measures resident memory. The comparison used Manyan 0.23.0. These runs do not measure the cost of liveness checks or `--temporal-view`.

| Workload | gotla CPU (ms) | Manyan CPU (ms) | gotla elapsed (ms) | Manyan elapsed (ms) | gotla peak RSS (MiB) | Manyan peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 6.625 | 5.176 | 8.599 | 7.453 | 6.656 | 4.391 |
| MCPaxosTiny | 148.800 | 159.255 | 149.738 | 161.649 | 10.953 | 7.156 |
| Private 1 | 9,516.928 | 8,095.087 | 9,523.853 | 8,118.330 | 14.078 | 6.250 |
| Private 2 | 5,398.304 | 4,950.354 | 5,411.939 | 4,959.800 | 14.219 | 6.125 |

The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more elapsed time than Manyan, capped at two extra seconds per workload. The interim memory limit is 2.5 times Manyan’s median peak RSS per workload.

The [v0.1.0 prerelease comparison](experiments/milestone-6/results.md#four-tool-comparison-on-the-reference-mac) also covers TLC and everystate. Those measurements are preliminary because other development work overlapped the runs.

## Roadmap

| Milestone | Status | Scope |
| --- | --- | --- |
| [5 · Liveness and fairness](experiments/milestone-5/results.md) | Complete | Report repeating counterexamples for supported temporal properties. |
| [6 · macOS release](experiments/milestone-6/results.md) | In progress | Complete clean-Mac qualification. See the [v0.2.0 release checks](experiments/milestone-6/results.md#v020). |
| [6.5 · TLC compatibility](docs/milestones/milestone-6.5.md) | Complete | [Survey results and remaining gaps](experiments/milestone-6.5/qualification/README.md). |
| [7 · Linux and tooling](docs/plan.md#subsequent-releases) | Planned | Qualify Linux support and add TLA+ formatting and PlusCal translation. |

## Run the package checks

From the repository root, run the tests and benchmark checks without Java or Docker.

```sh
go run ./cmd/checkci
```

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
