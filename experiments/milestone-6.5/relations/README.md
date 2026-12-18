# Compact relations and ordered filters

TLCSailfish2 represents its graph as a set of ordered pairs. The [previous measurements](../retention/README.md) found that a three-round search retained over 15 million words in sets and functions. A worker now stores eligible sets in two words and uses a worker-local index to answer edge queries. All the configurations below keep their original checks. The reduced models change only the round bound.

## Three rounds

All builds passed with 560,415 distinct states. Each row reports independent medians for the whole process. Master includes none of the changes in this series. Baseline includes the [powerset and sorted union](../powersets/README.md) and [retained value](../retention/README.md) changes. Candidate adds compact relations and indexed filtering.

| Build | Runs | CPU ms | Elapsed ms | Peak MiB |
| --- | ---: | ---: | ---: | ---: |
| Master `d91121c` | 1 | 51,261.742 | 51,584.774 | 376.484 |
| Baseline | 3 | 45,432.860 | 45,879.990 | 230.453 |
| Candidate | 5 | 32,759.250 | 33,034.718 | 161.000 |
| Manyan 0.23.0 | 5 | 29,970.154 | 30,057.600 | 85.719 |

Relative to the baseline, the candidate reduced elapsed time by **28.0%** and peak RSS by **30.1%**. Relative to the single master run, those reductions were 36.0% and 57.2%.

The candidate took 2.98 s longer than Manyan and used 1.88 times its peak RSS. Applying the project's limits to this workload gives a time allowance of 32.058 s and a memory allowance of 214.30 MiB. The candidate was 0.98 s over the time limit and inside the memory limit.

## What made the difference

The pilot compared representations and lookup strategies on the **original five-round configuration**, stopping at 25,000 states. These are three-run medians within each series. The state cap always produced an incomplete result with every check still pending, as required by [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). Manyan lacks a matching state cap.

| Series | Change | CPU ms | Elapsed ms | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| Pilot | Baseline | 1,074.333 | 1,075.539 | 17.828 |
| Pilot | One byte per pair | 1,192.813 | 1,196.958 | 15.453 |
| Pilot | Two-word bitset | 1,203.331 | 1,203.393 | 15.125 |
| Pilot | Bitset and direct pair lookup | 955.209 | 956.242 | 14.438 |
| Scan | Direct lookup with a type guard | 925.062 | 926.611 | 15.062 |
| Scan | Reuse the relation across a filter | 751.885 | 751.388 | 14.391 |
| Rows | Reuse the relation across a filter | 754.136 | 754.064 | 15.469 |
| Rows | Index pairs by first endpoint | 734.745 | 734.629 | 15.141 |

Packing alone made repeated lookups slower. In the larger three-round check, the bitset alone took 51.26 s. Direct membership took 41.56 s, reusing the relation across a filter took 33.37 s, and grouping pairs by first endpoint took 32.40 s. Each prototype ran once at this size. The integrated implementation assigns positions lazily, so a model can store unrelated tuples without consuming dictionary capacity.

A first implementation made `Pool.Items` too large for Go to inline. On MCInnerSerial, median CPU time increased from 590 to 650 ms. Moving the stable lookup behind a helper let Go inline the scratch path again.

In the follow-up trial, shrinking the temporary mask alone took 655 milliseconds. Restoring inlining took 602 ms, against a baseline of 592 milliseconds. The final candidate still has a small cost on this control.

### Fixed work and allocations

Two instrumented builds read Go runtime counters after reaching 100,000 states of the original Sailfish configuration. Both retained 100,563 values. These are cumulative allocations including startup, separate from peak resident memory.

| Build | Heap allocations | Allocated bytes | GC cycles |
| --- | ---: | ---: | ---: |
| Baseline | 13,896 | 58,220,672 | 7 |
| Candidate | 32,421 | 44,365,936 | 7 |

The candidate allocated 23.8% fewer bytes. It made more allocations because a cache miss reconstructs a sorted slice. An earlier caller may still be reading the evicted slice. A separate counter build found 99,957 packed relations and 204,811 retained payload words across all composites.

The same probe counted 899,822 binary unions. Only the left operand was packed in 216,065 cases. Neither operand was packed in the rest. None of 55 intersections or 717,471 differences had a packed input. A fast path requiring two packed operands would have seen no use here. The existing ordered merge handles unions.

## Repeated controls

Each row is the median of five trials. The full MCInnerSerial baseline and candidate passed with 195 states. See the [original reference runs](../powersets/README.md#original-mcinnerserial) for the master timeout and Manyan's 205.62 s pass on this configuration.

| Model | Build | CPU ms | Elapsed ms | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| Two rounds, 1,143 states | Master | 45.729 | 46.836 | 9.438 |
| | Baseline | 39.648 | 41.153 | 7.750 |
| | Candidate | 29.269 | 30.633 | 7.734 |
| | Manyan | 30.886 | 32.841 | 4.688 |
| Five rounds, 25,000-state cap | Baseline | 1,097.672 | 1,104.013 | 17.953 |
| | Candidate | 759.392 | 762.294 | 15.359 |
| MCInnerSerial | Baseline | 593.501 | 597.475 | 11.328 |
| | Candidate | 600.960 | 603.149 | 11.375 |

Gotla returned identical JSON across the builds checked on each input. The [deliberately failing invariants](../powersets/README.md#reproduction-and-controls) produced the same five-state Sailfish trace and three-state MCInnerSerial trace under [TLA-014](../../../docs/product.md#tla-014-safety-traces). Manyan also rejected the Sailfish invariant. The original five-round check remains open.

The CLI tests grow a relation from 128 to 129 pairs and shrink it again. They also vary the relation by endpoint and check bad lookups in empty and nonempty domains. Pool tests exercise rollback, forced hash collisions, eviction while an earlier view remains live, and temporarily borrowed endpoints. The focused `BenchmarkRelationFilter` scan of 16 candidates took 44–47 ns with zero allocations per operation in four 250 ms runs.

## Remaining CPU costs

A CPU profile of the candidate on the original model stopped at 180,000 states. Of 6.65 s of samples, `Worker.expr` accounted for 16.7% directly. `Worker.releaseBody` accounted for 10.1% directly and 12.3% including callees. Almost all of that routine's direct cost came from scanning saved bindings before reclaiming scratch storage. The indexed row filter accounted for 1.5% including callees. These figures describe this capped run only.

The next useful experiment is to track which outer bindings can still reference scratch values created during a predicate. Compare the cost of maintaining that information against scanning every outer slot. A reset must preserve every live borrowed value, including lazy arguments first evaluated in the predicate and saved post-state arguments.

## Reproduction

Use the [staging procedure](../powersets/README.md#reproduction-and-controls) and the pinned Examples files. Set `R` to `1..2` and `1..3` in separate copies of TLCSailfish2. For capped trials, keep `R == 1..5` and append `--max-states 25000` to the gotla command. The 100,000-state probe changes only the cap and adds instrumentation.

```sh
GOMEMLIMIT=512MiB gotla check TLCSailfish2.tla --config TLCSailfish2.cfg --workers 1 --json
manyan -workers 1 -config TLCSailfish2.cfg TLCSailfish2
```

The machine was an Apple M4 Max running macOS 26.5.1. Go 1.27.5 built the executables with `CGO_ENABLED=0` and `-trimpath`. Manyan was pinned to 0.23.0. Each process ran with one worker.

CPU combines user and system time, elapsed time includes process launch, and peak RSS comes from `wait4`. The machine also ran background services. Scheduling and memory pressure can affect individual trials.

[Raw trials](trials.csv) use `reference`, `base`, `large` and `extra` for the three-round table. Those timings were collected in separate batches. The `short` and `repeat` series rotate the build order. The other series cover exploratory builds. `Bits`, `Probe`, `Small`, `Inline`, `Guard`, `Filter` and `Rows` refer to the successive prototypes above.

The benchmark uses the [TLA-006](../../../docs/product.md#tla-006-performance) limits for context. The release suite uses different models.
