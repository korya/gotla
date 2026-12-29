# Reuse pure operator results across recursion depths

A recursive walk can ask the same helper the same question hundreds of times. Give each worker a separate table for those answers so recursive calls cannot crowd out ordinary calls. The approved change narrows the recursive bypass in [the cache rules](../architecture.md).

The [overflow cache](recursive-overflow.md) supersedes the original collision rule in step 4. The measurements below describe the original implementation.

## Approach summary

The optimizer identifies constant calls whose bodies depend only on arguments and fixed inputs. The baseline evaluator bypassed those plans inside recursion. Allow one exception when a planned unary call can supply its scalar argument without evaluating anything. Match the exact instruction and tagged argument across positive depths within one worker. The instruction fixes the body and bindings, and the argument supplies the only varying input.

Depth limits actual recursive work. A warm lookup can therefore finish a check that previously hit the limit, while a cold call still faces every guard. Never reuse a partial result or infer a verdict from an incomplete search. A separate 512-slot table sacrifices hits on collisions to bound storage and protect ordinary calls.

## Out of scope

Leave recursive self-call instructions, indexed recursive functions, ordinary definition sharing, post-state interpretation and the depth limit unchanged. Exclude cross-site reuse, composite keys, extra arities, new purity rules and eager argument evaluation. Keep syntax, CLI options, formatting, translation and model files unchanged.

## Plan

1. Pin behavior before changing dispatch. Add public models under `testdata/models/` and cases in `cmd/gotla/finite_test.go`. Record independent answers for the boundary examples below. Add crowding and positive-depth collision benchmarks in `internal/eval/constant_calls_test.go` and register both in `internal/testcheck/workloads.json`.
2. Factor the current hash and full comparison into `(*memoTable).slot` in `internal/eval/calls.go`. Define `memoTable` as `[512]memoEntry`. Keep `unarySlot` as the ordinary wrapper. In `internal/eval/plan.go`, give `execution` separate `fast` and `recursive` pointers to that type. Preserve ordinary allocation timing. Allocate the recursive table only on the first eligible probe.
3. In `Worker.call`, bypass post-state calls first. Leave depth zero on its existing path. At positive depth require exactly one argument in `w.exec.plan.Calls[id]`. Use `w.peek(args[0], from, 16, false)` to forbid following even warm nested calls. Fall back to `w.scope` on missing metadata, unavailable arguments or kinds at least `value.Set`.
4. Probe only the recursive table with `id+1` and the complete tagged word. Reserve zero for empty slots. Poll cancellation with `w.poll()` on hits. On collision evaluate normally without replacement or fallback map insertion. On vacancy evaluate with `w.scope`, then check vacancy again because inner calls can fill that slot. Publish only successful results passing `w.cacheable`. Use `w.Pool.Keep` for flat collections before publication. Never store a pending evaluation.
5. Extend `TestCacheBypass` in `internal/eval/plan_test.go` and the evaluator tests from step 1. Exercise the optimizer exclusions in `internal/optimize`. Run the test matrix below against the final binary. Stop on unexplained semantic differences or repeatable performance regressions.
6. Update the constant operator row in `docs/architecture.md` and link the exception from [the original design](constant-calls.md). Explain possible completion near the depth limit in `docs/development.md`. Add an Unreleased entry in `CHANGELOG.md`. Keep the current bypass if qualification fails.

## Assumptions validated

**Verified for the existing eligibility rules.** A hidden read from an enclosing frame or an observable effect would invalidate the key. The compiler records candidates in `internal/compile/bindings.go:398`. The optimizer checks effects and closure in `internal/optimize/plan.go:173` and `:237`. Only its accepted sites qualify.

A state variable may supply the argument because the key includes its current value. A body reading that variable independently cannot qualify.

**Verified on boundary probes.** A changed completed answer or a missing effect would refute reuse. The guard in `internal/eval/frame.go:133` checks actual recursion at 256 frames.

The fixed table matched the same-site prototype on all 154 generated cases. The prototype preserved 113 previously resolved cases and resolved 36 more. TLC independently confirmed those 36 outcomes, including 16 passes, 11 violations and nine input errors. Five cases remained incomplete. These experiments support the argument within the tested cases.

**Refuted for shared storage.** The ordinary map stops admitting new keys at 2,048 entries in `internal/eval/calls.go:118`. A 2,600-state cycle exposed the cost.

For the first 2,100 states, call a set helper with a distinct integer three times inside recursion. For the final 500 states, call one two-argument predicate ten times per state. Each uncached evaluation checks 400 integers. Sharing the map denied all 5,000 later calls a resident entry.

Use this probe with `INIT Init`, `NEXT Next` and `INVARIANT Check`. The literal pair in `Slow(3,1)` ensures ordinary map eligibility.

```tla
---- MODULE Probe ----
EXTENDS Integers
VARIABLE x
Init == x=0
Next == x'=(x+1)%2600
F(v)=={i \in v..(v+1): TRUE}
RECURSIVE Walk(_)
Walk(k) == IF k=0 THEN TRUE ELSE (F(x)={x,x+1}) /\ Walk(k-1)
Slow(a,b) == \A i \in 1..400 : i+a>b
Check == IF x<2100 THEN Walk(3) ELSE \A j \in 1..10 : Slow(3,1)
====
```

Run `check Probe.tla --config Probe.cfg --json` once per variant per round. Start with master, shared map, direct table and isolated map. Rotate the first variant each round. Measure child user plus system CPU, monotonic elapsed time and peak resident bytes divided by 1,048,576.

Eight rotating trials on revision `f6517b1` and experimental overlays gave these whole-process medians. All four variants agreed on JSON and exit status.

| Storage inside recursion | CPU ms | Wall ms | Peak RSS MiB |
| --- | ---: | ---: | ---: |
| Bypass on master | 5.857 | 6.773 | 6.922 |
| Shared fallback map | 42.006 | 42.921 | 7.102 |
| Isolated map with 512 entries | 5.890 | 6.873 | 6.984 |
| Isolated direct table with 512 slots | 6.068 | 6.894 | 7.000 |

**Confirmed for planning.** Either isolated design removes the large slowdown. The fixed table can reuse the existing lookup and needs 12,288 bytes of entries on 64-bit targets, excluding retained values. A map handles collisions better but adds separate allocation and growth behavior. The fixed prototype also passed 82 local acceptance trials. Repeat measurements on the final implementation before treating performance as settled.

## Project conventions to follow

- **AGENTS.md:37** Keep mutable data local to one worker and run in steps 2 through 4.
- **AGENTS.md:11,54–68** Use Go 1.27, real evaluator fixtures, registered benchmarks and the package checks in steps 1 and 5.
- **AGENTS.md:71–76** In step 5, compare identical inputs and checks. Keep private models, logs and measurements outside the repository.
- **AGENTS.md:118–121** Document the user-visible performance change in step 6.

This evaluator change introduces no services, ports, migrations, asynchronous jobs or external dependencies.

## Test plan

**Unit.** Force same-slot collisions with different instructions and tagged words. Verify both the computed answer and the surviving entry. Exercise nested publication, worker isolation, scratch reset, scalar and flat results, twelve versus thirteen words, nested collections, errors and cancellation. Confirm no recursive allocation on ordinary calls or ineligible probes. Check that ordinary fallback capacity survives saturation.

**Integration.** Compare plain and optimized evaluation for changing arguments, forwarded locals, current state, priming, membership, predicates and higher-order bindings. Include captures, effects, unused failing arguments, two-argument calls and cold or warm nested arguments. Verify ordered output, including repeated events. Assert that recursive self-calls still enter the guard.

**Temporal dependencies.** Preserve the read mask in `internal/eval/labels.go:21` through `w.current` on a warm recursive hit. Clear the mask before probing and assert the source bit afterward. Change only that source variable and require the predicate and fairness labels to change as the plain evaluator predicts.

**End to end.** Cycle `x` through zero to three from zero. Use this invariant body with `Walk(255)` and declare both recursive operators.

```tla
RECURSIVE Cost(_), Walk(_)
Cost(z) == IF z = 0 THEN 0 ELSE 1 + Cost(z - 1)
Walk(k) == IF k = 0 THEN x < 2 ELSE Cost(4) = 4 /\ Walk(k - 1)
```

Assert two independent misses on the first walk. At `k = 255` the ordinary path computes four. At `k = 254` the recursive table warms separately. Deeper frames can hit that second entry.

Expect a violation at two with trace zero, one, two and exit 1. Replace the base condition with TRUE for a pass and exit 0. Use `1 \div 0 = 1` there to require exit 3 and a positive-divisor diagnostic at the division.

Defer the first helper call until `k = 1` to require incomplete with exit 2. Check for `recursion depth` there and on unbounded self-recursion. Require exit 2 with distinct cancellation and `state-limit` causes on the passing model.

Use separate expectations for the plain evaluator when it exhausts depth. Verify newly completed outcomes against TLC or direct arithmetic. Keep exact plain versus optimized comparisons wherever both finish. Compare the generated probes, public compatibility cases and local acceptance suite again.

**Reproduction.** The original local experiment uses `probes.py` and `probe.log` for 154 cases. The generator varies helper cost over 1, 2, 4, 10 and 30. Set walk length to 257 minus cost plus offsets from minus one through two, skipping lengths above 256. Four endings cover success, violation, division failure and output across 68 cases.

Eight argument forms across seven call shapes add 56 cases. Thirty targeted cases exercise effects, captures, recursion and boundary failures.

The local scripts `tlc.py` and `verify.py` check the newly resolved cases against TLC. The experiment uses `sitecalls.go` for shared storage and `isolation.py` for the fixed and separate overlays. The local `confirm.py` compares outputs and records medians in `confirm.log`. These files live outside the checkout.

Step 1 should preserve the synthetic generator and reproducible public controls under `experiments/` after checking for private paths. Step 5 should retain raw public trials alongside the summaries.

**Performance.** Rotate master, candidate and Manyan on the seven generators and four release workloads. Include the crowding model, a late violation after saturation and a bounded Huang run. Record per-model CPU, wall time and peak RSS over five one-worker trials on the same Mac. Verify equivalent work first and flag unsupported comparisons.

Repeat noisy results and investigate slowdowns on ordinary calls. Apply [TLA-006](../product.md#tla-006-performance) independently per release workload with all four reference-suite tools. Require repeatable generator CPU savings before adoption.

**Manual qualification.** Inspect CLI JSON, trace and event order at the boundary. Run the repository checks from the root.

```sh
python3 scripts/release.py check
gofmt -l .
go vet ./...
go run ./cmd/checkci
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
```

## Risks and mitigations

Depth exhaustion can depend on lookup history. Document that a miss can still stop a check, and preserve every actual resource stop. Never require a warm entry for correctness. Future optimizer extensions could admit hidden dependencies. Require negative tests whenever eligibility expands.

Collision-heavy models can lose speed, so retain the crowding and collision benchmarks. Measure retained pool growth separately from the table size.

## Counterfactual

**Confirmed for planning.** Steps 1 through 5 cover unchanged inputs and verdicts under TLA-001 and TLA-002. Steps 3 through 6 cover incomplete runs, diagnostics, events and CI outcomes under TLA-003, TLA-008, TLA-010 and TLA-016. Steps 1 and 5 check violations, fairness and traces under TLA-011 through TLA-015 via regression and acceptance tests. Steps 1, 2 and 5 measure CPU savings, isolation and TLA-006 limits. No product criterion changes.

## Open questions

None. The approved design isolates recursive results in 512 slots per worker. See the [checks and measurements](../../experiments/milestone-6.5/recursive-constant-calls/README.md).
