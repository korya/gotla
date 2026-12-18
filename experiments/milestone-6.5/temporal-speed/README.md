# Why temporal checks take longer than Manyan

See the [combined implementation results](combined.md) and the [initial choice measurements](choices.md) for the changes that followed this investigation.

On these two models, gotla spends most of its time evaluating TLA+ expressions. Once the graph has its labels, checking it for fair cycles takes under 5 ms. Keep the [compact graph](../temporal-memory/README.md) and work on repeated evaluation first.

We tested two ideas in disposable Go build overlays. **Both depend on facts identified by hand in these particular models.** The results estimate the opportunity for an optimizer. The shipping checker is unchanged.

## Full checks

Five fresh processes per cell, one worker, identical checks within each model. These are medians from the separate `repeat` series in [trials.csv](trials.csv). All runs passed exhaustively with 26,731 distinct states on YoYoAllGraphs and 7,150 on EWD998Chan with two nodes.

| Model | Build | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| YoYoAllGraphs | gotla `1272546` | 991.340 | 998.411 | 19.016 |
| | Reuse facts about `Next` | 683.420 | 685.969 | 18.672 |
| | Manyan 0.23.0 | 632.095 | 639.193 | 35.969 |
| EWD998Chan, N=2 | gotla `1272546` | 676.531 | 681.553 | 11.031 |
| | Reuse choices and projections | 249.504 | 251.320 | 11.375 |
| | Manyan 0.23.0 | 260.346 | 265.525 | 8.453 |

Elapsed time fell 31.3% and 63.1% respectively. The probes finished within 8% of Manyan in both directions. The small lead on EWD998Chan needs confirmation in a general implementation. These are additional compatibility models outside the four [TLA-006 release workloads](../../../docs/product.md#tla-006-performance).

## Where the time goes

First remove checks from scratch configurations, keeping `SPECIFICATION`, constraints and deadlock settings intact. Every variant reached the same distinct count. Values below are whole-process CPU medians in ms from `controls`.

| Configured checks | YoYo gotla | YoYo Manyan | EWD gotla | EWD Manyan |
| --- | ---: | ---: | ---: | ---: |
| Neither invariants nor properties | 279.1 | 134.4 | 45.4 | 25.6 |
| Invariants only | 667.2 | 369.0 | 70.6 | 36.7 |
| Properties only | 586.2 | 381.7 | 644.6 | 244.6 |
| Both | 985.9 | 632.1 | 680.2 | 258.5 |

On YoYo, 84% of the CPU gap remains without the temporal property. Generation and ordinary invariants already cost more in gotla. On EWD, removing the property eliminates 92% of the gap. That property includes an action refinement check during exploration as well as fairness after exploration.

Next we timed individual operations in a separate build. These are median elapsed ms from [phases.csv](phases.csv). Some rows cover nested work. The last two rows separate labeling from the remaining completion work, including the cycle search.

| gotla operation | YoYo | EWD, N=2 |
| --- | ---: | ---: |
| Initial and successor generation plus traversal overhead | 282.8 | 26.2 |
| Constraint checks | — | 16.5 |
| State interning and duplicate detection | 21.1 | 8.4 |
| State checks | 370.6 | 27.3 |
| Action property on every generated transition | — | 251.6 |
| Graph recording | 1.6 | 1.3 |
| Labeling states and transitions | 333.9 | 351.3 |
| Remaining completion work | 4.6 | 1.9 |

Go CPU profiles over eight searches per model showed expression evaluation on the hot paths, including quantified predicates on YoYo and nested function lookups on EWD. Neither passing run constructs a counterexample. These profiles say little about the cost of a long failing trace.

## EWD998Chan and repeated refinement expressions

[EWD998Chan](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/ewd998/EWD998Chan.tla#L164-L190) describes messages in inboxes. Its property checks a simpler specification that sees a token and pending message counts. Getting the token requires finding its node, then its index in that node's inbox. Both searches use `CHOOSE`.

```text
40,154 generated transitions → check the abstract action       251.6 ms
37,084 admitted transitions  → test abstract fair occurrence   296.1 ms
                              ↳ both read token and inbox data
```

The checker must test actions even for transitions to known states and those outside the state constraint. The two checks ask different questions but can reuse pure subexpressions. Counting actual evaluations in separate builds showed the following.

| Expression | gotla | Manyan source build | Combined Go probe |
| --- | ---: | ---: | ---: |
| Find token node, line 165 | 2,201,643 | 1,366,266 | 147,390 |
| Find token index, line 168 | 570,898 | 344,372 | 146,034 |
| `SelectSeq` in the pending projection, line 185 | 363,391 | 291,720 | 119,821 |

We measured [Manyan's bounded choice loop](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L9741-L9765) and its [sequence filter](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L10524-L10536). Manyan also executed 40,154 action-property checks. Its interpreter [can reuse bindings when state reads permit](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L8481-L8510). The counters establish fewer expression evaluations. They do not isolate how much each Manyan mechanism contributes.

| Experiment | Series | Median elapsed ms |
| --- | --- | ---: |
| Baseline | objects | 670.4 |
| Cache functions containing a pure `SelectSeq` | objects | 654.9 |
| Extend the bounded object cache to eligible `CHOOSE` sites | objects | 415.2 |
| Both | objects | 403.8 |
| Choice cache with zero treated as a valid result | zero | 358.0 |
| Also cache functions containing `SelectSeq` | zero | 341.9 |
| Share choices within a transition, including zero | zero | 278.3 |
| Shared choices and cached functions | zero | 254.7 |

The existing [object cache](../../../internal/eval/objects.go) uses a zero result to indicate an empty slot. That works for its original composite results. When extending it to scalars, node zero becomes a valid hit. The probe used a nonzero site to identify occupied object entries and separate validity bits for the local choices.

The local probe recognized these two pure choices by source location and their sole input, `inbox`. It reset four scalar slots on each `Pair` call, separating the two choices and the before and after states. A diagnostic run recomputed all 2,407,981 local hits and found no differences. Source location alone cannot establish equivalent expressions across module instances. The `pair` and `variants` series also tried sharing stable object entries across sites and handling post-state evaluation separately. Neither extra change materially helped.

On the original N=3 input, a 50,000-state cap reduced the experiment to exploration. Three-run medians changed from 2,332 to 1,148 ms elapsed, 2,320 to 1,146 ms CPU and 14.59 to 15.13 MiB peak RSS. Both reported exit 2 with `TypeOK` and `EWD998Spec` pending. Manyan has no equivalent cap. This measures neither completed liveness nor a full N=3 verdict.

## YoYoAllGraphs and fairness on the entire next step

[YoYoAllGraphs](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/YoYo/YoYoAllGraphs.tla#L197-L201) uses `WF_vars(Next)`. Every concrete changing edge generated by `Next` already witnesses both its occurrence on that edge and its enabledness at the source. In [graph labeling](../../../internal/temporal/graph.go), gotla normally reinterprets the action for each question.

| Fact | Original calls | Elapsed ms inside evaluator | Calls avoided in probe |
| --- | ---: | ---: | ---: |
| Did this action occur? | 47,807 | 215.5 | 47,807 |
| Was a changing step enabled? | 26,731 | 100.7 | 26,730 |

The probe recognized the compiled action by hand. It marked distinct concrete successors as occurrences. Where the first explicit edge changed state, it also marked the action enabled. It retained ordinary enabledness evaluation elsewhere. A second run checked every inferred fact against the evaluator. All agreed.

In the `facts` series, elapsed time went from 1,002.9 ms to 775.9 ms with occurrence reuse alone, 900.0 ms with enabledness reuse alone, and 694.0 ms together. This offsets much of the overall gap even though most of that gap persists on safety checks alone. `NeighborInv` took 204.9 ms and `FinishIffTerminated` took 112.8 ms. The latter independently tests `ENABLED Next` during exploration.

[Manyan caches atom truth values](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L21070-L21140) and tests for stuttering before evaluating an angle action. We counted 74,537 step and 54,190 state evaluations in `holds_in` on YoYo. Its [labeling loop](https://github.com/soasme/manyan/blob/3521239fd0fb0b89bc285f2338fc7c86b9c8bd70/manyan.c#L22906-L22920) includes stutters. These counters have different meanings from gotla's callbacks. The Go shortcut comes from this model's fairness formula. We found no evidence that Manyan uses that shortcut or prunes reachable states here.

## What to build

1. **Start with bounded choice reuse.** Extend [dependency analysis](../../../internal/optimize/dependencies.go) to recognize pure choices, including bound variables. Use explicit occupancy, full tagged keys and a bounded per-worker cache. Share results within one transition only when the compiler proves equivalent bindings and state dependencies. Keep temporary values within their lifetime. Test zero, missing witnesses, changed inboxes, priming, distinct instances, effects and cache eviction.
2. **Recognize full-step fairness separately.** Require proof of the same action, a full state subscript and concrete transitions. Fall back for projections, symmetry, restricted actions, effects and ambiguous cases. An admitted changing edge proves enabledness. Absence of such an edge cannot prove disabledness because constraints can hide successors. Preserve stutters and the ordinary fallback for every uncertain case.
3. Rerun the compatibility and release suites before accepting either change. For safety-only YoYo speed, profile generation and `NeighborInv` next.

The scratch probes deliberately rely on these specific models. No compiler rule or shipping optimization was added.

## Checks and measurement details

- All full Go runs matched baseline JSON byte for byte. In separate YoYo copies, changing `Liveness` to `<>FALSE` and dropping `WF_vars(Next)` both produced the original exit 1 and identical liveness traces. Dropping concrete `WF_vars(System)` on EWD produced the same liveness violation. Restricting the abstract `[Next]_vars` to `[System]_vars` produced the same action violation. These controls target [TLA-011](../../../docs/product.md#tla-011-state-and-action-violations), [TLA-013](../../../docs/product.md#tla-013-progress-under-fairness-assumptions) and [TLA-015](../../../docs/product.md#tla-015-liveness-traces). Trace equality checks for regressions. It does not independently replay the trace.
- Uncached tests passed for `internal/eval`, `internal/optimize`, `internal/temporal` and `cmd/gotla` under the general choice, zero and sequence dependency overlay. The model-specific probes were exercised separately.
- Apple M4 Max, macOS 26.5.1, Go 1.27.5, `CGO_ENABLED=0`, `GOMEMLIMIT=512MiB`. The baseline was built from `1272546b3974e8a3ef29ab82a592201440ff12d4` with `-trimpath -buildvcs=true`. Timed Manyan runs used the pinned 0.23.0 macOS arm64 executable with SHA-256 `b1baebd1a32e9fc489ee3c41263dae5eba22938afe012cdcee82eda4e735ffde`.
- Follow the [public staging procedure](../reference-gaps/summary.md#reproduction-details) at Examples `e49bb98b42b19f73a9b9f449e6b6563a44156406`. Use the matching configuration in each directory. Only change `N = 3` to `N = 2` in the smaller EWD copy. For controls, remove the `PROPERTIES` block for `safety`, the invariant block for `temporal` or both for `bare`. Run from each staged directory with `model` set to `YoYoAllGraphs` or `EWD998Chan`.

```sh
"$gotla" check "$model.tla" --config "$model.cfg" --workers 1 --json
"$manyan" -workers 1 -config "$model.cfg" "$model"
```

- Run serially and rotate build order each round. Record monotonic elapsed time around process launch and exit, user plus system CPU and macOS peak RSS from `wait4`. Keep startup outliers. Each series has its own baselines. The repeat used previously launched binaries. Trials report ms and MiB rounded to three decimals.
- Instrumentation was separate from timed binaries. Go timers wrapped search callbacks, graph labeling and its evaluator calls, then completion. Generation subtracts `visit` and `Lookup` from exploration. Remaining completion subtracts labeling from the completion callback per run. Manyan probes used a local `clang -O2 -std=c11 manyan.c manyan-std.c -lm` build at `3521239f`. Counts came from `check_actions`, `check_list`, `holds_in`, `ev_choose` and `n_selectseq`. The local C build has different optimization and timer overhead. Use only the distributed binary for performance comparisons.
