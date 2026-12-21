# Recursive higher-order operators

Let a recursive TLA+ definition call an operator parameter and pass it unchanged to itself.
Bind that operator during compilation so the evaluator receives ordinary values.
The approved scope measures the new examples now and defers performance tuning.

## Approach summary

The resolver needs the parameter arities before it visits a recursive body.
The compiler already knows which operator each call supplies and which local bindings it captures.
Compile one body per entry into the recursion and let direct self-calls reuse that body.
A callback can enter the same definition again with its own operator and captured locals.
This duplicates some instructions at compile time but avoids runtime dispatch and a new type of value.
Keep the existing evaluator, optimizer contracts, command interfaces and file formats.

```tla
---- MODULE Fold ----
EXTENDS Naturals
VARIABLE x
RECURSIVE Sum(_, _)
Sum(F(_), n) == IF n = 0 THEN 0 ELSE F(n) + Sum(F, n-1)
Outer(i) == LET Add(j) == i+j+x IN Sum(Add, 2)
Init == x=0
Next == x'=(x+1)%5
Inv == Sum(Outer, 3) = 21+6*x
====
```

```text
Sum(Outer, 3)                  frame A holds n
  Outer(i)                     binds i to the current outer n
    Sum(Add, 2)                frame B holds its own n
      Add(j)                   reads i, j and the current x
      Sum(Add, n-1)            reuse B
  Sum(Outer, n-1)              reuse A after B returns
```

## Out of scope

Defer string operations, new PlusCal syntax, recursive actions and general higher-order level inference.
Exclude changing or permuting operator bindings on a recursive edge and cycles among several higher-order definitions.
Preserve existing support for ordinary recursion and indexed functions.
Keep private models and their measurements outside the repository.

## Plan

1. **Freeze expectations.** Add the example under `testdata/models/` with `INIT Init`, `NEXT Next` and `INVARIANT Inv`.
   Record independent arithmetic expectations and TLC verdicts for the variants below.
   Capture the failing baseline before edits. Use the same committed baseline for existing model comparisons.
2. **Resolve the signature.** In `internal/resolve/project.go`, check the declared arity and expose parameter arities before visiting the definition.
   Preserve the placeholder identity and finish it after visiting the body.
   Check recursive arguments against completed formal constraints in `internal/resolve/operator.go`.
   Test both branch orders, including a restriction discovered after the recursive call.
   Propagate constraints until stable for supported forwarding.
   Collect signatures for declared recursive names before resolving forward calls. Preserve declaration order for unrelated names.
   Test a caller between declaration and definition. Distinguish proven invalid levels (exit 3) from unsupported inference (exit 2).
3. **Identify the recursive edge.** Track the enclosing definition of the call site and the active frame in `internal/compile/bindings.go` and `lower.go`.
   For a direct self-call require each operator argument to reference the corresponding formal with the original binding.
   Follow the lexical frame pattern in `internal/compile/indexed.go:41-65`. Preserve the instance environment and evaluation phase. Reject unsupported changes before expanding another body.
   Reuse `internal/compile/operator.go` for named operators, lambdas, forwarded arguments and captures.
   Entering through a supplied callback starts a fresh specialization. Save and restore the previous active frame for that symbol.
   Distinguish callback entry from arbitrary cycles by tracking expansion through the supplied formal.
   Keep the existing expansion and depth checks even across callback boundaries.
4. **Pass only values.** Keep ordinary calls on the existing path.
   For recursive higher-order calls, bind value formals first in source order, then bind operator formals at compile time.
   Keep any placeholder slots after the values. Emit only the frame index and value expressions in `Recur`.
   Gate eager value passing on demand. Drop provably unused pure or effectful formals after resolving their syntax and names.
   Start with a single changing counter that the guard always reads first.
   Allow unchanged additional values only when already available without forcing lazy expressions.
   Prove demand order across branches before broadening this rule. Otherwise report incomplete at the recursive call.
   Preserve the existing scope, capture restoration and specialization guards against sharing constant results.
   Check the frame consumers in `internal/compile/finite.go`, `internal/optimize/plan.go` and `internal/eval/frame.go`.
   Require the finite filter proof to decline unproven shapes.
5. **Exercise all commands.** Add package tests, CLI scenarios in `cmd/gotla/` and fixtures in `testdata/format/` and `testdata/pluscal/`.
   Use the offline executable tests beside `cmd/gotla/main_test.go:30` for new acceptance scenarios.
   Run the existing reference suite separately. Keep its pinned counts in `cmd/reference/e2e_test.go:133-141`.
   Run the matrix below with unchanged project inputs on disposable copies.
6. **Measure before merging.** Add independent benchmarks and run the comparisons below.
   Record misses for follow-up profiling. Compare against an equivalent ordinary recursive definition with the callback inlined by hand.
   Separate search overhead using the same state cycle with a simple arithmetic invariant.
   Test fixes independently and together. Require fresh full comparisons after each final change.
7. **Document the boundary.** Update `docs/development.md`, `docs/acceptance.md` and the Unreleased section of `CHANGELOG.md` with the implementation.
   Report each unsupported form and publish only reproducible public evidence.

## Assumptions validated

The proposed approach fails if nesting requires runtime operator dispatch or loses the outer capture.
A disposable prototype on `7141333` changed resolution and compilation only.
It handled the example's first-position unary callback. It did not implement the general rejection rules.

| Check | Evidence |
| --- | --- |
| Signature timing | Baseline validation reported `Fold.tla:5:49: F requires 1 arguments`. The body precedes placeholder completion at `internal/resolve/project.go:258`. |
| Formatter independence | Baseline preview succeeded on the same source. The formatting boundary appears in `docs/architecture.md:17`. |
| Nested calls and capture | The prototype, TLC 2.19 and Manyan 0.23.0 passed all five states. Replacing 21 with 20 produced an initial violation at zero in all three. |
| Frame layout | `internal/compile/bindings.go:302` rejects recursive operator arguments. `internal/eval/frame.go:131` copies values into consecutive slots starting at the frame base. |
| Authoring | The prototype checked the formatted cycle with 100001 states. A translated PlusCal assignment using the sum of squares reached 14 in two states before and after formatting. |
| Sharing | `internal/compile/bindings.go:382` already limits sharing across specializations. Retain this protection for nested calls. |

The prototype also exposed a limit of eager evaluation.
In the following variant, TLC skipped the unused expression while the prototype printed 1.
Replacing the callback body with `1 \div 0 = i` made only the prototype fail.

```tla
RECURSIVE R(_,_,_)
R(F(_), n, unused) == IF n = 0 THEN TRUE ELSE R(F, n-1, F(n))
Emit(i) == PrintT(i)
Inv == R(Emit, 1, TRUE)
```

Step 4 must eliminate that unused argument.
Change the base case to read it and require the event or error on demand.
Test a conditional read too. Include a demanded callback in the guard and a short-circuited guard. Report incomplete if demand cannot be established.

The nested sum worked without runtime dispatch.
It left a performance gap. The following medians cover five rotating runs on one Apple Silicon Mac with one worker.
The probe changed the modulus to 100001 and checked all 100001 states.
Timing included the process wrapper, so these figures only guide investigation.

The local directory `~/.local/share/gotla/experiments/recursive-7141333/` holds the prototype script, binaries, driver and main samples.
Use `probe.py` only in a disposable archive of the baseline. The script implements only the diagnostic case.

| Tool | Wall ms | CPU ms | Peak MiB |
| --- | ---: | ---: | ---: |
| Prototype | 107.20 | 105.31 | 10.67 |
| Manyan | 65.62 | 63.24 | 8.02 |
| TLC 2.19 with pinned Temurin 21 | 851.63 | 1091.03 | 640.75 |

The ordinary recursive control shows a similar gap without operator parameters.
It computes the same sum with two explicit definitions, passing the outer index as a value.
The simple control replaces the invariant with `x < 100001`.

| Control | Master wall ms | Prototype wall ms | Manyan wall ms |
| --- | ---: | ---: | ---: |
| Simple cycle | 20.10 | 19.86 | 17.65 |
| Ordinary nested recursion | 106.99 | 106.75 | 53.41 |

Profile ordinary and higher-order recursion together before changing the evaluator.
A separate trial used a four-element stack buffer for recursive arguments.
Median wall time moved from 107.43 to 107.31 ms. Leave that change out.

## Project conventions to follow

- `AGENTS.md:54-68` and `go.mod:3` govern steps 1 through 6. Use Go 1.27, Go tests, gofmt, vet, checkci, release checks and local acceptance.
- `docs/architecture.md:41` governs steps 2 through 5. Keep the engines independent. Use real compiled programs for integration and injected operations for CLI failures.
- `AGENTS.md:56` governs step 6. Register independent tests and benchmarks in `internal/testcheck/workloads.json`. Add no dependencies, mocks of language behavior, ports or migrations.
- `AGENTS.md:115-118` governs step 7. Record the user-visible language improvement.

## Test plan

Cover every row with named scenarios. Count distinct behaviors separately from spelling variants.
Aim for at least 50 scenarios and include positive and negative controls for every applicable boundary.

| Layer | Required scenarios and assertions |
| --- | --- |
| Resolver | Module and LET declarations, imports, INSTANCE substitutions, shadowing, wrong declaration count, wrong operator arity, missing names, value in operator position and invalid levels. Assert diagnostic spans. |
| Compiler | First, middle and last operator positions, unary and binary callbacks, two callbacks, named and lambda arguments, wrapper forwarding, distinct captures and repeated nested calls. Inspect frame indices, argument order and bounded code size. |
| Evaluator | Empty, singleton and deep folds, branching recursion, reads after return, state changes, repeated captures and lazy branches. Check exact results and PrintT order. Check cancellation, errors, restoration and the 256-frame boundary. |
| Optimizer | Compare optimized and ordinary evaluation with changing state, shadowed bindings, different instances, effects and nested calls. Keep ordinary recursion, indexed recursion and finite filter controls. |
| Unsupported | Changed, swapped and freshly wrapped recursive arguments, recursive actions, higher-order cycles and expansion exhaustion. Require bounded termination and exit 2 with the cause for valid unsupported models. Use exit 3 for invalid input. Never issue a pass for an unsupported obligation. |
| validate | Run valid and invalid modules before and after formatting. Check text, JSON, source locations and exit status. Include a valid module with unsupported execution. |
| check | Cover ASSUME, Init, Next, invariant, action property on a known target, deadlock policy, temporal state predicates and a fair loop. Check counts, named obligations, traces, model output and exits 0 through 4 where applicable. |
| fmt | Map compact, multiline, commented and irregular variants to reviewed goldens. Cover nested LET, LAMBDA, recursive declarations, CRLF and protected regions. Verify preview, clean and dirty checks, write, byte stability, second pass and invalid syntax refusal. |
| translate | Call a module helper from a PlusCal expression. Check preview, missing, fresh and stale translations, write and replacement protection. Preserve surrounding definitions and configuration. Validate and check the saved translation. |
| Combined | Run format, validate and check on each executable fixture. Compare semantic outcomes and trace values after formatting. Verify locations against each source separately. Check input hashes on all read-only and failed operations. |

For PlusCal, make the saved helper call pass and the regenerated call violate the same invariant.
Assert the saved verdict and mismatch notice in text and JSON.
Check missing translation exit 3 and retained notices on preparation failure.
Verify that validation skips translation inspection.

Use TLC and hand calculations for expected values. Compare failing models as well as passes.
Run the pinned compatibility survey against the same capture and retain every verified result.
Privately validate affected modules and exercise each configuration through the next independent blocker.

### Performance decision

Freeze the example cycle at modulus 100001 with 100001 distinct states for each new performance case.
Keep the same configuration and vary only the definitions and invariant.

| Case | Invariant calculation |
| --- | --- |
| Named | Sum `i+x` for i from 1 through 16. Expect `136+16*x`. |
| Nested | Use the opening example unchanged apart from the modulus. Expect `21+6*x`. |
| Multiple | Forward both callbacks and sum `F(i)+G(i,x)` from 1 through 16. Use `F(i)=i` and `G(i,x)=i+x`. Expect `272+16*x`. |

Add a focused Go driver under `experiments/milestone-6.5/recursive-operators/` using `internal/conformance/runner/run.go`.
Stage identical files separately. Rotate the starting tool each round and check reviewed expectations before accepting samples.
Use the existing full measurement command in `docs/acceptance.md:63-69` for release comparisons.

Run five interleaved trials per tool and model on the same Mac with one worker.
Use pinned tools and identical checks from `internal/conformance/adapter/prepare.go:16-33`.
Report CPU, wall time, peak RSS, counts, outcomes, versions and raw samples.
Keep invalid or incomplete comparisons separate. Never time an input rejection as a baseline.

| Group | Comparison policy |
| --- | --- |
| New workloads | Measure named recursion, nested captures and multiple callbacks on state-dependent cycles. Compare median CPU and wall time against TLC. Report TLA-006 wall and RSS targets against Manyan per comparable model. Defer tuning. |
| Existing workloads | Compare master and candidate on EWD840, MCPaxosTiny, both private workloads and recursive controls. Include Manyan, TLC and everystate on the release suite. Report TLA-006 separately with no inherited exception. |
| Regression check | Repeat any worse median with reversed order. Investigate persistent CPU, wall or RSS increases using paired samples and profiles. Block reproducible regressions. Report unresolved noise separately and withhold clearance. |
| Components | Measure resolution, compilation, evaluation and formatting independently. Report ns/op, B/op, allocations, instruction count and frame size where applicable. Compare existing workloads with master. |

## Risks and mitigations

- Reusing the wrong frame can yield a plausible false pass. Mutate each expected result and require the corresponding violation.
- Nested specialization can inflate code. Enforce the existing budget and test adversarial nesting.
- A short benchmark can measure startup alone. Retain small examples for correctness and use larger cycles for performance.

## Counterfactual

**Confirmed for planning.** Steps 1 through 5 cover existing inputs, native use and command safety under TLA-001, TLA-004, TLA-005 and TLA-017 through TLA-020.
Steps 2 through 5 cover verdicts, limits, diagnostics, output and traces under TLA-002, TLA-003 and TLA-008 through TLA-016.

Step 6 checks TLA-006 and regressions. Step 7 documents the supported subset.
The [comparison report](../../experiments/milestone-6.5/recursive-operators/README.md) records the implemented behavior, remaining differences and benchmark results.

## Decision

The user approved the scope on 2026-12-21 and deferred performance improvements.
The new benchmarks provide diagnostic comparisons. Keep checking existing workloads for regressions.
The release suite and TLA-006 thresholds stay unchanged.
