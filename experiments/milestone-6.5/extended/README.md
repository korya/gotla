# Extended compatibility checks

A [later run on MCInnerSerial](../powersets/README.md#original-mcinnerserial) brought the retry count to 36. [Rechecking the remaining 41](../reassessment/README.md) brought it to 44. The [latest recheck](../recheck-33/refresh.md) brought it to 47, leaving 30 open. The numbers below describe the earlier build.

Two more configurations have repeatable comparisons with TLC. The [frozen survey](summary.md) at `11e582d` still has 111/111 matching verdicts and 110 independent verifications. Both generated reports agreed. All 188 [configuration keys and classifications](pairs.csv) match the [closeout](../qualification/pairs.csv). Separate retries now cover 35 of the other 77 configurations. We keep these results separate because deadlines, library staging and reference versions differ.

The full acceptance suite passed 90/90 trials. The package checks, benchmark checks, focused race tests and `go vet` passed. See [TLA-001 through TLA-003](../../../docs/product.md#tla-001-existing-project-inputs) for input, verdict and incomplete-run requirements.

## Graph control

The original `MCReachabilityTestRandomGraphs.cfg` run did not record its draws. That agreement remains unverified. A [permanent control](../../../docs/development.md#survey-tlc-compatibility) now runs with `GOTLA_COMPAT=graphs`.

1. The [independent Python check](../qualification/graph_control.py) verifies the four reachability claims on all 65,536 directed graphs on four nodes.
2. The harness substitutes the same 130 distinct [recorded graphs](../qualification/README.md#random-graph-control) into temporary copies of the MisraReachability model. TLC 2.19 and gotla both passed the reachability checks with zero states.
3. Both rejected a deliberately false claim that the set contained 131 graphs. This checks that both tools used the supplied set.

## Separate retries

Gotla agrees on **34/35** by default. `MCDistributedReplicatedLog.cfg` stays incomplete when a loop closes only under VIEW. With `--temporal-view`, the `InSync` violation on the projected graph brings agreement to **35/35**. The [projection safeguard](../temporal-view.md) preserves the distinction between a projected loop and a concrete trace under [TLA-015](../../../docs/product.md#tla-015-liveness-traces).

For the [first 31 configurations](../qualification/retries.csv), we ran `validate` and `check` twice, plus both projected checks. All 126 JSON results matched the earlier candidate after accounting for one display change. In the two animated traces, Hanoi and SlidingPuzzles, 250 occurrences of `_ALIASEvalError` now identify `TLCGet` instead of `ToString`. The states, transitions, violations and pending checks were unchanged. Animated rendering still has gaps. We also repeated the earlier passes for BufferedRandomAccessFile (3,316 states) and TLCSailfish1 (109,604).

| New comparison | TLA+ tools | Requested checks | Verdict in both tools | Distinct states in both |
| --- | --- | --- | --- | ---: |
| MCbtree | 1.7.4 | Six invariants and deadlock | Pass | 374,727 |
| EWD998PCal | 1.8.0, revision `7c00e6c` | EWD998Spec and deadlock | Pass | 321,370 |

Each tool ran twice on the original files with local libraries in temporary directories using the [earlier staging procedure](../reference-gaps/summary.md#reproduction-details). Both used one worker. TLC had 230 seconds with `-Xmx2g -XX:+UseParallelGC`. The pinned 1.7.4 release rejected `ALIAS` in EWD998PCal, so we used the alternate JAR for that comparison. Gotla had 160 seconds with `GOMEMLIMIT=2GiB` and no state cap. Both runs completed all requested checks, with identical JSON and no pending checks. These observations do not add independent verification credit to the frozen survey.

## Remaining configurations

**42 configurations** still lack a reliable comparison. See the [earlier probes](../qualification/probes.csv) for the inventory. The following full runs passed twice in gotla under the same uncapped settings as above.

| Configuration | Distinct states | Checks | Why it remains open |
| --- | ---: | ---: | --- |
| YoYoAllGraphs | 26,731 | 4 | TLC cannot enumerate the infinite sequence domain. |
| MCEWD687a | 18,028 | 5 | TLC cannot enumerate the infinite sequence domain. |
| SpanTreeTest5Nodes | 410,112 | 3 | TLC 2.19 exceeded 230 seconds twice. |

For the first two, the compiler recognizes a [specific path predicate](../../../docs/development.md#compatibility-limits). Removing cycles preserves existence of a walk between fixed endpoints. Reachability therefore settles this question without bounding the length of a sequence. The evaluator tests compare all 512 three-node edge masks in both directed and undirected edges for all nine endpoint pairs against transitive closure. Extra path constraints fall outside the rewrite.

### Fairness and temporal expressions

For [TLA-013](../../../docs/product.md#tla-013-progress-under-fairness-assumptions), pure guards can restrict finite fairness bindings. A property of the form `[](\E i \in S : P(i) => <>[]Q(i))` fails only if a single trigger state satisfies all the premises and one fair suffix repeatedly falsifies every conclusion. Failures on different behaviors cannot be combined.

Two reduced models agreed with TLC 2.19 in one reference run and two candidate runs each. MCInnerSerial with `Proc = {p1}` and `MaxQLen = 1` reached nine states. TLC warned about constraints. bcastFolklore with `N = 3` and `T = F = 1` reached 3,700. Exploratory runs of the original sizes exceeded 100 seconds. Neither reduction counts toward agreement. SpanTreeRandom still uses stateful random edges inside fairness.

### Run observations

`ToString` uses gotla’s canonical rendering. Composite ordering may differ from TLC. EWD998ChanTrace now reaches unsupported `TLCGet("level")` inside VIEW. SmokeEWD998_SC now reaches `JavaTime` and also requests file writes and Java subprocesses. We did not execute external overrides.

We compared `POSTCONDITION` probes with the alternate 1.8.0 JAR because 1.7.4 rejects the directive. Supported observations include distinct states, breadth-first depth and numeric startup registers. The initial layer counts as one. Early stops leave the postcondition pending. See [supported expressions and limits](../../../docs/development.md#compatibility-limits).

## Performance

The candidate met both [TLA-006 limits](../../../docs/product.md#tla-006-performance) on every agreed safety workload. Private 1 took 1.406 seconds longer than Manyan, within the two-second allowance. Private 2 came closest to the memory limit, with 1.094 MiB to spare. Against master the candidate took 0.5% and 1.6% longer on the two private workloads. The measurements do not establish a general speedup.

[Five rounds](timings.csv) used one worker on an Apple M4 Max with 128 GB running macOS 26.5.1. Builds were master `5001a2f`, gotla `11e582d` and Manyan 0.23.0. The Go builds used Go 1.27.5 with CGO disabled and `-trimpath`. The candidate SHA-256 was `5562e300699b3c0b4653c3dda702ef1d5dbf7c51f13b37fd9874f8a72e457ec2`.

We rotated process order each round, using the [same checks and arguments](../qualification/README.md#performance). Each run had to pass with the expected distinct count. Columns show separate medians for whole-process user plus system CPU, elapsed launch to exit, and peak resident memory. Ratios use Manyan as the denominator.

| Workload | Tool | CPU ms | Elapsed ms | Peak MiB | Elapsed ratio | RSS ratio |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | master | 8.150 | 11.130 | 6.609 | 1.493× | 1.505× |
| EWD840 | gotla | 6.625 | 8.599 | 6.656 | 1.154× | 1.516× |
| EWD840 | Manyan | 5.176 | 7.453 | 4.391 | 1.000× | 1.000× |
| MCPaxosTiny | master | 151.342 | 151.306 | 11.016 | 0.936× | 1.539× |
| MCPaxosTiny | gotla | 148.800 | 149.738 | 10.953 | 0.926× | 1.531× |
| MCPaxosTiny | Manyan | 159.255 | 161.649 | 7.156 | 1.000× | 1.000× |
| Private 1 | master | 9,473.438 | 9,480.799 | 14.109 | 1.168× | 2.257× |
| Private 1 | gotla | 9,516.928 | 9,523.853 | 14.078 | 1.173× | 2.252× |
| Private 1 | Manyan | 8,095.087 | 8,118.330 | 6.250 | 1.000× | 1.000× |
| Private 2 | master | 5,323.235 | 5,328.442 | 14.312 | 1.074× | 2.337× |
| Private 2 | gotla | 5,398.304 | 5,411.939 | 14.219 | 1.091× | 2.321× |
| Private 2 | Manyan | 4,950.354 | 4,959.800 | 6.125 | 1.000× | 1.000× |

EWD840 is sensitive to launch overhead. With [20 additional rounds](short-runs.csv), the elapsed medians across all 25 rounds were 6.487 ms for master, 6.603 ms for the candidate and 5.776 ms for Manyan. The five-round comparison above retains the original samples.

## Large state spaces

One diagnostic trial per build and configuration used one worker, `GOMEMLIMIT=512MiB` and `--max-states 250000`. All 14 processes exited 2 at the state limit with checks pending. Values show master → candidate. These trials measure partial searches and cannot establish verdicts or statistically reliable speedups.

| Configuration | CPU seconds | Elapsed seconds | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| SpanTreeTest5Nodes | 1.283 → 1.270 | 1.521 → 1.239 | 155.56 → 158.58 |
| MCbtree | 3.490 → 3.429 | 3.633 → 3.429 | 43.55 → 44.27 |
| TLCSailfish2 | 18.536 → 18.117 | 18.558 → 18.092 | 141.70 → 136.27 |
| EWD998 | 2.463 → 2.422 | 2.438 → 2.394 | 143.52 → 143.25 |
| EWD998Small | 2.126 → 2.068 | 2.170 → 2.069 | 27.91 → 28.23 |
| EWD998Chan | 16.818 → 16.310 | 16.880 → 16.268 | 216.16 → 210.34 |
| EWD998PCal | 5.212 → 5.103 | 5.218 → 5.105 | 25.53 → 25.14 |

At a one-million-state cap an earlier build still stopped on TLCSailfish2, EWD998, EWD998Small and EWD998Chan. EWD998Chan reached 835 MiB peak RSS. Go’s memory setting is a soft target. In an eight-second allocation profile, `temporal.Graph.Record` accounted for about 86% of cumulative allocated bytes on EWD998Chan. The next experiment should measure bytes per recorded transition and test a more compact edge representation against the existing fair-loop and trace tests.

On MCInnerSerial and TLCSailfish2, set evaluation including powersets accounted for about 99% and 62% of cumulative allocations by size. We now generate subsets in canonical order and reuse temporary storage for rejected subsets in pure filters. In exploratory MCInnerSerial runs capped at 1,000 states, peak RSS fell from 348 to 43 MiB. Both processes exceeded 100 seconds and other work overlapped. This gives a reason to keep investigating the predicate evaluation cost. It does not establish completion or a speedup.

Across three 250 ms runs of the evaluator benchmarks, median `BenchmarkPath` was 7,338 ns/op (208 B/op, 26 allocations) and `BenchmarkCardinalityGraph` was 8,457 ns/op (196 B/op, two allocations).

```sh
go test ./internal/eval -run '^Test(Path|OrderedPowerset|CardinalityGraph)$' \
  -bench 'Benchmark(Path|CardinalityGraph)$' -benchmem -benchtime=250ms -count=3
```
