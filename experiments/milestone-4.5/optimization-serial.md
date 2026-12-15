# Safety checker experiments under lower load

The [first experiment](optimization-experiments.md) showed a possible 10.8% slowdown on Private 1 with all four changes. In this repeat, the same build **cut median time by 2.0%** and beat the baseline in all five rounds. The original run overlapped a spike in host load. Serial execution also removed competition between the two private models, so the repeat cannot separate those two effects.

**Pruning** was the fastest individual change on both private models. **Caching** produced the largest single gain on MCPaxosTiny. **Compression** saved memory in the wide-row control only. None of the six gotla builds reached the original target of at most 1.10 times Manyan's median time and median peak RSS on each model.

The [follow-up experiment](optimization-followup.md) tested the shared operator cache, PGO combinations and two expression specialization strategies. It also fixed an action-property crash in the experimental source-state cache.

## Full safety checks

Each cell gives the median of five fresh processes. Percentages compare wall time with the direct-loop baseline on the same model. Negative numbers mean less time.

| Build | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| Direct loops | 289.3 ms | 18.300 s | 11.128 s |
| A · Dependency-aware caching | 234.3 ms (−19.0%) | 18.433 s (+0.7%) | 11.243 s (+1.0%) |
| B · Early pruning | 287.8 ms (−0.5%) | **17.732 s (−3.1%)** | **10.564 s (−5.1%)** |
| C · Incremental filtered sets | 276.6 ms (−4.4%) | 18.359 s (+0.3%) | 11.023 s (−0.9%) |
| D · Compressed state rows | 292.0 ms (+0.9%) | 18.456 s (+0.9%) | 11.100 s (−0.3%) |
| All four | **222.6 ms (−23.1%)** | 17.935 s (−2.0%) | 10.687 s (−4.0%) |
| Manyan 0.23.0 | 160.2 ms | 8.171 s | 4.970 s |

| Median peak RSS in MiB | Direct loops | Cache | Prune | Sets | Rows | All four | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.58 | 10.62 | 10.64 | 10.70 | 10.61 | 10.69 | 7.17 |
| Private 1 | 13.50 | 13.58 | 13.59 | 13.72 | 13.70 | 14.03 | 6.27 |
| Private 2 | 14.11 | 14.33 | 14.03 | 14.42 | 14.42 | 14.72 | 6.12 |

The fastest gotla build for each model took **1.39×, 2.17× and 2.13×** Manyan's time. Peak memory reached **1.49×, 2.17× and 2.29×** its peak memory, respectively. Selecting the winner per model is an optimistic comparison. The CLI would need to perform well with one configuration.

## How sensitive were the results to host activity?

The baseline and each variant ran in the same round, with order reversed every other round. The combined build beat the baseline in all 15 pairs. Pruning won all 10 private pairs. Caching and incremental sets each won all five MCPaxosTiny pairs. Differences around 1% are too small to guide implementation from these samples alone.

A second comparison keeps only pairs where the host was at least 60% idle in both trials. It reports the median of the per-round time reductions, whereas the first table compares medians. The main conclusions survive the stricter filter.

| Workload | Best individual change | Time saved | All four, time saved |
| --- | --- | ---: | ---: |
| MCPaxosTiny | Cache | 19.5% (4 pairs) | 23.8% (4 pairs) |
| Private 1 | Prune | 3.1% (5 pairs) | 2.6% (4 pairs) |
| Private 2 | Prune | 5.6% (4 pairs) | 4.7% (5 pairs) |

Process CPU time tells a similar story. All four changes cut median CPU time by 23.3%, 2.0% and 4.2% respectively. Pruning cut private CPU time by 3.1% and 5.2%.

## Profile-guided optimization

The Go build trained on the four synthetic controls won all 15 pairs against its own baseline. On Private 2 the first experiment suggested a 19.4% regression. This repeat found a 7.0% reduction. The Private 1 profile comparison ran under more background activity than the primary checks. Compare builds within their own group.

| Workload | Go baseline | Go with profile | Time saved | Manyan plain C | Manyan with profile | Time saved | Manyan release |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 294.6 ms | 273.3 ms | 7.2% | 197.5 ms | 162.1 ms | 17.9% | 163.0 ms |
| Private 1 | 18.874 s | 17.903 s | 5.1% | 10.683 s | 8.299 s | 22.3% | 8.337 s |
| Private 2 | 11.180 s | 10.398 s | 7.0% | 6.761 s | 5.153 s | 23.8% | 5.148 s |

These are separate five-round comparisons. The Go profile was applied to the baseline alone. Its benefit in combination with pruning or caching remains unmeasured.

## What drives Manyan's performance?

These three-round medians measure the effect of disabling each feature separately in a plain C build. Positive percentages mean disabling the feature cost time. See the [source analysis](optimization-experiments.md#what-manyan-actually-uses) for the relevant code.

| Disabled feature | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| Constant operator cache | −1.6% | +32.2% | +13.1% |
| Single-bound loop specialization | +10.2% | +8.8% | +6.6% |
| Value interning during state encoding | −2.1% | −3.0% | −2.9% |
| Lazy application shortcut | −11.3% | −0.4% | −1.5% |

Disabling interning raised private peak RSS from 6.23 to 7.88 MiB and from 6.08 to 8.16 MiB. The small private timing effects of disabling lazy application changed direction since the first experiment. The operator cache and specialized loops show a more consistent benefit on both private workloads.

**Next experiment.** Measure a bounded cache for pure, state-independent operators keyed by definition and scalar arguments. It could reuse results across states, while A clears its entries at each expansion. Verify the dependency analysis and measure the overhead on MCPaxosTiny, where Manyan recorded no operator hits. Manyan's percentages cannot predict the gain in Go.

## Synthetic controls

| Control | Direct loops | Corresponding change | All four |
| --- | ---: | ---: | ---: |
| Repeated source-state predicate | 91.9 ms | 15.9 ms | 16.1 ms |
| Early rejection in a two-variable search | 115.1 ms | 17.2 ms | 18.1 ms |
| One replacement in a 64-element set | 92.4 ms | 62.8 ms | 64.1 ms |
| 200,000 distinct twelve-word rows | 82.8 ms | 85.0 ms | 96.8 ms |
| Same rows, median peak RSS | 34.22 MiB | 25.84 MiB | 25.78 MiB |

Compression alone saved 24.5% of peak memory on wide rows and took 2.6% more time. None of the three full checks showed a comparable memory saving.

## Run record

The [285 individual measurements](data/optimization-serial-samples.csv) cover the same experiment, workload, build and round combinations as the [original samples](data/optimization-samples.csv). The repeat ran on December 15, 2026 on the same Apple M4 Max, on AC power, using the original executables and a temporary measurement harness. Each process ran alone within the suite with one worker. No checker code changed.

- The 105 primary trials passed the configured safety checks with matching model identities and state counts. All six gotla builds emitted identical output on each model. The harness also verified executable hashes and compared output with the original runs for the primary and Go profile comparisons. The controls checked exhaustive outcomes and expected counts. The Manyan rebuilds matched release output.
- The first 35 MCPaxosTiny trials completed before a spike. The harness recorded host activity throughout. The initial interrupted Private 1 series was discarded in full. Subsequent launches waited for at least 45% CPU idle over roughly three seconds. Trials lasting at least 1.5 seconds required 40% idle averaged over the trial. Eleven attempts were retried on that basis. Elapsed time relative to other builds never determined acceptance.
- Two entire supplementary comparisons were repeated. The Mac slept during the first Private 1 Go profile comparison. Host idle fell below 40% during short MCPaxosTiny Manyan profile trials. Only the replacement groups are included. Across the 105 primary trials the median host idle fraction was 67.6%, with a minimum of 42.0%. The host was shared throughout.
- The CSV uses `base` for direct loops, `a` to `d` for the individual changes and `abcd` for their combination. `start_s` is relative to the first process. `cpu_ms` includes user and system time. `host_idle_pct` comes from host CPU counters over the trial, using a centered two-second window for shorter runs where available. `load1` is the one-minute load average near launch. The Manyan profile driver did not collect peak RSS. The CSV leaves those cells empty.
