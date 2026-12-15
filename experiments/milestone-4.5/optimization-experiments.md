# Four safety checker experiments

Use selective caching for repeated source-state checks and try pruning multi-variable searches. Keep the two decisions independent. Each helps a different workload. The measurements below use temporary Go build overlays on top of the [direct loops](quantified-predicates.md). The normal CLI still uses the direct loops.

**Update, December 15.** Use the [serial repeat under lower load](optimization-serial.md) for timing decisions. The repeat found a 2.0% speedup for the combined build on Private 1. The measurements below preserve the original run.

## Full checks

| Median wall time in seconds | Direct loops | Cache | Prune | Sets | Rows | Combined | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 0.297 | 0.239 | 0.296 | 0.285 | 0.299 | 0.229 | 0.164 |
| Private 1 | 19.093 | 19.289 | 18.300 | 19.212 | 19.855 | 21.151 | 9.551 |
| Private 2 | 11.449 | 11.697 | 10.802 | 11.345 | 11.305 | 10.960 | 5.230 |

| Median peak RSS in MiB | Direct loops | Cache | Prune | Sets | Rows | Combined | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 10.500 | 10.797 | 10.688 | 10.531 | 10.484 | 10.438 | 7.156 |
| Private 1 | 13.094 | 13.297 | 13.375 | 13.469 | 13.578 | 13.672 | 6.281 |
| Private 2 | 14.000 | 14.047 | 14.031 | 14.406 | 14.641 | 14.656 | 6.141 |

**Host load changed mid-run.** The private workloads ran concurrently, each with one worker. Other development and diagnostic builds also ran on the Mac. Later, the one-minute load average exceeded 120 on a 16-logical-CPU machine. Several times jumped by more than 40%.

Paxos finished before the spike. Caching saved 19.45% of wall time there and the four changes together saved 23.05%. Pruning alone gave the lowest gotla medians on both private workloads, saving 4.2% and 5.7% respectively.

Private 1 changed direction during the load spike. The combined build was 1.8% faster across the first two rounds and 10.8% slower by the five-round medians. The baseline finished its third run before the spike and the combined build ran during it. The apparent regression is inconclusive. Private 2 had a 4.3% lower median with all four changes, with higher peak memory.

The first two complete rounds give a second view. They precede the spike and include both launch orders. Each cell gives the mean of those two elapsed times in milliseconds. Two runs can suggest a direction. They cannot settle a small difference.

| Workload | Direct loops | Cache | Prune | Sets | Rows | Combined | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 297.7 | 238.6 | 296.7 | 283.9 | 298.4 | 228.7 | 164.8 |
| Private 1 | 18,961 | 19,042 | 18,107 | 18,795 | 18,723 | 18,624 | 8,450 |
| Private 2 | 11,469 | 11,600 | 10,710 | 11,403 | 11,298 | 10,865 | 5,084 |

Repeat on an idle machine before any release decision. The [release criteria](../../docs/product.md#tla-006-performance) at the time required both time and peak memory within 10% of Manyan on every workload. EWD840 needs fairness and remains outside this comparison.

## What each experiment did

Counters came from separate instrumented builds on the full models. They explain how much work each change could avoid. They do not measure CPU time.

### A. Cache predicates that read only the source state

For `Ready(p) /\ lock' = p` the worker can reuse a pure `Ready(p)` across successor checks. It must still check the lock on each edge. The analysis rejects effects, successor reads and unsupported dependencies. It selects larger Boolean tests and allows up to two free scalar bindings. A 256-entry table checks the site and both tagged arguments. Each expansion starts empty.

The initial version required a current-state read and zero free bindings. It got no hits in the screening runs. The broader design hit 182,998 times in 203,274 requests on Paxos. It removed 22% of interpreter visits. On Private 1 it hit 6.71 million times but eliminated only 3.6% of visits. Checking eligibility and forming keys can cost more than repeating a cheap test.

### B. Prune combinations inside existential searches

In `\E i \in S, j \in T : Eligible(i) /\ Match(i,j)`, first establish that `T` has an element. Only then evaluate the leading condition. When it fails independently of `j`, skip the remaining values of `j`. For a disjunction, eliminate each branch separately and prune only when all branches fail. Keep the original order, cancellation checks and fallback for unknown dependencies.

This avoided 4,870,252 of 13,474,890 possible inner visits on Private 1 and 4,776,318 of 13,018,440 on Private 2. Paxos had no matching loop. Search order and state identity stayed unchanged. This is the strongest private-workload candidate for a focused implementation.

### C. Maintain a filtered set as its input changes

The experiment remembers the previous ordered members and one predicate bit per member. It compares the old and new sets, evaluates the predicate for additions, drops removals and reuses decisions for unchanged members. It still scans and materializes the result. It handles at most 64 members and uses 32 slots. It rejects unstable temporary handles and predicates with external state reads.

Paxos reused 961,008 of 1,007,742 eligible decisions. It still had to scan both sets. Each private model supplied just two eligible elements, with zero reuses. Broader incremental maintenance would need a way to identify which state changes invalidate each decision. The private results say little about that broader design.

### D. Compress stored rows without losing exact equality

The store starts each block with 32-bit signed words. An out-of-range tagged value widens the block to 64 bits. Lookups reconstruct a readable row. Hash collisions still require exact comparisons. An earlier 16-bit trial widened most Paxos blocks.

All measured rows fit 32 bits. This saved 63.75 KiB of allocated row capacity on Paxos and 335.56 KiB on each private model. The index, parent links, program and composite value pool remain unchanged. Decoding adds allocations. A 50% reduction in row bytes therefore has little effect on process memory for these workloads.

### Combined behavior

| Workload | Direct-loop expression visits | All four | Reduction |
| --- | ---: | ---: | ---: |
| MCPaxosTiny | 24,467,753 | 15,100,882 | 38.3% |
| Private 1 | 1,668,095,140 | 1,521,736,429 | 8.8% |
| Private 2 | 1,043,868,070 | 924,325,620 | 11.5% |

The effects overlap. On Paxos the predicate cache eliminated some work that the filter could reuse. On Private 1 pruning reduced cache probes from 7.35 million to 6.56 million. The design tested four individual builds and one combined build. It did not estimate every pairwise interaction.

## Controlled examples

Each control isolates an opportunity. The results show when an optimization can pay off. They are outside the release suite.

| Control | Direct loops | Corresponding change | All four |
| --- | ---: | ---: | ---: |
| Repeated source test across 220 successors | 91.1 ms | 15.5 ms | 15.4 ms |
| Failed prefixes in a 16 by 64 search | 115.4 ms | 17.2 ms | 17.7 ms |
| A 64-element set with one replacement | 91.1 ms | 62.4 ms | 62.9 ms |
| 200,000 distinct twelve-word rows | 80.5 ms | 87.0 ms | 83.8 ms |
| Same wide rows, peak RSS | 34.20 MiB | 25.91 MiB | 25.95 MiB |

The compression control paid about 8% more time to save 24% of peak memory. The first practical memory investigation should separate compiler and plan storage from the state store, then measure peak live bytes at each stage.

## What Manyan actually uses

I checked [Manyan 0.23.0](https://github.com/soasme/manyan/releases/tag/v0.23.0) at commit `3521239fd0fb0b89bc285f2338fc7c86b9c8bd70`. The benchmark executable matched the [repository SHA-256 pin](../../testdata/tools.json). Its explicit checker uses [interpreter dispatch by expression kind](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L9926). The following findings apply to this version and the one-worker safety path.

| Approach | Evidence from the source and counters |
| --- | --- |
| Dependency-aware reuse | [Binding evaluation](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L8484-L8511) tracks state reads and checks the binding's lifetime. [Operator memoization](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13054-L13162) keys on a definition and scalar arguments. In one diagnostic run I counted 46,288,155 and 20,636,835 operator hits on the private models. Paxos had none. |
| Quantifiers | [Single-variable bounds](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L8746-L8825) have direct loops. Multiple bounds use enumeration with early exit on a witness or counterexample. I found no equivalent of B in this explicit evaluation path. [Recorded witnesses](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L9662-L9669) concern symbolic replay. |
| Incremental sets | [Filters](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L9639-L9660) can defer work. [Aggregate hashes](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13178-L13210) are cached. [Function updates](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L2754) can update an existing hash by replacing one term. I counted 2.65 million such updates on Private 1. I found no cross-state filter maintenance like C here. |
| State storage | [Variable-length integers](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13216-L13243) and [adaptive sharing of repeated values](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L14163-L14238) shrink serialized states. [Visited-state lookup](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13466-L13475) accepts a matching fingerprint. gotla checks the full row on a hash match. Retain that guarantee. |

The [macOS release build](https://github.com/soasme/manyan/blob/v0.23.0/.github/workflows/release.yml#L39-L50) also uses [profile-guided compilation](https://github.com/soasme/manyan/blob/v0.23.0/Makefile#L63-L94). I rebuilt the same source using Apple Clang 21.0.0. The trained build used Manyan’s conformance suite. Five measured launches per tool gave these medians.

| Workload | Plain C `-O2` | Profile-guided | Time saved | Pinned release |
| --- | ---: | ---: | ---: | ---: |
| MCPaxosTiny | 197.8 ms | 163.5 ms | 17.3% | 167.8 ms |
| Private 1 | 10,642 ms | 8,209 ms | 22.9% | 8,349 ms |
| Private 2 | 6,780 ms | 5,061 ms | 25.3% | 5,126 ms |

I then disabled one feature at a time in separate plain C builds. All produced the same standard output as the reference run. These are three-run medians relative to plain C. Positive changes mean the modified build took longer.

| Disabled feature | MCPaxosTiny | Private 1 | Private 2 |
| --- | ---: | ---: | ---: |
| Constant operator cache | −1.4% | +31.0% | +10.8% |
| Single-bound loop specialization | +10.9% | +10.9% | +6.5% |
| Value interning during state encoding | −2.7% | −0.7% | −3.4% |
| Lazy application shortcut | −11.6% | +3.6% | +2.4% |

Removing interning increased private peak memory from 6.20 to 7.88 MiB and from 6.09 to 8.17 MiB. The timing effects depend on the workload. Do not add these percentages or extrapolate them to Go. These experiments establish contributors to Manyan’s performance. They cannot apportion the entire gap.

In a separate Go experiment I trained on the four synthetic controls only. Median times changed from 298 to 279 ms on Paxos, 26.32 to 24.17 s on Private 1 and 11.86 to 14.16 s on Private 2. The private trials span the load change. There is no reliable evidence here for a general Go profile-guided speedup.

## Validation and method

The [individual samples](data/optimization-samples.csv) include all 285 measured runs. The CSV uses a, b, c and d for the four changes in the order above, and abcd for their combination. I used an Apple M4 Max, Go 1.27.5, one worker per process and alternating launch order. The primary comparison uses five fresh processes per tool per model. Controls and local Manyan rebuilds use elapsed process time measured by the Python driver. A blank memory cell means the driver did not measure it.

All 105 primary runs passed the configured checks with matching state counts. The six gotla builds produced byte-identical standard output on each model. These comparisons cover the measured cases. General correctness still needs review before adoption.

All experimental builds passed evaluator, store and CLI tests. The combined overlay passed `go vet` and the repository race suite. All variants matched the baseline in 86 public trials, including the same 26 unsupported temporal or fairness outcomes. The differential suite matched on 50 passes, 57 violations and one evaluation error. A separate forced-collision test exercised block widening, exact lookup and state limits.
