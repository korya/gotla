# Integrated interpreter performance

The integrated checker cut wall time by more than half on all three measured workloads. Each workload met the [timing limit](../../docs/product.md#tla-006-performance). All three exceeded the memory limit. The fourth release workload, EWD840, still requires fairness.

## Comparison with the PR base

The baseline is [PR #7](https://github.com/korya/gotla/pull/7) before the direct-loop experiments. The integrated checker is the default Go build from [PR #9](https://github.com/korya/gotla/pull/9). Both ran alongside Manyan 0.23.0 in a separate three-build session. Negative percentages indicate less time or memory for new gotla.

Each measured source tree matches its corresponding commit on `master`. Use the merged revisions to reproduce the comparison.

| Build | At measurement | Equivalent source on master |
| --- | --- | --- |
| Old gotla | `952b716` | [`43e96ce`](https://github.com/korya/gotla/commit/43e96ced35d1d058da239371d1594d93f896b14a) |
| New gotla | `93e46fa` | [`318f7e9`](https://github.com/korya/gotla/commit/318f7e9c7c7e21adf389249b1a0ba132cc2d0e95) |

### Median wall time in milliseconds

| Workload | Old gotla | New gotla | Manyan | New vs old | New vs Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 365.895 | 141.804 | 165.376 | -61.2% | -14.3% |
| Private 1 | 21,100.003 | 9,812.953 | 8,405.063 | -53.5% | +16.8% |
| Private 2 | 12,414.714 | 5,242.648 | 5,045.727 | -57.8% | +3.9% |

### Median peak RSS in MiB

| Workload | Old gotla | New gotla | Manyan | New vs old | New vs Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.438 | 10.563 | 7.188 | +1.2% | +47.0% |
| Private 1 | 13.359 | 13.453 | 6.266 | +0.7% | +114.7% |
| Private 2 | 13.984 | 13.359 | 6.141 | -4.5% | +117.6% |

### Measurement details

Each timing and memory entry reports a median over five fresh processes. Wall time includes startup, preparation and the full safety check. Peak RSS measures resident memory for the process. We computed differences from unrounded medians.

- Apple M4 Max, macOS, Go 1.27.5, December 15, 2026. Each checker used one worker.
- Odd rounds ran old gotla, new gotla and Manyan. Even rounds reversed that order. The processes ran serially.
- Each model used identical inputs and requested checks. All three builds agreed on verdicts and state counts. Both gotla builds produced identical standard output.
- The harness waited for 50% host idle over roughly three seconds before launch. A trial required at least 45% idle during execution or in a surrounding window for short trials. It discarded eight busy attempts, six for old gotla and one each for new gotla and Manyan.

<details>
<summary>All 45 accepted observations</summary>

| Workload | Round | Old ms | New ms | Manyan ms | Old MiB | New MiB | Manyan MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 1 | 532.640 | 331.040 | 173.520 | 10.047 | 10.531 | 7.188 |
| MCPaxosTiny | 2 | 339.140 | 142.429 | 166.501 | 10.719 | 10.703 | 7.188 |
| MCPaxosTiny | 3 | 338.213 | 141.573 | 165.376 | 10.578 | 10.609 | 7.172 |
| MCPaxosTiny | 4 | 365.895 | 141.804 | 162.310 | 10.344 | 10.313 | 7.250 |
| MCPaxosTiny | 5 | 369.225 | 140.853 | 164.981 | 10.438 | 10.563 | 7.234 |
| Private 1 | 1 | 20,906.678 | 9,707.472 | 8,212.293 | 13.438 | 13.453 | 6.266 |
| Private 1 | 2 | 20,713.494 | 9,812.953 | 8,450.439 | 13.531 | 13.406 | 6.266 |
| Private 1 | 3 | 21,100.003 | 9,728.855 | 8,792.463 | 13.359 | 13.703 | 6.094 |
| Private 1 | 4 | 21,160.438 | 10,132.640 | 8,405.063 | 13.141 | 13.281 | 6.266 |
| Private 1 | 5 | 21,735.138 | 9,874.053 | 8,396.104 | 12.641 | 13.750 | 6.266 |
| Private 2 | 1 | 12,652.285 | 5,338.665 | 5,085.307 | 13.984 | 13.609 | 6.172 |
| Private 2 | 2 | 12,528.420 | 5,241.226 | 5,065.137 | 13.891 | 13.375 | 6.188 |
| Private 2 | 3 | 12,414.714 | 5,272.072 | 5,025.497 | 14.109 | 13.172 | 6.094 |
| Private 2 | 4 | 12,311.476 | 5,211.859 | 5,045.727 | 13.547 | 13.359 | 6.094 |
| Private 2 | 5 | 12,280.301 | 5,242.648 | 5,041.493 | 14.078 | 13.328 | 6.141 |

</details>

### Repeat the comparison

Use the [pinned tools](../../docs/development.md#run-public-references) on an Apple Silicon Mac. Run these commands at the repository root to compare the two default builds and Manyan. The test overlay removes the separate membership control from the development harness. It leaves the checkout unchanged.

```sh
export GOTLA_COMPARE="$(mktemp -d)"
mkdir "$GOTLA_COMPARE/old" "$GOTLA_COMPARE/new"
git archive 43e96ce | tar -x -C "$GOTLA_COMPARE/old"
(cd "$GOTLA_COMPARE/old" && go build -o "$GOTLA_COMPARE/base" ./cmd/gotla)
git archive 318f7e9 | tar -x -C "$GOTLA_COMPARE/new"
(cd "$GOTLA_COMPARE/new" && go build -o "$GOTLA_COMPARE/candidate" ./cmd/gotla)
python3 - <<'PYTHON'
import json, os
from pathlib import Path
directory = Path(os.environ["GOTLA_COMPARE"]).resolve()
test = Path("cmd/reference/comparison_test.go").resolve()
original = test.read_text()
line = next(s for s in original.splitlines() if "runs := []series" in s)
replacement = 'runs := []series{{label: "base"}, {label: "candidate"}, {label: "manyan"}}'
overlay = directory / "comparison_test.go"
overlay.write_text(original.replace(line, replacement))
config = {"Replace": {str(test): str(overlay)}}
(directory / "three.json").write_text(json.dumps(config))
PYTHON
go test -overlay "$GOTLA_COMPARE/three.json" -count=1 -timeout=30m -v -run '^TestSafetyComparison$' ./cmd/reference
unset GOTLA_COMPARE
```

The command runs MCPaxosTiny. To include the private workloads, set `GOTLA_COMPARE_PRIVATE` to the [local manifest](../../docs/development.md#run-the-full-suite-locally) for the test process. The commands reproduce the build selection and trial order. The local measurement session also monitored CPU activity and retried busy trials.

## Earlier six-build experiment

The integrated checker beat the intermediate direct-loop build on all three models. Elapsed time fell by **52.6% on MCPaxosTiny, 47.6% on Private 1 and 52.7% on Private 2**. It won all 15 matched rounds. Against Manyan the same executable took **15.1% less time, 18.2% more time and 4.7% more time**, respectively.

All three measured safety workloads meet the revised [wall-time limit](../../docs/product.md#tla-006-performance). The same samples passed on two workloads under the previous 10% allowance. Private 1 now passes with 489 ms to spare. Peak RSS still exceeds the 110% limit on all three, and EWD840 still requires fairness. The release criterion remains open.

| Workload | Manyan median | Integrated median | Maximum time | Time to spare |
| --- | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 168.016 ms | 142.598 ms | 210.020 ms | 67.423 ms |
| Private 1 | 8.311 s | 9.822 s | 10.311 s | 0.489 s |
| Private 2 | 5.094 s | 5.333 s | 6.368 s | 1.034 s |

The allowance is the smaller of 25% of Manyan's median and 2 seconds. Only Private 1 reaches the two-second cap. Values are rounded after comparison.

### Implementation

The CLI now uses the [execution plan](../../docs/architecture.md#3-compile-once-and-enumerate-successors) in a standard Go build. The planner selects eligible lookup and comparison paths, finds independent prefixes of existential predicates, and records which inputs can safely key cached values. It specializes only a two-clause filter comparing fields of the bound record with literals or locals. Checks keep their source locations and left-to-right evaluation order. Worker-local storage contains the lookup hints, completed values and per-source predicate results.

Inner loops check cancellation on the first poll and every 32 polls thereafter. Action steps, recursive calls and model output still check immediately. The original evaluator remains the comparison control in tests. The implementation builds on the [composite experiments](composite-experiments.md) and [dispatch experiments](dispatch-experiments.md). It needs no model-specific build, additional toolchain at runtime or CLI flags.

### Whole-process medians

The [90 accepted measurements](data/interpreter-samples.csv) cover complete one-worker safety checks, including startup, loading, preparation and exploration. The two tables give independent medians over five rounds. These builds were measured together. The labels in the first column identify the corresponding CSV rows.

| Build | Configuration | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `direct` | Pre-integration CLI | 301.093 ms | 18.741 s | 11.265 s |
| `base` | Previous tuned interpreter | 192.496 ms | 12.802 s | 8.169 s |
| `fp` | Fusion and batching prototype | 149.976 ms | 9.416 s | 5.086 s |
| `candidate` | Integrated default | 142.598 ms | 9.822 s | 5.333 s |
| `pgo` | Integrated with synthetic Go profile | 142.053 ms | 9.781 s | 5.306 s |
| `manyan` | Manyan 0.23.0 | 168.016 ms | 8.311 s | 5.094 s |

The integrated CLI beat the earlier fusion and batching prototype by 4.9% on MCPaxosTiny. It took 4.3% and 4.9% longer on the private workloads. The difference was consistent in every paired round. Median CPU time also rose by 4.2% and 3.7% on the private workloads. Several implementation details changed together, including dispatch selection, dependency analysis and the narrower filter path. This comparison cannot attribute the difference to any one change.

The profile-guided build saved 0.4–0.5% at the median and won eight of 15 matched rounds against the default. Keep ordinary `go build` as the default. Evaluate the extra profile maintenance only if a representative training workload yields a repeatable improvement.

### Peak RSS in MiB

| Build | Configuration | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `direct` | Pre-integration CLI | 10.594 | 13.391 | 14.031 |
| `base` | Previous tuned interpreter | 10.750 | 13.297 | 13.734 |
| `fp` | Fusion and batching prototype | 10.391 | 13.906 | 13.750 |
| `candidate` | Integrated default | 10.672 | 13.266 | 13.234 |
| `pgo` | Integrated with synthetic Go profile | 10.422 | 13.016 | 13.359 |
| `manyan` | Manyan 0.23.0 | 7.234 | 6.266 | 6.141 |

## Cancellation and correctness

The default build returned a median of 1.396 µs after cancellation. Across [100 trials per integrated build](data/interpreter-cancellation.csv), the default reached 6.041 µs at the 95th percentile and 26.250 µs at maximum. The profiled build measured 1.417, 5.875 and 23.958 µs.

A separate goroutine canceled an active two-bound existential scan. The measurement begins just before calling the cancel function and ends when the evaluator returns. This test does not bound Ctrl-C latency for a whole CLI process. A short expression may finish before the next scheduled poll.

Both integrated builds matched the previous tuned control on 186 cases. These covered 108 generated cases, 20 edge cases, 32 composite cases and 26 guard and quantifier cases. All 86 public captures matched after normalizing a randomized filename in one write-error case. Only 60 of 86 meet the acceptance criteria. The same 26 gaps remain.

Local checks included the full Go race suite, `go vet ./...` and `go run ./cmd/checkci`. The CLI tests also compare the planned worker with the ordinary evaluator, including errors, events and traces.

## Method for the six-build experiment

- Apple M4 Max, macOS, Go 1.27.5 and pinned Manyan 0.23.0 on December 15, 2026. The working tree was based on `952b716`. The direct-loop baseline includes the changes described in [quantified predicates](quantified-predicates.md). The earlier tuned and fusion builds are the same executables used in the preceding dispatch comparison.
- Build the default with `go build -o bin/gotla ./cmd/gotla`. The optional profile comparison used the same source with `-pgo` pointing to the earlier synthetic Go profile. The default executable matched the measured binary byte for byte. The SHA-256 digest was `29b8628bb2b0b8893669bb1bb984e64fe972b33481a6b057791e875429582b25`.
- The [development harness](../../docs/development.md#compare-safety-implementations) used a local test overlay to select six builds and log individual CPU and wall times. The checker binaries ran serially, with the order reversed every round. The harness waited for at least 50% host idle over roughly three seconds and rejected 13 busy trials below the 45% threshold. Short trials used a surrounding window. The CSV reports approximately two seconds around each short check. The comparison checked binary digests, model identities, requested checks, matching verdicts and state counts, per-tool output against earlier captures and non-overlap.
- Private inputs and identifiers stay local. The comparison covers the three matching safety workloads. EWD840 requires fairness. These results do not establish liveness, fairness, performance with multiple workers or full TLA+ compatibility.
