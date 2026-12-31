# Read evaluator instructions by reference

Keep the [tuple lookup fixes](tuple-lookup.md) and remove the CPU regression on both private workloads.
Read the current instruction directly in the expression and predicate loops.
The [prototype](../../experiments/milestone-6.5/tuple-comparisons.md#dispatch-prototype) used less CPU than master on all four measured workloads.

## Approach summary

The checker executes ordinary expressions hundreds of millions of times on the affected models.
Neither private workload called the new ranked search or string product check.
Changes to shared evaluation still added work, including an extra address calculation when copying an instruction on Apple Silicon.

The optimizer finishes its rewrites before workers read the program.
Each loop can use a local pointer into that immutable program and pass a value to helpers that require one.
Forwarding must refresh the pointer and preserve the location assigned to each error.
This saves a copy at dispatch while keeping the existing interfaces. Go can generate different code on another platform or after a future edit.

## Out of scope

Keep the CLI, language support, formatting, state identity, search order and release limits unchanged.
Leave lookup rules, predicate caches, instruction layout and helper signatures alone.
Do not add runtime switches, assembly, unsafe code or a new execution engine.

## Plan

1. **Preserve the comparison point.** Before editing Go code, save the current #93 executable and its digest outside the checkout.
   Archive the full #93 source snapshot, including untracked production files such as `internal/eval/text_product.go`, tests and the probe script.
   Exclude unrelated files. Record the revision, rebuild from that snapshot and verify the digest. Build the fetched PR base separately.
   The base measures the overall change. The #93 build isolates the cost of dispatch.

2. **Lock down dispatch behavior.** In `internal/eval/dispatch_test.go`, add `TestInstructionDispatch` and `BenchmarkInstructionDispatch`.
   In `internal/testcheck/workloads.json`, register the test and both leaf names under `internal/eval`.
   Use `BenchmarkInstructionDispatch/control` and `BenchmarkInstructionDispatch/planned` as required by `internal/testcheck/check.go:48–56`.
   Run the fixture before and after the edit. Use the same test source in both benchmark runs.

3. **Change both loops in one reviewable commit.** In `internal/eval/eval.go:101–240`, borrow the instruction at the existing `again` label.
   Refresh it after the existing single forward. Preserve reentry on conditional branches and scopes.

   ```go
   i := &w.code.Code[id]
   if i.Op == p.Forward {
       id = i.A
       i = &w.code.Code[id]
   }
   ```

   In `internal/eval/dispatch.go:99–171`, keep `orig := id` and borrow the instruction before checking the cache.
   Keep the cache check before forwarding. Reload the pointer after forwarding and dispatch on the target's test.
   Keep `w.expr(orig, row)` for fallback. Use `orig` for Boolean type checks in both the call and fallback paths.
   Propagate errors within the target unchanged.

   Both loops pass `*i` where a helper takes a whole instruction. Leave other operand reads unchanged.
   Never mutate the instruction, retain its address on the worker or pass the pointer to a helper.

4. **Verify the integrated build.** Run the tests below, including comparisons against the saved #93 build and the fetched base.
   Investigate every changed case, including unscored outcomes.
   Reject any semantic change from dispatch, even if the percentage stays flat.

5. **Measure and document the result.** Repeat the package and process measurements below.
   Record both comparisons and per-workload CPU, wall time and peak RSS in the [experiment report](../../experiments/milestone-6.5/tuple-comparisons.md).
   Add the ordinary-predicate control to [development guidance](../development.md#compare-package-benchmarks).
   Update Unreleased in `CHANGELOG.md` with the verified effect. Refresh the README score and link the checker PR when it exists.
   Report missed violations first, then individual gains, losses and other changes.

## Assumptions validated

The 2026-12-31 investigation used master `fdd7739` and the working tree on `fix/tuple-lookup-93`.
Here #93 refers to the issue and the branch before this optimization.
A second build using a temporary Go overlay reproduced the #93 and two-loop SHA-256 prefixes exactly.

| Build | Binary prefix | Private 1 CPU ms | Private 2 CPU ms |
| --- | --- | ---: | ---: |
| Master | `73ab77ff2bb4` | 4,414.517 | 3,814.712 |
| #93 | `fa3d1300a8e4` | 4,473.750 | 3,869.396 |
| Both loops | `b24078d10f00` | 4,118.695 | 3,522.236 |

These are five-run medians on one Apple M4 Max with Go 1.27.5 and one worker. The prototype occupied the middle slot in the three-build comparison.
The host had competing work. Use fresh measurements for each platform.

| Assumption | Evidence and verdict |
| --- | --- |
| Workers can borrow instructions | **Confirmed.** `internal/program/program.go:1,112` defines the immutable program and its instruction. `internal/optimize/plan.go:112–120` clones the slice before rewriting it. The overlay passed race-enabled tests in `internal/eval` and `internal/optimize`. |
| Both loops contribute | **Confirmed on Private 2.** Mean retired instructions in billions over two runs with reversed order were 64.408 before, 63.671 for expressions only, 63.785 for predicates only and 62.992 together. |
| The technique preserves observed behavior | **Confirmed on tested paths.** The prototype passed the evaluator and CLI packages, 82/82 local trials and 1,600/1,600 generated TLC probes. Neither frozen suite changed any status, outcome or exit against #93. |
| Restoring only the conditional loop would recover CPU | **Unresolved.** Private 2 still used 64.015 billion instructions against 63.667 billion on master. Instruction counts alone cannot establish CPU time. Keep the shared branch selector to avoid duplicating its logic. |

**Falsifier.** Reject the approach if dispatch changes a result or fails to recover CPU on either affected workload in repeatable comparisons.
The prototype survived both checks.

Across eleven focused benchmark cases, median time fell and allocations per operation stayed unchanged.
The [screen](../../experiments/milestone-6.5/tuple-comparisons.md#dispatch-prototype) used two batches per build in reverse order with three samples per batch.
It omitted both forwarded argument cases. Include those two in the integrated comparison.
Integration still needs step 5 because code generation can change with nearby edits.

## Project conventions to follow

- **`AGENTS.md:35–39`, `docs/architecture.md:153,227`.** Steps 2–3 keep the program read-only, caches worker-local and diagnostics tied to source IDs.
- **`go.mod:3`, `.github/workflows/ci.yml:18–35`, `AGENTS.md:52–68`.** Steps 1–4 use the pinned Go toolchain, formatting, vet, package checks, build and local acceptance commands.
- **`docs/development.md:88–91,99–106`, `internal/eval/dispatch_test.go:63–100`.** Step 2 uses Go tests with real instructions and checks the work inside each benchmark loop.
- **`AGENTS.md:70–78,125–132`, `docs/compatibility.md:28–44`.** Steps 4–5 keep private captures outside the repository and require same-PR evidence and release notes.
- **`docs/development.md:451–494`, `cmd/reference/comparison_test.go:42–123`.** Step 5 uses a temporary comparison overlay and the existing trial validator. No permanent harness change.
- No new dependency, port, service, migration, background job or external API applies. Both edits stay inside `internal/eval`.

The history includes tracked scalar calls in `3ae6684` and directional comparison in `c6bf3e2`.
The cache path in `internal/eval/predicates.go:19–49` reenters predicate dispatch with caching disabled.
Keep that recursion guard.

The [forwarded argument benchmark](../../internal/eval/plan_test.go) already exercises planned expression forwarding.
Reuse its fixture pattern. Structural forwarding in `internal/eval/lookup.go:28–43` prepares a domain and has different evaluation rules.
Do not consolidate those paths.

## Test plan

- **Unit.** Give the forwarding instruction and target different locations. Exercise a specialized target, a non-Boolean fallback, a cached predicate and a cache miss.
  Check the forwarding location for an outer Boolean error and the target location for incompatible comparison operands.
  Cover short-circuiting and an unselected failing branch.
  Run two workers sharing one plan with different inputs. Compare the instruction slice against a saved copy after success and failure.
- **Component benchmark.** Exercise an ordinary predicate over strings and mappings with a conditional, a pure image and a subset.
  Use homogeneous operands that need no ranked search. Alternate true and false inputs and verify the answer.
  Keep construction outside `b.Loop`, reset temporary values each iteration and report allocations.
  Compare both worker modes and repeat the existing source predicate, record filter, comparison lookup, quantifier, next-state, pair and forwarded argument benchmarks.
- **Integration and CLI.** Use `cmd/gotla/finite_test.go:49–66` to compare worker JSON through existing cases.
  Run the [tuple scenarios](../acceptance.md#tuple-comparison-checks), including forwarded products, guard output, unknown order and alias fallback.
  Include action violations on known states, deadlocks, fair loops, saved translation notices and interruption.
  Require 82/82 local trials and all 1,600 generated probes. Repeat both [compatibility comparisons](../compatibility.md#compare-a-checker-pr).
  The #93 controls matched 349/353 and 401/405 with zero missed violations. Compare cases individually.
- **Whole processes.** For a local overlay of `cmd/reference/comparison_test.go`, replace the historical membership control with the saved #93 build.
  Include EWD840 by removing the exclusion and expecting two public or four full workloads.
  Compare the fetched base, #93, integrated build and pinned Manyan on identical inputs with the original checks and one worker.
  Rotate the starting position across five rounds. Validate every trial and require five positive `Capture.CPUNS` values per build and workload.
  The field is optional in `internal/conformance/record/record.go:54`. Reject a missing or zero value and repeat the comparison.
  Compute the CPU median separately from the wall and peak RSS medians in `internal/conformance/compare/compare.go:104–117`.
  Keep the raw runs and repeat noisy comparisons separately. Apply [TLA-006](../product.md#tla-006-performance) to wall time and peak RSS per workload.

## Risks and mitigations

A stale pointer could select the wrong arm or report an error at the wrong line.
Step 2 covers both. A future rewrite during evaluation would break the ownership contract.
Keep rewrites in the optimizer and repeat the race check.

A compiler change can erase the speedup. Require lower median CPU than both gotla comparison builds on each private workload.
Investigate any repeatable public slowdown or new allocation before accepting the patch.
If the benefit disappears, revert both dispatch edits together and retain the comparison fixes.
The [existing memory misses](../../experiments/milestone-6.5/tuple-comparisons.md#repeat-measurements) remain separate from the CPU goal. No release exception carries over.

## Counterfactual

**Confirmed for plan coverage.** Steps 1, 2 and 5 isolate the regression and test recovery under TLA-006.
Steps 2–4 preserve verdicts, incomplete checks, errors, output and traces under TLA-002, TLA-003 and TLA-008 through TLA-016.
Steps 3–4 preserve existing inputs, native operation, saved translations and invocation under TLA-001, TLA-004, TLA-017 and TLA-018.
Step 5 records the results. No product or architecture change is required.

## Open questions

The [integrated comparison](../../experiments/milestone-6.5/tuple-comparisons.md#integrated-dispatch-results) records the implementation and verification results. No design decision remains.
