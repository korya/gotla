# Milestone 4.5 experiments

The [integrated checker](interpreter-results.md) cut median wall time by 53.5–61.2% compared with the evaluator in [PR #7](https://github.com/korya/gotla/pull/7). It met the timing limit on all three safety workloads. Peak memory still exceeded the limit on each workload.

Start with the [three-build comparison](interpreter-results.md#comparison-with-the-pr-base) for wall time, peak RSS and individual rounds. The [reproduction steps](interpreter-results.md#repeat-the-comparison) run the comparison on the public workload. The two private models require a local manifest.

## Experiment history

Each report identifies its own baseline. Earlier experiments used the timing limit in force when they ran. Use the [current performance criteria](../../docs/product.md#tla-006-performance) for release decisions.

| Question | Evidence |
| --- | --- |
| When can the evaluator safely reuse a result? | [Initial probes](evaluator-probes.md) and [first implementation](evaluator-results.md) |
| How much work do direct quantifier loops save? | [Quantified predicates](quantified-predicates.md) |
| Which workloads benefit from caching, pruning, incremental sets or compression? | [Initial comparison](optimization-experiments.md) and [repeat under lower load](optimization-serial.md) |
| Can operator caches and specialized expressions speed up the interpreter? | [Call reuse and Go profiles](optimization-followup.md) |
| What does native compilation cost? | [Bytecode, generated Go and compact values](execution-experiments.md) |
| Where can the worker avoid temporary values? | [Sets, records and functions](composite-experiments.md) |
| How do faster comparisons and less frequent polling affect cancellation? | [Dispatch and cancellation](dispatch-experiments.md) |
| How does the integrated checker compare with Manyan? | [Integrated build, controls and remaining gaps](interpreter-results.md) |

The [data directory](data/) contains timing samples, diagnostic counters and cancellation measurements. Each report links to its own data. Private inputs, full process captures and executables stay local.

The [milestone plan](../../docs/milestones/milestone-4.5.md) defines the scope. The [architecture](../../docs/architecture.md) explains the execution plan and worker boundaries.
