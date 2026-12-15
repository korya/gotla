# Quantified predicates and repeated work

The [Milestone 4.5 profile](evaluator-results.md#remaining-costs) put quantifiers on most sampled stacks. That includes everything evaluated inside each loop. A faster loop addresses only part of that cost.

## What changed

[Planned workers](../../internal/eval/quantifiers.go) loop directly over sets with one variable per bound group. An existential search stops on its first witness. A universal search stops on its first counterexample. Inner domains stay lazy and see the current outer binding. Single-group filters, images and `CHOOSE` use the same iteration order as the interpreter.

The [general iterator](../../internal/eval/functions.go) handles tuples, shared bounds and direct integer ranges. Multi-group images and function construction also use it. This keeps a witness at the start of a billion-element range cheap. The original interpreter remains available as a control. The change preserves the full state graph and adds no persistent cache.

## Complete safety checks

The direct loops finished faster in all 15 paired runs. The native builds produced identical standard output on each workload. Manyan 0.23.0 agreed on verdicts and state counts. Each ratio divides the direct-loop median by the Manyan median.

| Workload | Baseline ms | Direct loops ms | Time saved | Manyan ms | Time ratio |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 336.158 | 294.605 | 12.4% | 161.965 | 1.82 |
| Private 1 | 20,546.155 | 18,503.642 | 9.9% | 8,241.223 | 2.25 |
| Private 2 | 12,316.317 | 11,143.356 | 9.5% | 5,069.188 | 2.20 |

| Peak RSS in MiB | Baseline | Direct loops | Manyan | Memory ratio |
| --- | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.297 | 10.547 | 7.172 | 1.47 |
| Private 1 | 13.562 | 13.594 | 6.250 | 2.18 |
| Private 2 | 14.172 | 14.234 | 6.125 | 2.32 |

Peak memory rose slightly on all three models. The largest median increase was 0.25 MiB. These runs alone cannot distinguish a lasting increase from process variation.

I used the [development comparison](../../docs/development.md#compare-safety-implementations) on an Apple M4 Max with Go 1.27.5. Build `43e96ce` as `base` and the direct loops as `candidate`. I omitted the unrelated `without-membership` entry from the test's series with a temporary Go overlay. Each model ran five times per tool in fresh processes with one worker, alternating the order each round. Local development continued during the experiment. Wall time and peak resident memory are separate medians.

The [release limits](../../docs/product.md#tla-006-performance) at the time required at most 1.10 times Manyan on each metric for every model. These three safety comparisons omit EWD840, which requires fairness.

## What repeats

I instrumented expression visits separately from timing. MCPaxosTiny ran to completion. Each private run stopped at 1,200 distinct states. The percentages describe those samples and count visits, which can vary in cost.

| Workload | Expression visits | Generation | Single-state and setup checks | Checks on state pairs | Inside repeated predicates |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 24,467,753 | 9.4% | 11.7% | 78.9% | 47.5% |
| Private 1 | 92,474,824 | 2.5% | 33.8% | 63.8% | 22.3% |
| Private 2 | 57,562,055 | 3.9% | 15.2% | 80.9% | 28.1% |

The first three percentages partition the baseline visits. The final column overlaps the state-pair column. A separate diagnostic build tracked recurring Boolean tests on outgoing transitions. It cleared its table at each source state and keyed up to 256 results by instruction and up to three scalar bindings. It excluded successor reads, effects, recursive execution and unknown dependencies.

The diagnostic build evaluated every hit to check agreement and counted the outermost hit only. The observed agreement gives an estimate of repeated work. It cannot establish that the analysis is sound on arbitrary programs.

Consider a check for a process that is ready now and holds a lock in the successor.

```tla
\E p \in Processes : Ready(p) /\ lock' = p
```

Suppose `Ready(p)` is pure and reads only the source state. A worker can remember its result for each process while checking successors of that state. It must still check `lock'` for each relevant edge, including edges to known states. Compute entries on first demand so an unreachable error or an empty domain stays unobserved.

### Cache experiment

I tried two temporary builds that reused successful results on a hit. The first used the 256-entry table above. The second limited the table to 64 entries and required at least 16 instruction visits during static analysis of a candidate expression. Each ran in a single worker. The table below gives median elapsed milliseconds for five fresh processes after a warm-up, reversing the order each round.

| Workload | Direct loops | 256 entries | 64 entries and size threshold |
| --- | ---: | ---: | ---: |
| MCPaxosTiny, complete | 299 | 235 | 227 |
| Private 1, 1,200 states | 1,041 | 1,124 | 1,073 |
| Private 2, 1,200 states | 644 | 749 | 695 |

Both prototypes matched the direct loops on standard output and exit status. The private samples ended with the state limit. These timings include process launch and differ from the complete comparison above.

Both caches hurt the private samples despite avoiding work. I left them out.

The [four follow-up experiments](optimization-experiments.md) measured a worker-local cache for expensive source-only tests alongside three other changes. The first cache design had no free local bindings. The follow-up also tested up to two scalar bindings.

## Which ideas transfer

1. **Reuse expensive guards first.** [Leuschel's ProB study](https://doi.org/10.1007/978-3-031-07727-2_8) reports a geometric mean speedup of 4.65 times with operation caching and compression together. Caching alone raised memory consumption by 10% on average. The paper's workloads and baseline differ from ours. [LTSmin](https://research.utwente.nl/files/5293820/LTSmin-author.pdf) tracks the state variables each transition reads. In gotla, apply that idea to expensive parts of state-pair checks first. Measure lookups, saved evaluations and memory together. Always check the complete key.
2. **Prune failing combinations inside a quantifier.** In `\E i \in S, j \in T : Eligible(i) /\ Match(i,j)`, one failed eligibility test can rule out every `j` for that `i`. Preserve demand order. An empty `T` must never force `Eligible(i)`. A skipped test must be pure and independent of `j`. [ProB's partial guard evaluation](https://stups.hhu-hosting.de/downloads/pdf/DobrikovLeuschelEnablingAnalysis.pdf) exploits related facts about when operations can become enabled.
3. **Index repeated queries.** [Liu, Stoller and Lin](https://www3.cs.stonybrook.edu/~stoller/papers/distalgo-TOPLAS.pdf) describe incremental maintenance of quantified queries and comprehensions. For repeated filters of the same records, measure building a temporary index once per source state. Charge its construction to the first lookup. Keep the ordered scan when indexing could force an unvisited expression or change which witness wins.
4. **Reduce the state graph only under explicit conditions.** [Körner and Leuschel](https://stups.hhu-hosting.de/downloads/pdf/koerner22-por-analysis.pdf) report state-space reductions for 37 of 1,169 invariant-preserving models in their study. Partial-order reduction needs independence, visibility and cycle checks. [Symmetry reduction](https://lamport.azurewebsites.net/tla/book-01-08-21.pdf#page=261) requires permutations that preserve the model and properties. Either can change state counts. Keep both outside the exact-count comparison and require separate justification for liveness and fairness.
5. **Use heuristics for finding bugs.** [Directed explicit-state model checking](https://edocs.tib.eu/files/e01fn06/519424840l.pdf) prioritizes promising paths to errors. Reordering alone leaves the same work to prove an exhaustive pass. A limited search must report an incomplete result if it runs out of budget.

## Verification

The [unit tests](../../internal/eval/quantifiers_test.go) exercise both workers, cancellation, empty domains, early exits, collection limits and fallback selection. The [CLI tests](../../cmd/gotla/finite_test.go) check seven additional scenarios against the interpreter, including output before a fault, primed reads and a large lazy range.

A prepared eight-by-eight existential search took a median of 1,149 ns with the interpreter and 1,021 ns with direct loops. Both reported zero allocations per operation across five samples.

```sh
go test -run '^$' -bench '^BenchmarkQuantifiers$' -benchmem -count=5 -benchtime=200ms ./internal/eval
go test -count=1 ./internal/eval ./cmd/gotla
```

All 258 acceptance trials matched the prior build across the local, public and full suites. The comparison normalized the random filename in the write-error case. The full suite passed 64 of 90 trials. The same 26 trials still defer temporal or fairness checks. The race detector, `go vet` and repository checks for arm64 and amd64 passed. Unit tests exercised every statement in `internal/eval/quantifiers.go`.
