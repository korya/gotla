# Symmetry and temporal progress

Gotla `01f6e7f` closes the [MCKVsnap state count discrepancy](../operators/retries/summary.md#state-count-discrepancy). It proves termination with 32,293 orbits and preserves concrete counterexamples when the proof cannot establish progress. The optimization trusts the model's symmetry declaration for the transition system and safety checks.

## MCKVsnap

The [model](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/KeyValueStore) has three interchangeable transaction IDs, two keys and six possible renamings. Both tools checked `TypeOK`, `SnapshotIsolation`, `Termination` and deadlock freedom. A scratch configuration removed only the two lines declaring `SYMMETRY TxIdSymmetric`.

| Configuration | TLC 2.19 | gotla `1ef29a5` | gotla `01f6e7f` |
| --- | ---: | ---: | ---: |
| Original | Pass, 32,293 | Pass, 189,664 | Pass, 32,293 |
| Without symmetry | Pass, 189,664 | Pass, 189,664 | Pass, 189,664 |

A transaction advances through `START → READ → UPDATE → COMMIT → Done`. A change advances exactly one transaction. Renaming IDs preserves the sum of these positions. The only explicit loop occurs when all transactions are done. At every earlier state at least one unfinished transaction can move, so weak fairness excludes stuttering there forever.

Gotla discovers a more general sufficient condition without inspecting these program counters. Every transition must preserve or increase the orbit's discovery ID. An infinite behavior then stays in one orbit after a finite prefix. For every renaming in that orbit, either all targets hold or only an unfair stutter could stay there. The [architecture guide](../../../docs/architecture.md#symmetry-reduction) details the proof and fallback. Unlike a loop search on a reduced graph, this method never uses an edge between representatives as evidence that a fair action occurred.

## Why the fallback matters

The [TLA+ Toolbox guide](https://dl.tlapl.us/tlatoolbox/doc/model/model-values.html) warns against combining symmetry and liveness. Both pinned tools emit a warning on these runs. TLC [computes a fingerprint using a minimum under renaming](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/TLCStateMut.java#L173-L249) and [passes the fingerprint into liveness checking](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/Worker.java#L145-L152). Manyan 0.23.0 [retains the first state for a fingerprint and regenerates successors](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L21168-L21188). Its [fairness test](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L21632-L21642) can use any actual step reaching the destination fingerprint.

Consider a process that must yield to a different process. Weak fairness prevents it from staying put forever.

```tla
---- MODULE Rotate ----
EXTENDS TLC
CONSTANT Proc
VARIABLE x
Sym == Permutations(Proc)
Init == x \in Proc
Next == x' \in Proc \ {x}
Spec == Init /\ [][Next]_x /\ WF_x(Next)
P == \A i \in Proc: <>(x=i)
Never == <>FALSE
====
```

Use `SPECIFICATION Spec`, `SYMMETRY Sym`, `CONSTANT Proc = {a,b}` or `{a,b,c}`, and one `PROPERTY` per run. The TLC controls used `-workers 1 -fp 0 -seed 1`.

| With symmetry | TLC 2.19 | Manyan 0.23.0 | gotla |
| --- | --- | --- | --- |
| Two processes, `P` | Pass | Violation, stutter | Pass, 2 states |
| Three processes, `P` | Violation, stutter | Violation, stutter | Violation, `b → c → b` |
| Two processes, `Never` | Violation, stutter | Violation, stutter | Violation, `a → b → a` |

With two processes every fair behavior alternates, so `P` holds. With three, alternating between `b` and `c` can starve `a`. Stuttering forever violates `WF_x(Next)` in both configurations. With symmetry removed, all three tools agree on the verdicts and the violations have changing loops. A matching verdict alone cannot establish [TLA-015](../../../docs/product.md#tla-015-liveness-traces).

The [progress test](../../../internal/temporal/progress_test.go) varies the internal edges, target and enabledness on four concrete states in two orbits. It covers 6,144 combinations of graphs, labels, goals and fairness strengths. All 1,014 successful proofs agreed with the full monitor. [CLI scenarios](../../../cmd/gotla/temporal_test.go) cover the rotation example, a finite completion model, asymmetric targets and fairness, effects, limits and fallback.

## Process measurements

Five runs per binary on one Apple M4 Max, rotating launch order each round. The [raw measurements](measurements.csv) use `/usr/bin/time -l`. CPU adds user and system time, elapsed includes startup, and peak RSS divides the maximum resident bytes by 1,048,576. Times have 10 ms resolution per reported component.

| Median | CPU (s) | Elapsed (s) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: |
| gotla before, `1ef29a5` | 12.83 | 12.79 | 146.03 |
| gotla after, `01f6e7f` checker source | 2.47 | 2.46 | 21.81 |
| Manyan 0.23.0 | 1.43 | 1.45 | 23.30 |

Median elapsed time improved 5.20× and peak RSS fell 85.1%. Gotla took 1.01 s longer than Manyan and used 6.4% less peak RSS. MCKVsnap is outside the four [TLA-006 workloads](../../../docs/product.md#tla-006-performance). Applying their timing rule here would allow 1.81 s. The candidate would miss it. These end-to-end runs cannot isolate the cost of evaluating each renaming.

Build both revisions with Go 1.27.5 using `go build -trimpath -o gotla ./cmd/gotla`. The measured candidate was built before committing the checker. The [survey](summary.md) uses a clean committed build. Stage the original KeyValueStore modules and the five pinned library files in [the catalog](../../../testdata/compatibility/catalog.json). Run each command from that directory.

```sh
export GOMEMLIMIT=512MiB
/usr/bin/time -l gotla check MCKVsnap.tla --workers 1 --config MCKVsnap.cfg --json
/usr/bin/time -l manyan -workers 1 -config MCKVsnap.cfg MCKVsnap
java -XX:+UseParallelGC -Xmx512m -cp "$JAR" tlc2.TLC -workers 1 -config MCKVsnap.cfg MCKVsnap
```

### Reusing the callback

Gotla `9f86294` reuses a single image visitor for the proof. In `BenchmarkProgress`, checking six images at each of 512 orbits went from 512 allocations and 40,960 bytes to two allocations and 81 bytes. Median time fell from 24.38 µs to 19.22 µs across three 250 ms samples per build.

Five further MCKVsnap runs of this checker (`reuse` in the CSV) returned the same JSON with medians of 2.42 s CPU, 2.41 s elapsed and 21.58 MiB peak RSS. This was a separate series. The small timing difference from the earlier candidate could reflect run variation.

The final checker passed all 90 native acceptance trials. We repeated both validation and checking twice on the eight survey configurations declaring both `SYMMETRY` and `PROPERTY` or `PROPERTIES`. All 32 exit codes and output streams matched the earlier candidate byte for byte.

## Survey and separate retries

The [frozen comparison](summary.md) kept all 111 agreements, including three independently verified results. MCKVsnap finished within six seconds in both candidate rounds. The frozen TLC captures timed out, so this pair stays outside that denominator.

For the [separate retries](retries.csv), we selected the 31 rows with `selected=yes` and a conclusive TLC result from the [prior comparison](../composition/retries/pairs.csv). We used the same [profile inputs and deadlines](../reference-gaps/summary.md#reproduction-details) and filtered the candidate schedule to those pairs before launching each profile. Two validation and checking rounds used the clean `01f6e7f` binary. We compared complete passes by state count and violations by kind and property against the original two TLC captures. These comparisons do not independently certify traces or completeness. We did not retry the other 46 inconclusive pairs.

The default now matches **30 of 31** pairs. MCDistributedReplicatedLog still stops as incomplete. Two extra runs with `--temporal-view` returned identical JSON reporting the [projected InSync violation](../temporal-view.md). This yields 31 matching verdicts when that explicit choice is included. The projected trace has a different guarantee from a concrete loop.

## Reproducing the measured revisions

The reports retain the original revision IDs from the local runs. Rewording commit messages before publication changed the IDs. Each published commit below has the same Git tree as its measured counterpart.

| Run | Original revision | Published revision | Git tree |
| --- | --- | --- | --- |
| Reduced search and survey | `01f6e7f` | `0c1f314` | `c2c9bdbe605c31c37ec4c498ac60c2d2380d254b` |
| Callback reuse and final checks | `9f86294` | `f022144` | `544b4c0779f2487e70d5b8f2c2e077e0ed3bd5e6` |

Use the published revisions to rebuild the same source. The embedded revision changes the binary checksum.
