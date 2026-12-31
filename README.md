# gotla

**gotla is a fast, native TLA+ model checker written in Go.** Run many existing TLA+ specifications and TLC configurations unchanged, without Java or Docker.

Check finite models for safety violations, deadlocks and liveness failures under weak or strong fairness assumptions. The same executable lets you [inspect counterexamples](#read-a-counterexample), [format TLA+](#format-a-module) and [translate PlusCal](#translate-pluscal).

**Moving from TLC?** Review the [supported features](#tlc-compatibility) and update your CI scripts to use [gotla’s commands and exit codes](#use-gotla-in-ci).

[Download the latest release](https://github.com/korya/gotla/releases/latest) · [Build from source](#build-from-source) · [TLC compatibility](#tlc-compatibility) · [Performance](#performance-against-manyan) · [CLI options](#check-options)

## Try it

| Task | Command |
| --- | --- |
| Load modules and resolve names | `gotla validate Model.tla` |
| Explore states and check properties | `gotla check Model.tla --config Model.cfg` |
| Preview [formatting](#format-a-module) | `gotla fmt Model.tla` |
| Preview a [PlusCal translation](#translate-pluscal) | `gotla translate Model.tla` |

`check` runs the saved TLA+ definitions. If you edit PlusCal, use `gotla translate Model.tla --check` to check for drift before relying on a model check.

### Check your own model

Download the ZIP for your platform. macOS supports Apple Silicon. Linux and Windows builds for x86-64 and ARM64 are experimental. Verify the ZIP against the [archive checksums](https://github.com/korya/gotla/releases/latest/download/SHA256SUMS-archives) before extracting it.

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

### Format a module

Format one module with `gotla fmt`. The examples use a [source build](#build-from-source). For the downloaded executable, replace `bin/gotla` with `./gotla`.

```sh
bin/gotla fmt MyModel.tla
bin/gotla fmt MyModel.tla --check
bin/gotla fmt MyModel.tla --write
```

The first command prints a preview. The second exits 0 for a clean file and 1 for a formatting difference. Only the third saves changes. Use one path and one mode per invocation. Formatting works without a configuration or imported modules.

gotla indents by four spaces and aims for 80 columns. It preserves comments, embedded PlusCal, saved translations and everything after the primary module. Every mode reparses the result, compares structure and requires a second formatting pass to reproduce exactly the same bytes.

Use preview when another editor may save concurrently. See [formatting status codes and write safeguards](docs/acceptance.md#formatting) for limitations.

### Translate PlusCal

Translate one embedded algorithm in either PlusCal syntax with `gotla translate`. The examples use a [source build](#build-from-source). For the downloaded executable, replace `bin/gotla` with `./gotla`.

```sh
bin/gotla translate MyModel.tla
bin/gotla translate MyModel.tla --check
bin/gotla translate MyModel.tla --write
```

Preview prints the entire module. In CI, `--check` exits 1 if the translation is missing or would change. Use `--write` to insert a missing translation or refresh enabled checksums. A saved body may contain manual edits. Review the preview before allowing replacement with `bin/gotla translate MyModel.tla --write --replace`.

The translator leaves configurations untouched. A generated `CONSTANT defaultInitValue` needs a value in the model configuration. Run `validate` and `check` on the saved module to check dependencies and model behavior. Neither command regenerates a translation. See the [write safeguards and exit codes](docs/acceptance.md#pluscal-translation).

**Which model did I check?** `gotla check` evaluates the saved TLA+. If you edit only the algorithm, the old verdict can still be correct for the saved model. The checker reports the algorithm and body checksums separately in text and in the optional JSON [`translations` array](docs/acceptance.md#pluscal-translation). A missing translation in a required module stops the check with exit 3.

Run `gotla translate MyModel.tla --check` before checking the model in CI. A fairness change or a removed newline can leave both Java checksums unchanged.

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
| `--temporal-view` | Allow [liveness checks on a projected graph](#check-liveness-with-view) when `VIEW` merges states. |
| `--max-states N` | Stop as incomplete before admitting more than N distinct states. |
| `--output FILE` | Create a new result file. Existing destinations remain unchanged. |
| `--json` | Produce a structured result. Also available on `validate`. |

### Check liveness with `VIEW`

A TLC configuration can use `VIEW` to group states that differ only in details you want to ignore. By default, gotla stops a liveness check with exit 2 if two distinct states share a view. If every state has a unique view, no extra flag is needed.

Use `--temporal-view` when you want a verdict for the projected graph. Substitute your module and configuration paths. For a downloaded binary, replace `bin/gotla` with `./gotla`.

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

gotla supports a subset of TLA+ and uses its own flags, output formats and exit codes. Before switching CI, run both tools on the same `.tla` and `.cfg` files. Compare the properties checked and their verdicts. Treat an incomplete run (exit 2) as unresolved.

gotla supports [string operations](docs/development.md#sequences-and-functions) in models, including `"id" \o ToString(x)`.
Try `bin/gotla check testdata/models/TextCycle.tla` to see three states built from strings.

### Supported features

| Area | What you can check |
| --- | --- |
| State exploration | Finite models, invariants, action properties and deadlocks. Compose two complete actions with `A \cdot B`. Only the final state enters the search. |
| Liveness | Weak and strong fairness, recurrence and eventual stability. Assume `<>[][A]_v` to require every step after a finite prefix to satisfy `A` or leave `v` unchanged. |
| State reduction | Use symmetry for safety and [temporal progress](docs/development.md#symmetry-and-liveness). Use computed `VIEW` expressions for state identity and [`--temporal-view`](#check-liveness-with-view) for projected checks. |
| Recursion | Use recursive functions, `LAMBDA` and [recursive operators](docs/milestones/recursive-operators.md) that pass callbacks unchanged. |
| Strings and sequences | Join strings with `\o` or `Append`. Use `Len`, `Head`, `Tail`, `SubSeq`, `SelectSeq` and [`SortSeq`](docs/development.md#sequences-and-functions). Filtering or sorting a string returns a tuple of characters. |
| Sets and operators | Test membership in `Nat` and `STRING`, define infix operators and check supported [large filtered sets](experiments/milestone-6.5/finite-spaces/results.md) without constructing every candidate. |
| Configuration and traces | Load TLC configuration files and use `ALIAS` to choose fields for counterexamples. |

Some models still need TLC. For example, gotla cannot enumerate `Nat` to generate successors or check fairness directly on a composed action. Proof verification remains outside the CLI. See the [compatibility limits](docs/development.md#compatibility-limits).

### Compatibility results

**Development build · [score-v1](docs/compatibility.md)** matched **352/353** targeted TLC verdicts (**99.72%**). Gotla missed **0 violations**. TLC gave no verdict on 93 additional inputs. The expanded suite matched **404/405** verdicts (**99.75%**).

[PR #104](https://github.com/korya/gotla/pull/104) adds negative divisors to `\div` and recovers two passes in both suites. The one remaining scored gap is [`expr-enabled`](testdata/compatibility/score-v1/instances.json). TLC passes the model, while gotla reports an incomplete check when `ENABLED` uses a variable replaced by an expression through `INSTANCE`.

[PR #103](https://github.com/korya/gotla/pull/103) adds `SortSeq` and recovers one pass in each suite. The [tuple and string checks](experiments/milestone-6.5/tuple-comparisons.md#sortseq-results) now match all **182/182** conclusive TLC trials in both execution modes.

For the previous release, see [PR #99](https://github.com/korya/gotla/pull/99) and the [rendering results](experiments/milestone-6.5/rendering.md#implementation-results). Checks that use `ToString` can [reuse selected helper calls and filtered sets](experiments/milestone-6.5/rendering-reuse.md#tracked-filter-and-scalar-results). The [larger filter cache](experiments/milestone-6.5/rendering-reuse.md#filter-capacity-and-input-reuse) trades memory for fewer repeated evaluations.

If you used v0.7.0 or earlier with [`ToString` in guards or properties](docs/development.md#rendering-values), [configured predicates](docs/development.md#configured-predicates), [INSTANCE overrides](docs/development.md#instance-overrides) or [tuple and string comparisons](docs/development.md#comparing-tuples-and-strings), rerun the checks with v0.8.0 or later. Earlier versions could miss violations or report spurious failures.

These tests target difficult language features. Cross-check affected models with TLC, especially those using [mixed set comparisons](docs/development.md#comparing-tuples-and-strings) or [order-sensitive rendering](docs/development.md#rendering-values).

The [survey](experiments/milestone-6.5/results.md) covers **188 public module and configuration pairs**. A [build of the v0.7.0 revision](experiments/milestone-6/results.md#v070-qualification) matched all 111 conclusive TLC verdicts from the original run. We retried the other 77 pairs under different conditions, including longer deadlines and additional libraries.

| Group | Pairs | What we found |
| --- | ---: | --- |
| [Original comparison](experiments/milestone-6.5/extended/summary.md) | 111 | **111/111** verdicts matched, up from [97/111 in v0.2.0](experiments/milestone-6.5/lambda/pairs.csv). |
| [Separate retries](experiments/milestone-6.5/recheck-33/refresh.md) | 47 | **46/47** matched by default. **47/47** matched with `--temporal-view` on one model. |
| [Open comparisons](experiments/milestone-6.5/recheck-33/refresh.md#what-remains-open) | 30 | 13 hit resource limits, 10 lack a TLC verdict, 5 use unsupported operations, 1 used a fallback for a Java override and 1 has inconsistent TLC counts. |

**Why the flag matters.** For MCDistributedReplicatedLog, gotla returns incomplete by default. With [`--temporal-view`](experiments/milestone-6.5/temporal-view.md), it reproduces TLC’s `InSync` violation on the projected graph. That verdict applies only to the projection.

**Independent verification covers 110 of 188 pairs (58.5%).** We [verified 98 passes and all 12 violations](experiments/milestone-6.5/results.md#deterministic-configurations) from the original comparison. The remaining pass used random graphs that neither checker recorded. A [separate control](experiments/milestone-6.5/extended/README.md#graph-control) checks identical graphs in both tools. We count the retries separately.

The [latest recheck](experiments/milestone-6.5/recheck-33/refresh.md#repeatable-comparisons) confirmed CoffeeCan1000Beans, MCLeastCircularSubstringMedium and `bosco`. [DijkstraMutex](experiments/milestone-6.5/recheck-33/dijkstra.md) remains open. Gotla, TLC and Manyan all passed, but TLC reported two different state counts.

## Performance against Manyan

### Release benchmarks

The [v0.8.0 Mac binary](experiments/milestone-6/results.md#v080) finished faster than Manyan on all four workloads in the quieter repeat. **It exceeded the memory limit on both private workloads in both runs.** The first run also missed the EWD840 elapsed limit. The maintainer approved an exception for v0.8.0 only.

Each figure is the median of five runs on an Apple M4 Max with one worker. CPU time combines user and system time. Elapsed time includes startup. Peak RSS measures resident memory. The comparison used Manyan 0.23.0. These runs do not measure the cost of liveness checks or `--temporal-view`.

| Workload | gotla CPU (ms) | Manyan CPU (ms) | gotla elapsed (ms) | Manyan elapsed (ms) | gotla peak RSS (MiB) | Manyan peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 7.220 | 7.280 | 8.497 | 9.178 | 7.469 | 4.375 |
| MCPaxosTiny | 157.819 | 163.460 | 158.719 | 170.022 | 11.047 | 7.188 |
| Private 1 | 4,414.279 | 8,142.399 | 4,416.206 | 8,161.434 | 16.281 | 6.281 |
| Private 2 | 3,796.821 | 5,001.888 | 3,800.194 | 5,012.170 | 16.375 | 6.109 |

The [release criteria](docs/product.md#tla-006-performance) allow up to 25% more elapsed time than Manyan, capped at two extra seconds per workload. The interim memory limit is 2.5 times Manyan’s median peak RSS per workload.

The [v0.8.0 comparison](experiments/milestone-6/results.md#v080) also includes TLC and everystate.

### Repeated work in recursive models

Since v0.7.0, `check` can reuse the result of a pure helper across recursion depths. The helper must depend only on one scalar argument and fixed inputs. Some checks now finish within the same 256-frame limit. If the checker still reaches that limit, it reports an incomplete run.

[Collision benchmarks](experiments/milestone-6.5/recursive-constant-calls/README.md#overflow-cache) measured 13.9% less CPU on 80,000 repeated inputs and 1.5% more on single-use inputs. Models that repeatedly filter sets can also reuse pure results while preserving the order and duplicates of `Print` and `PrintT` output.

### Development builds

The [five-run comparison after the storage changes](experiments/milestone-6.5/retention/compact-tables/production.md#full-reference-comparison) met both limits on the four release workloads.

Manyan used less CPU on [seven other models that both checkers passed](experiments/milestone-6.5/recheck-33/refresh.md#what-the-process-measurements-tell-us). Gotla used less peak memory on YoYoAllGraphs, MCEWD687a and EWD998Chan. These individual runs overlapped on a busy Mac, so use them to identify models worth profiling.

## Roadmap

| Milestone | Status | Scope |
| --- | --- | --- |
| [5 · Liveness and fairness](experiments/milestone-5/results.md) | Complete | Report repeating counterexamples for supported temporal properties. |
| [6 · macOS release](experiments/milestone-6/results.md) | In progress | Complete clean-Mac qualification. See the [v0.8.0 release checks](experiments/milestone-6/results.md#v080). |
| [6.5 · TLC compatibility](docs/milestones/milestone-6.5.md) | Complete | [Survey results](experiments/milestone-6.5/results.md) and [remaining gaps](experiments/milestone-6.5/recheck-33/refresh.md#what-remains-open). |
| [7 · Linux and tooling](docs/plan.md#subsequent-releases) | Implemented | [Manual Linux checks](docs/development.md#manual-linux-checks) complete. [Formatting](#format-a-module) and [PlusCal translation](#translate-pluscal) have been available since v0.5.0. |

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
