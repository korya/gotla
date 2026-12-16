# Milestone 5 results

The native checker matched all 86 public acceptance trials, up from 60 at `f8fb0df`. The [approved scope](../../docs/milestones/milestone-5.md#approved-scope) covers eventuality, leads-to, weak fairness and strong fairness. The [comparison with Manyan](#comparison-with-manyan) identifies peak memory as a release risk.

## Scenario coverage

I tested the working tree on an Apple M4 Max running macOS arm64 with Go 1.27.5. Each [acceptance case](../../docs/acceptance.md#run-a-candidate) ran twice in a fresh directory. The suites overlap.

| Suite | Acceptance matches | [Front-end matches](../../docs/development.md#test-the-native-front-end) |
| --- | ---: | ---: |
| Local | 82/82 | 68/68 |
| Public | 86/86 | 78/78 |
| Full | 90/90 | 88/88 |

The [public reference run](../../docs/development.md#run-public-references) validated 216 trials across TLC, Manyan and everystate. The full suite adds two private configurations. Raw evidence stays outside the repository.

The local end-to-end review passed all 105 entries. It counted 45 full-suite scenarios once each, 40 additional cases, one delivery test and 19 shell checks. Several entries exercise the same model through different commands. The shell checks include help, usage errors, piping JSON and refusing an existing output path.

The [CLI regressions](../../cmd/gotla/temporal_test.go) exercise 40 additional scenarios. They distinguish a disabled action from an enabled action that never occurs. They also check rollback between alternatives, imported variables, overlapping actions, delayed triggers, fair subcycles and multiple required cycles. Unsupported formulas and effects stop before model output.

The [independent loop oracle](../../internal/temporal/monitor_test.go) matched all 4,380 two-state cases. It enumerates short paths and tests closing edges directly. The cases include 1,676 with one assumption and 2,704 with two. Separate tests interrupt the analysis and reject invalid witnesses.

### Reproduce a violation

Service becomes available on alternate turns. Weak fairness permits service to wait forever. Strong fairness requires service when it becomes available infinitely often.

```sh
go build -o bin/gotla ./cmd/gotla
bin/gotla check testdata/models/Progress.tla --config testdata/models/WeakFALSE.cfg
bin/gotla check testdata/models/Progress.tla --config testdata/models/StrongFALSE.cfg --json
```

The first command exits 1. The last line identifies the destination of the closing edge.

```text
Violation: ProgressMade (temporal) at Progress.tla:17:17
Init at Progress.tla:5:9
State 1: done = FALSE, turn = TRUE
Tick at Progress.tla:7:9
State 2: done = FALSE, turn = FALSE
Back to state 1
```

The second command exits 0 after four distinct states. Switch with `Stutter.cfg` exercises a different failure. Its initial state repeats forever. [Delivery tests](../../cmd/gotla/temporal_test.go) verify both messages, refusal to overwrite a file and limits just below and at the required state count.

### EWD840

The original project passes all five checks. Removing `WF_vars(System)` in disposable copies makes both temporal checks fail independently. The [negative controls](../../cmd/reference/ewd_test.go) replay each reported behavior, including the closing edge. Run them with the [cached public inputs](../../docs/development.md#test-liveness-and-fairness).

A separate instrumented build counted the graph and reachable monitor states after preparation. It counted each nonempty predecessor entry once per phase. The checker analyzes one property at a time.

| Quantity | Count |
| --- | ---: |
| Initial states | 192 |
| Distinct model states | 302 |
| Generated transitions after initialization | 1,809 |
| Stored edges including one implicit stutter per state | 2,111 |
| Liveness before a trigger | 302 |
| Liveness with an unanswered trigger | 38 |
| TDSpec with the fairness obligation under test | 302 |

The [graph analysis](probes.md) explains repeated edges and the imported specification. Keeping the two Liveness phases separate lets a violation start before the repeating part of the trace.

## Strong fairness

The checker avoids enumerating every combination of strong fairness assumptions. Suppose a strongly connected component contains no transition that takes a required action. A fair loop inside that component must avoid every state where the action is enabled. The [monitor](../../internal/temporal/monitor.go) excludes those states from the repeating suffix and searches again. They remain legal in the prefix.

A one-state development model exposed the cost of trying combinations. Its only transition preserves zero. Twenty strong assumptions each require a different positive assignment, and the property asks to reach one. No fair behavior exists.

| Development implementation | Median wall time over five launches |
| --- | ---: |
| Enumerate combinations | 28.841 ms |
| Refine components | 3.362 ms |

One launch of the second build took 200 ms. Treat these medians as a diagnostic for this constructed case. They do not predict performance on larger graphs.

## Comparison with Manyan

gotla met all four time limits and exceeded all four memory limits then in effect. The two-tool comparison used [`28a0c41`](https://github.com/korya/gotla/commit/28a0c4167971ea9f168b93a5945b63a14a9041ee) and Manyan 0.23.0 on December 15, 2026. Only documentation changes remained in the working tree. The [full release run](../../docs/acceptance.md#run-a-candidate) remains part of Milestone 6.

Both tools agreed on the verdict and distinct state count in every round. They used identical inputs and checks, one worker and five fresh processes each. The driver ran Manyan first in odd rounds and gotla first in even rounds. It measured each process from launch to exit on the same Mac.

| Workload | gotla ms | Manyan ms | Time difference | gotla MiB | Manyan MiB | RSS difference |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 7.429 | 6.623 | +12.2% | 6.234 | 4.391 | +42.0% |
| MCPaxosTiny | 140.693 | 162.458 | -13.4% | 10.688 | 7.219 | +48.1% |
| Private 1 | 10,246.646 | 8,392.424 | +22.1% | 13.234 | 6.297 | +110.2% |
| Private 2 | 5,581.547 | 5,150.691 | +8.4% | 13.391 | 6.141 | +118.1% |

Negative percentages favor gotla. The driver measured wall time and peak resident memory independently. The original comparison used 110% of Manyan’s median peak RSS. The [interim comparison](../milestone-6/probes.md#interim-memory-limit) applies the new limit to the same unrounded medians.

| Workload | Time limit (ms) | Time result | RSS limit (MiB) | RSS result |
| --- | ---: | --- | ---: | --- |
| EWD840 | 8.279 | Pass | 4.830 | Miss |
| MCPaxosTiny | 203.073 | Pass | 7.941 | Miss |
| Private 1 | 10,392.424 | Pass | 6.927 | Miss |
| Private 2 | 6,438.363 | Pass | 6.755 | Miss |

The first EWD840 launch took 202.565 ms for gotla and 27.106 ms for Manyan. Both samples remain in the results. Other activity on the Mac could affect timings. The driver did not filter runs by CPU load.

<details>
<summary>All 40 measurements</summary>

| Workload | Round | gotla ms | Manyan ms | gotla MiB | Manyan MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 1 | 202.565 | 27.106 | 6.188 | 4.438 |
| EWD840 | 2 | 7.429 | 6.177 | 6.281 | 4.391 |
| EWD840 | 3 | 7.313 | 6.660 | 6.172 | 4.359 |
| EWD840 | 4 | 7.587 | 6.623 | 6.234 | 4.391 |
| EWD840 | 5 | 7.386 | 6.557 | 6.312 | 4.391 |
| MCPaxosTiny | 1 | 140.693 | 162.583 | 10.688 | 7.234 |
| MCPaxosTiny | 2 | 139.813 | 161.984 | 10.438 | 7.219 |
| MCPaxosTiny | 3 | 141.019 | 163.172 | 10.406 | 7.266 |
| MCPaxosTiny | 4 | 142.010 | 160.838 | 10.859 | 7.172 |
| MCPaxosTiny | 5 | 139.507 | 162.458 | 10.828 | 7.172 |
| Private 1 | 1 | 10,375.781 | 8,253.318 | 13.594 | 6.281 |
| Private 1 | 2 | 10,163.361 | 8,433.618 | 13.234 | 6.266 |
| Private 1 | 3 | 10,246.646 | 8,340.969 | 12.969 | 6.297 |
| Private 1 | 4 | 10,269.132 | 8,392.424 | 12.844 | 6.297 |
| Private 1 | 5 | 10,023.555 | 8,421.121 | 13.375 | 6.312 |
| Private 2 | 1 | 5,756.246 | 5,135.973 | 13.656 | 6.156 |
| Private 2 | 2 | 5,711.859 | 5,154.546 | 13.594 | 6.156 |
| Private 2 | 3 | 5,581.547 | 5,108.348 | 13.297 | 6.109 |
| Private 2 | 4 | 5,572.292 | 5,150.691 | 13.359 | 6.125 |
| Private 2 | 5 | 5,537.497 | 5,217.793 | 13.391 | 6.141 |

</details>

### Repeat the two-tool comparison

Use the [pinned public inputs and tools](../../docs/development.md#run-public-references) on Apple Silicon. The Go overlay selects the four workloads and two executables in the [comparison test](../../cmd/reference/comparison_test.go). It leaves the candidate, process runner and verdict checks unchanged.

The default command runs the two public workloads. To include the private workloads, set `GOTLA_COMPARE_PRIVATE` to the [external manifest](../../docs/development.md#run-the-full-suite-locally). Keep that manifest and the raw reports local.

```sh
export GOTLA_COMPARE="$(mktemp -d)"
go build -o "$GOTLA_COMPARE/candidate" ./cmd/gotla
python3 - <<'PY'
from pathlib import Path
import os,json
src=Path('cmd/reference/comparison_test.go').resolve()
dest=Path(os.environ['GOTLA_COMPARE'])
s=src.read_text().replace('want := 1','want := 2').replace('want = 3','want = 4')
s=s.replace(' || c.ID == "EWD840-EWD840"','')
s=s.replace('{label: "base"}, {label: "without-membership"}, ','')
assert 'without-membership' not in s and 'EWD840' not in s
(dest/'comparison_test.go').write_text(s)
(dest/'overlay.json').write_text(json.dumps({'Replace':{str(src):str(dest/'comparison_test.go')}}))
PY
go test -overlay "$GOTLA_COMPARE/overlay.json" -count=1 -timeout=30m -v \
    -run '^TestSafetyComparison$' ./cmd/reference
```

The [release procedure](../../docs/acceptance.md#run-a-candidate) also runs TLC and everystate. It rotates all four tools and checks the release thresholds.

## Comparison with the previous gotla build

The [front-end driver](../../docs/development.md#test-the-native-front-end) measured five check invocations per workload with one worker. Each cell gives median wall time in milliseconds and median peak RSS in MiB. The builds ran separately on the same Mac. The baseline stopped before exploring EWD840.

| Workload | `f8fb0df` ms / MiB | Milestone 5 ms / MiB |
| --- | ---: | ---: |
| EWD840 | Incomplete | 8.000 / 6.297 |
| MCPaxosTiny | 173.085 / 10.578 | 143.363 / 10.594 |
| Private 1 | 10,054.086 / 13.250 | 10,320.894 / 13.500 |
| Private 2 | 5,572.835 / 13.422 | 5,677.249 / 13.297 |

The two private medians increased by 2.7% and 1.9%. These separate runs cannot isolate the cause. Milestone 6 must rotate the tools and compare both metrics on each workload against [TLA-006](../../docs/product.md#tla-006-performance).

## Component benchmarks

Enabledness and pair checks allocated nothing in these fixtures. Each result gives the median of five measurements. The graph fixtures use 512 states. The sparse component has 512 edges and the dense component has 32,768. Recording and labeling each handle 512 generated edges and 512 implicit stutters.

```sh
go test -count=5 -run '^$' -bench '^Benchmark(TemporalLower|Enabled|Pair|Record|Label|Monitor|Components|Walk|Loop|LoopJSON|Explore)$' \
    -benchmem -benchtime=100ms ./internal/{compile,eval,temporal,trace,report,search}
```

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| TemporalLower | 2,294 | 6,200 | 40 |
| Enabled | 37.11 | 0 | 0 |
| Pair | 23.42 | 0 | 0 |
| Record | 20,344 | 199,849 | 23 |
| Label | 8,980 | 1,552 | 4 |
| Monitor | 6,334 | 7,776 | 5 |
| Components/sparse | 18,090 | 30,656 | 17 |
| Components/dense | 403,310 | 30,656 | 17 |
| Walk | 6,387 | 18,872 | 23 |
| Loop | 4,487 | 12,888 | 68 |
| LoopJSON | 590.1 | 816 | 14 |
| Explore without temporal checks | 13,413 | 21,632 | 290 |

Safety runs keep the graph recorder off. The short Explore benchmark rose from 12,821 to 13,413 ns/op. I repeated it with eight one-second samples per build, alternating which build ran first. Each operation explores 128 states and 256 edges.

| Build | Median ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `f8fb0df` | 11,035 | 21,632 | 290 |
| Milestone 5 | 11,162.5 | 21,632 | 290 |

The longer comparison shows a 1.2% increase with unchanged allocations. Larger temporal models still need memory for the graph, labels and predecessor tables. A state limit alone cannot bound that cost.
