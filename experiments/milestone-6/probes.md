# Milestone 6 memory and release probes

All four recorded workloads fit the interim memory budget. The [blueprint](../../docs/milestones/milestone-6.md) prioritizes qualifying the packaged binary on the same workloads.

## Interim memory limit

The [interim TLA-006 ceiling](../../docs/product.md#tla-006-performance) is 2.5 times Manyan’s median peak RSS on each workload. I recalculated the limits from the original byte measurements for [Milestone 5](../milestone-5/results.md#comparison-with-manyan). These are the same five runs per tool, with no change to the timing rule.

| Workload | gotla bytes | Manyan bytes | Maximum bytes | Maximum MiB | Headroom MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 6,537,216 | 4,603,904 | 11,509,760 | 10.977 | 4.742 |
| MCPaxosTiny | 11,206,656 | 7,569,408 | 18,923,520 | 18.047 | 7.359 |
| Private 1 | 13,877,248 | 6,602,752 | 16,506,880 | 15.742 | 2.508 |
| Private 2 | 14,041,088 | 6,438,912 | 16,097,280 | 15.352 | 1.961 |

At 2×, Private 1 exceeded its ceiling by 0.641 MiB and Private 2 by 1.109 MiB. At 2.25×, Private 2 would have 0.426 MiB to spare. The 2.5× ceiling gives it 1.961 MiB. Continue reporting both absolute peaks and ratios so a rising footprint stays visible.

## Setup

I used `cfea2d5`, Go 1.27.5 and an Apple M4 Max on macOS arm64. The four workloads came from the [public and local manifests](../../docs/development.md#run-the-full-suite-locally). I used local copies and checked file hashes. Private inputs, profiles and raw output stayed outside the checkout.

These are diagnostic screens. The historical 110% limits below refer to the [original comparison](../milestone-5/results.md#comparison-with-manyan). Only a new five-round comparison with equivalent completed checks can qualify a build.

## Peak resident memory by stopping point

Each entry below gives median peak RSS in MiB over three fresh processes. I used temporary Go overlays and the same model arguments as `internal/conformance/adapter/prepare.go:12–19`. For each stage I ran a separate process and exited with code 72 at the indicated boundary. I read maximum resident set size from macOS `/usr/bin/time -l` and divided bytes by 1,048,576.

| Model | After binding | After lowering | Before search | Earlier limit |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 5.484 | 5.766 | 5.891 | 4.830 |
| MCPaxosTiny | 6.406 | 6.859 | 7.016 | 7.941 |
| Private 1 | 5.906 | 11.250 | 12.844 | 6.927 |
| Private 2 | 5.797 | 11.250 | 12.766 | 6.755 |

Use the returns from `Bind` and `Lower` in [check.go](../../internal/app/check/check.go) and the call immediately before [search.Explore](../../cmd/gotla/main.go). The last point includes planning, worker setup and initial safety preparation. Each peak covers the entire process up to that point. Subtracting columns cannot identify the live size of a data structure.

A separate control used the stock CLI with `--max-states 1`. All four workloads returned incomplete. Stripping symbols with `-trimpath -ldflags="-s -w"` changed the two private medians by less than 0.1 MiB.

| One-state limit | Stock | Stripped | GOGC=25 | GOGC=25 and GOMAXPROCS=1 |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 5.875 | 5.828 | 6.562 | 5.812 |
| MCPaxosTiny | 7.172 | 7.109 | 8.500 | 7.438 |
| Private 1 | 12.875 | 12.781 | 11.969 | 11.219 |
| Private 2 | 12.594 | 12.531 | 12.156 | 11.047 |

## Can allocation size alone solve compilation?

Both private lowering peaks fit the interim limits even without exact sizing. The experiment stops before planning and search. It cannot establish the peak for an entire check.

I counted emitted instructions, then reserved exactly that many instructions and locations before the first append in `internal/compile/lower.go:56–66`. A second control also omitted instruction locations. Both controls exited after lowering. Omitting locations breaks diagnostics and cannot ship.

| Median peak MiB over five runs | Same probe, original growth | Exact capacity | Exact, no locations | Exact, no locations, GOMAXPROCS=1 |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 5.750 | 5.516 | 5.531 | 4.875 |
| MCPaxosTiny | 6.859 | 6.656 | 6.688 | 6.000 |
| Private 1 | 11.234 | 10.062 | 9.531 | 8.094 |
| Private 2 | 11.188 | 10.156 | 9.500 | 8.000 |

Each private compilation produced over 31,000 instructions from fewer than 1,900 distinct source locations. Grouping by the complete instruction and its location still left over 24,000 unique pairs per model. Equal source positions alone cannot establish equivalent bindings. Count repeated operator expansions by scope and mode before designing shared code.

## What still allocates?

I collected one allocation profile per completed check in separate builds. I set `runtime.MemProfileRate` to one before running the CLI and collected the profile after a final collection. I inspected allocation volume with `go tool pprof -alloc_space`. I excluded diagnostic bookkeeping in the probe itself. Cumulative allocations can reuse the same pages.

- Private profiles attributed about 2.5 MiB to two growth sites and about 1 MiB to cloning the instruction slice. Inspect [lowering](../../internal/compile/lower.go) and [plan rewrites](../../internal/optimize/plan.go).
- MCPaxosTiny allocated about 1.18 MiB at the two union appends in [sets.go](../../internal/eval/sets.go). Promotion in [Pool.Keep](../../internal/value/pool.go) accounted for about 1 MiB directly.
- The [object cache](../../internal/eval/objects.go) allocated 640 KiB on each of these three workloads. EWD840 allocated about 229 KiB while recording the graph. EWD840 already exceeded the earlier limit after binding.

### MCPaxosTiny alternatives

Writing the union directly into a scratch set reduced peak RSS in this sample. I replaced the two appends with one `Pool.Alloc`, two copies and `FinishSet`. The cache experiment changed `objectBits` from 14 to 11, reducing both slots and the linked promotion budget. I ran the four variants in the order below and reversed that order on even rounds.

| Five runs each | Median peak MiB | Median elapsed ms including wrapper |
| --- | ---: | ---: |
| Stock | 10.516 | 140.944 |
| Direct union | 9.859 | 138.067 |
| Smaller cache | 10.109 | 148.720 |
| Both | 9.641 | 147.855 |

All 20 processes returned zero and identical JSON. Elapsed times include the timing wrapper and process launch from Python. Small differences need confirmation with the direct runner. The combined result exceeded the original 7.941 MiB ceiling. Even the stock build fits the revised 18.047 MiB budget.

### Runtime scheduling

Restricting Go to one logical processor reduced peak RSS in this screen. `GOMAXPROCS=1` limits simultaneous Go execution. The checker used one model worker in both variants.

| Completed checks | Default MiB | GOMAXPROCS=1 MiB | Runs per variant |
| --- | ---: | ---: | ---: |
| EWD840 | 6.234 | 5.609 | 3 |
| MCPaxosTiny | 10.906 | 9.312 | 3 |
| Private 1 | 13.344 | 11.906 | 1 |
| Private 2 | 13.344 | 12.953 | 1 |

These are medians for public models and individual samples for the private ones. All processes reported a pass. No result reached its earlier limit. The stock help command had a median peak of 4.469 MiB over five launches. A small Counter check reached 5.203 MiB. Treat both as controls, since different code paths touch different pages.

## Release checks

Local archive tests preserved the binary byte for byte. I built the CLI with the documented Go command, archived it as `gotla` in a gzip-compressed tar file and extracted it into a path containing spaces. The local acceptance driver passed 82/82 trials against that file. I repeated the test with a ZIP containing only the executable. The extracted ZIP copy retained execute permission and passed 82/82 trials.

The binary reported an ad hoc signature. The experiment does not establish distribution signing, a clean machine or release readiness.

A synthetic comparison exposed a gap in the release helper. I reused `synthetic()` from [compare_test.go](../../internal/conformance/compare/compare_test.go) with a temporary test overlay. For one workload I gave Manyan a reviewed exception for four states and changed all five Manyan observations to match. The gotla observations still reported three states. I also changed only the requested checks on a copy of the original case.

```text
3 vs 4 distinct states with a reviewed exception, release error = <nil>
case identity preserved after changing requested checks = true
```

The helper accepted that synthetic comparison. This tests the helper in isolation. The historical measurements used matching counts. The release decision needs a common expected result and an independently frozen list of checks.

The existing release tests passed at this revision. `TestRegenerateMeasurement` also demonstrates why a successful baseline command cannot certify a release. It accepts a valid reference-only report without a candidate.

```sh
go test -count=1 -run '^Test(Release|RegenerateMeasurement|CandidateMeasurement)$' ./cmd/reference ./internal/conformance/compare
```

[Post-merge CI](https://github.com/korya/gotla/actions/runs/49667970730) passed package checks. The public job never acquired an arm64 runner. GitHub reported capacity constraints. A cancelled job supplies no comparison evidence.
