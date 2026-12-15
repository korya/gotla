# Operator caching, Go profiles and expression specialization

The same experimental build won on all three models. It combined profile-guided optimization (PGO), source-state predicate caching, early pruning, a shared operator cache and expression paths selected during planning. It cut median wall time by **23.31%, 9.36% and 9.75%** relative to the direct-loop CLI and won all 15 matched rounds.

PGO alone saved 4.96–7.27% with no checker logic changes. It is the first change worth evaluating for release builds. Of the evaluator changes, prioritize the planned expression paths. Before promoting the operator cache, measure the full combination with just that cache removed. The normal CLI is unchanged.

The [execution experiments](execution-experiments.md) compare this prototype with register bytecode, generated Go and compact value storage.

## Full checks

Each cell reports median wall time across five fresh processes. Each percentage compares with the baseline in its column. Lower is better. The [165 measurements](data/optimization-followup-samples.csv) include process CPU time and host activity.

| Build in CSV | Changes from baseline | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `base` | Direct loops | 296.62 ms | 18.855 s | 11.259 s |
| `memo` | Shared operator cache | 296.81 ms (+0.07%) | 18.468 s (−2.05%) | 11.333 s (+0.65%) |
| `pgo` | Go PGO | 281.89 ms (−4.96%) | 17.598 s (−6.67%) | 10.441 s (−7.27%) |
| `ab` | Source-state cache and pruning | 241.09 ms (−18.72%) | 18.542 s (−1.66%) | 10.812 s (−3.98%) |
| `abpgo` | ab with PGO | 232.63 ms (−21.57%) | 17.834 s (−5.41%) | 10.796 s (−4.11%) |
| `mabpgo` | abpgo plus shared operator cache | 233.08 ms (−21.42%) | 17.484 s (−7.27%) | 10.693 s (−5.03%) |
| `special` | Expression paths selected at runtime | 303.85 ms (+2.44%) | 18.316 s (−2.86%) | 11.031 s (−2.03%) |
| `all` | mabpgo plus runtime paths | 238.61 ms (−19.56%) | 17.102 s (−9.30%) | 10.448 s (−7.21%) |
| `fused` | Expression paths selected during planning | 294.57 ms (−0.69%) | 18.032 s (−4.37%) | 10.868 s (−3.48%) |
| `full` | mabpgo plus planned paths | **227.47 ms (−23.31%)** | **17.090 s (−9.36%)** | **10.162 s (−9.75%)** |
| `manyan` | Pinned Manyan 0.23.0 | 164.31 ms | 8.419 s | 5.104 s |

## Memory and remaining gap

| Median peak RSS in MiB | Baseline | PGO | Full | Manyan | Full / Manyan time | Full / Manyan RSS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.73 | 10.47 | 10.58 | 7.25 | 1.38× | 1.46× |
| Private 1 | 13.22 | 13.36 | 13.53 | 6.27 | 2.03× | 2.16× |
| Private 2 | 13.98 | 13.92 | 14.34 | 6.14 | 1.99× | 2.34× |

The full build increased median private peak RSS by 0.31 and 0.36 MiB. All three models exceeded the original 1.10× target for both metrics. These are one-worker safety experiments. They say nothing about liveness or parallel scaling.

## 1. Cross-state operator memoization

The [existing evaluator](../../internal/eval/plan.go) already keeps successful calls across state expansions. The [planner](../../internal/optimize/plan.go) requires a closed constant-level body with a loop or recursion. The cache key includes the call site and up to four tagged scalar arguments. This differs from the [source-state predicate cache](optimization-experiments.md), which clears on every expansion.

The prototype shares eligible single-argument calls by compiler-assigned definition ID within a worker. It excludes instance contexts from sharing. A 512-slot table verifies the definition and full tagged word. Collisions fall back to the bounded map.

The worker can inspect available state, field and function values without forcing an unavailable argument. It keeps the normal lazy path for missing keys, effects, composite arguments, recursive frames and primed evaluation. Other arities keep their existing behavior.

| Operator hits in separate diagnostic runs | Existing cache | Prototype |
| --- | ---: | ---: |
| MCPaxosTiny | 0 | 0 |
| Private 1 | 28,917,033 | 35,241,410 |
| Private 2 | 13,144,782 | 19,690,002 |

Private 2 gained 6.55 million hits but essentially no CPU time in isolation. The baseline already avoided much of the work. The additional hits alone cannot establish how much time was saved. Sharing, argument lookup and the new table changed together. The [Manyan experiment](optimization-serial.md) removed its existing cache entirely, so its slowdown measures a different effect.

## 2. PGO with caching and pruning

All profiled builds reused the same profile trained on the four synthetic controls. Adding PGO to `ab` saved 3.51%, 3.82% and 0.14%. On both private workloads, `abpgo` lost to PGO alone in all five rounds. The improvement on MCPaxosTiny was substantial. The cost of checking a cache can outweigh the work it removes on other inputs.

Adding shared memoization to `abpgo` saved 1.97% and 0.96% on the private cases and cost 0.19% on MCPaxosTiny. Treat differences near 1% cautiously with five samples. No result here isolates training on representative real models.

## 3. Expression specialization

Private 1 and Private 2 made about 188 million and 108 million explicit function applications, respectively. The diagnostic run counted only instructions visited at least 1,000 times each.

The first prototype inspects operands at runtime and reads common leaves directly. The second identifies lookup and equality patterns during planning, including indexed fixed functions, current-state functions, local values and record fields. It also uses a bit mask for small sets of tagged literals. Unrecognized shapes retain ordinary evaluation. The second version changes both selection time and pattern coverage.

Adding planned paths to `mabpgo` saved 2.41%, 2.25% and 4.97%, winning all 15 pairs. Against `all`, the planned version saved 4.67% on MCPaxosTiny and 2.74% on Private 2. The 0.07% difference on Private 1 is inconclusive. The full build beat PGO alone by 19.31%, 2.89% and 2.67%, winning every paired round.

## Validation and host activity

On December 15, 2026, an Apple M4 Max on AC power ran one process at a time with one worker. Go 1.27.5 built the variants through temporary overlays. Build order reversed on alternate rounds. All trials used the original inputs, check settings and pinned Manyan executable. The harness checked model identities, matching state counts, successful outcomes and byte-identical gotla output against the [earlier serial baseline](optimization-serial.md).

An action-property test without local bindings exposed a nil dereference in the experimental source-state cache. The prototype now checks for a binding frame before reading recursion depth. The baseline CLI passed the case. All timing tables here use fresh runs after the fix.

All ten gotla builds matched on 20 targeted cases, 108 generated cases and 86 public acceptance trials. These include the same 26 unsupported outcomes. The leading overlay also passed the full Go race suite and go vet. Rebuilding the kit against a clean checkout produced identical overlay sources. Equivalence on these cases is insufficient to guarantee general correctness.

Launches waited for at least 50% idle CPU over roughly three seconds. Attempts lasting at least 1.5 seconds required 45% idle over the attempt. The harness retried four Private 1 attempts and eighteen Private 2 attempts. It never selected trials by relative speed.

The CSV estimates idle percentage from periodic samples during each process. Short runs use a centered two-second window. This can differ slightly from the launch and completion snapshots used for retries. Median host idle was 58.0%, 58.2% and 54.2%. The host was shared throughout.

For the full build versus baseline, the median of the five paired time reductions was 23.62%, 9.36% and 10.88%. The corresponding reductions in median process CPU time were 23.64%, 9.92% and 10.07%. The same direction across these measures supports the main speedup. Small differences among the faster builds need further replication.
