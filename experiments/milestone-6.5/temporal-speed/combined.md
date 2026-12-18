# Full-step fairness and choice reuse

Both interpreter changes together reduced median elapsed time by **31.3% on YoYoAllGraphs** and **63.3% on EWD998Chan with two nodes**. The combined checker was 10.9% slower than Manyan on YoYo and 4.8% faster on EWD. Peak memory moved in opposite directions across the two workloads.

## Temporal comparison

[Individual process measurements](combined.csv) include five runs per combination. All four executables passed both configurations. The three gotla builds produced byte-identical JSON, including the same completed checks and distinct counts.

| Model | Build | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| YoYoAllGraphs | Base | 985.054 | 983.916 | 18.844 |
| | Choice | 988.164 | 987.381 | 18.891 |
| | Both | 677.037 | 676.438 | 18.078 |
| | Manyan | 606.505 | 609.899 | 32.625 |
| EWD998Chan, N=2 | Base | 677.546 | 678.612 | 11.312 |
| | Choice | 250.981 | 253.255 | 11.516 |
| | Both | 248.478 | 249.180 | 11.438 |
| | Manyan | 259.333 | 261.658 | 8.547 |

- `base` is `1272546`. `choice` is `414e251` with [choice and sequence reuse](choices.md). `both` is `b8916cd` with the additional fairness optimization. `manyan` is the pinned 0.23.0 binary.
- The [measurement method and inputs](README.md#checks-and-measurement-details) match the investigation. Use clean builds with `CGO_ENABLED=0 go build -trimpath -buildvcs=true`. Rotate build order and alternate which model runs first each round. Use every sample.
- Both models remain outside the four [TLA-006 release workloads](../../../docs/product.md#tla-006-performance). The [original N=3 experiment](choices.md) stopped at 50,000 states before labeling. It gives no estimate of full-step fairness performance.

## When an edge proves a fairness fact

For `WF_vars(Next)` and `SF_vars(Next)`, a concrete transition between distinct states witnesses a changing step when `vars` contains every variable. The compiler checks that the resolved action is identical to the one used to generate the graph. A matching display name or trace label would be insufficient.

```text
Changed concrete edge from this state
  ├─ Full action and full subscript proved → mark the edge taken
  │    └─ First explicit edge changes state → mark the action enabled
  └─ Otherwise → evaluate the original predicates

No changing edge observed → search for enabledness
  └─ A state or action constraint may have removed the changing successor
```

The implementation retains direct evaluation for views, symmetry, quantified actions, projections and uncertain assignment kinds. Assignments such as `x'=1 \/ x'=TRUE` can raise an incompatible equality diagnostic when testing a generated pair. Reusing the result there could hide the error. Concrete self-loops and synthetic stutters remain non-occurrences.

The CLI scenarios compare optimized output with direct evaluation after disabling the compiler's fairness flag. They cover weak and strong fairness, partial subscripts, stuttering and both constraint roles. All four [negative controls](README.md#checks-and-measurement-details) also returned exit 1 with the same counterexamples across the three gotla builds. The local acceptance run passed all 82 trials.

## Release workload regression checks

Whole-process medians over the existing four workloads, one worker and five runs per build. [Public trial records](regression.csv) include startup outliers. Private inputs and individual private measurements stay outside the repository.

| Workload | Build | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| EWD840 | Base | 8.352 | 12.047 | 6.469 |
| | Choice | 8.206 | 11.847 | 6.453 |
| | Both | 6.624 | 8.238 | 6.469 |
| | Manyan | 6.522 | 9.032 | 4.422 |
| MCPaxosTiny | Base | 153.773 | 155.761 | 11.188 |
| | Choice | 154.227 | 155.072 | 10.953 |
| | Both | 151.983 | 153.811 | 11.000 |
| | Manyan | 162.986 | 166.533 | 7.219 |
| Private 1 | Base | 9,742.698 | 9,809.122 | 14.250 |
| | Choice | 9,769.065 | 9,838.964 | 14.422 |
| | Both | 9,755.760 | 9,807.763 | 14.188 |
| | Manyan | 8,274.144 | 8,349.110 | 6.250 |
| Private 2 | Base | 5,495.894 | 5,511.108 | 14.047 |
| | Choice | 5,485.745 | 5,506.979 | 14.109 |
| | Both | 5,489.897 | 5,524.133 | 13.812 |
| | Manyan | 5,070.183 | 5,124.649 | 6.125 |

The initial series rotated Base, Choice and Manyan. The combined build ran separately on the same Mac with the same pinned inputs and commands. It met both TLA-006 limits against the earlier Manyan medians. This comparison does not qualify a release. The largest elapsed premium was 17.5% on Private 1, where peak memory was 2.27 times Manyan's.

### EWD840 startup variability

Base and Choice exceeded the initial 11.290 ms wall limit by 0.757 ms and 0.557 ms respectively. Their first launches took 234 and 195 ms. As a separate sensitivity check, we rotated all four builds over 25 more invocations each. The combined build finished 16.0% behind Manyan in that series. The change in relative order across series makes this workload a poor basis for attributing small differences to the optimizer.

| Build | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Base | 6.298 | 7.345 | 6.453 |
| Choice | 6.340 | 7.354 | 6.453 |
| Both | 6.382 | 7.516 | 6.578 |
| Manyan | 4.942 | 6.479 | 4.375 |

## Compatibility check

The combined executable ran the [survey](../../../docs/development.md#survey-tlc-compatibility) twice against the same frozen TLC reference as the [previous survey](../extended/summary.md). All 188 classifications were unchanged. Of 111 conclusive reference results, 110 were independently verified and one sampling case remained unverified. No discrepancy or candidate gap appeared. The remaining 77 inputs lack conclusive reference results.

Four configurations in that last group crossed the six-second cutoff in one round compared with the earlier survey. `MCCheckpointCoordinationFailure`, `MCNanoMedium` and `FastPaxos` finished one additional run. `MCLamportMutex` finished one fewer. These timing differences do not establish a gain or loss in compatibility.

The candidate receipt is `candidate-3871787455:66bfe0f5a7e91846aa17936fcbef801807fee273316cc3167a60e4d6f4d4a77e`. Regenerating the summary and pairs twice produced identical files.

The separate [deterministic graph control](../../../docs/development.md#survey-tlc-compatibility) passed. Python checked all 65,536 four-node graphs. TLC and gotla both accepted the fixed set of 130 graphs and rejected the deliberately incorrect count of 131. This does not recover the original random draws.
