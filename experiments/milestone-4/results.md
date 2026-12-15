# Milestone 4 results

The native checker passes all 58 focused safety trials on unchanged projects. It finishes the three safety workloads and misses the [performance target](../../docs/product.md#tla-006-performance) on each one. The remaining 26 full acceptance trials require liveness or fairness.

## What changed

Use the [Counter commands](../../README.md#try-it) to see the distinction between state and transition checks. The counter reaches states 0, 1 and 2. Report observes each state once. NoWrap fails on the final step from 2 back to 0. A search that checks only new states would miss this failure.

```mermaid
flowchart LR
    A["0"] --> B["1"] --> C["2"]
    C -->|"NoWrap fails"| A
```

The diagnostic points to NoWrap at `Counter.tla:8:13`. The trace identifies the generating Next expression at `Counter.tla:5:12`. Combined reports the same failure with Bounded and deadlock still pending. In Clip, the constraint excludes state 1 from the queue. The step to 1 still prevents deadlock and can fail either Small or Stay.

The [CLI scenarios](../../cmd/gotla/finite_test.go) also exercise nested substitutions, finite functions and collections, recursive operators, repeated calls and ordered model output. One test changes the underlying state while preserving a derived function. Its companion changes the function and has to fail on the offending step. Separate tests check that a failed insertion leaves the borrowed candidate intact and that a repeated state at capacity still succeeds.

## Acceptance

I used the [candidate commands](../../docs/acceptance.md#run-a-candidate) on macOS arm64 on December 14, 2026. The build used Go 1.27.5 and local changes over `3671ee1`. The candidate SHA-256 starts with `baf1a5d5053f`. The [earlier experiments](probes.md) used the same source tree before these changes.

| Gate | Passing trials | Interpretation |
| --- | ---: | --- |
| Focused safety | 58/58 | 22 model cases and seven CLI scenarios, twice each |
| Front end | 68/68 local, 78/78 public, 88/88 full | Binding facts and expected process outcomes, including explicit deferrals |
| Local acceptance | 58/82 | Four Mixed, six Progress, Quiet and Switch-Stutter cases remain, twice each |
| Public acceptance | 60/86 | Adds two successful MCPaxosTiny checks and two deferred EWD840 checks |
| Full acceptance | 64/90 | Adds two successful checks for each external configuration |

All three unfiltered acceptance commands exit 1. Each deferred trial reports `unsupported:fairness` for Mixed, Progress and EWD840 or `unsupported:temporal` for Quiet and Switch-Stutter. The front-end comparison requires the complete pending list. Those incomplete outcomes still count as failures for release.

The focused gate also checks the raw ordered events and source steps. The [reference tests](../../cmd/reference/safety_test.go) deliberately corrupt a location, drop an edge, add a completed check and duplicate, reorder or omit events. Independent replay checks the state sequence. The [output contract](../../docs/acceptance.md#provisional-cli-contract) bounds both text and JSON using the encoded size of the JSON array.

### Reproduce the local checks

Run these commands from the repository root with Go 1.27. The finite CLI test adds 33 scenarios, including the event budget and output delivery. The coverage command measures instrumented Go statements. Standalone child processes have separate execution and their own output assertions.

```sh
go test -count=1 -run '^TestSafetyCLI$' ./cmd/reference
go test -count=1 -run '^TestFiniteCLI$' ./cmd/gotla
go run ./cmd/checkci
go test -race -count=1 ./...
go test -count=1 -coverpkg=./... -coverprofile="$TMPDIR/gotla-coverage.out" ./...
go tool cover -func "$TMPDIR/gotla-coverage.out"
```

The package checks passed on arm64 and under amd64 emulation on the same Mac. Race detection, `go vet` and workflow linting passed. Repository-wide statement coverage was 81.7%.

## Development comparisons

I compared the same checks with one worker on an Apple M4 Max with 128 GiB of memory. Each series used five fresh processes per tool, alternating which tool ran first. The table gives separate medians for wall time and peak resident memory. Each ratio divides gotla by Manyan 0.23.0. At the time of this experiment, the release target was at most 1.10 for both ratios on every workload.

| Workload | gotla ms | Manyan ms | Time ratio | gotla MiB | Manyan MiB | RSS ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Counter-Bounded | 3.635 | 3.998 | 0.91 | 4.969 | 3.250 | 1.53 |
| MCPaxosTiny | 1,409.392 | 160.060 | 8.81 | 12.109 | 7.188 | 1.68 |
| Private 1 | 25,358.090 | 8,147.401 | 3.11 | 16.766 | 6.250 | 2.68 |
| Private 2 | 13,492.348 | 5,030.015 | 2.68 | 16.203 | 6.125 | 2.65 |

Counter is a development control. The [standard probe](../../docs/development.md#compare-counter-during-development) reran TLC first. Its previous gotla result was [3.600 ms and 4.89 MiB](../milestone-3/results.md#first-complete-comparison-with-manyan).

For the three safety workloads I used a temporary local driver with the existing process runner, `analyze` and `compare.Summarize`. The driver used the reviewed TLC expectations. It checked the workload identity, configured checks, invocation, verdict, count and normalized output before including each measurement. All 30 samples qualified for these development medians. MCPaxosTiny finished the invariant, refinement and deadlock checks on 3,921 distinct states.

Some runs overlapped local development checks. Treat the numbers as development evidence. EWD840 still needs fairness. The [release procedure](../../docs/development.md) requires all four workloads. The shipped probe remains restricted to Counter and the development captures stay outside release reports.

## Repeated evaluation in Paxos

A separate diagnostic run isolated the cost of checking that Paxos implements Voting. I used temporary configurations that varied the requested checks on MCPaxosTiny. All runs explored 3,921 distinct states with one worker. Each cell is the median of five launches.

| Checks enabled | gotla ms | Manyan ms |
| --- | ---: | ---: |
| Exploration and deadlock | 54.76 | 26.60 |
| Add only the invariant | 128.04 | 42.53 |
| Add only the refinement | 1,388.86 | 147.55 |
| Both checks and deadlock | 1,463.99 | 165.50 |

The refinement reads a function called `votes` derived from the message set. The checker constructed that function 662,354 times. A temporary experiment reused its value within each predicate evaluation, keeping the two states separate. Constructions fell to 50,893 and expression evaluations fell from 169,812,926 to 33,778,490.

With counters removed, five alternating runs gave a median of 1,521 ms for the baseline and 369 ms with reuse. Both produced the same complete JSON result. This experiment targeted one expression outside the repository. It establishes the opportunity on this model. [Milestone 4.5](../../docs/plan.md#45-reduce-repeated-evaluation-before-liveness) will test a general implementation across all three safety workloads.

## Where time and space go

In a separate instrumented MCPaxosTiny run, expression evaluation accounted for about 20% of CPU samples directly. Bounded quantification appeared on about 69% of sampled stacks. These figures overlap. The run used 1,076 expression instructions, 55 generation instructions and 142 local slots. Profiling should start with repeated evaluation of quantified predicates and the temporary values created by each candidate.

| Allocation in the instrumented run | Reserved bytes |
| --- | ---: |
| Four-slot state blocks | 130,560 |
| State hash index | 32,768 |
| 4,055 retained composite values and their item arrays | 507,856 |
| Reusable scratch entries, item arrays and normalization buffer | 103,504 |

The first three rows total about 171 bytes per distinct state. These are backing array capacities. They exclude the composite hash map, parent links, compiled program, slice headers outside the arrays and Go runtime overhead. The scratch figure covers the arrays still reserved after exploration. Total process memory also includes temporary allocations and runtime pages.

## Independent benchmarks

I repeated nine shared workloads on `3671ee1` and this build in five alternating pairs. Each sample used a 250 ms benchmark duration. The table reports medians. The Counter benchmarks start with a compiled program and include worker and store creation.

| Operation | Milestone 3 ns | Milestone 4 ns | Bytes before → after | Allocations before → after |
| --- | ---: | ---: | ---: | ---: |
| Parse configuration | 1,426 | 1,523 | 2,208 → 2,720 | 8 → 12 |
| Bind configuration | 478.2 | 532.5 | 952 → 1,464 | 9 → 10 |
| Lower six instructions | 419.9 | 504.6 | 1,100 → 1,260 | 16 → 16 |
| Enumerate scalar Next | 16.44 | 24.79 | 0 → 0 | 0 → 0 |
| Check one safety predicate | 4.619 | 4.904 | 0 → 0 | 0 → 0 |
| Explore 128 scripted states | 10,897 | 11,042 | 21,632 → 21,632 | 290 → 290 |
| Render an incomplete result | 65.55 | 68.60 | 192 → 192 | 1 → 1 |
| Counter with exact rows | 385.2 | 478.1 | 912 → 984 | 15 → 15 |
| Counter with test packing | 301.8 | 381.6 | 640 → 712 | 13 → 13 |

Scalar Next slowed by about 51% and the complete in-process Counter by about 24%. The scalar path still allocates nothing per transition. The extra work includes evaluator error handling and continuation dispatch. Moving local bindings and cached constants out of the basic worker reduced the first expanded Counter run from 1,192 to 984 bytes. The additional configuration allocations include typed literal structure and the pass that applies assignments before selecting checks.

For new workloads I used five 100 ms samples with `-benchmem`. The [workload registry](../../internal/testcheck/workloads.json) identifies the independent benchmark for each operation.

| Operation | ns/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Lower two constraints through nested substitutions | 1,263 | 3,276 | 24 |
| Compare one argument across a state pair | 21.17 | 0 | 0 |
| Build a set and tuple, then select a member | 30.38 | 0 | 0 |
| Promote 256 nested states | 48,817 | 107,360 | 562 |
| Revisit a nested state at capacity | 57.31 | 0 | 0 |
| Capture 4,096 single-digit events | 18,171 | 32,792 | 2 |
| Capture and encode 1,024 record events | 76,091 | 33,115 | 7 |
| Reconstruct 32 tuple states | 4,331 | 13,632 | 131 |

Promotion retained 512 distinct values and used two scratch values at a time. Each row had 56 bytes of logical word data before metadata and indexes. The duplicate benchmark reuses one borrowed row. It retained exactly two values across all iterations.

[Milestone 4.5](../../docs/plan.md#45-reduce-repeated-evaluation-before-liveness) addresses repeated evaluation before Milestone 5 adds liveness and fairness. Keep the safety cases and independent benchmarks running while adding graph storage. The [compatibility limits](../../docs/development.md#compatibility-limits) still apply.
