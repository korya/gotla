# Reusing results across outgoing edges

The two caches together saved 22.6% CPU on ElevatorLivenessLarge and 16.3% on ElevatorLivenessMedium. They had little effect on the three controls. Manyan remained faster on both Elevator models. These temporary experiments leave production code unchanged.

## What changed

Both approaches evaluate the real edge first. Neither draws conclusions from enabledness, which can [hide errors](../../../docs/milestones/fairness-guards.md).

- **Predicate** activates the [existing cache](../../../internal/eval/predicates.go) while labeling outgoing edges from one source. The optimizer selects predicates independent of the destination. The key includes the instruction and up to two free scalar values. Clear the table at every source change, even when the row address stays the same. Release the source on exit.
- **Occurrence** remembers a false answer only when the action ran successfully without reading the target. Each expanded action gets one temporary bit per current source. Clear all bits at the next source. The prototype tracked target reads in expression evaluation, object keys and nested enabledness. A false comparison involving the target never qualifies.
- **Combined** checks the occurrence bit first. The ordinary edge evaluator can still reuse individual predicates on a miss. All variants excluded VIEW and programs with the effects flag.

## Measurements

[All 125 trials](edge-cache.csv) used five fresh processes per build per model on one Apple Silicon Mac on 2026-12-19. Each cell gives median CPU seconds / wall seconds / peak RSS MiB. CPU includes user and system time.

| Model | Master | Predicate | Occurrence | Combined | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| ElevatorLivenessLarge | 1.971 / 1.985 / 35.19 | 1.833 / 1.836 / 35.13 | 1.600 / 1.606 / 35.27 | 1.526 / 1.530 / 35.30 | 0.572 / 0.575 / 32.41 |
| ElevatorLivenessMedium | 0.131 / 0.131 / 11.38 | 0.127 / 0.128 / 11.25 | 0.113 / 0.114 / 10.91 | 0.109 / 0.110 / 11.19 | 0.078 / 0.080 / 14.38 |
| EWD840 | 0.006 / 0.007 / 6.53 | 0.006 / 0.007 / 6.48 | 0.006 / 0.008 / 6.53 | 0.006 / 0.007 / 6.55 | 0.005 / 0.006 / 4.39 |
| MCPaxosTiny | 0.149 / 0.150 / 10.11 | 0.149 / 0.150 / 9.98 | 0.147 / 0.148 / 9.84 | 0.146 / 0.147 / 9.98 | 0.157 / 0.160 / 7.17 |
| YoYoAllGraphs | 0.650 / 0.649 / 15.95 | 0.654 / 0.654 / 15.92 | 0.656 / 0.657 / 16.03 | 0.652 / 0.653 / 16.06 | 0.597 / 0.599 / 31.58 |

Use the [measurement procedure](README.md#how-to-repeat-the-measurements) with Go 1.27.5, master 92332c7 and pinned Manyan 0.23.0. Use the two Elevator configurations, YoYo/YoYoAllGraphs and the two public [release controls](../../../docs/product.md#tla-006-performance). Use one worker, the original checks, and a fresh directory per trial. Set GOMEMLIMIT to 2GiB for gotla except on release controls. Start in table order and rotate left one place each round. The CSV records the order within each model. The prototypes used local Go overlays outside the repository.

Every process passed with matching distinct counts per model. These checks establish repeatability against the baseline. They do not independently verify the verdict or qualify a release. One combined run on Elevator Large took 1.808 wall seconds with 1.518 seconds of CPU. We retained it.

## What the cache reached

Separate instrumented runs counted hits and misses in the combined version. Each occurrence hit bypasses the whole predicate evaluation.

| Model | Occurrence hits | Occurrence misses | Predicate hits | Predicate misses |
| --- | ---: | ---: | ---: | ---: |
| ElevatorLivenessLarge | 2,317,278 | 1,399,602 | 707,916 | 933,032 |
| ElevatorLivenessMedium | 107,815 | 92,957 | 32,240 | 74,010 |
| EWD840 | 1,203 | 1,733 | 1,224 | 892 |
| YoYoAllGraphs | 0 | 0 | 0 | 0 |

MCPaxosTiny did not enter the temporal cache. YoYoAllGraphs recorded no reuse. Treat small differences on these controls as inconclusive. In a separate audit, every skipped occurrence on Elevator Large returned false without error when reevaluated. The audit also rechecked individual predicate hits.

## Correctness and next experiment

Each variant matched master on the [200 generated cases](../../../docs/milestones/fairness-guards.md#check-evaluation-order) and 200 additional cases. For the second set use `Step == x' \in {0,1,2}` and replace `x' = 1 - x` in the assignment list with `x' = 2 - x`. Across both sets, the checker returned 96 passes, 232 temporal violations and 72 input errors. Compare exit status, JSON bytes and stderr.

All variants preserved the earlier assignment, direct instance, wrapped instance and nested action diagnostics. They also caught an invalid equality on the second successor when the first comparison returned false. Use `Next == x' = 1 \/ x' = "oops"` and `A == x' = 0 /\ FALSE` with initial value zero, weak fairness on A and `Live == []<>(x = x)`. The combined prototype passed the evaluator, temporal and CLI tests and all 82 local acceptance trials.

Before shipping, centralize target access so a new read cannot silently bypass tracking. Return the reuse decision with the occurrence result. Keep scratch local to the worker, honor cancellation and fall back when label memory is tight. Test cached object keys, primed lazy arguments, nested ENABLED, bindings, errors, stuttering and projected targets. Repeat the audit and compare the full release suite. If target tracking cannot be enforced, the existing predicate cache alone remains a smaller option.

## Implementation results

The [implementation](../../../docs/milestones/edge-cache.md) saved 20.0% CPU on Elevator Large and 14.1% on Medium. Peak RSS changed by less than 0.1 MiB on both models. Manyan still used less CPU on both. YoYoAllGraphs showed no meaningful change.

The [75 public trials](edge-production.csv) used the procedure above on 2026-12-19. We rotated three tools in table order and used the same original inputs and one worker. Each cell shows median CPU milliseconds / wall milliseconds / peak RSS MiB.

| Model | Master 92332c7 | Combined implementation | Manyan 0.23.0 |
| --- | ---: | ---: | ---: |
| ElevatorLivenessLarge | 1917.655 / 1930.598 / 35.203 | 1534.382 / 1551.557 / 35.234 | 562.722 / 566.032 / 31.312 |
| ElevatorLivenessMedium | 129.908 / 130.086 / 11.078 | 111.550 / 112.087 / 11.141 | 73.731 / 76.065 / 14.375 |
| YoYoAllGraphs | 652.772 / 653.218 / 16.000 | 652.908 / 655.141 / 16.016 | 600.838 / 603.528 / 33.766 |
| EWD840 | 6.707 / 8.536 / 6.562 | 6.457 / 7.802 / 6.484 | 5.541 / 8.457 / 4.391 |
| MCPaxosTiny | 152.909 / 153.852 / 9.969 | 148.379 / 149.875 / 9.906 | 158.065 / 160.620 / 7.172 |

All processes passed with matching counts. The two gotla builds produced identical JSON per model. We retained all samples, including the first Manyan launch on EWD840 at 261.6 ms. Other development activity continued on the Mac. Treat small differences as inconclusive.

The candidate met both [TLA-006 limits](../../../docs/product.md#tla-006-performance) on every release workload. The Elevator and YoYo models are separate diagnostic cases. This development comparison excludes TLC and everystate. It does not qualify a release.

The measured candidate had SHA-256 `30fd1218a6feedea32a62d0511f96780d7aa3f4fc87bd329ceb0d038c377cd38`. A separate audit disabled the predicate cache on each occurrence hit and repeated the original action evaluation. All 2,317,278 hits on Elevator Large returned false without error. The implementation also matched master on the 400 generated cases above.
