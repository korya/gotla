# gotla experiments

The [ToString experiments](milestone-6.5/rendering.md) show when equal values change a verdict through their spelling. The [call cache controls](milestone-6.5/rendering-reuse.md) cover fresh sets and ordered iteration.

The [configured predicate experiments](milestone-6.5/configured-predicates.md) distinguish false passes, initial violations and configuration errors.

The [string and tuple experiments](milestone-6.5/tuple-comparisons.md) trace missed violations through set operations and repeated assignments.

The [INSTANCE investigation](milestone-6.5/instance-overrides.md) compares direct and internal calls under scoped configuration overrides.

The [score-v1 comparison](milestone-6.5/compatibility-score.md) shows why checker PRs report newly missed violations alongside the percentage.

The [recursive helper checks](milestone-6.5/recursive-constant-calls/README.md) exercise the recursion limit, repeated calls and cache pressure.

The [constant operator measurements](milestone-6.5/constant-calls/README.md) separate indexed lookups from nested calls on Echo and a recursive sum.

The [string sequence comparison](milestone-6.5/string-sequences/README.md) measures short and long joins, filters, recursive output and tuple controls.

The [recursive operator comparisons](milestone-6.5/recursive-operators/README.md) measure named callbacks, nested captures and multiple operator parameters against TLC and Manyan.

The [PlusCal qualification](milestone-7.3/qualification.md) compares native and Java translations with TLC and gotla. The [baseline](milestone-7.3/README.md) records the formatter fix for legacy markers.

The [formatter qualification](milestone-7.2/results.md) covers source preservation, independent references and component benchmarks.

The [quantified action experiments](milestone-6.5/quantified-actions/README.md) test which bindings affect a successor.

The [fairness prototypes](milestone-6.5/fairness-reuse/README.md) tested hand-selected actions on Elevator and six other models. The [automatic fairness comparison](milestone-6.5/generated-fairness/README.md) measures the implementation on liveness checks and safety controls.

The [interpreter experiments](milestone-6.5/interpreter-reuse/README.md) compare temporal reuse, incremental invariant checks and action dispatch independently and together against master and Manyan. The [integrated comparison](milestone-6.5/interpreter-reuse/integrated.md) repeats the measurements after implementation.

The [TLC survey](milestone-6.5/results.md) covers 188 public configurations. The [latest recheck](milestone-6.5/recheck-33/refresh.md) explains which comparisons remain open and includes CPU time, elapsed time and peak memory for each trial.

The [CPU investigation](milestone-6.5/cpu-gap/README.md) compares gotla and Manyan on bosco, DijkstraMutex and ElevatorLivenessLarge. It tests how much work the checker can save by narrowing subset choices, skipping disabled actions and packing state keys. The [compact state comparison](milestone-6.5/compact-rows/README.md) covers exact one-word keys and fallback to full rows. The [powerset measurements](milestone-6.5/cpu-gap/production.md) cover the implementation in gotla.

The [visited-state index experiments](milestone-6.5/visited-index/README.md) compare hash filters, grouped probing and table growth against exact state IDs. See the [production results](milestone-6.5/visited-index/production.md) for CPU, elapsed time and peak memory.

The [predicate cache comparison](milestone-6.5/deferred-predicate-clearing/production.md) measures the cost of clearing only on first use across five public workloads.

For performance, compare the [v0.4.0 Mac release](milestone-6/results.md#v040) and the [development build after the storage changes](milestone-6.5/retention/compact-tables/production.md#full-reference-comparison) against their respective Manyan baselines. The [Milestone 4.5 comparison](milestone-4.5/interpreter-results.md) documents the earlier interpreter work.

Use the reports below to trace a design decision to the experiments that informed it. Earlier reports retain their original baselines and acceptance limits. The [product requirements](../docs/product.md#tla-006-performance) define the current release criteria.

| Stage | Experiments |
| --- | --- |
| Architecture | [Source fidelity, package boundaries and reference behavior](architecture/probes.md) |
| 1. Reference suite | [Replaying evidence and testing comparison rules](milestone-1/probes.md) |
| 2. Front end | [Loading and resolving project files](milestone-2/probes.md) |
| 3. Safety exploration | [Search and state storage](milestone-3/probes.md) and [Counter results](milestone-3/results.md) |
| 4. Finite models | [Model output and action checks](milestone-4/probes.md) and [safety comparisons](milestone-4/results.md) |
| 4.5. Interpreter | [Optimization studies and measurements](milestone-4.5/README.md) |
| 5. Liveness and fairness | [TLC checks, abstract actions and fair cycles](milestone-5/probes.md) and [implementation results](milestone-5/results.md) |
| 6. macOS release | [Memory by phase, compiler controls and packaging](milestone-6/probes.md) and [v0.1.0 checks](milestone-6/results.md) |
| 6.5. TLC compatibility | [Rechecking 33 configurations](milestone-6.5/recheck-33/refresh.md), [packed representatives](milestone-6.5/symmetry/packed.md), [Symmetric state keys](milestone-6.5/symmetry/renaming.md), [constant sets and process actions](milestone-6.5/execution/README.md), [large filtered sets](milestone-6.5/finite-spaces/results.md), [rechecking 41 open configurations](milestone-6.5/reassessment/README.md), [scratch reuse](milestone-6.5/scratch/README.md), [relation storage and lookups](milestone-6.5/relations/README.md), [composite storage](milestone-6.5/retention/README.md), [powerset filters and set unions](milestone-6.5/powersets/README.md), [temporal execution speed](milestone-6.5/temporal-speed/README.md), [temporal graph memory](milestone-6.5/temporal-memory/README.md), [extended checks](milestone-6.5/extended/README.md), [closeout](milestone-6.5/qualification/README.md), [public model survey and comparison limits](milestone-6.5/results.md) and [symmetry in temporal checks](milestone-6.5/temporal-symmetry/README.md) |

The [implementation plan](../docs/plan.md#milestone-status) links each milestone to its blueprint. The [development guide](../docs/development.md#compare-safety-implementations) explains how to benchmark a working tree.
