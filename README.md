# gotla

gotla is a TLA+ model checker written in Go. It runs as a single executable without Java or Docker. Give it a `.tla` module and a TLC `.cfg` file to check a finite model for invariant violations, deadlocks and progress failures.

When a check fails, gotla shows the steps that led to the violation. For a liveness failure, it also identifies the loop that can repeat forever.

[Download v0.2.0](https://github.com/korya/gotla/releases/tag/v0.2.0) · [Build from source](#build-from-source) · [TLC compatibility](#tlc-compatibility) · [CLI options](#check-options)

## Try it

[Version 0.2.0](CHANGELOG.md#020---2026-12-17) adds quantified fairness, recurrence, eventual stability, `ENABLED`, symmetry reduction for safety checks, recursive functions and `LAMBDA` arguments.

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
| `--temporal-view` | Check liveness on the configured `VIEW` graph. [Read the limitations](docs/development.md#temporal-checks-with-view) before relying on a projected verdict. |
| `--max-states N` | Stop as incomplete before admitting more than N distinct states. |
| `--output FILE` | Create a new result file. Existing destinations remain unchanged. |
| `--json` | Produce a structured result. Also available on `validate`. |

### Use gotla in CI

Use the exit status to decide whether a check passed. Exit 2 means the check remains incomplete, even if gotla found no violation.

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

The [compatibility survey](experiments/milestone-6.5/results.md) covers 188 module and configuration pairs. TLC gave a conclusive result for 111. **The development build agreed on all 111 conclusive pairs.** Three agreements have independent verification. The other 108 still need review of the checks and evidence.

| Survey outcome | Pairs |
| --- | ---: |
| Independently verified agreement | 3 |
| Agreement awaiting review | 108 |
| Gaps among conclusive pairs | 0 |
| No conclusive TLC result | 77 |

Look up a specific model in the [per-model results](experiments/milestone-6.5/composition/pairs.csv). [v0.2.0](experiments/milestone-6.5/lambda/pairs.csv) matched 97 pairs. The development build adds 14 matches, including [five passes and one liveness counterexample](experiments/milestone-6.5/results.md#six-additional-agreements) in the frozen survey. One graph configuration uses random samples, so a matching verdict can cover different graphs.

[Separate retries](experiments/milestone-6.5/composition/retries/summary.md) with longer deadlines, extra modules or a different TLC version produced 31 repeatable results among the other 77 pairs. The development build matched 29, including MCCRDT and MCReplicatedLog. Both tools passed one more model, MCKVsnap, with different state counts. MCDistributedReplicatedLog remains incomplete by default. An [opt-in check](experiments/milestone-6.5/temporal-view.md) reproduced TLC’s liveness violation on the projected graph.

### What v0.2.0 can check

- **Infinite domains.** gotla can test `x \in Nat` or look up `F[2]` for a function over `Nat`. It cannot enumerate all natural numbers to generate successors.
- **Temporal properties.** For a finite set of workers, `\A p \in Workers : []<>ready[p]` requires every worker to become ready infinitely often. gotla supports this form of recurrence.
- **Unsupported operations.** Evaluating `SelectSeq` or `SortSeq` still produces an incomplete result. Some valid TLA+ syntax can also produce input errors.
- **Other tools.** gotla can check existing PlusCal translations. Proof verification, PlusCal translation and source formatting are outside the current CLI.

See the [supported language and configuration features](docs/development.md#compatibility-limits) for more examples and restrictions.

## Performance against Manyan

The [development build in PR #20](https://github.com/korya/gotla/pull/20) met the elapsed time and memory targets on all four workloads. It finished MCPaxosTiny faster than Manyan and used more peak memory on every workload.

Each figure is the median of five runs on an Apple M4 Max with one worker. CPU time combines user and system time. Elapsed time includes startup. Peak RSS measures resident memory. The comparison used Manyan 0.23.0.

| Workload | gotla CPU (ms) | Manyan CPU (ms) | gotla elapsed (ms) | Manyan elapsed (ms) | gotla peak RSS (MiB) | Manyan peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 144.599 | 156.242 | 145.567 | 158.134 | 10.812 | 7.188 |
| EWD840 | 6.510 | 5.237 | 7.810 | 6.807 | 6.469 | 4.406 |
| Private 1 | 9,963.546 | 8,145.501 | 9,974.242 | 8,167.502 | 13.859 | 6.266 |
| Private 2 | 5,516.723 | 5,023.603 | 5,525.038 | 5,033.952 | 13.750 | 6.109 |

The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more elapsed time than Manyan, capped at two extra seconds per workload. The interim memory limit is 2.5 times Manyan’s median peak RSS per workload.

The [v0.1.0 prerelease comparison](experiments/milestone-6/results.md#four-tool-comparison-on-the-reference-mac) also covers TLC and everystate. Those measurements are preliminary because other development work overlapped the runs.

## Roadmap

| Milestone | Status | Scope |
| --- | --- | --- |
| [5 · Liveness and fairness](experiments/milestone-5/results.md) | Complete | Report repeating counterexamples for supported temporal properties. |
| [6 · macOS release](experiments/milestone-6/results.md) | In progress | Complete clean-Mac qualification. See the [v0.2.0 release checks](experiments/milestone-6/results.md#v020). |
| [6.5 · TLC compatibility](docs/milestones/milestone-6.5.md) | In progress | Close remaining gaps and independently verify more results. |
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
