# Reducing repeated work in gotla

We tested three independent interpreter changes and then combined them with a cache for single-key function updates. The target was at least 20% less whole-process CPU than [master at 58bc526](https://github.com/korya/gotla/commit/58bc5268e1e08b402d2eb983a9e3d964a1e6687c) on Elevator, Substring, YoYo and DijkstraMutex. We included bosco as a regression check. These are experimental builds. The shipped checker is unchanged.

**The combined prototype cleared the target on all four workloads.** It used less CPU than master in all 25 paired runs, including bosco. Manyan still uses less CPU on Elevator. The best next step is to ship the invariant and dispatch changes in small, independently tested stages, then add temporal reuse after centralizing read tracking.

## Combined results

CPU and wall time are seconds. Peak resident memory is MiB. Each cell lists **CPU / wall / peak RSS** as separate medians. CPU wins count the rounds in which the combined build used less CPU than master.

| Model | Master | Combined | Manyan 0.23.0 | CPU vs master | CPU vs Manyan | Wins |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Elevator | 1.605 / 1.605 / 35.328 | 1.135 / 1.135 / 36.172 | 0.588 / 0.591 / 35.562 | -29.3% | +93.1% | 5/5 |
| Substring | 2.195 / 2.185 / 131.578 | 0.684 / 0.681 / 132.188 | 1.244 / 1.249 / 98.828 | -68.8% | -45.0% | 5/5 |
| YoYo | 0.661 / 0.663 / 16.156 | 0.500 / 0.498 / 17.078 | 0.611 / 0.614 / 32.609 | -24.4% | -18.2% | 5/5 |
| Dijkstra | 108.758 / 109.188 / 681.906 | 70.839 / 71.049 / 779.625 | 80.349 / 80.741 / 1107.578 | -34.9% | -11.8% | 5/5 |
| bosco | 68.923 / 69.052 / 62.094 | 66.613 / 66.731 / 62.766 | 139.479 / 139.828 / 58.297 | -3.4% | -52.2% | 5/5 |

Peak RSS rose on all five models at the median. The largest increase was Dijkstra, up 97.719 MiB (14.3%). Its ranges overlapped, from 650.609 to 836.453 MiB on master and 678.109 to 878.688 MiB on the combined build. The comparison cannot isolate which change caused this difference.

The [raw whole-process trials](trials.csv) use the [same five configurations](../deferred-predicate-clearing/README.md#whole-processes) on an Apple M4 Max, Go 1.27.5 and one worker. We pinned input files and the Manyan binary by SHA-256. Each run used a fresh directory. All five models used GOMEMLIMIT=2GiB for gotla. The series ran serially with a rotating starting tool. Independent tests and control runs overlapped some of the early short trials. The machine had background activity. The host idle counter can return no ticks over a short interval, recorded as zero or blank. Treat small changes as noise.

CPU sums user and system time from wait4. Wall time uses a monotonic clock. Peak RSS comes from wait4. We compared unrounded CPU medians. Each gotla result matched saved JSON byte for byte, with the same completed checks, no pending checks and exhaustive success. Each Manyan run reported the expected generated and distinct counts, no errors and an empty queue.

## Separate builds and interactions

CPU seconds on the short workloads are five-run medians. The last two rows are **single capped runs** from [cross-limit](screening.csv), included only to compare the builds at the same search prefix. All capped runs returned identical incomplete results. The full standalone Dijkstra comparison appears below.

| Workload | Master | 1. Temporal | 2. Invariants and scalar dispatch | 3. Indexed dispatch and invariant memo | Combined |
| --- | ---: | ---: | ---: | ---: | ---: |
| Elevator | 1.605 | 1.186 | 1.596 | 1.604 | 1.135 |
| Substring | 2.195 | 2.194 | 0.792 | 2.112 | 0.684 |
| YoYo | 0.661 | 0.665 | 0.492 | 0.665 | 0.500 |
| Dijkstra at 1.5M | 4.007 | 4.057 | 3.323 | 2.526 | 2.552 |
| bosco at 60k | 0.386 | 0.381 | 0.358 | 0.376 | 0.346 |

The CSV names are plain for master, one for temporal, p2 for invariants and scalar dispatch, three for indexed dispatch with invariant memoization and plus for the combined build. In the screening data, best identifies a candidate within its group. In the invariants group, pcbest adds scalar dispatch to best. For the update comparison, core includes all three early prototypes before scalar dispatch and all adds the 4,096-entry update cache.

## What each experiment changed

All numbers below are CPU seconds. The [screening data](screening.csv) includes elapsed time and peak RSS. Some screening jobs ran concurrently. Use the final series above for comparisons between tools.

### 1. Temporal evaluation

On Elevator, the old edge cache still evaluated 1,399,602 occurrences. The prototype recorded which variables each evaluation actually read. For eligible pure checks it reused a successful evaluation only when the same expanded predicate or action had exactly the same values for every recorded input. This includes variables used to choose a branch. The hash locates an entry and the entire key must match. Evaluation errors never enter the cache.

The prototype handled two to four variables and up to 256 expanded actions and predicates each. It kept at most two source inputs per key, excluding full rows. It used a separate shortcut for false occurrence checks that read one destination slot, valid only within the same source. It excluded effects, randomness, register operations, VIEW, symmetry, action composition and several special fairness forms. Other cases followed the original evaluator.

| Elevator variant | Median CPU, 5 runs |
| --- | ---: |
| Master | 1.638 |
| Batch the remaining actions on each edge | 1.596 |
| Batch plus state predicates alone | 1.420 |
| Batch plus enabledness alone | 1.469 |
| Batch plus edge reuse alone | 1.486 |
| All three without the same-source destination shortcut | 1.278 |
| All three with the shortcut and one source input | 1.220 |
| All three with the shortcut and up to two source inputs | 1.209 |

A diagnostic run reused 770,158 of 810,448 predicate results and 639,153 of 1,013,060 enabledness results. The same-source shortcut answered 144,352 occurrence queries and the source cache answered another 640,972. That left **614,278 actual occurrence evaluations**, down 56%.

Prefer the simpler one-input cache for the first production experiment. The combined measurements use two. Centralize access to state slots before shipping. A fast lookup that bypasses tracking can make the key incomplete. In the combined build the new local lookup records its source read and direct current-value assignment stays disabled during enabledness probes.

### 2. Invariants, membership and scalar action dispatch

A reached parent has already passed its invariants. When every input of a pure conjunct is unchanged, its previous result still applies. Recheck every clause on initial states. For successors, retain source order and check every clause with an unknown dependency. Keep action properties on all required edges, including returns to known states.

One example is a pairwise universal predicate over a fixed domain. If its only state reads are indexed by the two bound keys, a change to one function entry can affect only pairs using that key in the corresponding position. Check those pairs in the original order. Fall back on unrecognized reads, mismatched domains or a domain larger than 64 keys.

| Variant | Substring | YoYo |
| --- | ---: | ---: |
| Master | 2.243 | 0.666 |
| Inherit unchanged conjuncts | 1.301 | 0.610 |
| Also restrict eligible pair checks | — | 0.546 |
| Also use direct local lookups and IF tail dispatch | 1.299 | 0.519 |
| Also specialize membership and comparisons with the empty set | 1.290 | 0.498 |
| Scalar action dispatch alone | 1.755 | — |
| Complete priority 2 | 0.818 | 0.498 |

Inheritance alone used three runs and the pair-only variant used four. Other rows used five runs in separate screening series. Substring also benefits from recognizing a disjunction in which every arm starts with a different string equality on the same variable. The direct jump preserves the action label and rechecks the guard. Unexpected values, duplicate labels or an incomplete table retain normal branching.

### 3. Successor generation and interpreter dispatch

The biggest Dijkstra gain came from recognizing an invariant over one stable composite value. The prototype uses one bit per canonical pool ordinal for the first 65,536 entries. It sets a bit only after a successful true result. A pool replacement or rollback invalidates the bitset. Temporary and out-of-range values take the normal path.

| Dijkstra, one run stopped at 3 million states | CPU |
| --- | ---: |
| Master | 8.439 |
| Reuse a proved single-input invariant | 6.326 |
| Collapse forward jump chains alone | 7.630 |
| Skip a guard already proved by indexed dispatch alone | 8.163 |
| Copy a current value directly into an unbound slot alone | 8.286 |
| Invariant reuse and jump threading | 5.602 |
| All four | 5.280 |

The cache answered 2,980,802 checks and missed 19,198 in an instrumented prefix. The full standalone search took 73.391 CPU seconds against 111.769 for master, both with 33,288,512 distinct states. A prefix is useful for screening and cannot establish a verdict. The existing [TLC fingerprint discrepancy](../recheck-33/dijkstra.md) remains open.

### Additional experiments

- **Single-key EXCEPT.** Evaluate the key and replacement in order, preserving the old value bound to @. On promotion, remember the canonical result for the exact base mapping, entry position and replacement value. Reject temporary handles and invalidate the table on rollback. On Dijkstra at 2.5 million states, three-run CPU medians were 6.949 for master, 6.902 for a direct update, 6.548 with 4,096 cache entries and 6.504 with 65,536. The combined prototype uses 4,096. Measure scratch growth before adopting this broadly.
- **Go profile-guided optimization.** A merged CPU profile from the four target workloads improved master by about 0.3–4.5% across those same inputs. Dijkstra used a 2.5 million state cap. These are in-sample results. The final build uses ordinary Go compilation. See the [Go PGO guide](https://go.dev/doc/pgo).
- **Interactions.** In a separate full Dijkstra run the three early prototypes together took 81.446 seconds. Adding the update cache reduced that to 73.662. Priority 3 alone took 73.391 in a different run. Gains overlap. Avoid paying for pairwise comparison when a single stable ordinal already answers an invariant. The early combination predates scalar action dispatch.

## How Manyan differs

The comparison used Manyan 0.23.0. Its [action collection](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L12864-L12888) can split alternatives and constant existential bindings before search. Its [visited table](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L13466-L13480) checks fingerprints. gotla keeps exact row equality. Manyan's [invariant path](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L15082-L15104) evaluates the configured checks in order. The inspected loop does not inherit individual conjuncts from a parent.

Manyan's [component acceptance code](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L21831-L21885) can stop looking once an internal edge witnesses a fairness action. It also has [other paths that evaluate labels eagerly](https://github.com/soasme/manyan/blob/v0.23.0/manyan.c#L22906-L22921). Source inspection alone cannot attribute a fraction of its speed to either path. gotla preserves eager diagnostic order. A later failing expression still matters when fairness has already been witnessed.

The dependency analysis follows the idea of grouping transitions by the state slots they use in [LTSmin](https://cadp.inria.fr/ftp/publications/others/Blom-Pol-Weber-10.pdf). Recording the inputs actually read follows [selective memoization](https://www.cs.cmu.edu/~blelloch/papers/ABH03.pdf). Neither technique requires pruning reachable states or changing the input specifications.

## Controls and correctness

We ran the original four performance configurations five times per build with one worker and identical check settings. The [public control runs](controls.csv) used a separate schedule from the target series. The first launch on EWD840 had seconds of wall delay for milliseconds of CPU. These observations include that launch. A [separate repeat](ewd-repeat.csv) used 15 more fresh processes per tool after the initial launches. Median CPU was 6.171 ms on master, 5.928 ms combined and 4.885 ms on Manyan. Median wall times were 7.210, 6.931 and 6.526 ms respectively. Small changes on this case remain sensitive to host activity.

| Public control | Master CPU / wall / MiB | Combined CPU / wall / MiB | Manyan CPU / wall / MiB |
| --- | ---: | ---: | ---: |
| EWD840 | 0.00792 / 0.01148 / 6.484 | 0.00730 / 0.00815 / 6.750 | 0.00553 / 0.00774 / 4.359 |
| MCPaxosTiny | 0.15252 / 0.15302 / 10.219 | 0.14968 / 0.15145 / 10.266 | 0.16203 / 0.16471 / 7.234 |

The private configurations stayed outside this repository. This study compares CPU against master. [TLA-006](../../../docs/product.md#tla-006-performance) measures release wall time and memory against Manyan and requires additional reference tools. The experiment does not establish release qualification.

- The combined checker passed 90/90 native acceptance trials. The extracted tree passed the release script check, go vet, checkci and race tests for eval, store, search, safety, optimize, temporal and value.
- We compared exit status, stdout and stderr on 800 generated temporal cases, 224 pair-invariant cases, 180 scalar action cases and 11 distinct two-process Dijkstra variants. They covered passing checks, violations, diagnostics and counterexamples. Every comparison matched master.
- An instrumented build exported state and enabledness labels, edge labels and stuttering labels on Elevator. All 7,439,988 bytes matched master. The SHA-256 was `8ea2506dd1c684e2c93a698078e602cde4221dfd4e8fc2839c2531d5ea022faa`.
- We also compared 41 staged public configurations at a 10,000-state cap. All outputs and exit codes matched master. There were 34 state limits, five unsupported outcomes, one violation and one pass. CarTalkPuzzle required a longer timeout and printed the expected solution. These comparisons used master as their reference. They add no independent TLC verdicts.

## Recommended production sequence

1. Introduce bounded, pure invariant dependencies and scalar action dispatch separately. Keep the optimized safety checks in the safety and evaluator packages. The experimental CLI wiring is temporary.
2. Add the single-input bitset and dispatch shortcuts. Prefer the bitset over pairwise changes when either applies. Check pool replacement, rollback, missing keys, unknown labels, cancellation and action traces.
3. Add temporal reuse behind an evaluator interface. Centralize read tracking. Differentially check every label and the first diagnostic, including late failures, before enabling it by default.
4. Reassess the update cache after the other changes land. It adds per-scratch bookkeeping and can increase memory on workloads with little reuse. Preserve collision checks, temporary value lifetimes and rollback behavior.
5. Repeat the full comparison on the integrated implementation. Keep the interpreter fallback for unsupported shapes. Preserve exhaustive search, incomplete outcomes and safety and temporal traces under [TLA-003, TLA-014 and TLA-015](../../../docs/product.md#acceptance-criteria).
