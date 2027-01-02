# Changelog

## Unreleased

## [0.9.0] - 2027-01-01

gotla v0.9.0 adds sequence sorting and support for negative divisors. Rerun models that compare strings with tuples or depend on the order of values in `ToString`. Existing modules and configurations need no edits.

Use `gotla validate` and `gotla check` for model checks, `gotla fmt` for formatting and `gotla translate` for PlusCal translation.

See the [release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v090) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.9.0/docs/development.md#compatibility-limits).

### Added

- `gotla check` now evaluates [`SortSeq`](https://github.com/korya/gotla/blob/v0.9.0/docs/development.md#sequences-and-functions) from the TLC module. Rerun checks that stopped at this operator with exit 2.

### Fixed

- `gotla check` now accepts negative divisors in `\div` and rounds down like TLC. For example, `3 \div (-2)` gives `-2`. Rerun models that stopped with “expected positive divisor” using the same inputs. Division by zero still exits 3.
- Rerun checks that probe Cartesian products with strings or stored string sets with tuples. Gotla now compares characters in product order and can reproduce TLC's search when it knows the string order. Ambiguous searches still report an incomplete check. See [#93](https://github.com/korya/gotla/issues/93).
- Checks that depend on the order of numeric strings and reserved names in `ToString` can now reach a different verdict. Gotla accounts for numerals, reserved names and the order of literals in set images. A choice that depends on an unknown string order can now stop with exit 2 before emitting output.

### Performance

- `gotla check` reads instructions directly when evaluating expressions and predicates. In a five-run comparison against `fdd7739`, median CPU time fell by 4.0–7.3% across the four [benchmark models](https://github.com/korya/gotla/blob/v0.9.0/experiments/milestone-6.5/tuple-comparisons.md#integrated-dispatch-results). Existing models and commands need no changes.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

## [0.8.0] - 2026-12-29

gotla v0.8.0 fixes cases where the checker could miss a violation or report one incorrectly. Rerun affected checks with your existing modules and configurations.

Use `gotla validate` and `gotla check` for model checks, `gotla fmt` for formatting and `gotla translate` for PlusCal translation.

See the [release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v080) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.8.0/docs/development.md#compatibility-limits).

### Fixed

- Rerun models whose guards or properties depend on `ToString`. Earlier versions could confuse an interval with an equal set, miss a violation or report a spurious failure. Gotla now preserves the distinction in checks and counterexamples. If it cannot establish the required order or spelling, it reports an incomplete check. Gotla speeds up repeated helper calls and filters over pairs of scalars when it can preserve the spelling and comparison order. Checks that repeatedly filter pairs can use more memory per worker. Tracking can still slow down a check. Existing files need no edits. See [#94](https://github.com/korya/gotla/issues/94).
- Rerun checks that override a constraint, invariant or property. Earlier builds could ignore a literal assignment and report a pass after exploring zero or one state. Gotla now applies the assignment before search and reports violations under the configured name. Existing files need no edits. See [#92](https://github.com/korya/gotla/issues/92).
- Rerun models comparing tuples with strings, including membership and subset checks. Earlier versions could miss violations, report spurious failures or reject valid comparisons. Gotla now reports an incomplete check when it cannot establish the required comparison order. Existing files need no edits. See [#93](https://github.com/korya/gotla/issues/93).
- Rerun models that use `INSTANCE` overrides. Earlier versions could ignore a configured replacement or apply it to the wrong instance, missing safety and liveness violations or reporting spurious failures. Existing modules and configurations need no edits. See [#91](https://github.com/korya/gotla/issues/91).

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.7.0] - 2026-12-28

gotla v0.7.0 reduces repeated work in recursive models and set filters. Existing modules and configurations need no changes.

Use `gotla validate` and `gotla check` for model checks, `gotla fmt` for formatting and `gotla translate` for PlusCal translation.

See the [release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v070) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.7.0/docs/development.md#compatibility-limits).

### Changed

- Speed up recursive checks that repeatedly call the same pure helper with one scalar argument. The checker also keeps a small set of additional results when arguments compete for the same cache slot. Some checks can now finish within the existing recursion limit.
- Speed up checks that repeatedly filter sets in models using `Print` or `PrintT`. The checker reuses pure filter results while preserving output order and duplicates.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.6.0] - 2026-12-21

gotla v0.6.0 adds string operations and support for recursive operators that pass callbacks unchanged. The checker also reuses more results from constant calls.

Keep your existing TLA+ modules and TLC configurations. Use `gotla validate` and `gotla check` for model checks, `gotla fmt` for formatting and `gotla translate` for PlusCal translation.

See the [release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v060) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.6.0/docs/development.md#compatibility-limits).

### Added

- Check models that build strings with `\o`, `\circ` or `Append`. Use `Len`, `Head`, `Tail`, `SubSeq` and `SelectSeq` on strings and test membership in `STRING`. As in TLC, filtering a string produces a tuple of characters.
- Validate and check recursive operators that pass callbacks unchanged, including nested calls and locally captured values. Checks stop as incomplete when a recursive call changes callbacks or needs unsupported lazy argument evaluation.

### Changed

- Speed up repeated constant operator calls that look up fixed functions or use results of nested calls. Existing models need no changes.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.5.0] - 2026-12-21

gotla v0.5.0 adds TLA+ formatting and native PlusCal translation. Both commands preview changes by default and run without Java or Docker.

Check existing projects with `gotla validate` and `gotla check`. The checker evaluates saved TLA+. Run `gotla translate Model.tla --check` in CI to detect changes that checksums can miss.

Both checkers agreed on all 30 conclusive PlusCal configurations. Five more reached resource limits. See the [PlusCal comparison](https://github.com/korya/gotla/blob/v0.5.0/experiments/milestone-7.3/qualification.md), [release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v050) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.5.0/docs/development.md#compatibility-limits).

### Added

- Translate an embedded PlusCal algorithm with `gotla translate Model.tla`. Preview by default, detect drift with `--check` or insert a missing translation with `--write`. Review changes before replacing an existing body with `--write --replace`. Configuration files stay unchanged.
- `gotla check` now reports PlusCal checksum discrepancies while evaluating the saved TLA+. A missing translation in a required module exits 3. Preview it with `gotla translate Model.tla` and insert it with `--write` before checking again.
- Format one TLA+ module with `gotla fmt Spec.tla`. Preview the result by default, use `--check` for CI or save verified changes with `--write`. Standalone comments stay with the declarations they describe. Existing checker commands leave source files untouched.
- Preserve generated PlusCal translations when their markers use repeated asterisks, tabs or unusual spacing.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.4.0] - 2026-12-20

gotla v0.4.0 fixes a fairness check that could miss liveness violations. If you swap variables through `INSTANCE`, rerun your liveness checks. Existing models and commands need no changes.

This release also checks larger finite sets and reduces repeated work during state exploration. Use `gotla validate` to check modules and `gotla check` to check safety, deadlocks and liveness under fairness assumptions.

See [supported workflows and release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v040) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.4.0/docs/development.md#compatibility-limits).

### Added

- Check large initial record sets such as CoffeeCan1000Beans and CoffeeCan3000Beans without storing the full set. Test membership in supported filtered record and function sets directly.
- Check CarTalkPuzzle Model_3 by skipping ordered functions that cannot reach the required sum. The original configuration and output stay unchanged.

### Fixed

- Fairness checks now respect variable substitutions in instantiated actions. Previously, swapping two variables through `INSTANCE` could hide a liveness violation.

### Performance

- Skip repeated successor generation when different choices enable the same updates. Speed up fairness checks through `INSTANCE` and lookups in identity functions. Existing models need no changes.
- Speed up checks that repeatedly build the same filtered sets or evaluate invariants with unchanged inputs. Eligible models can use extra memory for cached results.
- Speed up eligible liveness checks by reusing the actions that generated each transition. The checker may use extra memory to record these actions.
- Speed up safety checks by reusing unchanged invariant results, selecting actions by their program counter and caching repeated function updates. Large models can use more peak memory.
- Speed up liveness checks with repeated fairness conditions by reusing results when the state values they read match.
- Speed up large searches such as DijkstraMutex by skipping unnecessary comparisons with previously visited states.
- Speed up state exploration when the checker can skip clearing an unused predicate cache.
- Reduce peak memory on large searches such as DijkstraMutex by packing compatible states into one 64-bit word. Existing models and configurations need no changes.
- Speed up liveness checks when several outgoing transitions repeat the same predicates or fairness checks. No model or configuration changes are needed.
- Speed up actions that choose a subset and immediately check it against an independent upper bound. Existing models and configurations need no changes.
- Reduce peak memory during large searches by keeping counterexample links in place as the checker discovers more states.
- Reduce memory used to look up previously seen sets, tuples and functions during state exploration.
- Reduce memory use on large `VIEW` searches by storing concrete states in blocks for expansion and replay.
- Reduce peak memory when checks retain millions of distinct sets and functions. Growing the value pool no longer copies the entire table of retained values.
- Reduce peak memory on large `SYMMETRY` searches by packing the original states used for counterexamples into blocks.
- Speed up checks with `SYMMETRY` by reusing renamed values and skipping redundant permutations of interchangeable IDs in sets and functions.
- Reuse constant sets returned by named operators across membership checks. This avoids rebuilding the same set for every state in LeastCircularSubstring.
- Select the matching action directly when process steps start with distinct program counter labels, speeding up models such as DijkstraMutex and Slush.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.3.0] - 2026-12-18

gotla v0.3.0 supports more existing TLC configurations and reduces memory use during liveness checks. You can compose actions, customize counterexamples with `ALIAS` and check `POSTCONDITION` after a successful search.

Use `--temporal-view` only when you want a liveness verdict for the projected graph. The loop can repeat in the view while the concrete states keep changing. Without this flag, gotla reports an incomplete check if a projection merges distinct states.

See [supported workflows and release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v030) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.3.0/docs/development.md#compatibility-limits).

### Added

- Check whether a path connects two nodes in a finite graph when a model quantifies over `Seq`. This lets YoYoAllGraphs and MCEWD687a run without enumerating every sequence.
- Restrict finite quantified fairness to bindings that satisfy a guard. Check whether at least one of several responses eventually stabilizes when a property requires it.
- Use `ToString` in expressions and counterexample aliases. Use `POSTCONDITION` to check the final distinct count, search depth or a startup register after a successful search.
- Load companion modules directly after the main module in the same file. Check membership in parameterized record types with sequence fields.
- Check sequences of records with infinite field domains, including unions of message types. Use `EmptyBag` and `SetToBag` in models with multisets.
- Enumerate graphs from a powerset filtered by the cardinality of every edge, including all 1,024 simple graphs on five nodes.
- Pass built-in arithmetic and comparison operators to higher-order definitions. Nested unnamed `INSTANCE` imports preserve substitutions and expose inherited standard operators.
- Use declared `SYMMETRY` to prove eventuality, recurrence and stabilization when the search can rule out a failing infinite behavior. Inconclusive proofs fall back to the full graph for concrete counterexamples.
- Check liveness on the graph defined by `VIEW` with `gotla check --temporal-view`. Projected traces show each concrete successor and identify the view where the loop repeats.
- Compose two complete next-state actions with `A \cdot B`. Only the final state enters the search and the counterexample.
- Check progress under `<>[][A]_v` assumptions, including finite universal quantifiers. The restriction applies to the repeating loop of a counterexample.
- Read `mode`, `worker` and `deadlock` through `TLCGet("config")`. Startup assumptions can also use numeric `TLCSet` and `TLCGet` registers.
- Use conditional permutation groups in `SYMMETRY`, including helpers that return `{}` for small domains.
- Define and use infix operators such as `\prec`, `++`, `^^`, `&` and `|`, cite them in proof definitions and pass set intersection or union as an operator argument.
- Use `ALIAS` to display extra counterexample fields alongside replayable states. JSON includes `trace.aliases` when configured. A display error preserves the violation and reports `_ALIASEvalError`.
- Use pure computed `VIEW` expressions. By default, temporal checks stop as incomplete if two distinct reachable states share a view.
- Check response properties written as `[](P => <>Q)` and fairness with qualified subscripts such as `WF_R!vars(R!Next)`.
- Check sequence membership inside nested function ranges and record fields without enumerating `Seq`.
- Repeated parameter-free local imports can share a declaration. Configuration replacements can call the original definition through a named `LET` instance.
- Checks support conjunctions of weak and strong fairness under finite universal quantifiers, explicit recurrence of a state or a changing action, and `[](P => <>[]Q)`.
- Next-state actions can use `[A]_v` to generate both action and stuttering alternatives. Configurations can supply an action for an operator constant.
- Safety checks support `VIEW` over variables and variable tuples. The first concrete state for each view supplies the values used in expansion and traces.
- Modules that import `Bags` or `Randomization` can resolve their standard signatures. Checks that need other operations from these modules beyond `EmptyBag` and `SetToBag` still report an incomplete result.
- `SPECIFICATION` can combine several initial predicates. Action arguments can assign successor values through nested operators, including `UNCHANGED` clauses.
- `gotla check` evaluates TLC's `Assert` operator. Failed assertions stop the check with a diagnostic at the call site.
- `gotla check` concatenates sequences with `\circ` or `\o`, extracts ranges with `SubSeq` and filters sequences with `SelectSeq`. Tuples and functions indexed from 1 are supported. String inputs to `SubSeq` and `SelectSeq` report an incomplete check.
- `CASE` arms in initial and next-state actions can now assign variables, including through actions that use `UNCHANGED`.
- `gotla check` evaluates `:>` and left-biased function overrides with `@@`. Variable-free checks support `RandomElement` on finite sets and disclose sampled inputs. Stateful checks that demand a random choice remain incomplete.

### Changed

- Speed up quantified expressions and filters by skipping repeated checks of unchanged arguments when reusing temporary storage.
- Store eligible sets of ordered pairs more compactly and speed up edge lookups and neighbor filters in graph models.
- Reduce allocations when retaining sets and functions. Repeated equality checks can reuse the identity of stored values.
- Reuse filtered powersets when the inputs repeat across candidate states. Merge sorted sets directly to reduce allocations during exploration.
- Reuse changing transitions to check fairness when the fair action is the complete next step and its subscript covers every variable.
- Speed up repeated `CHOOSE` lookups and functions that filter sequences with `SelectSeq`, especially when checking refinement between models.
- Reduce peak memory during liveness and fairness checks by storing transitions in compact blocks and keeping labels separately.
- Generate subsets in canonical order and reuse scratch space for rejected subsets in pure filters.
- Reduce repeated instruction reads during exploration and reuse the fairness callback to avoid an allocation per enabledness check.
- Test membership in pure filtered powersets directly without enumerating every subset.
- Pure filters can scan finite function spaces and unions of such spaces without storing every rejected function. This allows larger bounded sequence models to run.
- `gotla check` reuses repeated recursive function results within a single call for eligible functions over `Nat` or `Int`. This speeds up transitive closure checks such as Echo.

### Fixed

- Nested applications of the same recursive local function now use their own captured arguments.
- Qualified references such as `P(graph)!Reachable` now bind each instance argument at its use. As in TLC, `INSTANCE` imports definitions without adding the module's assumptions to the caller. `EXTENDS` still inherits assumptions.
- Chained Cartesian products now generate flat tuples. Use parentheses for nested pairs. Product membership evaluates every factor so an early mismatch cannot hide a later evaluation error.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for x86-64 or `arm64` for 64-bit ARM. Verify the ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID signing or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

The dedicated clean Mac runner was unavailable for first-launch testing. The publisher checks its rebuild against its own manifest before uploading. We compare all seven public files with the rehearsal after publication.

## [0.2.0] - 2026-12-17

gotla v0.2.0 checks more existing TLA+ models without changes to their source files. It adds quantified fairness, eventual stability, enabledness tests and support for operator arguments. The CLI still uses one worker.

See [supported workflows and release checks](https://github.com/korya/gotla/blob/master/experiments/milestone-6/results.md#v020) and [TLC compatibility limits](https://github.com/korya/gotla/blob/v0.2.0/docs/development.md#compatibility-limits).

### Added

- `gotla check` accepts `LAMBDA` predicates and named operators as arguments. A lambda can read the surrounding state and local definitions. Nested membership tests can check a named powerset without constructing it.
- `gotla check` evaluates ordinary function lookups by key. A valid lookup can succeed even when another key divides by zero or the domain is `Nat`, `Int` or `STRING`. Finite module functions with model output can print during initialization.
- `gotla check` evaluates recursive functions such as `F[n \in Nat]` at the requested keys. Models can use these functions without expanding each recursive call at compile time or enumerating the domain.
- `gotla check` supports `<>[]P` for state predicates, including properties quantified over finite sets. A violation shows a fair loop that repeatedly reaches a state where `P` is false.
- `gotla check` now checks `ENABLED A` in state predicates, action guards and temporal properties. A step that leaves the state unchanged can satisfy `ENABLED A`. Use `ENABLED <<A>>_v` to require a change in `v`.
- `gotla check` supports `IF P THEN <>Q ELSE <>R` as a temporal property. The initial state selects which eventuality must hold.

- `gotla check` checks finite functions and records against types containing `Nat` and `Int`, including filtered ranges and unions with finite sets. The checker needs no upper bound for the integers.

- `gotla check` now reduces safety searches for `SYMMETRY` declarations built from `Permutations` on disjoint sets of model values. Temporal checks retain the full graph. State counts and `--max-states` reflect the states explored.
- `gotla check` accepts `\intersect`, numeric selectors on bulleted lists and the statement selector on simple named theorems.
- `gotla check` evaluates assumptions and constant checks in variable-free modules with no configured behavior. Successful runs report zero states.
- `gotla check` supports `Print(a, b)`, integer powers, finite subset tests against `Nat` and `Int`, recursive `LET` definitions and user-defined `**` and `\preceq` operators.
- `gotla check` checks recurrence of states and changing actions, conditional temporal properties and finite universal liveness properties. It also accepts independent groups in a single universal fairness clause.
- `gotla check` supports `q \in Seq(S)` and `q \notin Seq(S)` for existing sequences, including checks on sets and functions of sequences. Generating all sequences from `Seq(S)` remains unsupported.
- `gotla check` supports `IsFiniteSet` from `FiniteSets` in model assumptions, actions and properties.
- `gotla check` now accepts `\union` as an alias for `\cup` in set expressions. Both `validate` and `check` accept chains that mix the two spellings.
- `gotla check` supports weak and strong fairness for every member of a finite, state-independent set in specifications and checked properties. Existing `.tla` and `.cfg` files need no changes. Unsupported domains and exceeded expansion limits produce an incomplete result.

### Fixed

- Testing a Boolean or string against `Nat` or `Int` now raises an evaluation error. Previously, a negated membership test could incorrectly pass.

- `validate` and `check` accept proof-local declarations, `PICK`, `TAKE`, `WITNESS`, `HAVE`, `BY DEFS` and additional proof references. Other executable selectors remain unsupported.
- Empty configuration lists and surplus literal constant assignments no longer block checking. Required constants and replacement operators still need valid bindings. The checker also resolves operator substitutions and standard operators imported inside an `INSTANCE`.
- `gotla check` now recognizes a primed variable passed as an operator output, including through a configuration override. Models using calls such as `Send(old, x')` can assign the successor value without an unassigned-variable error.
- `validate` and `check` now accept more structured proofs, including unlabeled steps, optional periods, `USE`, `HIDE`, `CASE`, `SUFFICES` and references to parameterized operators in `DEF` lists. Proof verification remains outside the checker.

### Changed

- `gotla check` compares nested sets and tuples faster when they share elements or contain integers.
- `gotla check` reuses temporary storage between quantified tests, filters and choices. Nested checks over large domains can use much less memory.
- One Linux build produces all five downloads. Native checks run separately before release.
- `gotla check` reuses results of repeated function lookups in models such as MCPaxosTiny. It still evaluates only the requested keys.
- ZIP files now store the executable uncompressed with fixed timestamps and permissions. Downloads are larger, and repeated builds can reproduce the same archive checksums.
- Release notes now come from this changelog.

### Installation

Choose `darwin_arm64` for Apple Silicon. Linux and Windows builds are experimental. Choose `amd64` for Intel or AMD x86-64 and `arm64` for 64-bit ARM. Verify your ZIP against `SHA256SUMS-archives` before extracting it.

The macOS binary has an ad hoc signature without Developer ID or Apple notarization. macOS may block the first launch. See [Apple’s guidance](https://support.apple.com/en-us/102445).

### Release checks

This release has two exceptions. A dedicated clean Mac runner was unavailable for first-launch testing. The publisher verifies the rebuilt archives against its own manifest before upload. We compare the public files with the rehearsal files after publication.

## [0.1.0] - 2026-12-15

### Added

- Check finite TLA+ models with a native executable that runs without Java or Docker.
- Validate existing modules and configurations with `gotla validate` and check models with `gotla check`.
- Check invariants, action properties, deadlocks, eventuality, leads-to, weak fairness and strong fairness.
- Inspect finite counterexamples and repeating traces in text or JSON.

The [initial prerelease](https://github.com/korya/gotla/releases/tag/v0.1.0) included a macOS Apple Silicon build and experimental Linux and Windows builds for x86-64 and ARM64.
