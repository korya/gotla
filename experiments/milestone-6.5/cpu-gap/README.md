# Where gotla spends more CPU than Manyan

The [December 18 recheck](../recheck-33/refresh.md) identified three large gaps on a busy Mac. We repeated each comparison five times, running one checker at a time. Both tools passed every run with the same distinct state counts. Even the fastest gotla run used more CPU than the slowest Manyan run on each model.

**Start with bosco.** Restricting the domain before enumerating subsets [saved 69.9% of CPU time](#what-the-experiments-changed) and cost 6.84 MiB of additional peak RSS. Elevator benefited from skipping disabled actions. DijkstraMutex benefited mainly in memory. Each change is an experiment.

The [production measurements](production.md) cover the corrected implementation. The `restrict` prototype below can report an error before an earlier state limit. The checker now runs each successful choice in order before testing the next element.

## Whole-process results

The [30 trials](trials.csv) use gotla `6c5acf8` and [Manyan 0.23.0](../../../testdata/tools.json). Each cell gives the median of five fresh processes. CPU includes user and system time. RSS is peak resident memory.

| Configuration | States | CPU seconds, gotla / Manyan | CPU ratio | Wall seconds, gotla / Manyan | RSS MiB, gotla / Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| bosco | 1,072,452 | 232.928 / 140.987 | 1.65× | 235.376 / 142.089 | 75.55 / 61.00 |
| DijkstraMutex, Safety-4-processors | 33,288,512 | 122.197 / 82.232 | 1.49× | 126.206 / 82.659 | 1,645.95 / 1,240.63 |
| ElevatorLivenessLarge | 50,653 | 2.036 / 0.589 | 3.46× | 2.037 / 0.594 | 35.28 / 34.27 |

**The host was busy.** Trial-average CPU idle ranged from 13.89% to 66.32%. We retained every run. Manyan took 81.75–120.13 wall seconds on DijkstraMutex while using 80.93–85.54 CPU seconds. Its peak RSS varied from 995 to 1,328 MiB, compared with 1,593 to 1,793 MiB for gotla. Small differences in elapsed time or peak RSS deserve a quiet rerun.

These are diagnostic models outside the [TLA-006 release suite](../../../docs/product.md#tla-006-performance). The comparison leaves the [TLC evidence](../recheck-33/refresh.md#what-remains-open) unchanged. DijkstraMutex still has conflicting TLC counts and ElevatorLivenessLarge still lacks a completed TLC verdict.

## Why the gaps differ

### bosco spends nearly half its samples checking subsets

The [Receive action](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/bosco/bosco.tla#L68-L73) lets each of three processes pick any subset of eight messages. The first guard requires every chosen message to be available. The second requires the process to retain every message it already received.

```text
1,072,452 states × 3 processes × 256 subsets
    823,643,136 candidates
     95,014,272 after checking availability
     18,430,572 after checking prior receipts
     29,223,200 generated states including initial states and later branches
```

We counted calls at both guards in gotla and at [Manyan's subset operator](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L9335-L9340) by source line. Both evaluated the guards **exactly the same number of times**. Manyan's advantage here cannot come from skipping those candidates. We did not isolate its per-call instruction costs.

Gotla's [subset check](../../../internal/eval/sets.go) accounted for 48.45% of CPU samples including callees. Membership accounted for 46.33% and overlaps that figure. Constructing powersets accounted for 2.73% and interning candidates for 6.15%. The profiled run allocated 91.5 MiB cumulatively and collected garbage seven times. Reducing repeated predicate evaluations has more potential here than tuning the collector.

### ElevatorLivenessLarge labels actions that cannot occur

The [model](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/MultiCarElevator/Elevator.tla#L222-L235) expands into 20 fairness actions. Gotla reached 50,653 states in 0.44 seconds in a diagnostic run. [Labeling the graph](../../../internal/temporal/graph.go) took another 1.47 seconds before cycle search and accounted for 71% of the CPU samples.

| Diagnostic counter | gotla | Manyan |
| --- | ---: | ---: |
| Enabledness calls | 1,013,060 | 509,505 |
| Action occurrence calls | 3,716,880 | 651,723 |

Gotla evaluates enabledness once per state and action, then tests every action on each changing edge. [Manyan checks fairness inside candidate components](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L21836-L21876) and can stop when it finds a witness. The counters measure calls at different interfaces. Manyan's step counter includes calls that immediately reject a synthetic stutter.

Only 480,632 of gotla's 3,716,880 occurrence calls involved an enabled action. Every one of the 123,660 positive answers came from those calls. Skipping the other 87.1% requires a genuine enabledness result for the same action, bindings and change predicate. An occurrence-only action or an explicit state disjunct does not provide that evidence. Preserve error reporting, concrete VIEW targets and [TLA-015 replay](../../../docs/product.md#tla-015-liveness-traces).

### DijkstraMutex retains and compares five words per state

The safety search generated 146,157,716 candidates and retained 33,288,512 distinct states. Each [stored row](../../../internal/store/store.go) contains five 64-bit words. Just the occupied rows require 1,270 MiB before accounting for trace parents or the index.

The Go profile attributed 70.06% of samples to `Store.Intern` including callees. It charged 47.51 sampled seconds to the row copy and 27.82 to row equality. Sample attribution alone cannot predict the benefit of replacing those instructions. The retained heap profile estimated 1,282 MiB of row storage, 256 MiB of index slots and 247 MiB of trace parents. Go allocated 2,049 MiB across the run and collected garbage ten times. Heap samples and process RSS measure different things.

A separate wall-clock probe timed the first 256 expansions of every 16,381. It covered 520,448 rows and 2,289,111 candidates. Of 2.080 seconds inside `Next`, 1.021 seconds fell outside the visit callback. The callback spent 0.623 seconds on admission through interning, 0.380 on state checks and 0.056 on other work.

These timings include instrumentation and can miss infrequent table growth. They disagree with the apparent dominance of copying in the CPU profile. The cause of the remaining CPU gap is still open. Measure successor generation and invariant evaluation separately before changing the store for speed.

[Manyan encodes repeated values using IDs](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L14199-L14232) and [uses fingerprints for visited-state lookup](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13466-L13481). Gotla compares the full canonical row after hashing. The experiments below preserve exact equality. The [TLC count discrepancy](../recheck-33/dijkstra.md) remains separate.

## What the experiments changed

We ran experimental binaries outside the product tree on the original inputs. All [diagnostic trials](probes.csv) returned byte-identical JSON to stock gotla. Results are medians where repeated. The experiments ran after the baseline on a generally quieter Mac. Single runs establish feasibility and need replication before making a performance claim.

| Configuration | Experiment | Runs | CPU s | Wall s | Peak MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| bosco | `restrict` the domain before enumeration | 5 | 70.109 | 70.407 | 82.39 |
| bosco | `upper` cache by available messages | 1 | 73.174 | 73.697 | 86.38 |
| bosco | `lower` cache by previous receipts | 1 | 99.457 | 100.399 | 78.64 |
| bosco | `both` cache by both bounds | 1 | 67.385 | 67.796 | 82.59 |
| ElevatorLivenessLarge | `disabled` skip impossible occurrences by default | 5 | 1.437 | 1.446 | 35.33 |
| ElevatorLivenessLarge | `optin` require the evaluator to enable the shortcut | 5 | 1.441 | 1.455 | 35.11 |
| DijkstraMutex | `narrow` pack five exact column IDs | 1 | 119.010 | 119.875 | 700.08 |
| DijkstraMutex | `fixed5` copy and compare fixed arrays of five words | 1 | 122.622 | 124.019 | 1,615.39 |

### First choice for implementation

**Restrict the domain before building subsets.** Median CPU fell 69.9% versus gotla and 50.3% versus Manyan on bosco. Peak RSS rose 6.84 MiB versus gotla. The repeated CPU range was 69.95–70.49 seconds.

```text
Original     Choose r from SUBSET U, then require r ⊆ A and L ⊆ r
Experiment   Choose r from SUBSET (U ∩ A), then require L ⊆ r
```

A subset passes the first guard exactly when every element belongs to both sets. In bosco, `U` has eight messages and `A` contains at most five. Enumerating at most 32 subsets replaces a scan of 256. A separate instrumented run still generated exactly 29,223,200 candidates at the search boundary and retained 1,072,452 distinct states. Filtering `U` in its original order preserves the cardinality and lexicographic order of surviving choices.

The experiment recognized a single bound variable and an immediate subset guard in the compiled action. It checked each element of the base set against the upper bound once per binding and used the existing powerset generator on the filtered elements. The other probes cached the positions of passing subsets in the original ordered domain. They assumed the fixed domain and pure guards of this model. The lower-only probe applied the receipt guard first. The fastest single cache result is too close to the repeated restriction result to justify adding a cache and managing its lifetime.

A production implementation should recognize safe cases in [the optimizer](../../../internal/optimize/) and keep execution in [the evaluator](../../../internal/eval/). Require an independent, pure upper bound and preserve evaluation order, including errors from a lazy operand. Fall back when those conditions are uncertain. Test empty sets, nested bindings, candidate-dependent bounds, observable effects, cancellation, and the first failure in a branch. Compare the emitted sequence, diagnostics and traces with ordinary execution under [TLA-002](../../../docs/product.md#tla-002-property-verdicts-and-counterexamples) and [TLA-010](../../../docs/product.md#tla-010-model-output-and-distinct-states).

### Separate follow-ups

- **Elevator** used 29.2% less CPU with the opt-in shortcut at essentially unchanged peak RSS. It still used 2.45× Manyan's CPU. The first version failed [TestGraph](../../../internal/temporal/graph_test.go) because an injected evaluator received two calls instead of the expected three. The second version kept the default contract and let the native caller opt in for unprojected models without effects. Both versions excluded occurrence-only actions and explicit disabled predicates. Verify error order, stutters, overlapping actions and excluded successors before adoption.
- **DijkstraMutex** used 57.5% less peak RSS in one trial when each column had a reversible dictionary. Three 8-bit and two 16-bit IDs fit into one word. The probe checked overflow and compared exact keys. It assumed five columns and a single borrowed decoded row for this safety search. That representation needs a fallback and lifetime tests to support other models. The CPU difference was small relative to run variability. Keeping five full words and replacing slice operations with fixed-width array operations also gave no clear speedup.

## Verification

Stock gotla passed the package checks. Stock, `restrict`, `disabled` and `optin` each passed 82/82 local acceptance trials. The `restrict` and `optin` experiments also passed the unchanged CLI, evaluator, optimizer, search and temporal package tests. Only the specific experimental workloads exercised the other probes. No prototype is part of the released checker.

## Release workload controls

We ran the unchanged build, the `restrict` experiment and pinned Manyan five times each on all four release workloads. Every trial passed with the expected checks and count. Both Go builds were within the [TLA-006](../../../docs/product.md#tla-006-performance) wall and RSS limits on each workload. These development runs cover three tools and do not qualify a release.

Each cell gives median CPU milliseconds / wall milliseconds / peak RSS in MiB. The [public control trials](public-controls.csv) include run order. Private inputs and measurements stay outside the repository.

| Model | gotla | Restrict before enumeration | Manyan |
| --- | ---: | ---: | ---: |
| EWD840 | 6.988 / 8.287 / 6.55 | 7.047 / 8.519 / 6.50 | 5.196 / 7.852 / 4.44 |
| MCPaxosTiny | 154.724 / 156.959 / 10.02 | 152.960 / 153.763 / 9.95 | 161.141 / 163.092 / 7.20 |

## How to repeat the measurements

1. Build commit `6c5acf8511076301d34677035eba364768b992ba` with `go build -o gotla ./cmd/gotla` on Apple Silicon. We used Go 1.27.5 on an M4 Max running macOS 26.5.1. The measured executable had SHA-256 `014ad6b0dabf195ecd607fe62db3a865b807eef435b22953d379d8590b4ea2ae`. Check Manyan against the [tool pin](../../../testdata/tools.json).
2. Use [the same staging procedure](../recheck-33/refresh.md#reproduction) and Examples revision `e49bb98b42b19f73a9b9f449e6b6563a44156406`. Select `MultiCarElevator/Elevator.tla` with `ElevatorLivenessLarge.cfg`, `bosco/bosco.tla` with `bosco.cfg` and `dijkstra-mutex/DijkstraMutex.toolbox/Safety-4-processors/MC.tla` with `MC.cfg` under `specifications/`. Keep a fresh working directory per process.
3. For each pair, run `GOMEMLIMIT=2GiB gotla check "$module" --json --config "$config" --workers 1` and `manyan -workers 1 -config "$config" "${module%.tla}"`. Leave the state count uncapped and deadlock checking on. In each of five rounds run Elevator, bosco and DijkstraMutex in order. Start with gotla on the first two and Manyan on the third. Swap which tool starts each pair every round.
4. Use a monotonic clock around each process, `wait4` user plus system CPU and Darwin peak RSS in bytes divided by 2²⁰. Sample host CPU ticks before and after each process. Check exit status, completed properties, exhaustion, counts and full gotla JSON against the previous runs. Require a successful Manyan result with an empty queue. This checks repeatability and does not independently prove a pass.
5. Profile a separate build with `runtime/pprof`, count generated candidates at `traversal.visit` and capture the live heap with the traversal reachable after exploration. Inspect `go tool pprof -top -cum` and `-inuse_space` separately. Count calls in a separate build of the [Manyan tag](https://github.com/soasme/manyan/tree/v0.23.0) at `ev_cup` for subset tests, `fair_enabled` and `fair_step`. Never use instrumented durations in the timing tables.
6. For the four release controls, use the [standard inputs and checks](../../../docs/product.md#tla-006-performance) with default Go memory settings. Rotate the order of the three binaries by one place each round.

See the [edge cache experiments](edge-cache.md) for the subsequent Elevator investigation.
