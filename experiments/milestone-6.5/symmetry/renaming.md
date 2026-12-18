# Reusing renamed values and ordering interchangeable IDs

On 2026-12-18 the [symmetry store](../../../docs/architecture.md#symmetry-reduction) used **12–44% less CPU** than master on the reduced KVS and MultiPaxos checks. Manyan still took less time and memory on all three. The [trial log](renaming.csv) separates completed checks, state limits and the original survey runs.

## Which optimizations helped?

The original store already filtered permutations by occurrence count. It could still rebuild nested values repeatedly to compare tied renamings. Four prototype changes were measured independently and together on fixed prefixes of the three original configurations. Positive percentages mean CPU saved relative to the baseline in the same five-run series.

| Prototype | KVS Large | KVS Medium | MultiPaxos |
| --- | ---: | ---: | ---: |
| Cache renamed immutable subvalues | 25.5% | 12.3% | 19.5% |
| Compare nested values lazily | 3.7% | 3.7% | 3.1% |
| Order interchangeable IDs directly | 31.5% | −1.3% | 2.6% |
| Reuse unchanged fields | 4.1% | 8.1% | −1.3% |
| All four | 40.2% | 6.2% | 18.8% |

The original MultiPaxos input has two symmetry groups, so direct ordering fell back to the existing algorithm. Its apparent gain illustrates the noise in the prototype measurements. On Medium, ranking two IDs cost about as much as trying both permutations. The implementation caches retained composites and restricts direct ordering to eligible single groups of at least three atoms. The other two changes added little in combination.

## Completed searches

Five-run medians for the integrated implementation. Every run passed exhaustively with the same distinct count and no pending checks. KVS checks `TypeInvariant`, `TxLifecycle` and deadlock. MultiPaxos checks `TypeOK`, `Linearizability` and deadlock.

| Configuration | Build | States | CPU s | Wall s | Peak MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| Large reduced | master | 36,720 | 1.121 | 1.121 | 14.44 |
| Large reduced | candidate | 36,720 | 0.631 | 0.634 | 14.69 |
| Large reduced | Manyan | 36,720 | 0.232 | 0.235 | 5.27 |
| Medium reduced | master | 65,520 | 1.235 | 1.236 | 18.45 |
| Medium reduced | candidate | 65,520 | 1.083 | 1.083 | 18.64 |
| Medium reduced | Manyan | 65,520 | 0.406 | 0.408 | 6.05 |
| MultiPaxos Small | master | 343,796 | 8.425 | 8.421 | 83.12 |
| MultiPaxos Small | candidate | 343,796 | 6.939 | 6.935 | 76.94 |
| MultiPaxos Small | Manyan | 343,796 | 4.002 | 4.011 | 39.80 |

## Original inputs

The same limits on both gotla builds produced byte-identical incomplete results, exit 2, with every check still pending ([TLA-003](../../../docs/product.md#tla-003-incomplete-runs)). These five-run medians measure early exploration. The limits count distinct states. Manyan was excluded from this series because the same state limit was unavailable.

| Input | Limit | Build | CPU s | Wall s | Peak MiB |
| --- | ---: | --- | ---: | ---: | ---: |
| Large | 75,000 | master | 1.371 | 1.372 | 22.25 |
| Large | 75,000 | candidate | 0.769 | 0.774 | 22.53 |
| Medium | 125,000 | master | 1.053 | 1.048 | 29.16 |
| Medium | 125,000 | candidate | 0.927 | 0.923 | 29.39 |
| MultiPaxos | 45,000 | master | 1.146 | 1.140 | 37.27 |
| MultiPaxos | 45,000 | candidate | 0.962 | 0.960 | 37.38 |

Each uncapped input reached the external 180-second deadline on master, the candidate and Manyan. These nine trials provide no verdict or completion speed. They ran concurrently by workload, one trial per tool and input. The [log](renaming.csv) includes CPU and peak memory at termination.

The baseline and Manyan observations came from the preceding prototype investigation on the same Mac, using the same inputs. Baseline commit `d37ea07` has the same source tree as `12a5e8e`. Peak memory at a deadline can reflect different amounts of completed work.

## Correctness and remaining costs

- [Store tests](../../../internal/store/symmetry_columns_test.go) compare 3,584 rows with exhaustive permutation search. They include absent atoms, tied counts, subsets and nested function results. A separate seven-atom check reaches the permutation budget. [Cache tests](../../../internal/store/rename_cache_test.go) cover collisions, eviction, scratch reuse, rejected rows, promotion limits and borrowed temporal images.
- Instrumented builds hashed candidate rows, canonical rows, concrete representatives, assigned IDs and duplicate decisions in order through 2,000 distinct states per original input. The hashes matched across 8,112, 8,255 and 4,224 successful insertions including duplicates. On Large, direct ordering removed 19,637 comparisons between competing renamings. The other two inputs kept the original comparison counts.
- Separate witness modules added `Cardinality(tx) # 2` on KVS and `Cardinality(msgs) # 2` on MultiPaxos. Both builds returned exit 1 with identical JSON, including three-, three- and two-state traces. The [CLI regression](../../../cmd/gotla/finite_test.go) checks the actual IDs along the trace. No additional TLC verification credit follows from these measurements.
- In separate seven-second CPU profiles of the original inputs, `Symmetric.Intern` including callees accounted for 58%, 52% and 53% of samples. Growing the slice of concrete representatives accounted for 44% and 49% of cumulative allocated bytes on Large and Medium. On MultiPaxos, `Pool.Keep` including callees accounted for 57% of allocated bytes. These are allocation totals over time. Peak RSS is measured separately.

## Reproduction

Use [survey staging](../reassessment/README.md#reproduction) at Examples `e49bb98`. For KVS, use `KeyValueStore/MCKVS.tla` and `MCKVSSafetyLarge.cfg` or `MCKVSSafetyMedium.cfg`. For the completed runs only, set `Key = {k1, k2}` in copies of both configurations and `Val = {v1}` in the Large copy. Preserve the original symmetry, transaction IDs and invariants. Use `MultiPaxos-SMR/MultiPaxos_MC.tla` with `MultiPaxos_MC.cfg` for the original and `MultiPaxos_MC_small.cfg` for the completed runs.

The baseline is `12a5e8e`. The integrated build uses the store changes at `ebb2418`. Both use Go 1.27.5 on an Apple M4 Max with `CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$OUT/gotla" ./cmd/gotla`. Use [Manyan 0.23.0](../../../testdata/tools.json). In each staged directory, set `MODULE` to the module name without the extension and `CFG` to the configuration filename.

```sh
export GOMEMLIMIT=2GiB
"$OUT/gotla" check "$MODULE.tla" --config "$CFG" --workers 1 --json
"$MANYAN" -workers 1 -config "$CFG" "$MODULE"
```

Append `--max-states` and the indicated limit for capped checks. Rotate tools over five rounds, one process at a time. Record elapsed time around each launch and use `wait4` for user plus system CPU and maximum RSS.

The monitor polled every half second with a 2,048 MiB ceiling and a 60-second timeout for short trials. The original uncapped runs used 180 seconds. Some diagnostic builds and tests overlapped on the same Mac. Treat small changes as provisional. These models fall outside the [TLA-006 release suite](../../../docs/product.md#tla-006-performance).
