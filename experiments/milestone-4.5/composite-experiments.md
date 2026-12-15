# Interpreter experiments with sets, records and functions

The tuned interpreter completed all 15 matched safety checks faster than the [previous interpreter](optimization-followup.md). It cut median elapsed time by **14.2% on MCPaxosTiny, 24.8% on Private 1 and 18.3% on Private 2**. The largest win came from avoiding repeated work. The baseline already recycled scratch buffers millions of times per check.

**Recommendation.** Keep the smaller cache. Start with direct construction, then add guarded lookups and bounded reuse in separate changes. Direct construction improved all 15 matched rounds on its own. Reuse needs the most review because an incomplete dependency key could produce a false verification result. Keep a way to compare each optimization against ordinary evaluation in tests.

The results cover one-worker safety checks. All three median times still exceed Manyan's by more than 10%. The current candidate also exceeds the previous memory target on all three. Here we prioritized elapsed time. This is a development experiment. The normal CLI is unchanged.

## What changed

1. **Model-specific layouts.** Derive output positions from literal record fields. Seed a 4,096-entry table of offsets from literal key domains. Encode eligible small scalar sets as bit masks. Keep field evaluation in source order. Validate the actual key before using an offset. On a miss, scan the mapping and update the hint. Composite keys use ordinary structural comparison. This specializes access to the existing representation. Arbitrary computed domains still use the common representation.
2. **Direct construction.** Fold small, closed set literals. Reuse small fixed Cartesian products after the first successful evaluation. Fill scratch storage directly and use canonical ordering in simple functions and filters. Handle sets of size zero, one or two without a general sort. Ranges and tuple destructuring retain their existing iterators.
3. **Reuse completed records and functions.** Scan eligible pure expressions for up to three dependencies. Key each worker's cache by instruction and complete stable values from locals, the current state or the successor. Verify the entire key on a hit. Skip temporary composite keys, effects, unsupported expressions, nested calls and post-state evaluation. Keep small results in the worker's value pool. The normal table has 16,384 slots and admits up to 32,768 results. The large version scales both limits by 16.

The layout experiment combines plan preparation with offsets learned during evaluation. The checker needs no compiler on the user’s machine. Unlike the [earlier compact storage experiment](execution-experiments.md), these changes avoid converting between packed and expanded representations. All builds use the same state exploration algorithm.

## Whole-process measurements

Each cell shows median **wall time in milliseconds / peak RSS in MiB** across five fresh CLI processes. The two medians are computed independently. The [individual measurements](data/composite-experiments-samples.csv) also contain process CPU time and host load.

| CSV build | Changes | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `base` | Direct loops | 304.9 ms / 10.53 MiB | 18,880.5 ms / 13.66 MiB | 11,103.0 ms / 13.95 MiB |
| `layout` | Planned domains and fields | 293.5 ms / 9.62 MiB | 17,997.8 ms / 12.98 MiB | 10,550.0 ms / 12.80 MiB |
| `direct` | Direct construction | 273.6 ms / 10.58 MiB | 17,936.1 ms / 13.89 MiB | 10,631.0 ms / 14.11 MiB |
| `reuse` | Reuse completed objects | 297.3 ms / 10.98 MiB | 17,003.2 ms / 14.36 MiB | 10,331.5 ms / 15.05 MiB |
| `skip` | Construction + reuse | 269.1 ms / 10.86 MiB | 14,904.5 ms / 14.56 MiB | 9,541.0 ms / 15.42 MiB |
| `combined` | All three | 259.0 ms / 10.61 MiB | 14,140.9 ms / 13.61 MiB | 8,921.9 ms / 13.59 MiB |
| `full` | Previous interpreter with PGO | 233.1 ms / 10.34 MiB | 16,777.2 ms / 13.78 MiB | 9,877.1 ms / 14.39 MiB |
| `retained` | Previous + reuse | 217.6 ms / 11.14 MiB | 14,333.3 ms / 14.64 MiB | 9,018.1 ms / 15.58 MiB |
| `tuned` | Previous + all three | 199.9 ms / 10.47 MiB | 12,619.6 ms / 13.83 MiB | 8,069.0 ms / 13.70 MiB |
| `large` | Tuned with 16× cache | 199.8 ms / 19.58 MiB | 12,519.5 ms / 16.64 MiB | 8,035.9 ms / 14.91 MiB |
| `manyan` | Manyan 0.23.0 | 174.6 ms / 7.19 MiB | 8,368.4 ms / 6.25 MiB | 5,014.4 ms / 6.14 MiB |

The first six builds share the same direct-loop control. The next four share the previous prototype's synthetic Go profile, predicate caching, pruning, shared operator cache and planned expression paths. PGO means profile-guided optimization. Compare `tuned` with `full` to isolate the incremental benefit over that prototype.

| Time change (rounds faster) | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| `layout` vs `base` | −3.7% (4/5) | −4.7% (5/5) | −5.0% (5/5) |
| `direct` vs `base` | −10.3% (5/5) | −5.0% (5/5) | −4.3% (5/5) |
| `reuse` vs `base` | −2.5% (3/5) | −9.9% (5/5) | −6.9% (5/5) |
| `skip` vs `base` | −11.7% (5/5) | −21.1% (5/5) | −14.1% (5/5) |
| `combined` vs `base` | −15.1% (5/5) | −25.1% (5/5) | −19.6% (5/5) |
| `combined` vs `skip` | −3.8% (5/5) | −5.1% (5/5) | −6.5% (5/5) |
| `retained` vs `full` | −6.7% (5/5) | −14.6% (5/5) | −8.7% (5/5) |
| `tuned` vs `full` | −14.2% (5/5) | −24.8% (5/5) | −18.3% (5/5) |
| `tuned` vs `base` | −34.4% (5/5) | −33.2% (5/5) | −27.3% (5/5) |
| `large` vs `tuned` | −0.1% (2/5) | −0.8% (3/5) | −0.4% (3/5) |
| `tuned` vs `manyan` | +14.5% (0/5) | +50.8% (0/5) | +60.9% (0/5) |

The changes interact. On Private 1, direct construction saved 5.0% and reuse saved 9.9% individually. Together they saved 21.1%. Adding the layout changes reduced that time by another 5.1%. The comparison isolates groups of changes. It cannot assign a specific share of the gain to each operation within a group.

## Where the time went

The baseline built **60.37 million** temporary sets and mappings on Private 1. Only **1,695** requests required a new or larger backing buffer. A logical construction can still cost time to interpret the body, fill the buffer, compare values, sort keys and remove duplicates. The [diagnostic runs](data/composite-experiments-counters.csv) recorded these events separately from the timed series.

| Workload | Build | Scratch constructions | Buffer growths | Go allocations | Cumulative MiB allocated | GC pause ms | Cache hits |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | `base` | 1,739,384 | 561 | 47,644 | 6.10 | 0.117 | 0 |
| MCPaxosTiny | `full` | 1,302,313 | 405 | 47,795 | 6.11 | 0.096 | 0 |
| MCPaxosTiny | `tuned` | 870,055 | 309 | 16,514 | 5.03 | 0.118 | 266,503 |
| MCPaxosTiny | `large` | 870,039 | 309 | 16,508 | 14.40 | 0.183 | 266,515 |
| Private 1 | `base` | 60,373,230 | 1,695 | 51,411 | 9.94 | 0.375 | 0 |
| Private 1 | `full` | 59,437,228 | 1,680 | 52,462 | 10.11 | 0.080 | 0 |
| Private 1 | `tuned` | 7,229,696 | 420 | 26,195 | 9.30 | 0.067 | 7,504,655 |
| Private 1 | `large` | 7,141,491 | 412 | 26,188 | 18.67 | 0.084 | 7,522,296 |
| Private 2 | `base` | 32,115,997 | 710 | 60,862 | 10.62 | 0.127 | 0 |
| Private 2 | `full` | 31,870,146 | 686 | 61,912 | 10.84 | 0.086 | 0 |
| Private 2 | `tuned` | 5,449,467 | 269 | 26,100 | 9.30 | 0.104 | 2,909,888 |
| Private 2 | `large` | 5,433,202 | 269 | 26,102 | 18.67 | 0.085 | 2,913,141 |

Scratch constructions count calls to the pool for sets and mappings, including tuples. Buffer growths count requests exceeding the capacity of that slot's backing slice. Go allocations and cumulative heap bytes cover the measured CLI invocation, including compilation and setup. Each diagnostic cell comes from one instrumented process. GC pauses exclude concurrent collector work. The table gives an indication of scale only.

Stable inputs increased cache hits, and checked offsets removed most lookup scans.

- **Avoiding construction enables reuse.** On Private 1, `reuse` and `skip` each made 7,713,517 probes. Direct construction reduced bypasses for unavailable or temporary keys from 2,409,776 to 190,972. Hits rose from 5,284,414 to 7,504,655. Keeping closed inputs stable made more results reusable. Compared with `full`, `tuned` reduced scratch constructions by 87.8% and Go allocations by 50.1%. Both runs had three collections with less than 0.1 ms of total pauses. The 4.16 seconds saved cannot be explained by those pauses.
- **Guarded offsets eliminate most scans.** On the same model, `base` and `layout` both made 187,880,458 pool lookups. The baseline performed 333,456,120 linear search steps. With layouts, all but four requests hit a checked offset, leaving 12 search steps. This counts calls through the pool. Some builds also perform lookups in specialized evaluator paths, so cross-build lookup totals can differ.
- **A larger table buys little.** The 16× table added 12, 17,641 and 3,253 hits, respectively, and increased median RSS by 9.11, 2.81 and 1.20 MiB. It won eight of 15 rounds. The median time improvements were all below 1%, with overlapping ranges on every model. Even when prioritizing speed, these samples give little reason to grow the table.

The tuned build still spent over 40% of CPU time in three evaluator functions. Together, `expr`, `complex` and `test` accounted for **43.0% and 44.1%** of flat samples on the private workloads. Cancellation polling and the context error check together accounted for about 10% on each. The samples identify where the CPU spent time. They cannot predict how much of that work we can remove.

The [dispatch experiment](dispatch-experiments.md) combines common lookup and comparison sequences into one interpreter operation. Preserve short-circuiting, source locations, effects and cancellation, and compare against `tuned`.

## Controls and checks

- December 15, 2026 on an Apple M4 Max running macOS with Go 1.27.5 and pinned Manyan 0.23.0. The baseline was commit `952b716` with the direct-loop changes. The comparison reused the direct-loop baseline and previous interpreter binaries from the earlier interpreter experiments. All checker binaries were built before measurement. Launch, input handling, planning and checking are included.
- The comparison ran one process at a time and reversed the build order every other round. The harness waited for at least 50% host idle over roughly three seconds before launching. It required at least 45% idle during long runs or in a surrounding window for short runs. It rejected 14 busy trials and retained 165. The CSV reports approximately two seconds centered on each short run or the measured interval for longer runs. Host activity varied, so small differences should be treated cautiously.
- The harness checked binary digests, matching model identities, configured obligations, verdicts, state counts, one worker and non-overlapping timing intervals. Each tool's output matched its earlier baseline byte for byte. The three models already have comparable passing checks. EWD840 is outside this comparison.
- All ten Go builds matched on 108 generated scenarios, 20 earlier edge cases and 32 additional composite cases. The composite cases included 26 successes, three violations and three evaluation errors. All matched the same 86 public captures after normalizing one random filename. **60 of 86** met the acceptance criteria. The same 26 gaps remain. Matching the baseline cannot prove its correctness.
- Focused worker tests exercised collisions, cache saturation, reused scratch handles, effects, nested evaluation, worker isolation and changing successors. The tuned overlay passed the full Go race suite and `go vet`. A fresh archive rebuilt every variant, reproduced the public output and passed the composite cases. The standalone tuned patch also reproduced that output. These checks do not establish equivalence for arbitrary models, liveness, fairness or concurrent workers.
