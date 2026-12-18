# Integrated temporal graph storage

See the [comparison with remote master and Manyan](review.md) for the post-merge baseline at `5726d77`.

The integrated checker cut median peak RSS by 83.8% on SpanTreeTest5Nodes. Both builds finished in about 13.7 seconds. The single million-state run of EWD998Chan used 88.7% less peak memory. These reductions come from the production storage layout described in the [architecture guide](../../../docs/architecture.md#5-find-fair-counterexamples). See the [original experiments](README.md) for the effect of each change separately.

The [implementation](../../../internal/temporal/graph.go) uses 16-byte vertex records and 8-byte transitions on this Mac. Only the first block of each array grows by copying. It starts with four records. Once it reaches 2,048, subsequent blocks have a fixed size. The monitor and witness replay both read transitions by local index. The graph keeps the actual target for a merged VIEW transition. Label rows share flat arrays allocated after safety exploration.

## Whole processes

Each value is the median of the stated number of runs. These earlier builds used `31b3d8d` and `30b5e31` before the branch rebase. Their trees match `a37b893` and `141fbec` respectively. Manyan is 0.23.0. The [raw measurements](integrated.csv) include exit codes and a prefix of the SHA-256 digest of standard output.

| Model | Build | Runs | CPU s | Elapsed s | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| SpanTreeTest5Nodes | Base | 5 | 13.8011 | 13.6819 | 465.64 |
| SpanTreeTest5Nodes | Candidate | 5 | 13.6377 | 13.6675 | 75.38 |
| EWD998Chan | Base | 1 | 78.5560 | 79.6414 | 896.06 |
| EWD998Chan | Candidate | 1 | 79.5926 | 79.8070 | 101.50 |
| YoYoAllGraphs | Base | 5 | 0.9861 | 0.9867 | 29.12 |
| YoYoAllGraphs | Candidate | 5 | 0.9774 | 0.9801 | 18.92 |
| YoYoAllGraphs | Manyan | 5 | 0.6123 | 0.6229 | 35.38 |
| EWD998Chan-N2 | Base | 5 | 0.6734 | 0.6730 | 15.44 |
| EWD998Chan-N2 | Candidate | 5 | 0.6704 | 0.6717 | 11.06 |
| EWD998Chan-N2 | Manyan | 5 | 0.2583 | 0.2634 | 8.34 |

- **SpanTreeTest5Nodes** passed with 410,112 states. Both gotla builds completed TypeOK, Liveness and Safety. Manyan previously [exceeded the 35-second probe deadline](README.md#manyan-comparison). We have no matching time for it.
- **EWD998Chan** at `N = 3` stopped at one million distinct states in each build. Both returned exit 2 with TypeOK and EWD998Spec pending. This single pair measures graph construction. It excludes labeling and cycle analysis. Manyan lacks the matching state limit.
- **YoYoAllGraphs** passed with 26,731 distinct states. The requested checks include three invariants and Liveness.
- **EWD998Chan-N2** is a temporary copy of EWD998Chan with only `N = 3` changed to `N = 2`. All three tools completed with 7,150 states. This smaller input has its own result and gives no verdict for the larger model.

Manyan was faster on both comparable workloads. Gotla used less memory than Manyan on YoYoAllGraphs and more on the two-node EWD998Chan. The elapsed times exceed the 25% allowance if applied to these two examples. These temporal measurements are separate from the four safety workloads in [TLA-006](../../../docs/product.md#tla-006-performance).

## Correctness

All 90 full acceptance trials and 82 local trials passed. Package checks, vet, formatting, the release checks and focused race tests passed. For each workload the candidate had to return byte-identical JSON to the base. No capped search received credit for a completed check under [TLA-003](../../../docs/product.md#tla-003-incomplete-runs).

The new [CLI scenarios](../../../cmd/gotla/temporal_test.go) check progress under weak fairness across 4,097 choices and a property that fails only on the last choice. The latter trace goes from 0 to 4,097 and stutters there. Separate tests check projected loops whose only fair closing transition falls just before, on or after a block boundary. They verify the concrete action and target and reject replay through a neighboring edge. These cases exercise [TLA-013](../../../docs/product.md#tla-013-progress-under-fairness-assumptions) and [TLA-015](../../../docs/product.md#tla-015-liveness-traces).

Two [YoYoAllGraphs controls](README.md#manyan-comparison) check for missed violations. With `Liveness == <>FALSE`, both builds returned the same 11-state trace with a loop at state 11. Removing weak fairness instead produced identical 10-state traces with a loop at state 10. All four runs exited 1.

## Component benchmarks

Medians of three 250 ms runs. Recording uses a ring with one generated edge and one implicit stutter per vertex. TinyRecord, Record and BlockRecord cover 1, 512 and 4,097 vertices respectively. Only the candidate has the two new sizes. Each FairGraph suffix counts bound actions on the 512-state ring.

| Benchmark | Base ns/op | Base B/op | Base allocs/op | Candidate ns/op | Candidate B/op | Candidate allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| TinyRecord | — | — | — | 52 | 152 | 5 |
| Record | 15,646 | 199,849 | 23 | 6,292 | 32,728 | 20 |
| BlockRecord | — | — | — | 42,447 | 229,817 | 34 |
| Label | 9,962 | 1,552 | 4 | 7,369 | 1,552 | 4 |
| FairGraph/label/1 | 10,744 | 2,064 | 4 | 7,949 | 2,064 | 4 |
| FairGraph/monitor/1 | 38,394 | 61,400 | 45 | 45,985 | 61,400 | 45 |
| FairGraph/label/8 | 28,998 | 13,072 | 4 | 24,503 | 13,072 | 4 |
| FairGraph/monitor/8 | 42,335 | 61,400 | 45 | 50,517 | 61,400 | 45 |
| FairGraph/label/65 | 183,516 | 114,776 | 4 | 164,973 | 114,776 | 4 |
| FairGraph/monitor/65 | 81,821 | 61,688 | 47 | 93,250 | 61,688 | 47 |

Recording the 512-state ring took about 60% less time and allocated 84% fewer bytes. Labeling also took less time at every tested width. The isolated monitor took 14–20% longer with the indexed reader. Its allocation count and bytes did not change. The complete models above showed less than 1% change in median elapsed time between gotla builds. Models that spend most of their time in cycle analysis may see a different trade-off.

## Reproduction

The measurements used an Apple M4 Max with 128 GB on macOS 26.5.1 and Go 1.27.5. Both clean builds used `CGO_ENABLED=0 go build -trimpath -buildvcs=true`. We used one worker per process, `GOMEMLIMIT=512MiB` and the [same staged public inputs](README.md#method-and-checks) as the prototypes. The base and candidate ran in alternating order for SpanTreeTest5Nodes. We rotated the order of all three tools on YoYoAllGraphs and the smaller EWD998Chan. A parent process timed each child from launch through exit using a monotonic clock. CPU is user plus system time and peak RSS comes from macOS `wait4`.

Use the module name and configuration from the [inventory](../qualification/probes.csv). SpanTreeTest5Nodes uses the module SpanTreeTest. Supply `--max-states 1000000` only for the original EWD998Chan.

```sh
GOMEMLIMIT=512MiB gotla check "$module.tla" --config "$config.cfg" --workers 1 --json
manyan -workers 1 -config "$config.cfg" "$module"
go test -run '^$' -bench '^(BenchmarkTinyRecord|BenchmarkBlockRecord|BenchmarkRecord|BenchmarkLabel|BenchmarkFairGraph)$' \
  -benchtime 250ms -benchmem -count 3 ./internal/temporal
```
