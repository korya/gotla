# Temporal graph performance against remote master and Manyan

Peak RSS on SpanTreeTest5Nodes fell by 83.6% against `origin/master`. Elapsed time changed by -1.4%. The capped EWD998Chan run used 85.0% less peak memory. Its result covers graph construction only.

The baseline is `5726d77` from `origin/master` after #39 merged. The candidate is `8430f25`, which includes the graph storage change and its documentation. We built both from clean trees with Go 1.27.5, `CGO_ENABLED=0`, `-trimpath` and `-buildvcs=true`. The other checker is the pinned Manyan 0.23.0. The [raw process measurements](review.csv) cover 102 invocations. The private rows use anonymous workload IDs.

## Temporal workloads

Both gotla builds produced identical output on all four inputs. Manyan completed YoYoAllGraphs in less time but used more peak memory than gotla. On the two-node EWD998Chan, Manyan used less memory and finished faster.

| Model | Build | Runs | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| SpanTreeTest5Nodes | master | 5 | 13,967.146 | 13,837.585 | 460.266 |
| SpanTreeTest5Nodes | PR | 5 | 13,648.441 | 13,648.820 | 75.656 |
| EWD998Chan | master | 1 | 80,136.356 | 80,682.073 | 790.750 |
| EWD998Chan | PR | 1 | 79,186.217 | 81,037.737 | 118.281 |
| YoYoAllGraphs | master | 5 | 988.960 | 996.961 | 26.109 |
| YoYoAllGraphs | PR | 5 | 994.672 | 1,010.079 | 18.906 |
| YoYoAllGraphs | Manyan | 5 | 612.521 | 619.382 | 35.562 |
| EWD998Chan-N2 | master | 5 | 674.417 | 677.523 | 16.391 |
| EWD998Chan-N2 | PR | 5 | 674.175 | 677.434 | 11.031 |
| EWD998Chan-N2 | Manyan | 5 | 259.703 | 268.497 | 8.375 |

- **SpanTreeTest5Nodes** passed with 410,112 distinct states. The original [Manyan probe](README.md#manyan-comparison) exceeded its 35-second deadline. No completed Manyan sample is available for this table.
- **EWD998Chan** uses the original three-node configuration. Each gotla build stopped after admitting one million states, before labeling or cycle analysis. Both returned exit 2 with TypeOK and EWD998Spec pending. Manyan lacks an equivalent state cap. This single pair measures scale and provides no verdict.
- **YoYoAllGraphs** passed with 26,731 distinct states. Three invariants and Liveness remained enabled.
- **EWD998Chan-N2** changes only `N = 3` to `N = 2` in a temporary copy. All three tools completed with 7,150 states. This model provides a comparison with Manyan at a smaller size.

All gotla results matched the [earlier captures](integrated.md) byte for byte. On the two uncapped models with results from all three tools we required success and matching distinct counts. Two earlier controls changed the liveness property and removed fairness in separate copies of YoYoAllGraphs. All three builds detected each expected failure.

## Safety workloads

The candidate met both limits on all four workloads. It took 19.1% longer than Manyan on Private 1 and finished MCPaxosTiny 7.6% faster. The five PR samples on EWD840 ranged from 7.1 to 12.5 ms including startup.

| Workload | Build | Runs | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| EWD840 | master | 5 | 6.634 | 7.983 | 6.594 |
| EWD840 | PR | 5 | 6.912 | 8.509 | 6.484 |
| EWD840 | Manyan | 5 | 5.791 | 8.050 | 4.422 |
| MCPaxosTiny | master | 5 | 150.229 | 150.702 | 10.984 |
| MCPaxosTiny | PR | 5 | 150.967 | 152.143 | 11.109 |
| MCPaxosTiny | Manyan | 5 | 161.492 | 164.598 | 7.234 |
| Private 1 | master | 5 | 9,693.563 | 9,709.579 | 13.875 |
| Private 1 | PR | 5 | 9,760.787 | 9,817.636 | 14.000 |
| Private 1 | Manyan | 5 | 8,229.645 | 8,246.414 | 6.266 |
| Private 2 | master | 5 | 5,467.304 | 5,486.167 | 14.031 |
| Private 2 | PR | 5 | 5,487.534 | 5,493.980 | 14.141 |
| Private 2 | Manyan | 5 | 5,029.090 | 5,044.923 | 6.141 |

The [TLA-006 limits](../../../docs/product.md#tla-006-performance) apply only to these four workloads. The elapsed allowance is the smaller of two seconds and 25% of the Manyan median. The peak RSS limit is 2.5 times the Manyan median. Margins use unrounded samples. Positive values mean headroom.

| Workload | Elapsed margin ms | Peak RSS margin MiB | Result |
| --- | ---: | ---: | --- |
| EWD840 | +1.553 | +4.570 | Pass |
| MCPaxosTiny | +53.605 | +6.977 | Pass |
| Private 1 | +428.778 | +1.664 | Pass |
| Private 2 | +812.173 | +1.211 | Pass |

## Changes by reference

Each percentage is 100 times the ratio of the candidate median to the named reference median, minus 100. Negative values mean less time or memory. An unavailable comparison has no ratio.

| Model | CPU vs master | Elapsed vs master | RSS vs master | CPU vs Manyan | Elapsed vs Manyan | RSS vs Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| SpanTreeTest5Nodes | -2.3% | -1.4% | -83.6% | n/a | n/a | n/a |
| EWD998Chan | -1.2% | +0.4% | -85.0% | n/a | n/a | n/a |
| YoYoAllGraphs | +0.6% | +1.3% | -27.6% | +62.4% | +63.1% | -46.8% |
| EWD998Chan-N2 | 0.0% | 0.0% | -32.7% | +159.6% | +152.3% | +31.7% |
| EWD840 | +4.2% | +6.6% | -1.7% | +19.4% | +5.7% | +46.6% |
| MCPaxosTiny | +0.5% | +1.0% | +1.1% | -6.5% | -7.6% | +53.6% |
| Private 1 | +0.7% | +1.1% | +0.9% | +18.6% | +19.1% | +123.4% |
| Private 2 | +0.4% | +0.1% | +0.8% | +9.1% | +8.9% | +130.3% |

## Temporal package

Recording the 4,097-state ring took 78.1% less time and allocated 89.9% fewer bytes per operation. The indexed monitor took 10.8–17.9% longer in isolation. Recording a single state and recording a projected graph each needed one more allocation. Both allocated fewer bytes overall.

| Operation | Master ns/op | PR ns/op | Time change | Master B/op | PR B/op | Master allocs/op | PR allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| TinyRecord | 49.6 | 52.9 | +6.6% | 168 | 152 | 4 | 5 |
| Record | 17,962.0 | 6,358.0 | -64.6% | 199,849 | 32,728 | 23 | 20 |
| BlockRecord | 193,841.0 | 42,468.0 | -78.1% | 2,264,251 | 229,817 | 35 | 34 |
| Label | 10,153.0 | 7,433.0 | -26.8% | 1,552 | 1,552 | 4 | 4 |
| FairGraph/label/1 | 10,873.0 | 8,085.0 | -25.6% | 2,064 | 2,064 | 4 | 4 |
| FairGraph/monitor/1 | 39,445.0 | 45,778.0 | +16.1% | 61,400 | 61,400 | 45 | 45 |
| FairGraph/label/8 | 29,441.0 | 24,887.0 | -15.5% | 13,072 | 13,072 | 4 | 4 |
| FairGraph/monitor/8 | 43,719.0 | 51,566.0 | +17.9% | 61,400 | 61,400 | 45 | 45 |
| FairGraph/label/65 | 186,673.0 | 166,974.0 | -10.6% | 114,776 | 114,776 | 4 | 4 |
| FairGraph/monitor/65 | 85,608.0 | 94,853.0 | +10.8% | 61,688 | 61,688 | 47 | 47 |
| ViewRecord | 22,414.0 | 23,492.0 | +4.8% | 115,872 | 94,800 | 29 | 30 |

The [component samples](components.csv) measure three 250 ms runs per build and operation. For the baseline we used a Go test overlay containing the same ring benchmark helper as the candidate. We replaced `g.edges.n` with `len(g.edges)` in the assertion and used 4,097 for the large ring. All baseline production files stayed unchanged.

TinyRecord, Record and BlockRecord cover 1, 512 and 4,097 vertices. Each suffix on FairGraph counts bound actions. Manyan exposes its CLI for whole-process comparisons. These Go benchmarks exercise internal functions specific to gotla.

## Measurement conditions

We used the same Apple M4 Max with 128 GB of memory and macOS 26.5.1, with one worker per process. The parent measured launch through exit using a monotonic clock. CPU adds user and system time from `wait4`, which also provides peak RSS. Each column reports the median of that metric separately.

Temporal runs used `GOMEMLIMIT=512MiB` and the [model staging and commands](integrated.md#reproduction). We alternated the two gotla builds on SpanTreeTest5Nodes. The uncapped three-tool comparisons rotated the order across five rounds. The single capped runs used master first.

For the safety runs we followed the [qualification procedure](../qualification/README.md#performance). We reused the reference runner’s inputs, environment, check lists and command arguments. All safety runs had to pass with the expected distinct counts. Gotla also had to exhaust the model and report every requested check complete.
