# Milestone 4.5 experiments

A general rule for reusing function values recovered the improvement from the [earlier Paxos experiment](../../docs/milestone-4-results.md#repeated-evaluation-in-paxos). Direct membership tests on small sets helped the other workloads. The [blueprint](../../docs/milestone-4.5.md) separates the two changes so each must earn its cost.

## Method

I built the baseline from `e7dc436` with Go 1.27.5 on macOS arm64 on December 14, 2026. Its source tree matches PR #5. Temporary Go build overlays outside the repository supplied the experiments. No model names, source positions or variable names participated in optimization decisions.

The probes used the existing configurations with one worker and JSON output. I compared stdout and exit status against the baseline. Instrumented builds also wrote counters to stderr. The measurements below use different builds for counting and for the final time comparison. A development probe cannot qualify a release.

## Can compiled expressions identify the same work?

A single source definition can produce several instruction sequences. The first experiment reused the successful result of each eligible function instruction within a predicate. The second also shared results across equivalent instructions.

The probe built an ordered structural key for each function. It encoded instruction kinds, literal words, state slots and read direction. It treated an existing fixed constant as a reference to its cache slot. It numbered locally bound variables by introduction order, after visiting each domain. This preserves tuple destructuring and distinguishes a reference to the inner variable from a reference to the outer variable.

Renaming a local preserved three hits across six requests in the synthetic example. The free-variable and separate-call examples each constructed all six requested values. The printing function also constructed all six and emitted all twelve events.

The probe rejected effects, free locals, unrecognized operations and keys exceeding 256 instruction visits. It bypassed reuse during generation and dynamic post-state evaluation. Each predicate started with empty slots. The prototype used process globals for instrumentation and a single worker. The proposed implementation owns all mutable data per worker.

| Full MCPaxosTiny, instrumented | Function requests | Constructions | Expression evaluations | Median ms |
| --- | ---: | ---: | ---: | ---: |
| No optimization | 662,359 | 662,359 | 169,812,926 | 1,508.3 |
| One slot per eligible instruction | 662,359 | 181,285 | 65,401,908 | 611.8 |
| Share equivalent instructions | 662,359 | 50,898 | 33,778,490 | 347.6 |
| Direct small-set membership alone | 662,359 | 662,359 | 169,803,941 | 1,500.8 |
| Both changes | 662,359 | 50,898 | 33,769,505 | 346.4 |

Each row used five launches. The process order reversed each round. Some instrumented launches overlapped other work. The earlier experiment counted one definition. These counters cover every function constructor, which explains the five extra constructions.

## Does reuse change the answer?

A deliberately incorrect key made a real violation disappear. I used the following module with `INIT Init`, `NEXT Next` and `PROPERTY Check`.

```tla
---- MODULE Demo ----
EXTENDS Naturals, TLC
VARIABLE x
Init == x=0
Next == x'=(x+1)%3
F == [i \in {1} |-> x]
Check == [][F'=F]_x
====
```

On the first edge, `x` changes from zero to one. The baseline and the structural key reported a violation with exit 1. Mapping both reads to one slot returned a false pass with exit 0. A cache keyed by source position alone also lacks the state direction needed to distinguish those reads.

I ran ten synthetic cases against the baseline, function reuse alone and the combined probe. All ten matched on stdout and exit status.

| Variation | Required observation |
| --- | --- |
| Primed and unprimed function | Fail on the first edge |
| Renamed function parameters | Equal functions agree |
| Free outer variable and separate calls with different arguments | Each function sees the current binding |
| Function body prints twice per construction | Preserve all twelve events across three states |
| Unreached division by zero | No error |
| `TRUE \in {TRUE, PrintT(x)}` | Emit 0, 1, 2 despite the first match |
| `TRUE \in {TRUE, 1 \div x = 3}` | Report the error at zero despite the first match |
| Two equivalent failing expressions in different branches | Report the demanded source location |
| Reuse with successive scratch resets | Emit 0, 1, 2 and pass |

Both uninstrumented binaries also ran the local acceptance suite. Both passed 58/82. All 82 pairs matched on exit code and stderr. Stdout matched byte for byte in 80 pairs. The two write failures matched after replacing only the random digits of the temporary filename in the diagnostic. Compare every other byte, including event order, source positions and pending checks.

## What helps the other workloads?

Function reuse had zero hits in two partial external profiles. A second experiment avoided sorting and allocating an explicit set used only for membership. For up to eight elements it compared each value directly and evaluated every element in order. The cutoff is a trial parameter.

| Instrumented run with a 1,200-state limit | Baseline ms | Reuse only ms | Direct membership only ms | Both ms |
| --- | ---: | ---: | ---: | ---: |
| Private 1 | 1,473.2 | 1,467.0 | 1,360.0 | 1,372.8 |
| Private 2 | 779.9 | 785.4 | 709.1 | 710.4 |

These are medians of three launches per mode. Every run stopped as incomplete. They measure work before the limit and provide no completed verdict. The direct path avoided more than two million set constructions in each sampled run. The allocation counters also showed a cost for installing unused reuse metadata. Keep a baseline path for programs that cannot benefit.

## Does the gain survive a fresh process?

The combined probe improved full Paxos time in all five pairs with counters removed. Each pair reversed the preceding launch order. Both builds reported the same complete JSON result for 3,921 states, including Inv, the refinement and deadlock.

| MCPaxosTiny | Wall times in launch order within each series, ms | Median ms | Median peak RSS, bytes |
| --- | --- | ---: | ---: |
| Merged baseline | 1,434.9 · 1,425.5 · 1,425.0 · 1,424.4 · 1,437.9 | 1,425.5 | 12,976,128 |
| Combined probe | 333.0 · 337.8 · 340.0 · 337.4 · 340.2 | 337.8 | 11,894,784 |

I measured elapsed time around each direct child launch and collected its peak RSS at exit. Both full external configurations also completed with byte-identical JSON and empty stderr. The single pairs below are observations only. They cannot establish a stable speedup.

| One complete run per build | Baseline ms | Combined probe ms |
| --- | ---: | ---: |
| Private 1 | 25,748 | 24,491 |
| Private 2 | 13,395 | 12,276 |

## How close is the prototype to Manyan?

The combined prototype missed both [release limits](../../docs/product.md#tla-006-performance) on every safety workload. Each ratio divides the prototype median by the Manyan median. The limit for each ratio was 1.10 at the time of this experiment.

| Workload | Prototype ms | Manyan ms | Time ratio | Prototype MiB | Manyan MiB | Peak RSS ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 338.627 | 164.767 | 2.06 | 11.422 | 7.234 | 1.58 |
| Private 1 | 24,478.902 | 8,460.063 | 2.89 | 16.703 | 6.281 | 2.66 |
| Private 2 | 12,477.696 | 5,072.419 | 2.46 | 16.578 | 6.125 | 2.71 |

I ran the prototype without counters against Manyan 0.23.0 on the same Mac. Each tool ran five fresh processes per workload with one worker. The first tool alternated each round. All 30 runs passed with matching state counts. I took separate medians for wall time and peak resident memory.

The [Milestone 4 comparisons](../../docs/milestone-4-results.md#development-comparisons) used different runs. Repeat the comparison with the implementation candidate. EWD840 still requires fairness.
