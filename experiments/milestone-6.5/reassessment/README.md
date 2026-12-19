# Rechecking the 41 open configurations

On 2026-12-18, gotla completed **16 exhaustive passes** and found one source-only violation. Of those passes, **8** now have matching TLC results in two runs of each tool. The other 8 still lack a repeatable reference. No model or configuration was reduced.

[Earlier retries](../powersets/README.md#original-mcinnerserial) recovered 36 of the 77 pairs left inconclusive by the original survey. With these 8 additions, gotla matches **43/44** separate retries by default and **44/44** with [`--temporal-view`](../temporal-view.md) on MCDistributedReplicatedLog. The [next 33 retries](../recheck-33/refresh.md) confirmed three more comparisons after this run. The [frozen survey](../extended/summary.md) stays at 111/111 matching verdicts, 110 independently verified. These runs provide no additional independent verification credit.

| Remaining obstacle | Pairs | Next step |
| --- | ---: | --- |
| Gotla still exploring at the deadline | 15 | Profile successor generation and allocation on the original inputs. |
| Gotla exceeds the memory budget | 1 | Examine the growth of the BPConProof search queue. |
| No repeatable TLC verdict for a gotla pass | 8 | Six TLC timeouts and two infinite sequence domains need different reference strategies. |
| Large finite function or record sets | 3 | Start with the two CoffeeCan configurations. |
| Runtime observations or I/O dependencies | 4 | Review the operations needed by each model before enabling effects. |
| Random graph and fairness | 1 | Reproduce the input graph and check fairness effects in SpanTreeRandom. |
| Executable dependency | 1 | Establish whether the Hanoi fallback and Java override agree. |

## What the merged checker finished

All 41 module validation runs succeeded. The [check ledger](checks.csv) names the exact inputs, requested checks that completed or remained pending, first diagnostics and process measurements. Every returned result reproduced with the same exit status and byte-identical JSON. All passes were exhaustive with no pending checks.

| Initial run at `978f862` | Pairs | Follow-up |
| --- | ---: | --- |
| Pass | 15 | Repeated on the original configurations. |
| Invariant violation | 1 | The Hanoi Toolbox model reached `NotSolved` on a 32-state trace. |
| Unsupported feature | 8 | Each returned exit 2 with a source location. |
| Wall deadline | 16 | Recovered 1 on retry. |
| RSS limit | 1 | BPConProof exceeded 2 GiB. |

The [Hanoi source fallback](../reference-gaps/summary.md#where-retries-helped) reproduces the earlier TLC violation. The original distribution includes `Bits.class`. We replayed all 31 moves. Each transferred one top disk to a legal destination and preserved all five disks. Only the last state reached `<<0, 0, 31>>`. We excluded executable overrides and cannot establish equivalence to that class.

### New repeatable comparisons

For [TLA-002](../../../docs/product.md#tla-002-property-verdicts-and-counterexamples) and [TLA-010](../../../docs/product.md#tla-010-model-output-and-distinct-states), both tools passed twice on identical inputs. We counted only comparisons with matching distinct-state counts. The [TLC ledger](tlc.csv) retains all 22 new reference attempts across 13 configurations, including timeouts. We reused the documented reference limitations for SpanTreeTest5Nodes, YoYoAllGraphs and MCEWD687a.

| Configuration | Distinct states in each run | Completed checks in gotla |
| --- | ---: | --- |
| MCBoulanger | 7,866,982 | MutualExclusion, TypeOK, Inv, deadlock |
| MCCheckpointCoordination | 901,692 | TypeInvariant, SafetyInvariant, deadlock |
| Huang | 81,256 | TypeOK, Safe, Live |
| MCKVSSafetySmall | 3,409,605 | TypeInvariant, TxLifecycle, deadlock |
| SlushMedium | 9,886,336 | TypeInvariant, deadlock |
| cf1s_folklore | 2,057,174 | TypeOK, OneStep0_Ltl, OneStep1_Ltl, deadlock |
| EWD998Small | 1,520,618 | TerminationDetection, Inv, TypeOK |
| PaxosCommit | 1,321,761 | PCTypeOK, deadlock |

### Gotla passes still awaiting comparison

| Configuration | Distinct states | Why it stays open |
| --- | ---: | --- |
| ElevatorLivenessLarge | 50,653 | TLC reached the same state count and emptied the queue, then timed out checking eight temporal branches. |
| SpanTreeTest5Nodes | 410,112 | [Earlier TLC trials](../extended/README.md#remaining-configurations) exceeded 230 seconds twice. |
| YoYoAllGraphs | 26,731 | TLC cannot enumerate the infinite sequence domain. |
| aba_asyn_byz | 5,843,977 | TLC exceeded 300 seconds. |
| bcastFolklore | 501,552 | TLC exceeded 300 seconds. |
| PConProof | 1,009,133 | TLC exceeded 300 seconds. |
| MCEWD687a | 18,028 | TLC cannot enumerate the infinite sequence domain. |
| EWD998Chan | 1,524,022 | TLC exceeded 300 seconds. |

## Where exploration stops

An external stop has no CLI verdict. For [TLA-003](../../../docs/product.md#tla-003-incomplete-runs), keep those stops separate from the eight explicit unsupported results. A timeout alone cannot identify a CPU bottleneck.

For all 17 external stops, we ran two separate diagnostic probes with one worker and no state cap. The first allowed 12 seconds and 1,536 MiB RSS. The second allowed 180 seconds and 2,048 MiB RSS with up to five probes in parallel. If a probe finished, we reran the unmodified checker twice with 210 seconds per run. The [check ledger](checks.csv) uses those confirmation runs for recovered cases. The [progress ledger](progress.csv) preserves the initial stops.

The longer probe measured CPU seconds, peak RSS and admitted states at the last sample. The stop columns distinguish the clean run from the probe. A deadline during active search makes the model a candidate for CPU profiling. Hitting the RSS limit calls for a memory profile. A sampled count is a lower bound on progress within that probe.

| Configuration | Clean stop | Probe stop | CPU (s) | Peak RSS (MiB) | States sampled |
| --- | --- | --- | ---: | ---: | ---: |
| MCKVSSafetyLarge | Time | Time | 157.4 | 674.4 | 4,976,591 |
| MCKVSSafetyMedium | Time | Time | 160.6 | 1,009.4 | 8,193,405 |
| MCLeastCircularSubstringMedium | Time | Time | 161.4 | 1,424.2 | 60,927 |
| ElevatorSafetyLarge | Time | Time | 156.7 | 694.5 | 13,768,848 |
| ElevatorSafetyMedium | Time | Time | 161.8 | 546.0 | 11,636,967 |
| MultiPaxos_MC | Time | Time | 168.6 | 945.0 | 3,744,126 |
| MCNanoLarge | Time | Time | 157.5 | 1,935.9 | 12,941,348 |
| SlushLarge | Time | Time | 156.6 | 1,366.5 | 23,437,096 |
| bosco | Time | Time | 169.7 | 79.4 | 1,003,394 |
| BPConProof | Memory | Memory | 35.9 | 2,153.3 | 8,117,055 |
| c1cs | Time | Time | 168.5 | 1,037.0 | 6,413,868 |
| TLCSailfish2 | Time | Time | 161.2 | 767.6 | 3,527,523 |
| EnvironmentController | Time | Time | 164.3 | 338.1 | 2,485,994 |
| DijkstraMutex, Safety-4-processors | Time | Time | 173.7 | 1,962.6 | 29,698,147 |
| MC_HDiskSynod | Time | Time | 176.0 | 595.2 | 5,992,877 |
| EWD998 | Time | Time | 176.6 | 707.4 | 8,761,579 |

### Interpreting the samples

| Configuration | Evidence from the longer probe | Interpretation |
| --- | --- | --- |
| MCCheckpointCoordination | The first check got 95.2 CPU seconds in 161.8 seconds elapsed. Two clean retries finished in 98.3 and 99.4 CPU seconds. | Scheduling can move a result across the deadline. Both retries passed at 901,692 states. |
| SlushLarge | At 180.6 seconds, the checker had admitted 23,437,096 states and was expanding state 17,368,554. | Over six million states were still waiting. Successor generation remained active. |
| DijkstraMutex, Safety-4-processors | The last sample had 29,698,147 admitted states, with 757,868 still waiting. Peak RSS reached 1,962.58 MiB. | The deadline stopped this run. A longer retry also needs memory headroom. |
| MCNanoLarge | 12,941,348 states admitted and 4,638,229 reached for expansion. Peak RSS was 1,935.86 MiB. | The process approached its memory budget before the wall deadline stopped it. |
| MCLeastCircularSubstringMedium | Producing 9,841 initial states took 36.2 seconds. At 178.6 seconds, only 60,927 states had been admitted despite 24.6 GB of cumulative allocations. | Profile allocation and repeated evaluation in the initial and successor paths. Cumulative allocation includes memory the process has already freed. |
| BPConProof | The first process reached 2,268.86 MiB RSS. The longer probe hit the same limit after admitting over 8.1 million states while expanding state 6,753. | The first few expansions produce a large backlog. Check the size of the frontier and retained state storage before raising the limit. |

To reproduce the progress samples, use a separate Go build with an overlay on [search.go](../../../internal/search/search.go). Measure elapsed milliseconds from process startup. Sample at entry to `Explore`, immediately after `steps.Initial` and before `checks.Complete`.

Increment a candidate counter on entry to `visit`. Starting at candidate one, check every 512 visits and sample if at least a second has elapsed. Record `t.frontier`, `t.id`, the candidate counter and `runtime.ReadMemStats` values `HeapAlloc`, `TotalAlloc` and `NumGC`.

The ledger reports the last sample of each probe. ID zero means initialization. Candidates include duplicates and rejected transitions. These samples describe progress and never count as verdicts.

## Why eight configurations stop immediately

All eight return exit 2 with an unsupported-feature diagnostic. The [check ledger](checks.csv) gives the first failing source location. An earlier failure can hide a second dependency.

| Configurations | First blocker | What would help |
| --- | --- | --- |
| CoffeeCan1000Beans, CoffeeCan3000Beans | Size of the record set `Can` | Stream the two bounded fields through the initial filter. Check membership directly in the invariant. |
| CarTalkPuzzle, Toolbox Model_3 | Size of the function set in `Break` | Generate nondecreasing tuples whose sum can still reach 121. Enumerating all 121⁵ assignments would visit 25,937,424,601 candidates. |
| SpanTreeRandom | Effect in weak fairness | The graph uses `RandomElement`. Earlier TLC counts varied. Record identical graphs before comparing fairness results. |
| TestGraphs, TestMCReachability | Enumeration of `STRING` in `IOUtils.tla` | Identify the required file operations and inputs. The source fallback cannot enumerate every string. |
| EWD998ChanTrace | `TLCGet("level")` in `VIEW` | Preserve the breadth-first level used for trace replay. The model also needs trace input and runtime observations. |
| SmokeEWD998_SC | `JavaTime` | The script also writes CSV and launches processes. Supporting the clock alone would leave those dependencies. |

The two CoffeeCan cases make a useful first implementation target. For bound `m`, the filter accepts exactly `m(m+3)/2` initial records with a total of one through `m` beans. That gives **501,500** and **4,504,500** initial records. Compare smaller instances exhaustively with TLC first. Then check the full inputs with all four properties and the invariant enabled. Raising the general collection limit would still materialize the square of the domain and would leave the cost of temporal analysis unknown.

## Reproduction

1. Build clean commit `978f862bb43c90a8be6a627c3c18f32475113686` with Go 1.27.5 on Apple Silicon. The run used an M4 Max with 128 GiB of RAM and macOS 26.5.1.
2. Start from the 46 [qualification probes](../qualification/probes.csv). Remove BufferedRandomAccessFile, TLCSailfish1, MCbtree, EWD998PCal and MCInnerSerial, already recovered in [earlier comparisons](../extended/README.md#separate-retries) and the [powerset investigation](../powersets/README.md#original-mcinnerserial).
3. For each row stage the original module, dependencies and configuration from Examples `e49bb98b42b19f73a9b9f449e6b6563a44156406`. Check the [catalog digests](../../../testdata/compatibility/catalog.json) and the [additional library digests](../reference-gaps/summary.md#reproduction-details). Use separate directories containing only TLA+ sources and configurations. Keep the profile in `checks.csv` when selecting libraries. Use the basenames from that row for `module` and `config`.
4. Run the following from the clean checkout and then from each staged directory. Use absolute paths for the tools. Set the locale to `C` and the time zone to UTC.

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$GOTLA" ./cmd/gotla
cd "$STAGED"
export GOMEMLIMIT=2GiB
"$GOTLA" validate "$module" --json
"$GOTLA" check "$module" --json --config "$config" --workers 1
```

The gotla binary had SHA-256 `5e656d3505c7ec32ee1bb958ee44e351104f246f6d35668de66208dd938980d8`. Validation had a 10-second deadline. Each check had 160 seconds and no state cap. Repeat every returned result with up to 240 seconds, comparing the exit code and complete JSON byte for byte.

Monitor RSS separately from the soft Go memory limit. Sample every half second and stop the process above 2,048 MiB or past the deadline. A sample can overshoot either threshold.

For fresh TLC comparisons, use a separate copy of the staged inputs for each trial with Temurin 21.0.13.1. Use TLC 2.19 from release 1.7.4 (`5a47802`) or the [alternate 1.8.0 JAR](../reference-gaps/summary.md#reproduction-details) (`7c00e6c`) for the alternate profile.

```sh
"$JAVA" -Xmx2g -XX:+UseParallelGC -cp "$JAR" tlc2.TLC \
  -workers 1 -config "$config" "${module%.tla}"
```

Allow 300 seconds and 3,200 MiB RSS per TLC trial. Repeat completed runs. Give Huang two 420-second retries after its first timeout. The [TLC ledger](tlc.csv) records the last printed progress on a stop. A queue of zero can still leave temporal checks unfinished.

Up to seven initial gotla checks ran at once. Repeats, diagnostic runs, reference checks and other activity overlapped. CPU seconds include user and system time. Elapsed time uses a monotonic clock and peak RSS comes from macOS `wait4` in bytes converted to MiB. Use these single trials to diagnose limits. They do not establish a speedup or qualify a release under [TLA-006](../../../docs/product.md#tla-006-performance).
