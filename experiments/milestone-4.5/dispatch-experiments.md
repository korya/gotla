# Interpreter dispatch, quantifier loops and cancellation

**Batching cancellation checks was the strongest individual change.** It saved 21.4%, 22.2% and 34.7% against the [previous tuned interpreter](composite-experiments.md). Fusion plus batching (`fp`) was the fastest build on both large models. On MCPaxosTiny, specialized loops plus batching (`qp`) won.

I would start with batching, review its cancellation semantics, then add fusion for the larger workloads. The specialized loops deserve a narrower follow-up for record filters. Keep the ordinary evaluator available for differential testing. None of the prototypes requires generating or compiling code for a user's model.

## Five-round medians

Each fresh process completed a one-worker safety check. Timings include startup and model preparation. All eight Go builds used the same synthetic profile for Go profile-guided optimization. The [135 accepted samples](data/dispatch-experiments-samples.csv) include elapsed time, process CPU time, relative start, peak RSS and host activity.

| Build | Change | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `base` | Previous tuned interpreter | 188.7 ms | 12.718 s | 8.013 s |
| `fuse` | Fused instructions | 198.1 ms | 12.296 s | 7.645 s |
| `quant` | Specialized loops | 182.7 ms | 12.810 s | 8.324 s |
| `poll` | Batched cancellation checks | 148.3 ms | 9.891 s | 5.229 s |
| `fq` | Fusion + loops | 185.4 ms | 12.333 s | 7.709 s |
| `fp` | Fusion + batching | 152.2 ms | 9.377 s | 5.029 s |
| `qp` | Loops + batching | 136.5 ms | 9.913 s | 5.304 s |
| `all` | All three | 139.9 ms | 9.535 s | 5.144 s |
| `manyan` | Manyan 0.23.0 | 169.6 ms | 8.299 s | 5.048 s |

The `fp` build beat Manyan by **10.3% on MCPaxosTiny**. It took **13.0% more time on Private 1** and **0.4% less on Private 2**. On Private 2, it won three of five paired rounds and the ranges overlapped. Treat that as a tie.

On Private 1, it missed the original 110% timing limit by 248 ms (2.6% of its own median). Two of the three models passed that limit. All three still exceed the 110% RSS threshold.

Each cell gives the change in median time relative to the named control. Negative values mean less time. Parentheses count matched rounds won. The repeated measurements describe this host and these models. Small differences can change with run conditions.

| Comparison | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| `fuse` vs `base` | +4.9% (0/5) | −3.3% (5/5) | −4.6% (5/5) |
| `quant` vs `base` | −3.2% (5/5) | +0.7% (1/5) | +3.9% (0/5) |
| `poll` vs `base` | −21.4% (5/5) | −22.2% (5/5) | −34.7% (5/5) |
| `fq` vs `base` | −1.7% (3/5) | −3.0% (5/5) | −3.8% (5/5) |
| `fp` vs `base` | −19.3% (5/5) | −26.3% (5/5) | −37.2% (5/5) |
| `qp` vs `base` | −27.7% (5/5) | −22.1% (5/5) | −33.8% (5/5) |
| `all` vs `base` | −25.9% (5/5) | −25.0% (5/5) | −35.8% (5/5) |
| `fp` vs `poll` | +2.6% (1/5) | −5.2% (5/5) | −3.8% (5/5) |
| `all` vs `fp` | −8.1% (5/5) | +1.7% (1/5) | +2.3% (0/5) |
| `all` vs `qp` | +2.5% (2/5) | −3.8% (5/5) | −3.0% (5/5) |
| `fp` vs `manyan` | −10.3% (5/5) | +13.0% (0/5) | −0.4% (3/5) |
| `all` vs `manyan` | −17.6% (5/5) | +14.9% (0/5) | +1.9% (1/5) |

## What each change does

- **Fusion** combines lookup, equality, set membership and Boolean branching for supported shapes, and handles nested scopes without repeated evaluator calls. The evaluator still checks key presence and operand types and uses the source location of the failing instruction. Unsupported shapes use ordinary evaluation.
- **Specialized loops** recognize field comparisons, conjunctions and implications in simple bounded predicates and filters. For comparisons such as `table[k][i] = v`, the loop can read `table[k]` once when it is independent of `i`. The first lookup happens only after the loop has a first element. Empty domains, early witnesses, missing fields and short-circuit behavior matter here. Computed bounds, effects and expressions outside the recognized patterns retain the existing paths.
- **Batching** gives each worker a small counter. At each evaluation entry the next inner poll checks the context immediately. The worker then skips at most 31 inner checks between reads. It still checks on every action step, on recursive entry and before model output. A print callback resets the interval, so cancellation in a callback is visible at the next poll.

## How much work changed?

These are separate single-worker [diagnostic runs](data/dispatch-experiments-counters.csv). The expression counter counts entries to the general expression function. Evaluation checks count calls to the context error method in polling and its immediate replacements. The flow column counts additional action steps checking cancellation. Other checks in the application and search engine are outside these counts.

| Workload | Expression calls before → with fusion | Evaluation checks before → with batching | Flow checks in both |
| --- | ---: | ---: | ---: |
| MCPaxosTiny | 10,146,439 → 5,875,348 | 3,142,480 → 115,347 | 595,049 |
| Private 1 | 886,306,425 → 605,644,665 | 113,009,265 → 13,258,427 | 17,036,783 |
| Private 2 | 552,802,520 → 338,543,033 | 72,957,315 → 3,040,097 | 18,411,470 |

Batching left expression counts unchanged and eliminated 88–96% of evaluator context checks. The previous profile attributed about 10% of flat samples to polling and the context error method. The observed time savings were larger. Sampling cannot isolate the cost of the surrounding code or compiler decisions such as inlining. These measurements establish the effect of the patch as a whole.

Fusion by itself reduced general expression calls by 31.7% on Private 1 and 38.8% on Private 2. Its branch evaluator still delegated 113.2 million and 76.0 million calls to the ordinary test path. In separate profiles of `fp`, `branchTest` accounted for 9.9% and 15.8% of flat CPU samples, and `expr` for 22.4% and 21.7%. The next experiment I would run on Private 1 is selecting the fused path once during planning so unsupported predicates can bypass it directly.

The loop specialization explains the split by workload. MCPaxosTiny made 1,214,076 specialized field tests. Private 1 evaluated 5,479,525 table items but still needed 5,089,251 table reads. Private 2 needed 394,626 reads for 414,786 items. Short scans leave little repeated work to remove. Preparing and consulting extra metadata can outweigh that saving.

## Cancellation responsiveness

The [latency samples](data/dispatch-experiments-cancellation.csv) measure from just before calling the Go cancel function until a running evaluator returns. A second goroutine cancels a two-dimensional existential scan after its first check and a short delay. Each build ran four alternating batches of 25 trials with two Go scheduler threads. The 95th percentile is the 95th ordered observation out of 100.

| Build | Median µs | 95th percentile µs | Maximum observed µs |
| --- | ---: | ---: | ---: |
| `base` | 0.770 | 2.625 | 4.625 |
| `fuse` | 0.916 | 4.000 | 5.792 |
| `quant` | 0.792 | 3.375 | 23.833 |
| `poll` | 0.959 | 3.542 | 5.792 |
| `fq` | 0.709 | 2.542 | 10.750 |
| `fp` | 1.166 | 3.834 | 9.542 |
| `qp` | 0.980 | 3.583 | 9.709 |
| `all` | 1.292 | 3.667 | 7.041 |

The direct interval test canceled immediately after a successful poll. The first subsequent poll caught cancellation in ordinary builds and the 32nd caught it in batched builds. Additional tests checked deadline errors, callback cancellation, scratch cleanup and worker reuse. Wall time depends on the work between polls. A short expression could finish before its next scheduled check. The measurements apply to this evaluator loop and do not bound end-to-end Ctrl-C latency, I/O or expensive individual operations.

## Median peak RSS in MiB

| Build | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| `base` | 10.52 | 13.34 | 13.67 |
| `fuse` | 10.75 | 13.72 | 13.53 |
| `quant` | 10.62 | 14.75 | 14.75 |
| `poll` | 10.45 | 13.70 | 13.55 |
| `fq` | 10.61 | 14.77 | 14.72 |
| `fp` | 10.56 | 13.91 | 13.66 |
| `qp` | 10.62 | 14.73 | 14.78 |
| `all` | 10.58 | 14.69 | 14.72 |
| `manyan` | 7.22 | 6.27 | 6.12 |

## Reproduction and limits

- The comparison ran on macOS with an Apple M4 Max and Go 1.27.5 on December 15, 2026. It used the same tuned control binary as the preceding experiment, pinned Manyan 0.23.0 and the same inputs and checks. The control derives from commit `952b716`, the direct-loop patch and the tuned interpreter patch. All prototypes are development overlays. The normal CLI is unchanged.
- One process ran at a time. The harness reversed the order every round. It waited for 50% idle over roughly three seconds before launch. It required at least 45% idle during each long run or a surrounding window for short runs. It retried nine busy trials. The sample CSV reports a centered window of roughly two seconds for short runs. The harness checked binary digests, model identities, matching verdicts and state counts, per-tool output against the preceding experiment and non-overlap of the accepted processes.
- All eight Go builds agreed on 108 generated scenarios, 20 earlier edge cases, 32 composite cases and 26 additional guard and quantifier scenarios. They also matched all 86 public captures after normalizing a randomized filename in a write-error check. Only **60 of 86** meet the acceptance criteria. The existing 26 gaps remain. Agreement with the control cannot prove model-checker correctness.
- The four batching variants passed the full race suite and `go vet`. Separate tests exercised cache isolation, lifted reads, changing table values, short-circuiting, missing keys, incompatible comparisons and fallback selection. A fresh archive rebuilt every variant and reproduced the public model output. The four incremental patches also applied and reproduced that result independently.
- The performance comparison excludes EWD840, liveness, fairness and multiple workers. The three workloads have comparable, passing safety checks. There is no claim of a release pass.
