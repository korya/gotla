# Compact rows on other models

The store saved memory on some additional models. SlushLarge used more CPU and memory after an early switch to full rows. The number of variables alone cannot predict the benefit.

## Survey

We selected 39 configurations from the [public probes](../qualification/probes.csv). We excluded the four previously studied cases for DijkstraMutex, bosco, ElevatorLivenessLarge and YoYoAllGraphs. We also excluded SpanTreeRandom, TestGraphs and TestMCReachability.

The [survey](survey.csv) compares master, the candidate and a diagnostic build at a 120,000-state cap. We compared exit codes and complete JSON bytes. The survey includes the comparison flag and SHA-256 of each JSON output, including the trailing newline. A separate overlay logged field widths after conversion, rejected layouts and the prefix count when creating a suffix.

| Outcome | Configurations |
| --- | ---: |
| Exhaustive pass | 4 |
| Invariant violation in Tower of Hanoi | 1 |
| State limit | 29 |
| Unsupported TLCGet or JavaTime | 2 |
| Diagnostic timeout before comparison | 3 |

All 36 comparable configurations agreed. Of those, 15 stayed packed, three switched to a suffix, three rejected the layout and 15 never tried packing. The three timeouts were CarTalkPuzzle Model_3, Huang and EnvironmentController. Each diagnostic process had 12 seconds. We retried BufferedRandomAccessFile with 45 seconds and restored missing dependencies from the pinned sources before counting results.

The survey tests behavior against master. It supplies no new TLC verdicts. A capped result does not establish state set equality.

## Additional process measurements

The [87 trials](additional.csv) used the [same binaries and measurement protocol](README.md#reproduction). We rotated the first tool between rounds. Processes on different workloads overlapped. Each pair below shows master / candidate medians. Each candidate produced identical JSON to master.

| Configuration | Trials per build | Outcome | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | --- | ---: | ---: | ---: |
| MCLeastCircularSubstringMedium | 5 | Pass, 1,007,232 states | 2.358 / 2.391 | 2.351 / 2.384 | 144.94 / 132.59 |
| SpanTreeTest5Nodes | 5 | Pass, 410,112 states | 14.332 / 14.663 | 14.372 / 14.672 | 70.44 / 68.30 |
| bcastFolklore | 1 | Pass, 501,552 states | 38.996 / 39.037 | 39.615 / 39.177 | 212.41 / 191.44 |
| TLCSailfish1 | 5 | Pass, 109,604 states | 10.567 / 10.601 | 10.563 / 10.656 | 31.72 / 31.61 |
| CoffeeCan1000Beans | 15 | Pass, 501,500 states | 2.059 / 2.074 | 2.050 / 2.067 | 121.69 / 136.81 |
| PaxosCommit | 5 | 500,000-state limit | 7.028 / 7.026 | 7.075 / 7.022 | 94.03 / 86.61 |
| SlushLarge | 5 | 500,000-state limit | 1.812 / 1.901 | 1.814 / 1.902 | 37.31 / 38.33 |

Manyan 0.23.0 also passed MCLeastCircularSubstringMedium with the same state count. Its medians were 1.252 CPU seconds, 1.257 wall seconds and 98.83 MiB. We only ran Manyan on this configuration. The [previous comparison](../recheck-33/refresh-pairs.csv) recorded missing or incomplete reference results on several others. The two capped workloads compare gotla builds only.

The diagnostic build kept SpanTreeTest5Nodes, bcastFolklore and PaxosCommit packed. The single bcastFolklore trial provides preliminary evidence only. TLCSailfish1 needed a wider layout. LeastCircularSubstring and SlushLarge switched after 78,722 and 72,666 states respectively. The first saved memory while the second lost ground on both metrics.

CoffeeCan has one variable and never packs. Its RSS measurements clustered around 121 and 138 MiB in both builds. The initial five pairs prompted ten additional pairs.

A [separate control](coffee.csv) rotated master, the candidate and a build that bypassed the wrapper for one variable. All 30 processes produced the same JSON. Median RSS over ten rounds was 138.49, 138.51 and 138.55 MiB respectively. The control did not reproduce a consistent memory penalty.

## Should an early outlier trigger expansion?

We tried the [bounded expansion prototype](README.md#cost-of-a-late-outlier) on two public models that switched early. Expansion rebuilds full rows when the prefix contains at most 131,072 states. The candidate freezes the packed prefix. Each cell gives five-run medians in the order master / frozen / expanded.

| Case | CPU seconds | Wall seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| [SlushLarge, 500,000-state limit](slush.csv) | 1.791 / 1.883 / 1.808 | 1.790 / 1.889 / 1.817 | 38.53 / 38.30 / 37.80 |
| [LeastCircularSubstring, exhaustive](lcs.csv) | 2.319 / 2.372 / 2.347 | 2.312 / 2.361 / 2.335 | 145.19 / 134.42 / 149.16 |

SlushLarge repeated the CPU penalty. The small RSS increase did not repeat. Expansion recovered 75 ms of CPU time on SlushLarge. On LeastCircularSubstring it saved 25 ms but used 14.73 MiB more than the frozen prefix. All three builds returned identical JSON for each workload.

## State identity across all eligible widths

A temporary Go test compared the ordinary and compact stores for every width from two to eight. Each store received 100,000 calls per width. We compared every ID, insertion flag and error, then looked up all 93,333 distinct rows per width. All 700,000 calls and 653,331 row comparisons agreed.

To repeat the test, seed Go's `math/rand/v2.NewPCG` with 42 and the row width. Use a zero-based counter in the first column. Fill each remaining column with `IntN(8)` in order. Encode all integers with `value.Int`.

Replace the first column with −1 at index 80,000. For each later index divisible by three, replace the whole generated row with a uniformly selected prior row. Select its ID with `1 + IntN(distinct)`. Check that packing starts at index 65,536 and the suffix starts at index 80,000.

## Counterexamples across the storage boundary

We tested four variants of this module. Each diagnostic run froze the prefix at 65,537 states. The negative value entered the suffix. The next positive value fit the original layout but was new. The return to 65,536 had to find the original ID.

```tla
---- MODULE Mixed ----
EXTENDS Integers
VARIABLES x, y
Init == /\ x \in 0..65536
        /\ y = <<1>>
Next == /\ x' = (IF x = 65536 THEN -1 ELSE IF x = -1 THEN 65537 ELSE IF x = 65537 THEN 65536 ELSE x)
        /\ UNCHANGED y
Spec == Init /\ [][Next]_<<x,y>> /\ WF_<<x,y>>(Next)
Safe == x # 65537
NoReturn == [][~(x=65537 /\ x'=65536)]_<<x,y>>
Bad == <>[](x # -1)
Display == [now |-> x, later |-> x']
====
```

Each configuration included `ALIAS Display`. The first three used `INIT Init` and `NEXT Next`. The last used `SPECIFICATION Spec`.

| Case | Change | Expected x values |
| --- | --- | --- |
| Invariant | Add `INVARIANT Safe` | 65536, −1, 65537 |
| Action | Add `PROPERTY NoReturn` | 65536, −1, 65537, 65536 |
| Deadlock | Add the guard `x # 65537` to Next | 65536, −1, 65537 |
| Fair loop | Add `PROPERTY Bad` | 65536, −1, 65537, then return to state 1 |

All three binaries exited with status 1 and printed identical JSON in each case. We checked the kind, property, state values, loop index and every alias against the expected sequence. The final alias reads the terminal state on finite traces and the loop target on the fair loop.

## Store benchmarks

Packing reduced retained storage but increased time to build a small table that crosses the conversion threshold. The [45 measurements](store.csv) cover nine workloads on the same Apple M4 Max. The table gives median elapsed time per batch over five runs. Other verification jobs overlapped part of the run.

Each growth batch creates a store and inserts 131,072 distinct five-word rows. The mixed batch adds 65,536 hits on prior rows. The spill case introduces −1 after the first 65,537 rows and keeps the prefix frozen.

| Layout | Insert batch (ms) | Mixed batch (ms) | Retained bytes per state |
| --- | ---: | ---: | ---: |
| Flat | 6.779 | 8.601 | 49.25 |
| Packed | 9.172 | 11.171 | 16.25 |
| Packed prefix with full suffix | 11.499 | 13.670 | 37.49 |

Retained bytes include row capacity and index slots in both tables. They exclude the value pool, block headers, scratch buffers and runtime overhead. The [whole-process results](README.md#whole-process-measurements) measure peak RSS separately.

The prepared store benchmarks use batches of 4,096 operations. Duplicate insertion took 90.123 µs per batch and lookup took 23.251 µs. The combined control took 127.426 µs including full row comparisons. All three reported zero allocations per batch.

Run the [store benchmarks](../../../internal/store/compact_test.go) from the repository root.

```sh
go test ./internal/store -run '^$' -bench '^BenchmarkCompact' -benchmem -count=5
```
