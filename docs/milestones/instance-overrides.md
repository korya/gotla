# Honor scoped INSTANCE overrides

Binding and compilation now select the same configured definition for [#91](https://github.com/korya/gotla/issues/91). The [implementation results](../../experiments/milestone-6.5/instance-overrides.md#implementation-results) show 15 recovered default matches, including 13 missed violations. Links to original source lines refer to the base revision.

## Approach summary

An operator can have several public names and one original body. A setting for `I!F` affects that export, while an unqualified call inside `I!Use` can still reach the original `F`. A setting for a module can affect every caller of its export. Nested references can cross more than one such module. Keep the export path separate from the environment that supplies arguments.

The binder builds an immutable index for one configuration and selects obligations through it. The compiler consults the same index before expanding definitions or optimizing calls. This costs extra work during setup and keeps configuration logic out of state exploration.

## Out of scope

Leave the CLI, file formats, parser grammar, evaluator, search and fairness algorithms unchanged. Preserve both frozen suites. Keep the unrelated `expr-enabled` gap, direct constraint semantics in #92, string membership in #93 and rendering in #94 separate. This change covers instance references inside constraints. It does not redefine how TLC treats a constant as a directive.

Keep direct operator calls with excess parent arguments outside the supported subset pending independent verification. Return incomplete on those uses. The [reference throws](../../experiments/milestone-6.5/instance-overrides.md#where-the-reference-stops) before reaching a verdict.

## Plan

1. **Lock down observable behavior.** Add paired regressions in [overrides_test.go](../../cmd/gotla/overrides_test.go) and [finite_test.go](../../cmd/gotla/finite_test.go). Start with the [frozen cases](../../testdata/compatibility/score-v1/instances.json) and the precedence matrix below. Derive each new expectation from the pinned TLC run and manually check its trace. Record the failures on the base build.
2. **Represent an export independently of its arguments.** In `internal/resolved/project.go` and `internal/resolve/project.go`, retain the ordered declarations that introduce a qualified reference. Record each named instance by its declaring module and node ID. Preserve anonymous import sites when they introduce substitutions. Keep existing symbols, source spans and substitution environments intact. Reuse the same path construction in `internal/bind/bind.go` when walking configuration names. Never compare copied environment addresses or join textual names in the compiler.

   **Implicit substitutions.** Keep the supplying export on [resolved expressions](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolved/project.go#L40-L64) when [an implicit binding](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolve/project.go#L307-L326) points directly to a declaration. Preserve it across substitution and compiler conversion. The [symbol fallback](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/bindings.go#L67-L78) can lose the supplying copy. Prefer the recorded identity. Keep existing handling for a formal supplied directly.
3. **Index the settings once.** Add typed lookup data and accessors in `internal/model`. Let `internal/bind` populate them before selecting any obligations. Index root and module settings separately. A module setting can itself target a qualified export. Use the declaring scope, ordered path and terminal declaration as its key. Keep ordinary constants and built-ins on their current identity path. Keep the ordered `Model.Assignments` for the conformance readers. Separate the replacement's own environment from the target's. Validate duplicate keys, cycles, level and arity before following a replacement.

   **Parameterized exports.** Retain parent signatures separately from the path key. For an exact replacement, concatenate outermost to innermost instance formals and then terminal formals. Check this signature against the replacement. For a module setting count only the formals visible from that module. Reject a mismatched signature before lowering.

   A literal on an applied export can supply a constant result even when the export takes arguments. Limit that rule to TLC-confirmed forms. Preserve the normal arity checks for other settings.
4. **Select by use.** Resolve an exact exported setting first. Walk the lexical path from its outermost module toward the defining declaration. At each module look up the remaining export path in that scope. Stop at the first hit. On a proven miss expand the original definition with its substitutions.

   For an unqualified call, use the lexical export visible where the call was written. A parameter-free anonymous import shares the source identity for these calls. An anonymous import with substitutions has its own exposed definition. Never prepend a caller's dynamic instance path to a helper's lexical references. Preserve the root override that calls the original through a named local instance.
5. **Use one selection result everywhere.** Apply steps 3–4 to directive selection and temporal `split` in `internal/bind/bind.go`. In `internal/compile`, replace the pointer map and blanket qualified bypass in `lower.go`, `bindings.go`, `expr.go` and `operator.go`. Return the selected literal, replacement with its environment, or original reference. Carry that decision through literal emission. Preserve lexical parameters, action arguments, recursive calls and `WITH` substitution order.

   **Directive boundary.** Preserve current direct literal-as-directive handling, including #92. Use scoped replacement lookup when selecting a definition. Within a selected body, leave nested value references in the syntax for normal lowering.

   In temporal `split`, expand only a selected definition with a body. If a literal would have to stand for a temporal definition or a required body, return unsupported before search. Never take the original body in that case.

   **Call arguments.** For an operator replacement, pass the actuals belonging to its selected export in signature order. Parent arguments precede terminal arguments. Reject excess outer arguments on a direct call as unsupported. The surrounding frame of a helper supplies lexical bindings only.

   Preserve each actual's caller environment. Extend the [existing call binder](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/bindings.go#L246-L285) for both qualified values and calls. A literal result must bypass both the original operator body and evaluation of unused arguments. Do not supply a missing argument from a different invocation.

   **Operator arguments.** Extend [operator](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/operator.go#L12-L48) to carry the selection and captured lexical bindings through each formal. Preserve the caller's actuals until invocation. A literal selection supplies a constant result when invoked.

   Handle [SelectSeq](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/operator.go#L94-L117) through the same selection when it supplies a compiled argument. Preserve the empty sequence path. Stop incomplete on unsupported configured callback forms before lowering an incorrect call.

   **Diagnostics.** Preserve existing input errors and surplus-literal handling. For valid unsupported scope selection, record the source diagnostic on the bound model. Collect requested names from the configuration, including deadlock policy and collisions, without evaluating an unresolved body. Return that diagnostic at the start of lowering.

   [Preparation](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/app/check/check.go#L30-L40) then supplies the pending names. An immediate binding error would discard them. Keep invalid settings on the existing binding error path. The [front-end reader](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/conformance/frontend/check.go#L196-L200) never lowers models. Have it surface a deferred diagnostic before reading binding facts. Test that exploration never starts.
6. **Protect compiler shortcuts.** Check every assignment reader, including `generation.go`, `indexed.go`, `path.go`, `tables.go`, `recursive.go` and `sequence.go`. Pass the index into isolated compiler probes. Specialize only when normal lookup proves the same target, arguments and environment. Otherwise lower normally. Check fixed values and call reuse across siblings. Keep existing cache eligibility restrictions.

   **Independent checks.** In `internal/conformance/frontend/check.go`, walk each configured target and replacement from its specified namespace through resolved exports. Compare the complete path, source declarations and scope with the assignment. Never reuse the production selector as the oracle. Decide surplus only after this walk.

   In `survey.go`, distinguish qualified paths in binding facts while retaining the old spelling for existing unqualified evidence. Require a deliberately swapped sibling to fail verification. Review affected captures separately. Never rewrite expectations from checker output.
7. **Qualify and document.** Run the test plan. Document the supported override rules and limits in `docs/development.md`, the shared contract in `docs/architecture.md` and the cases in `docs/acceptance.md`. Add an Unreleased fix and advise rerunning affected models. Publish both comparisons and case changes in the checker PR. Refresh the development result and PR link in the README from the final default run.

### Interface contracts

Keep all identities local to one resolved project. Preserve the existing public CLI and result schema.

| Producer → consumer | Data and invariant |
| --- | --- |
| `resolved` → binder and compiler | A declaration has a module and syntax node. A qualified reference retains its lexical path, separate from argument expressions and caller environments. |
| `bind` → `model` | Build a read-only index of settings and keep their original order and source spans. Resolve replacement names from the root. Validate the complete set before traversing any edge. |
| `model` → binder and compiler | Select by lexical use. Return original, literal, replacement or unsupported. A hit identifies its assignment and matching scope. Only a proven miss can return original. |
| `compile` → `program` | Lower the selected expression in its correct frame. Emit ordinary instructions and retain no path index, syntax or configuration in the executable program. |

The [implementation](../../internal/model/overrides.go) uses a reverse trie. A parent-linked path already lists qualifiers from the innermost outward. Starting at the terminal declaration lets lookup check all relevant suffixes in one walk. Remember the outermost module match, then prefer a root setting if the whole path matches. This implements the priority in step 4 without rescanning the path for each scope. Configuration names and source references share declaration identities while arguments belong to the use site.

Bound storage by the number of written path segments and declarations. A lookup for a path of depth d may examine up to d suffixes. Use bounded traversal, charge each segment to the existing expansion budget during lowering and check cancellation while binding. Benchmark long misses as well as exact hits. Avoid scanning all assignments per reference.

### Selection examples

Use `F == FALSE` and `Use == F` in Support. Unless specified, the caller only imports the indicated instance. The cells give the value at the use site.

| Imports and settings | Direct F | Through Use | Other direct export |
| --- | --- | --- | --- |
| Named I and J, `I!F = TRUE` | I!F true | I!Use false | J!F false |
| Named I and J, `F = [Support] TRUE`, `I!F = FALSE` | I!F false | I!Use true | J!F true |
| Anonymous, `F = TRUE` | true | true | |
| Anonymous with `K <- FALSE` and `F == K`, `F = TRUE` | true | false | |
| Anonymous with the same substitution, `F = [Support] TRUE` | true | true | |
| EXTENDS Support plus named I, `F = FALSE`, `F = [Support] TRUE` | F false | Use and I!Use false | I!F true |

Repeat the final row with an anonymous import in place of EXTENDS Support, keeping named I. Both rows need distinct scopes for the same source declaration. Test both orders and invert the assigned values. A scope-specific entry wins over module fallback regardless of input order.

### Nested selection

```text
Call written in Audit               Lookup order for that call
I!J!F                               Audit.I!J!F → [Middle] J!F → [Support] F
I!H       where H == J!F            Inside H, [Middle] J!F → [Support] F
I!J!Use   where Use == F            Inside Use, [Support] F
```

This example assumes no override on H or Use and no root import of bare F. The [three-level matrix](../../experiments/milestone-6.5/instance-overrides.md#scope-order) covers conflicting settings in both orders. An override of the exposed name never implicitly rewrites the helper body.

### Delivery order

| Review unit | Exit condition |
| --- | --- |
| 1. Identity, index and independent verification | Steps 1–3 and the front-end checks from step 6 distinguish siblings and merged declarations. Unit tests prove precedence in both orders. Keep the existing checker active until all consumers can switch together. |
| 2. Binding and compilation | Steps 4–6 switch directive selection, literal emission, calls, argument forwarding and optimization guards together. Include CLI regressions with their fixes. Remove the old pointer-only and bypass rules for scoped definitions. |
| 3. Qualification and documentation | Step 7 records individual case changes, trace checks, timing and memory results. Revert the consumer switch if any new false pass appears. Keep the failing case as a regression fixture. |

## Assumptions validated

| Hypothesis or risk | Check and result |
| --- | --- |
| Compilation alone can explain the false loop verdicts | Confirmed. The [diagnostic](../../experiments/milestone-6.5/instance-overrides.md#counterfactual) recovered the one-state loops and the three-state safety trace without search edits. |
| A symbol or environment pointer can identify the configured export | Refuted. [Compose](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolved/project.go#L92-L102) copies nested frames. Instrumented nested lookup saw distinct addresses for the same route. |
| Existing syntax retains enough information to identify a qualified use | Confirmed for the tested paths. [Resolution](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolve/project.go#L332-L386) visits each parent and separates call arguments. The probe distinguished siblings, nested `I!J!F` and `I(FALSE)!F`. |
| An anonymous import always shares its source definition | Refuted. Explicit and implicit substitutions changed the helper result. [Instance construction](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolve/project.go#L285-L328) records both. |
| A single last assignment per declaration suffices | Refuted. Reversing the combined settings flipped the base verdict. Keeping separate entries matched the 32 order and polarity trials. |
| Exact export plus defining module suffice for nested names | Refuted. Intermediate settings changed the direct call and Middle helper in both orders. Step 4 now examines each scope. |
| Argument positions stay stable across nested replacement calls | Confirmed for exact exports. [Nine projections](../../experiments/milestone-6.5/instance-overrides.md#argument-order-and-evaluation) distinguish two parent actuals and one terminal argument. Module replacements with excess arguments remain unsupported. |
| A declaration alone identifies an implicit argument | Refuted. The [paired substitutions](../../experiments/milestone-6.5/instance-overrides.md#indirect-references) disagreed on master. Step 2 preserves the supplier. |
| Binding diagnostics always preserve pending names | Refuted. [Preparation](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/app/check/check.go#L30-L40) only supplies the model’s names on lowering errors. Step 5 covers this distinction. |

**Falsifier.** The original two-level proposal predicted identical outcomes with or without an intermediate assignment. TLC refuted that prediction. The revised rule fails if a sibling setting changes another path, or changing assignment order alters which export wins. TLC kept each sibling isolated and gave the same verdict in both orders.

Separate [argument probes](../../experiments/milestone-6.5/instance-overrides.md#parameterized-exports) confirmed that replacement signatures must include parent formals. Recheck any new ambiguous form against TLC before assigning semantics. Do not generalize from TLC configuration errors.

## Project conventions to follow

- **[AGENTS.md:54–68](../../AGENTS.md#check-a-change).** Steps 1–7 use the pinned Go toolchain, Go tests, real CLI fixtures, formatting, vet, package checks and local acceptance. Use real modules in CLI tests. No new mocking framework.
- **[Architecture:19,65](../architecture.md#module-boundaries).** Steps 2–6 keep resolution independent of configuration. Model data can reference resolved identities. Binding and compilation stay separate. The [dependency rules](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/archtest/packages.json#L62-L73) permit the shared data path.
- **[Development:89–104](../development.md#compare-package-benchmarks).** Steps 2–7 extend independent workloads in `internal/testcheck/workloads.json`. Reuse the benchmarks in `internal/resolve/project_test.go:138`, `internal/bind/bind_test.go:64` and `internal/compile/lower_test.go:202`.
- **[AGENTS.md:73–78](../../AGENTS.md#compare-checker-results).** Step 7 preserves pinned expectations, measurement conditions and private evidence boundaries. Follow [the PR procedure](../compatibility.md#report-the-result-in-the-same-pr) and [changelog rules](../../AGENTS.md#changelog-for-every-pull-request).
- No storage migration, external service, new URL, port, async worker or package dependency enters this local compilation change.

The sweep found two replacement walks in the binder and separate compiler paths for expressions and calls. Preserve the ordered assignment readers in `internal/conformance/frontend/check.go:157` and `survey.go:40`. Commit `058ef35` explains the [original-operator regression](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/cmd/gotla/finite_test.go#L2247-L2261). No other open PR overlapped at planning time.

## Test plan

- **Unit.** Test path equality across repeated lookup, copied frames and differing argument values. Test distinct siblings, shadowing, nested names, local declarations, implicit and explicit substitutions and re-exports. Test both orders, duplicate targets, cycles and arity errors. For the [nullary chain](../../experiments/milestone-6.5/instance-overrides.md#where-the-reference-stops), require a diagnostic about the repeated identifier in both orders. An arity error fails the test. Cover a replacement whose destination receives a literal in either order. Bind two configurations against one immutable project.
- **Integration.** Exercise literal and operator replacements, operators with arguments, direct calls, helper calls, indexed results and references inside guards, invariants and temporal properties. Include original calls from replacements and standard operators. Compare optimized paths with ordinary lowering. Test the conformance readers. Verify rerunning `validate` and `fmt` on the same qualified syntax preserves validation, parse structure and formatting idempotence. Neither command consumes configuration settings.
- **Indirect access.** Use the [paired configurations and callbacks](../../experiments/milestone-6.5/instance-overrides.md#indirect-references). Check that implicit and explicit substitutions give all six violations. Compare immediate and forwarded applications of a configured unary operator and both literal values. Require the operator replacement to work as a sequence predicate. Keep literal sequence predicates and partially applied configured selectors outside the verified subset. Report unsupported if execution reaches these unverified forms.
- **Directive controls.** Preserve existing direct literal directive tests. Compare a guard in an invariant with the same guard under an always property. Test the unsupported temporal-body branch with an isolated binder fixture. Confirm the lowering diagnostic retains pending names, including the built-in deadlock check. Keep invalid inputs distinct from valid unsupported ones.
- **Parameter passing.** For `I(k)!F`, test a literal, a unary replacement and a wrong-arity nullary replacement. For `I(k)!G(v)`, project each argument in turn, then invert the inputs. Repeat with two parents, state-dependent actuals, unused failing arguments and calls through a helper. Include missing parent arguments in directives and replacement names as diagnostic controls. TLC rejected those inputs, so they provide no pass or violation expectation. Verify that a valid unsupported form exits 2 with its cause and a pending check. Invalid input exits 3 with its source location.
- **End to end.** Require exit 1, the configured name and a replayable 0 → 1 → 2 invariant trace. Require a one-state loop at zero for both WF and SF. Check the closing transition, fairness and violated goal independently. Reverse the branches and require exhaustive passes with three distinct states for both temporal controls. Exercise text and JSON output and verify unchanged inputs. Include a configured action property that fails on the return edge to zero. Check state counts and ordered `PrintT` events through an overridden helper.
- **Compatibility.** Compare clean base and candidate binaries on both [frozen suites](../compatibility.md#compare-a-checker-pr). Require all 15 and 27 recovered matches respectively, zero lost matches and zero newly missed violations. Inspect every other change, including unscored cases. The default target is at least 307/353 and the expanded target is at least 343/405 on the measured baseline. Keep existing survey and acceptance checks separate.
- **Performance.** Benchmark resolution, binding and lowering with no overrides, many siblings and nested overrides. Include simultaneous conflicts, deep misses and direct hits. Record time, bytes and allocations. Use a separately registered lookup benchmark in `internal/model` if selection logic lives there. Mark that package critical and register its contract tests with the benchmark. Run the [four workloads](../product.md#tla-006-performance) on the same Mac with one worker and five runs per tool. Include base, candidate, Manyan, everystate and pinned TLC. Report median CPU, wall time and peak RSS per workload. Apply the existing per-model limits and investigate reproducible regressions against base. Do not count an incorrect verdict as a speedup.

## Risks and mitigations

A path key can accidentally include caller arguments or lose lexical identity. Intern only the observed declaration paths per project or model. Avoid expanding every possible instance combination. Keep cancellation and expansion bounds. Check that qualified paths cannot capture an unrelated local export.

An unsupported assignment can disappear before the compiler sees it. Distinguish unknown surplus literals from resolved settings. Preserve configured names in diagnostics. Reject a silent fallback to the original when the lookup cannot decide. A higher aggregate score cannot excuse a new missed violation.

## Counterfactual

**Confirmed for the plan.** Steps 1–6 restore the configured behavior without editing inputs (TLA-001, TLA-002, TLA-010 and TLA-011). Steps 3–5 handle unsupported and invalid inputs (TLA-003, TLA-008 and TLA-016). Steps 1, 5 and 6 cover progress and independently checked traces (TLA-013 through TLA-015). Step 7 measures TLA-006 and guards the remaining models. The integration controls protect TLA-019 and TLA-020 for authoring.

See the [measurements](../../experiments/milestone-6.5/instance-overrides.md#implementation-results) for the candidate build.

## Open questions

No product requirement needs to change. The incomplete outcome for unverified direct calls follows TLA-003. Two independent re-exports with competing module settings also stop incomplete. See the [current limits](../development.md#instance-overrides).
