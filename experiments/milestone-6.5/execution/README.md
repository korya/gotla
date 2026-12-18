# Reusing constant sets and selecting process actions

Two of the three original [survey timeouts](../reassessment/README.md) completed on December 18, 2026. LeastCircularSubstring and DijkstraMutex passed with the same distinct-state counts as Manyan. SlushLarge reached the deadline on all three builds.

The compiler preserves the symbol for a named set that resolves to a call. The evaluator can reuse a closed set after the first membership test. At 500 admitted string states the original evaluated the union 501 times. The candidate evaluated it twice, once for initialization and once for membership.

The planner recognizes distinct string guards on the same process counter. The evaluator jumps to the matching arm and runs its original guard. At a 400,000-state limit, median CPU fell by 37% for Dijkstra and 15% for SlushLarge. These runs used the existing full-width state store.

## Measurements

The [individual trials](trials.csv) use one worker per process. Each metric below is a median for repeated trials or one observation where the table shows a single run. A state count indicates a completed pass.

| Configuration | Build | Runs | States or stop | CPU s | Wall s | Peak MiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| MCLeastCircularSubstringMedium | master | 1 | deadline | 178.185 | 180.796 | 1756.14 |
| MCLeastCircularSubstringMedium | cache | 5 | 1,007,232 | 2.414 | 2.424 | 139.14 |
| MCLeastCircularSubstringMedium | candidate | 5 | 1,007,232 | 2.441 | 2.559 | 140.77 |
| MCLeastCircularSubstringMedium | manyan | 5 | 1,007,232 | 1.266 | 1.271 | 98.89 |
| DijkstraMutex Safety-4-processors | master | 1 | deadline | 178.241 | 180.776 | 1946.03 |
| DijkstraMutex Safety-4-processors | candidate | 1 | 33,288,512 | 120.393 | 123.187 | 1984.08 |
| DijkstraMutex Safety-4-processors | manyan | 1 | 33,288,512 | 80.624 | 81.446 | 1093.41 |
| SlushLarge | master | 1 | deadline | 177.506 | 180.353 | 1901.06 |
| SlushLarge | candidate | 1 | deadline | 177.011 | 180.322 | 1993.48 |
| SlushLarge | manyan | 1 | deadline | 177.411 | 180.170 | 1479.27 |
| SlushSmall | master | 5 | 274,678 | 1.599 | 1.609 | 35.72 |
| SlushSmall | candidate | 5 | 274,678 | 1.371 | 1.378 | 36.00 |
| SlushSmall | manyan | 5 | 274,678 | 0.927 | 0.935 | 19.73 |
| DijkstraMutex Safety-4-processors (400k limit) | master | 3 | state-limit | 1.750 | 1.801 | 39.33 |
| DijkstraMutex Safety-4-processors (400k limit) | candidate | 3 | state-limit | 1.095 | 1.100 | 39.81 |
| SlushLarge (400k limit) | master | 3 | state-limit | 1.673 | 1.678 | 39.75 |
| SlushLarge (400k limit) | candidate | 3 | state-limit | 1.415 | 1.425 | 39.06 |

The string model still took about twice as long as Manyan. Dijkstra took about 51% longer and came within 64 MiB of the memory limit. These models fall outside the four [TLA-006 release workloads](../../../docs/product.md#tla-006-performance). Some trials ran concurrently on a shared Mac. Small timing differences need replication.

A deadline measures resource use until the monitor stopped the process. It supplies no verdict or completion time. The equal state limits returned incomplete with exit status 2 under TLA-003. SlushSmall uses a separate published configuration and provides a complete comparison.

## Correctness checks

- TLC 2.19 completed the unchanged string check twice during the investigation. Both runs generated 1,017,073 states and found 1,007,232 distinct states. The candidate checked `TypeInvariant`, `Correctness` and deadlock on every run.
- Dijkstra completed the configured mutual exclusion and deadlock checks. The matching count comes from Manyan. This experiment leaves the permanent TLC survey totals unchanged.
- Separate diagnostic builds hashed source IDs, action IDs, rendered state values, destination IDs and freshness in order. The candidate matched master through the first 500 admitted string states and the first 10,000 states of each large process model. This covers 501, 29,654 and 37,337 candidates respectively, including the candidate that triggered each limit.
- The CLI scenarios compare ordinary and planned execution, including overlapping labels, effects, multiple participants, nested choices, failed lookups, safety traces and fair loops.

## Reproduction

Use the [survey staging procedure](../reassessment/README.md#reproduction) and [tool pins](../../../testdata/tools.json) on Apple Silicon. The trials used Go 1.27.5 and an M4 Max. The baseline uses `150f230`. The cache build includes only the compiler change (`9c60e2d`). The candidate also includes direct dispatch (source at `853bfd4`). Build each revision with `CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$OUT/gotla" ./cmd/gotla`.

Use each staged directory as the working directory. Set `MODULE` to the root module name and `CFG` to the configuration filename. Use `MCLeastCircularSubstring`, `MC` in Safety-4-processors, or `Slush`.

```sh
GOMEMLIMIT=2GiB "$OUT/gotla" check "$MODULE.tla" --config "$CFG" --workers 1 --json
"$MANYAN" -workers 1 -config "$CFG" "$MODULE"
```

For the bounded gotla runs append `--max-states 400000`. Sample resident memory and elapsed time every half second. Stop at 2,048 MiB or 180 seconds. Record user plus system CPU and peak resident memory with `wait4`. Use elapsed time from launch through process exit.
