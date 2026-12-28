# Reuse constant operator results across states

Extend gotla’s existing cache to cover fixed function lookups and nested operator calls.
A worker can skip work only when the same arguments guarantee the same observable result.

## Approach summary

The optimizer already checks constant operators for loops and rejects every indexed function call.
Allow a lookup when the enclosing proof covers its key, domain and body.
The evaluator can then find a cached argument inside another call, such as `Top(BoxOf(n))`.
It can inspect an existing result without evaluating the argument.

A miss leaves the original lazy evaluation in charge.
This trades extra checks during planning and lookup for fewer repeated computations.
The compiler, parser, search, formatter and CLI keep their existing interfaces.

## Out of scope

- Caching operators that depend on mutable state, tracking changes across states or caching failures.
- Eager argument evaluation, larger caches, new storage policies, native code generation or model-specific rules.
- Changing language support, output, flags, release limits or the ordering of checks.

## Plan

1. **Establish the control.** Extend `internal/optimize/plan_test.go` and `internal/eval/plan_test.go`.
   Follow the integration pattern in `cmd/gotla/temporal_test.go:746`.
   Use the same compiled program for `eval.New` and `eval.NewPlanned` in integration tests.
   Record the expected verdict independently. Check the plan and actual cache use separately.
   Start with failing eligibility and reuse tests. Keep negative examples passing throughout.

2. **Prove indexed lookups safe.** Extend `closedLoop` in `internal/optimize/plan.go:200` with a private helper.
   Inspect the original instructions before specialization. Keep the existing loop requirement and argument checks.
   A lookup alone does not justify caching.

   | Obligation | Evidence required before admitting an `IndexCall` |
   | --- | --- |
   | Operator | Keep the compiler’s constant classification, one to four arguments and existing identity rules in `internal/compile/bindings.go:398`. |
   | Function | Reject recursive functions, local function slots and prepared tables. Reject frames that begin before the enclosing scope. |
   | Closure | The call’s contiguous instruction range must cover the function body and key. Allow an external operand only for a proven pure fixed constant. |
   | Domain | Check every group, including tuple binders. Accept `DomainInt`, `DomainNat`, `DomainString`, covered expressions or pure fixed constants. Reject unknown cases. |
   | Dependencies | Preserve the scan for effects, outer slots, post-state saves, state reads, escaping recursion and unknown instructions. Check indirect references against compiler guarantees. |
   | Cost | Charge group inspection to the existing analysis budget. On exhaustion keep the original scope. Never expand a function or enumerate its domain during analysis. |

   Check these guarantees against `internal/compile/indexed.go:54` and `internal/compile/expr.go:194`.

   Follow `internal/resolve/project.go:581`. Every function domain resolves in the outer scope.
   Check the key and all domains before adding any function binders. Only the body sees those binders.
   Follow the ordering in `internal/optimize/dependencies.go:145`. Test rejection of shadowing and references to sibling binders.

   The compiler emits each ordinary indexed frame within its use. Recursive references can target an earlier frame.
   Keep rejecting any reference whose ownership the optimizer cannot establish.
   Audit `internal/optimize/dependencies.go:107` because other optimizations trust a cached call’s arguments as its complete inputs.

3. **Reuse a warm argument.** In `internal/eval/calls.go:72`, share the unary slot calculation and exact comparison between ordinary calls and nested probes.
   Keep the existing definition identity and full tagged scalar key. Never identify a value by its hash alone.
   Limit the new behavior to argument inspection. Keep the relation filter at `internal/eval/quantifiers.go:62` on its original lookup rules.

   | During inspection | Worker behavior |
   | --- | --- |
   | Known unary site with a shared definition | Inspect its argument within the existing depth limit. Decrease the remaining depth on each descent. |
   | Exact hit in the worker’s direct table | Return the retained result to the probe. Only a scalar can become a call key. |
   | Missing entry, collision, unknown argument, effect or exhausted depth | Return unavailable. Let the ordinary path decide whether to demand the argument. |
   | Post-state or recursive evaluation | Skip nested probes. The [recursive helper cache](recursive-constant-calls.md) handles eligible unary calls separately. |

   Never populate a cache during inspection. Preserve cancellation polling and record every required state read through `internal/eval/labels.go:25`.
   Probes may record extra reads when an operator ignores its argument. Allow a conservative miss.
   Change each required input after a hit and check the new label against ordinary evaluation. Never require identical read masks.

   Keep the ordinary overflow map, site-specific keys, entry limits and promotion through `Pool.Keep`.
   Store only successful results. Verify that retained results precede the store rollback mark in `internal/store/composite.go:17`.
   Keep worker ownership in `internal/eval/plan.go:35`.

4. **Check the composed behavior.** Add CLI scenarios under `cmd/gotla/` and public fixtures under `testdata/models/`.
   Exercise expression, predicate, membership and filter paths in `internal/eval/{expression,dispatch,filter}.go`.
   Confirm that specialization in `internal/optimize/paths.go:62` preserves errors and events.
   Run the test matrix below after each change and with both together.

5. **Measure and document.** Follow the rotation in `experiments/milestone-6.5/string-sequences/measure.go:67` with a driver for these fixtures.
   Register independent tests and separate planning and execution benchmarks in `internal/testcheck/workloads.json:165`.
   Compare master, each change alone and both together. Keep only changes with reproducible benefits and no confirmed regression.
   Publish public results under `experiments/` and describe the optimization in `CHANGELOG.md` under Unreleased.
   Document the proof boundary in `docs/architecture.md`. Drop either change independently if it fails its checks.

## Assumptions validated

**The two changes help different workloads.** A public graph model exercises indexed lookup. A separate workload exercises nested reuse.
The experiment used the same source tree as master at `aa9e3e3`. The table shows exploratory whole-process CPU medians in milliseconds.

| Echo nodes | States | Runs per tool | Master | Both changes | Manyan 0.23.0 |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 3 | 75 | 15 | 4.040 | 3.893 | 4.497 |
| 4 | 3,415 | 15 | 27.790 | 16.468 | 376.480 |
| 5 | 1,080,435 | 3 | 11,856.049 | 6,122.825 | 4,982.730 |

Use Examples revision `e49bb98`, directory `specifications/echo`. Extend only `N1` in `MCEcho.tla` with consecutive letters.
Keep `MCEcho.cfg` and the complete graph relation unchanged. The checkers agreed on state counts.

The [gotla samples](../../experiments/milestone-6.5/constant-calls/prototype.csv) record CPU, elapsed time and peak RSS on an Apple M4 Max with Go 1.27.5.
Only summaries remain for the original Manyan runs. The CSV includes separate five-run repeats under `manyan-repeat`.
The four-node repeat took 372.425 ms of median CPU.
Some timing runs overlapped. Treat small differences as inconclusive.

- **Confirmed from code.** The compiler records constant calls and restricts shared definition IDs. The evaluator already retains small successful values in bounded worker caches.
- **Risky, confirmed on probes.** Master and the prototype agreed on six cases covering pure, stateful, printing, lazy, failing and nested calls.
  The unused invalid lookup passed. The demanded lookup exited with status 3. The printing case preserved both events.
- **Plausible, confirmed experimentally.** On four nodes, indexed lookup alone took 16.367 ms and nested reuse alone took 27.874 ms over eleven runs each.
  The two changes need separate benchmarks. A scan of 188 configurations found new hits only in Echo.
  Each run allowed 1,000 states and two seconds. Incomplete runs cannot rule out other beneficiaries.
- **Falsifier.** Reject this design if it requires forcing an argument, loses observable behavior or shows no benefit after each change runs alone.
  The probes and separate measurements support proceeding. The production guards still need the tests below.

The exploratory overlays used the same master tree. The indexed variant rejected recursive frames, local slots, prepared tables and external bodies.
It checked domain ownership and allowed pure fixed references. The nested variant extended the shared probe to read existing direct unary entries.
The combined build included both changes. The production design narrows the probe to call arguments and charges for domain checks.

**The stricter key check retained the benefit.** Five four-node runs reduced median CPU from 26.635 to 15.750 ms.
The comparison also checked complete JSON and exit status. This follow-up also rejected external keys unless they were pure fixed constants.
The CSV labels the paired runs `key-check-base` and `key-check-strict`.

**Reproduce the six probes** with Naturals, TLC and FiniteSets. Start `x` at zero and use `x' = 1-x`.
Define `T == [i \in 0..1 |-> body]`, `F(k) == {j \in 0..1 : T[k]=j}`, `G(k) == Cardinality(F(k))` and `Skip(a) == TRUE`.

| Body | Invariant | Expected observation |
| --- | --- | --- |
| `i` | `F(1) = {1}` | Pass |
| `(i+x)%2` | `F(1) = {1-x}` | Pass with changing results |
| `IF PrintT(i) THEN i ELSE i` | `F(1) = {1}` | Output 0 then 1 |
| `i` | `IF x=0 THEN F(1)={1} ELSE F(3)={}` | Invalid key on the second state |
| `i` | `Skip(F(3))` | Pass without demanding the key |
| `i` | `G(1)=1 /\ F(G(1))={1}` | Pass |

**A synthetic model isolates nested reuse.** Use Naturals with one variable, initialize `x` to zero and set `x' = (x+1) % 5000`.
Check the following invariant over all 5,000 states.
Each first demand of `Sum(Id(i))` computes the scalar identity and sum. Later states reuse both unary entries for the same integer.
The dependency on `x` keeps the invariant active across transitions.

```tla
RECURSIVE Id(_), Sum(_)
Id(k) == IF k = 0 THEN 0 ELSE 1 + Id(k-1)
Sum(k) == IF k = 0 THEN 0 ELSE k + Sum(k-1)
Check == \A i \in 1..12 : Sum(Id(i)) + x = (i*(i+1)) \div 2 + x
```

| Five-run CPU medians in ms | Master | Indexed only | Nested only | Both | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| Nested sum | 39.059 | 39.161 | 8.148 | 7.862 | 8.507 |

## Project conventions to follow

- **`AGENTS.md:37` and `docs/architecture.md:153`.** Steps 1–3 keep plans immutable and caches local. The engines share only program data.
- **`AGENTS.md:55` and `internal/optimize/plan_test.go:102`.** Steps 1–4 use Go tests and real models. No mock framework or dependency changes.
- **`AGENTS.md:60` and `go.mod:3`.** Step 5 uses the repository Go version, release checks, formatting, vet, package checks, build and local acceptance.
- **`AGENTS.md:75` and `AGENTS.md:120`.** Step 5 keeps private evidence outside the checkout and records the user-visible speedup.
- **`docs/architecture.md:72`.** This synchronous engine change needs no ports, URLs, background jobs or migrations.

## Test plan

| Layer | Scenarios and required observations |
| --- | --- |
| Optimizer | Accept pure graph filters, fixed tables expressed as ordinary functions and recursive operators with closed lookups. Reject hidden state in keys, bodies and domains, effects, captures, primed saves and unsupported frames. Test budget exhaustion and cancellation. |
| Evaluator | Test cold and warm calls, equal hashes with different keys or definitions, full tables, retained sets after scratch reset, large results, non-scalar arguments and exhausted probe depth. Check two workers sharing a plan. |
| Integration | Compare both evaluators on nested calls, repeated keys, changing scalar arguments, LET, INSTANCE substitutions, higher-order callbacks, ENABLED, priming and recursion limits. Assert computed values, required dependencies, errors and ordered output. |
| CLI | Check a pass, deliberate violation with trace, deadlock, fair loop, repeated edges, state limit, unused and demanded invalid keys, duplicate PrintT events and output limits. Compare JSON, text, exit status, location, counts and event order. |
| Authoring | Validate and format representative fixtures. Reparse and check formatted copies. Confirm unchanged verdicts and preserve original files. |
| Performance | Benchmark eligible and rejected plans, hits, misses, collisions and nested calls. Measure allocations and compare the public graph, ordinary checks, private generators and all four release controls. |

Use the checks in `AGENTS.md:60–68`, the race test pattern in `docs/development.md:22` for `./internal/eval` and `./internal/optimize` and repeated benchmarks in `docs/development.md:103`.
Repeat the public compatibility survey from `docs/development.md:448` on a clean candidate. Report inconclusive references separately.
For each generator compare the complete event multiset against independent expectations. Compare ordered output separately against the baseline.

Use five launches per configuration on the same Mac with one worker. Rotate tool order and pin versions and inputs.
Record CPU, elapsed time and peak RSS for master, candidate and Manyan. Include TLC and everystate for release qualification.

Apply both limits in `docs/product.md:74` separately to each release control. Repeat noisy regressions in isolation before deciding.
Require repeatable CPU savings on scaled Echo and a nested workload. Never trade a changed result for speed.

## Risks and mitigations

- A hidden dependency can turn a violation into a pass. Keep the original scope whenever a proof fails.
- A nested probe can accidentally demand unused work. Permit only inspection of materialized values and exact cache entries.
- Reusing scratch handles can corrupt later calls. Exercise resets, collisions and worker isolation under the race detector.
- Extra probes can slow models with few hits. Bound the work and benchmark misses independently.

## Counterfactual

**Confirmed for planning.** Each criterion has a verification step. The implementation results appear below.

| Steps | Criteria in `docs/product.md` |
| --- | --- |
| 1–4 | TLA-001 through TLA-003 and TLA-008 preserve inputs, verdicts, diagnostics and incomplete runs. |
| 2–4 | TLA-010 through TLA-016 preserve events, safety, deadlocks, fairness, traces and CI outcomes. |
| 4 | TLA-005 and TLA-020 preserve authoring behavior. |
| 5 | TLA-006 governs release performance. Independent benchmarks establish whether each change earns its cost. |

## Implementation status

Both stages are implemented. See the [measurements and verification](../../experiments/milestone-6.5/constant-calls/README.md) for results.
