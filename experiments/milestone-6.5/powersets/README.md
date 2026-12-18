# Powerset filters and set unions

**MCInnerSerial now finishes in 588 ms** on the original two-process configuration. The candidate and both references passed with 195 distinct states. TLCSailfish2 still has an open five-round comparison. The smaller three-round run finished with 560,415 states in all three executables.

## Original MCInnerSerial

| Build | Runs | CPU ms | Elapsed ms | Peak MiB | Outcome |
| --- | ---: | ---: | ---: | ---: | --- |
| Remote master `d91121c` | 1 | 240,622.890 | 240,010.983 | 42.422 | External timeout |
| Candidate | 5 | 586.469 | 587.681 | 11.219 | Pass |
| Manyan 0.23.0 | 1 | 204,109.732 | 205,620.689 | 50.531 | Pass |

The long baseline and Manyan trials overlapped other work, including a TLC check. Their times indicate the scale of the gap. The timeout records resources consumed up to termination. The candidate ran separately. The shorter controlled comparisons below isolate the effects.

Two TLC 2.19 runs agreed on the original `Spec` with `Constraint`, `DataInvariant`, deadlocks and `AlwaysResponds`. It warned that state constraints can change the meaning of liveness. The comparison covers this constrained graph only. Manyan and TLC generated 6,181 states and found 195 distinct states at depth five. Each candidate run returned the same JSON with all requested checks complete.

This adds one comparison to the [35 earlier retries](../extended/README.md#separate-retries). Across these separate runs, gotla agrees on 35/36 by default and 36/36 with `--temporal-view` for MCDistributedReplicatedLog. That leaves 41 of 77 reference gaps open. The frozen 111/111 result and independent verification count stay unchanged.

## Why it changed

`UpdateOpOrder` tries many successor relations for the same queue. Each attempt evaluates `Serializable'`, which looks for an extension in the set of strict total orders. With three operation IDs, the square has nine pairs, hence 512 possible relations. Only six are strict total orders.

The set of orders depends on the queue. The extension check also depends on the proposed relation. Caching the entire Boolean answer by queue would be unsound. Instead, the optimizer walks the filter and all bound domains to collect its inputs. The worker reuses only the filtered set and checks each proposed relation against it.

```text
queue Q ──► possible orders for Q ──┬─► extension test for relation A
                                   ├─► extension test for relation B
                                   └─► extension test for relation C
queue Q′ ─► separate cache key
```

Only pure filters with known inputs qualify. An unassigned candidate, unstable key or oversized tree takes the interpreter path. Temporary candidate inputs must be interned before reuse. The [cache limits](../../../docs/architecture.md) apply per worker and cover retained keys and results. The checker never stores a scratch handle in the cache.

Two eight-second allocation profiles of the baseline identified different sources of cost. Record domain slice growth accounted for 587 MiB of 612 MiB allocated on MCInnerSerial. On TLCSailfish2, appending operands of binary unions accounted for 117 MiB of 205 MiB. These are cumulative sampled allocations. Peak resident memory appears separately in the tables. The candidate keeps four domain descriptors inline and merges two ordered sets into one scratch allocation.

[Manyan’s evaluator](https://github.com/soasme/manyan/blob/3521239f/manyan.c#L1988-L2051) streams filtered powersets in canonical order. It reuses a subset buffer, discards temporary predicate storage and copies accepted values. Gotla already streamed pure powerset filters before this experiment. Repeated evaluation across assignments was the larger issue here.

## Isolated experiments

These are five-run medians on original files, in milliseconds and MiB. MCInnerSerial stopped at 150 states and TLCSailfish2 at 10,000. All runs returned the same incomplete JSON per model, with every check pending. The state cap measures exploration only under [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). Manyan lacks an equivalent cap.

| Build | Inner CPU | Inner elapsed | Inner RSS | Sailfish CPU | Sailfish elapsed | Sailfish RSS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| master | 132.299 | 130.104 | 11.984 | 416.134 | 417.939 | 13.203 |
| Stream | 131.295 | 129.068 | 11.750 | 419.686 | 421.860 | 13.391 |
| Prune | 35.721 | 35.099 | 11.391 | 405.531 | 406.139 | 13.156 |
| Incremental | 34.238 | 35.173 | 11.328 | 399.976 | 402.592 | 13.266 |
| Specialize | 13.455 | 14.403 | 10.359 | 404.011 | 405.248 | 13.234 |
| Four together | 13.482 | 14.292 | 10.266 | 406.976 | 407.748 | 13.281 |
| Generate | 11.298 | 12.339 | 10.016 | 410.357 | 410.445 | 13.422 |
| Filter cache | 11.639 | 12.440 | 10.094 | 421.998 | 423.306 | 13.234 |
| Record domains | 122.134 | 123.434 | 9.891 | 419.026 | 420.073 | 13.344 |
| Sorted union | 132.361 | 129.470 | 12.188 | 392.131 | 394.100 | 12.344 |
| Candidate | 10.522 | 11.733 | 8.375 | 392.466 | 398.049 | 12.234 |
| All probes | 8.022 | 8.898 | 9.703 | 383.058 | 386.172 | 12.625 |

The first four experiments used disposable interpreter overlays. They estimate opportunities under known model assumptions. The candidate contains none of the model-specific rules.

- **Stream** enumerates action choices on demand in canonical order. Both models usually exhaust the domain.
- **Prune** rejects relations of the wrong cardinality and deliveries with fewer than three vertices before interpreting the predicate.
- **Incremental** reuses the shared prefix of neighboring subsets. It tracks a pair mask for order checks or a distinct-node count for deliveries. The relation probe still checks transitivity in the interpreter.
- **Specialize** uses the strict-order laws on a bit mask. It replaces the size of the projected node set with the delivery size for vertices from one round.
- **Four together** enables all four. The rules overlap, so their gains cannot be added.
- **Generate** replaces the inner order powerset with permutations. For each permutation it emits exactly the pairs whose first element precedes the second. It starts same-round deliveries at size three. This additional probe ran separately.
- **Filter cache**, **Record domains** and **Sorted union** isolate the three general changes. **Candidate** combines those changes with a shared retention budget for filter keys and values. **All probes** adds the first four experiments to the three general prototypes.

All three experiments passed the full MCInnerSerial check with 195 states. Direct generation took 695 milliseconds. The four combined probes took 4,970 ms and all probes together took 253 milliseconds. These experimental shortcuts were limited to the two staged models.

A generic optimizer must prove the laws and show that the projection is injective. It must also rule out effects and preserve evaluation errors. The small extra gain on Sailfish does not justify adding them.

## Smaller exhaustive controls

| Model | Build | CPU ms | Elapsed ms | Peak MiB | States |
| --- | ---: | ---: | ---: | ---: | ---: |
| MCInnerSerial one process | master | 12.097 | 13.869 | 9.547 | 9 |
|  | Candidate | 5.064 | 6.043 | 8.094 | 9 |
|  | Manyan | 7.344 | 8.864 | 4.750 | 9 |
| TLCSailfish2 two rounds | master | 44.408 | 45.539 | 9.406 | 1,143 |
|  | Candidate | 39.787 | 40.630 | 7.812 | 1,143 |
|  | Manyan | 30.058 | 31.878 | 4.688 | 1,143 |
| TLCSailfish2 three rounds | master | 50,195.980 | 50,286.823 | 377.250 | 560,415 |
|  | Candidate | 46,788.996 | 46,943.836 | 241.031 | 560,415 |
|  | Manyan | 30,571.130 | 30,710.820 | 85.141 | 560,415 |

On the three-round configuration, elapsed time fell by 6.6% and peak RSS by 36.1% against master. Manyan remained faster and smaller. In the next eight-second profile of the original model, `Pool.Keep` accounted for 68.55 MiB of 92.10 MiB allocated, including copies of child arrays. Investigate which composite values need permanent storage on repeated transitions.

Only `Proc` changed to `{p1}` on the smaller MCInnerSerial. Only `R` changed to `1..2` or `1..3` on Sailfish. The one-process and two-round rows use five runs each. The three-round rows use one run per tool, in sequence while the second TLC check ran. These reductions do not count toward compatibility coverage.

## Reproduction and controls

See [all process measurements](trials.csv). The short series rotated build order each round. Each column reports its own median.

CPU adds user and system time from `wait4`. Elapsed time includes launch through exit. RSS is the process high-water mark. These workloads are separate from the four [TLA-006 release workloads](../../../docs/product.md#tla-006-performance).

- Apple M4 Max, macOS 26.5.1, Go 1.27.5, one worker and `GOMEMLIMIT=512MiB`. Build with `CGO_ENABLED=0 go build -trimpath -o gotla ./cmd/gotla`. The measured candidate SHA-256 was `db270e8cebbfe2478d50058d9bceefce505fb890d5f00c206275186f3952f463`.
- Use [the staging procedure](../reference-gaps/summary.md#reproduction-details) at Examples `e49bb98b42b19f73a9b9f449e6b6563a44156406`. The directories are `SpecifyingSystems/AdvancedExamples` and `dag-consensus`. In separate copies, set `model` to `MCInnerSerial` or `TLCSailfish2`. Use TLC 2.19 with `-Xmx1536m -XX:+UseParallelGC` and one worker.
- Add `INVARIANT Probe` to temporary configurations. Define `Probe == opOrder = {}` on MCInnerSerial or `Probe == \A n \in N \ F : round[n] < 2` on Sailfish. Both gotla builds and Manyan rejected each edit. Gotla produced byte-identical counterexamples with three and five states respectively.
- We measured a nine-element candidate in three 250 ms Go benchmark runs. The median direct filter took 15,601 ns and five allocations. Repeated cache hits took 95 ns and zero allocations. Merging two 24-element sets with eight common members took 97 ns and zero allocations after warm-up.

```sh
"$gotla" check "$model.tla" --config "$model.cfg" --workers 1 --json
"$manyan" -workers 1 -config "$model.cfg" "$model"
go test ./internal/eval ./internal/value -run '^$' \
  -bench '^Benchmark(CandidateFilter|Union)$' -benchmem -benchtime=250ms -count=3
```
