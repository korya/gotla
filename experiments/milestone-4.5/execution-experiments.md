# Register bytecode, generated Go and compact values

Generated Go was the strongest of the three individual experiments. It saved **12.4–16.1%** against direct loops and beat the register interpreter in all 36 matched rounds. On the private models it also improved the [previous fastest prototype](optimization-followup.md) by 10.1% and 12.2%. On MCPaxosTiny it slowed that prototype by 11.9%.

Keep native compilation experimental. The next useful comparison is to generate only frequently executed predicates and leave the existing fast paths in place elsewhere. Measure how often generated functions still call the evaluator and how much memory the instruction tables retain. The current implementation needs a Go toolchain at generation time. The normal CLI is unchanged.

## What was measured

Each cell gives median wall time for a new one-worker process running the configured safety check. The binaries were already built. Preparation and execution plan construction inside the CLI are included. Generating Go and building a new executable are measured separately. Bold cells identify the fastest gotla build on each model.

| Build in CSV | Changes | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| `base` | Direct loops | 301.1 ms | 19.116 s | 11.290 s |
| `vm` | Register interpreter | 284.2 ms | 17.536 s | 10.377 s |
| `native` | Generated Go | 263.7 ms | 16.030 s | 9.467 s |
| `values` | Compact retained values | 325.3 ms | 19.662 s | 11.923 s |
| `both` | Generated Go and compact values | 279.3 ms | 16.796 s | 9.967 s |
| `full` | Previous fastest prototype | **225.9 ms** | 16.809 s | 9.954 s |
| `hybrid` | Previous prototype and generated Go | 252.8 ms | **15.119 s** | **8.737 s** |
| `manyan` | Pinned Manyan 0.23.0 | 164.3 ms | 8.349 s | 5.073 s |

The three individual changes were built on the same direct-loop code, without profile-guided optimization (PGO). The previous prototype includes PGO, predicate caching, pruning, shared operator memoization and preplanned expression paths. The hybrid uses that same synthetic profile. All comparisons below use the appropriate control. Negative percentages mean less elapsed time.

| Change | Control | MCPaxosTiny | Private 1 | Private 2 |
| --- | --- | ---: | ---: | ---: |
| Register interpreter | Direct loops | −5.6% | −8.3% | −8.1% |
| Generated Go | Direct loops | −12.4% | −16.1% | −16.1% |
| Generated Go | Register interpreter | −7.2% | −8.6% | −8.8% |
| Compact values | Direct loops | +8.0% | +2.9% | +5.6% |
| Add compact values | Generated Go | +5.9% | +4.8% | +5.3% |
| Add generated Go | Previous prototype | +11.9% | −10.1% | −12.2% |

## Memory and the Manyan target

| Median peak RSS in MiB | Direct loops | Registers | Generated Go | Compact | Both | Previous | Hybrid | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.59 | 10.73 | 11.00 | 10.69 | 10.99 | 10.69 | 11.08 | 7.23 |
| Private 1 | 13.55 | 13.70 | 14.83 | 13.19 | 14.59 | 13.42 | 14.91 | 6.28 |
| Private 2 | 14.08 | 14.64 | 15.19 | 14.12 | 14.81 | 14.33 | 15.73 | 6.14 |

The fastest build on each model took 1.38×, 1.81× and 1.72× Manyan's time. Those builds used 1.48×, 2.37× and 2.56× Manyan's memory. The original target was at most 1.10× on both measures for every model. The fastest private build trades roughly 1.4–1.5 MiB of additional RSS for speed compared with the previous prototype.

## 1. Register bytecode

The planner lowers selected Boolean predicates to blocks of at most 64 instructions operating on eight local registers. It preserves source instruction IDs and turns short-circuit logic into forward jumps. Loads, function application, equality and membership can run within a block. Unsupported operations call back into the evaluator, and expressions that exceed the limits stay on their original path. The existing checker still handles enumeration, state storage, property scheduling and traces.

The register interpreter beat direct loops in 35 of 36 rounds. It requires no per-model executable. Its speedup establishes a benefit for reducing recursive expression dispatch within this subset. A full replacement of the evaluator would need separate evidence.

## 2. Native execution

A preparation build extracts the register, opcode and jump patterns used by the model. A generator emits a Go function for each unique pattern. The Go compiler produces a native executable. Model values, source locations and operand indices stay in the loaded program. The runtime matches the entire instruction pattern and falls back to the register interpreter for unseen patterns.

The three models produced 36, 140 and 137 patterns, with 167 unique patterns in the combined build. The native executable grew from 3,425,602 to 4,164,338 bytes. A diagnostic build with generated code and compact values recorded the following dynamic counts. A generated function can still invoke the ordinary evaluator for nested operations.

| Workload | Predicate calls | Generated entries | Share | Register fallbacks for compiled blocks |
| --- | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 3,641,036 | 3,056,390 | 83.9% | 0 |
| Private 1 | 233,697,306 | 149,106,582 | 63.8% | 0 |
| Private 2 | 162,373,584 | 102,391,313 | 63.1% | 0 |

### Cost of producing a native executable

The [15 build samples](data/execution-experiments-builds.csv) use freshly generated source and a warm Go dependency cache. The timer includes running the exporter, emitting and formatting Go, compiling and linking. It excludes installation, building the exporter itself and the subsequent model check. Build timing ran separately on a shared host. Compiler peak RSS was not measured.

| Workload | Median build | Estimated checks to recover cost vs direct loops | Estimated checks vs register interpreter |
| --- | ---: | ---: | ---: |
| MCPaxosTiny | 356 ms | 10 | 18 |
| Private 1 | 522 ms | 1 | 1 |
| Private 2 | 504 ms | 1 | 1 |

These estimates divide per-model build time by the difference in median check times, rounding up. The timed checker contained the union of patterns for all three models. Build timings used each model separately. The estimates assume reuse of the generated binary and are approximate. They apply to the plain generated build. Against the previous prototype, the hybrid already loses on MCPaxosTiny before compilation cost.

## 3. Specialized representations

The value pool packs retained sets of integers from 0 through 63 into a bitmap. Functions and records with 2–64 scalar keys can share one of 32 ordered key layouts, storing values separately. Dense integer domains use direct offsets. Generic operations that request a flat slice expand the value once. Temporary values retain their existing representation.

| Workload | Packed sets | Packed maps | Direct map reads | Maps expanded |
| --- | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 1 | 126 | 815 | 100 |
| Private 1 | 0 | 216 | 6,494 | 137 |
| Private 2 | 0 | 163 | 2,384 | 74 |

The private models made no bitmap membership queries. Many eligible maps reverted to flat storage. The counters show limited use, but cannot separate the costs of detecting layouts, checking metadata and expanding maps. Adding this representation slowed the generated build in every matched round.

A separate Go benchmark created and retained 4,096 distinct values per batch. Median allocation volume fell by 9.8% for integer sets and 15.7% for dense functions and records. These are allocated bytes per batch. They do not establish a reduction in process peak RSS. Further work should first measure the domains and lifetimes of temporary values.

## Measurement quality and limits

The [process samples](data/execution-experiments-samples.csv) record elapsed time, user plus system CPU time, peak RSS, relative launch time and host activity. Runs used Go 1.27.5 on an Apple M4 Max on December 15, 2026.

One process ran at a time, with the order reversed on alternate rounds. The host was shared. A launch required roughly three seconds at 50% idle or higher. For checks lasting at least 1.5 seconds, the runner retried ten Private 1 attempts and two Private 2 attempts below 45% idle. Both private comparisons retained five complete rounds.

Short public trials could overlap a spike after launch. Eight complete five-round series produced 40 public rounds. No entire series cleared the stricter activity check.

The public summary pools 26 complete rounds with at least 45% host idle for every participant. The check used a centered two-second window where available. This is a post-run filter based only on host activity. The CSV retains all 40 rounds and marks the rows used with `include=1`. A further incomplete series was abandoned under sustained load. Including all 40 complete rounds leaves the ranking unchanged and changes the native improvement from 12.4% to 12.8%.

The harness verified model identities, matching state counts and byte-identical gotla output against the earlier baseline. All seven gotla builds matched on 20 targeted cases, 108 generated scenarios and 86 public trials, including the same 26 unsupported outcomes.

The VM passed the full Go suite. Both combined overlays passed the full race suite and go vet. A clean checkout reproduced matching output for the public model. Other inputs can take fallback paths. These tests do not establish full TLA+ equivalence or performance on liveness and multi-worker checks.
