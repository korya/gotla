# Developing gotla

Go 1.27 runs the package checks from the repository root. CI pins Go 1.27.5. Intel Macs run package tests. Ubuntu cross-compiles the release archives. The reference job uses Apple Silicon for the pinned binaries. Public and private reference runs have a separate setup below.

## Check a change

```sh
gofmt -l .
go vet ./...
go run ./cmd/checkci
```

The first command should print nothing. The last command runs uncached tests and one iteration of each benchmark. It checks Go's JSON events for missing or skipped tests and actual benchmark measurements. These checks run without reference executables, external models, Java or Docker.

For checker changes, follow the [compatibility checklist](compatibility.md#compare-a-checker-pr) before submitting the PR.

### Test the formatter

The public survey checks saved translation bytes independently of the scanner. Include [legacy markers](../experiments/milestone-7.3/README.md#marker-regression) when changing source protection.

The [formatter](milestones/milestone-7.2.md) uses reviewed pairs in [testdata/format](../testdata/format/). Multiple inputs can share one expected output. Review both sides of every pair. Keep independent examples for whitespace-sensitive lists and embedded translations.

```sh
go test -race ./internal/format ./internal/verify ./internal/layout ./internal/app/formatfile ./internal/files
go test -run TestCommands/formatting ./cmd/gotla
go test -run TestFormattedModels ./cmd/reference
go test -cover ./internal/format ./internal/verify ./internal/layout ./internal/app/formatfile
go test ./internal/format -fuzz '^FuzzRender$' -fuzztime 30s
go test ./internal/format -fuzz '^FuzzExpressions$' -fuzztime 30s
```

For independent qualification on Apple Silicon, complete the [public setup](#run-public-references) and [Examples checkout](#survey-tlc-compatibility). Use the default checkout under the cache directory.

```sh
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference format -candidate "$PWD/bin/gotla"
```

Read `results.json` in the printed directory. The driver runs independent processes with different scheduler settings, checks accepted whitespace variants and verifies the preview again. It stages one changed root at a time. SANY checks catalog modules with their project dependencies and pinned libraries. An inconclusive original stays separate from paired successes. A newly rejected output fails qualification.

The driver also checks both versions of each public suite case with parseable source against SANY, TLC, reviewed expectations and witness replay. The intentional syntax error stays in negative CLI tests. Model counts and catalog file counts have different denominators.

### Test PlusCal reference data

For the full [paired qualification](../experiments/milestone-7.3/qualification.md#reproduce-the-survey), compare both translators in each checker. Report complete catalog results separately from reduced models, limits and unsupported references.

Run the offline tests without Java or a network connection.

```sh
go test ./internal/conformance/translation ./internal/pluscal ./internal/translation ./internal/app/translate
go test -count=1 -run 'TestCommands/(translat|saved_translation)' ./cmd/gotla
go test -run '^TestFragments$' ./internal/parser
go test -run '^TestCommands$/^translated_models$' ./cmd/gotla
go test -run '^Test(TranslationSurvey|PlusCalFrontend)$' ./cmd/reference
```

For the real survey on Apple Silicon, complete the [public setup](#run-public-references) and [Examples checkout](#survey-tlc-compatibility). Then run from the repository root.

```sh
go run ./cmd/reference translate
```

Run `go test -count=1 ./cmd/gotla -run TestCommands/saved_translation` to exercise notices and missing blocks across imports, companion modules and nested modules. Benchmark the observer with `go test ./internal/pluscal -run '^$' -bench '^BenchmarkInspect' -benchmem`. The survey requires both checksum fields to match on each fresh Java translation.

This development command checks Java against [reviewed reference data](../testdata/pluscal/README.md). It then compares the Go parser and binder with Java on algorithm names, label order, label renaming and process fairness. Rejections must agree on the reason and source line. For positive inputs the survey also compiles the algorithm in Go, writes `native-body.tla` in the case directory and compares the algorithm checksum, declarations and order of `vars` against Java. SANY checks each generated fixture module. Follow the [compiler experiments](../experiments/milestone-7.3/README.md#native-compiler) to check the public dependencies and compare fixture graphs with TLC.

The command prints the external directory containing `results.json`, generated files, raw trees and per-process logs. Each case uses disposable copies. Keep the captures outside the checkout. See the [stage experiment](../experiments/milestone-7.3/README.md#trace-the-tree-that-java-checksums) for differences between parsed and final trees.

### Manual Linux checks

On 2026-12-20 we manually tested the [v0.4.0 Linux binaries](https://github.com/korya/gotla/releases/tag/v0.4.0) in Docker on Apple Silicon. ARM64 ran in the Linux VM and AMD64 ran under Rosetta. Each published binary passed all 82 offline acceptance trials.

Separate source builds passed 90 full acceptance trials and 88 front-end trials on each architecture. Exit codes and output matched macOS across all 90 acceptance trials after normalizing the temporary filename in the write-error case.

Linux builds remain experimental. Repeat a check when investigating a Linux issue. For a quick smoke test, verify and extract the matching release ZIP. Set `cli` to the absolute path of the directory containing `gotla`. Run the following command from the repository root.

```sh
arch=arm64  # Use amd64 for the x86-64 ZIP.
docker run --rm --network none --platform "linux/$arch" \
  -v "$cli:/cli:ro" -v "$PWD/testdata/models:/models:ro" \
  golang:1.27.5-bookworm /cli/gotla check /models/Counter.tla --config /models/Bounded.cfg
```

Expect three distinct states and completed checks for `Bounded` and deadlock.

### Add a package

1. Give the package a rule in [packages.json](../internal/archtest/packages.json). List every local package it may reach, including indirect dependencies. Reserve `TestAllow` for extra test dependencies.
2. Mark each critical component with `Critical`. Register its required tests, benchmarks and workloads in [workloads.json](../internal/testcheck/workloads.json). Review removals from either registry against the base revision.
3. Test each replaceable implementation against the same contract. When only one exists, use a double to prove callers can replace it.
4. Build fixtures outside `b.Loop` and check work counts. Benchmark one component at a time. Keep state fresh when measuring operations that mutate it.

Run the dependency checks alone to see the full import chains in the negative fixture.

```sh
go test -count=1 -v ./internal/archtest
```

### Compare package benchmarks

Run the same command on an idle Mac at the base and candidate revisions. Keep the Go version, benchmark inputs and hardware fixed. Store results outside the checkout alongside the commit, workload size, Go version and machine details.

```sh
go test -count=1 ./internal/conformance/replay
go test -run '^$' -bench . -benchmem -count=5 ./internal/conformance/replay
```

Compare repeated measurements for ns/op, B/op and allocs/op. Investigate regressions before merging. The [release limits](product.md#tla-006-performance) use separate whole-process measurements.

### Check ordinary predicates after evaluator changes

Include a control that never exercises the new feature. A change to instruction dispatch can affect every expression, even in models that never call the new operation.

```sh
go test -run '^TestInstructionDispatch$' -bench '^Benchmark(InstructionDispatch|ForwardedArgument|SourcePredicate|RecordFilter|ComparisonLookup|Quantifiers|Next|Pair)$' -benchmem -count=5 ./internal/eval
```

`BenchmarkInstructionDispatch` alternates true and false subset checks over a string image and a conditional. Both modes use the same mapping and avoid ranked tuple lookup. Compare each mode against itself across revisions. Keep the test source identical in both builds. Check the answer and allocations alongside elapsed time, then confirm any gain on whole models. See the [dispatch comparison](../experiments/milestone-6.5/tuple-comparisons.md#integrated-dispatch-results).

## Test the native front end

The local suite runs offline with the Go toolchain. It tests the real process as well as the underlying module and configuration data. Run from the repository root.

```sh
go build -o bin/gotla ./cmd/gotla
GOTLA="$PWD/bin/gotla"
go run ./cmd/reference frontend -candidate "$GOTLA"
```

Use the [reference setup](#run-public-references) for public inputs and the pinned SANY build on Apple Silicon. The public comparison runs automatically on master. The full comparison stays local.

```sh
go run ./cmd/reference frontend -suite public -candidate "$GOTLA"
go run ./cmd/reference frontend -suite full -candidate "$GOTLA" \
    -private "$MANIFEST" -facts "$FRONTEND_FACTS"
```

The [reviewed facts](../testdata/frontend/public.json) pin each case identity, a selected declaration, configuration settings and obligation roles. Some cases also pin list grouping or instance substitutions. Negative cases pin the diagnostic category and location.

Keep external expectations in a separate JSON file outside the repository. Use the same schema for the two private IDs and copy their identities from the reviewed reference run. Derive facts from the original files, SANY and TLC. Never regenerate expectations from the native results.

The driver stores `frontend.json` and separate logs in the external directory printed on startup. A gap fails the comparison. The report includes the executable digest, environment details, input identities and per-process timings. Each trial records its process outcome. `ProcessCost` reports medians from five matching invocations per workload, including incomplete outcomes. These measurements cannot qualify a release.

| Suite | Correctness runs | Additional workload launches | Total |
| --- | ---: | ---: | ---: |
| Local | 34 × 2 | 0 | 68 |
| Public | 36 × 2 | 2 × 3 | 78 |
| Full | 38 × 2 | 4 × 3 | 88 |

Inspect [Milestone 2](milestones/milestone-2.md) for module boundaries and the [probe notes](../experiments/milestone-2/probes.md) for independent reference checks. The [release suite](acceptance.md) expects eventual checker verdicts and uses a separate report.

### Compatibility limits

The current grammar, level checks and configuration handling target the pinned corpus. Project modules load from the root directory. Native signatures cover Naturals, Integers, FiniteSets, Sequences, TLC, Bags and Randomization. The checker evaluates `EmptyBag` and `SetToBag`. Other Bags and Randomization operators have name and arity checks only. Other dependencies need local source files. The front end preserves proof syntax from the fixtures and existing PlusCal translations. Proof verification remains outside the CLI. The separate `translate` and `fmt` commands operate on one module. Use [the authoring tests](#test-pluscal-reference-data) when changing PlusCal support.

A companion module can follow the main module in the same file when only whitespace separates its header from the terminator. Nested unnamed `INSTANCE` imports preserve substitutions. Higher-order definitions can accept built-in numeric infix operators.

The checker can test membership in parameterized record types and sequences of records with infinite field domains, including unions of message types. It can enumerate a powerset of graphs filtered by a fixed edge cardinality by restricting the edge set first. General enumeration of infinite domains remains unsupported.

General higher-order level inference, user-defined operator syntax and proof forms beyond the corpus need further compatibility work. Some valid language forms can still produce input diagnostics. `check` supports one worker. The checker supports direct `INIT` and `NEXT` and a `SPECIFICATION` with a complete variable tuple.

Define an infix operator in the module that supplies its behavior, for example `a \prec b == a < b`. The parser recognizes `\prec`, `\preceq`, `\succ`, `++`, `**`, `^^`, `&`, `|` and `(-)` in definitions and proof `DEF` lists. Undefined names still fail resolution. A binary operator parameter can receive `\intersect` or `\cap` for intersection and `\union` or `\cup` for union.

`VIEW V` selects a state key. A variable or tuple of distinct variables such as `V == <<ledger, received>>` uses the selected slots directly. A computed view such as `V == [size |-> Len(queue)]` must be free of effects. The first concrete state for each key determines the successors and invariants checked. Action checks still inspect incoming transitions. Only use a projection when the discarded information cannot affect the behavior or properties you care about. By default, temporal checks stop as incomplete if two distinct admitted states share a view. See [temporal checks with VIEW](#temporal-checks-with-view) for the opt-in mode. Views with `SYMMETRY` or variable-free checks remain unsupported.

`ALIAS Display` controls counterexample output. For example, `Display == [now |-> x, later |-> x']` shows each state alongside its successor. Choose a parameterless state or action expression. The checker retains concrete states for replay, including when a presentation operator such as an external SVG serializer is unavailable. See the [trace contract](acceptance.md#provisional-cli-contract).

A `SPECIFICATION` can combine several initial predicates with one boxed next action. Gotla evaluates the predicates in source order and emits only states that satisfy them all. For example, `PrintT(R) /\ Spec` prints the relation before generating the initial states of `Spec`.

In a next-state predicate, `[A]_v` generates the alternatives `A` and `UNCHANGED v`. Later conjuncts can read variables bound by either alternative. A configuration can also replace a declared operator constant with an action of the same arity, for example `CONSTANT Move <- Advance` where `Advance(out)` assigns a successor supplied as `Move(x')`.

An action passed to another operator can assign successor values. In `Keep(A) == A /\ UNCHANGED y`, calling `Keep(x'=1)` sets the next value of `x` and preserves `y`. A computed expression such as `UNCHANGED (x+y)` compares the two values once the action has assigned the successor variables.

Use `A \cdot B` in a next-state action when both operands generate complete states. For example, if `Add == x' = x+1`, the action `Add \cdot Add` takes `x` from 0 to 2 in one step. Only the final state reaches the invariant checks and trace. Gotla enables composition by default and answers `TLCGet("-Dtlc2.tool.impl.Tool.cdot")` with `"true"`. Composition inside `ENABLED` or an action predicate remains unsupported.

For a breadth-first check, `TLCGet("config").mode` returns `"bfs"`, `.worker` returns `1` and `.deadlock` reflects the effective setting after `CHECK_DEADLOCK` and `--no-deadlock`. A literal string index such as `TLCGet("config")["mode"]` also works. Gotla cannot supply the entire TLC configuration, Java installation details or queries such as `TLCGet("level")`. These requests produce an incomplete check.

Startup assumptions can use `TLCSet(i, value)` and `TLCGet(i)` with nonnegative integer indices. A write returns `TRUE`. Later assumptions see the latest value. Reading an unset register or using a negative index is an evaluation error. Each run starts with empty registers. Register access during state exploration remains unsupported.

`ToString(v)` returns a string containing the checker’s TLA+ rendering of `v`. The worker shares generated strings with matching literal values and preserves them for the run. A single rendering is limited to 8 MiB. The pool allows 64 MiB of generated text and up to 1,048,576 strings including literals. See [rendering values](#rendering-values) for spelling and ordering limits.

`POSTCONDITION Done` asks for a parameterless Boolean expression about the completed run. TLC 1.8.0 supports this directive. The pinned 1.7.4 release rejects it. For example, `Done == TLCGet("distinct") = 3 /\ TLCGet("stats").diameter = 3` checks the three-state counter. Initial states occupy layer one. The checker runs these expressions in order once safety and temporal checks pass. A false postcondition reports its name with exit 3, like a failed assumption. A violation or state limit leaves the postcondition pending. A postcondition can read a numeric startup register. References to state variables are invalid. Expressions without a supported run observation remain incomplete.

For finite node sets, the compiler recognizes the following reachability predicate and its directed variant with an ordered edge pair. It also recognizes a helper returning the nonempty paths as a filtered sequence space. The endpoints must be references. Extra restrictions on the path, effects or modified indices fall outside this optimization. A path of one node connects it to itself. Removing cycles preserves reachability, so the search visits each node at most once.

```tla
Connected(m,n) == \E p \in Seq(Nodes) :
    /\ p # <<>>
    /\ p[1] = m /\ p[Len(p)] = n
    /\ \A i \in 1..Len(p)-1 : {p[i],p[i+1]} \in Edges
```

Fairness can restrict finite bindings with a pure guard, as in `\A i,j \in Nodes : i # j => WF_vars(Send(i,j))`. The guard cannot read a state variable. A stateful random graph inside a fair action still yields an incomplete check.

For `[](\E i \in S : P(i) => <>[]Q(i))`, the domain must be finite and independent of state. A counterexample needs a single state where all `P(i)` hold. Its fair suffix must visit a failure of every `Q(i)` infinitely often. Different positions on the same loop can witness those failures. Combining failures from separate behaviors would be unsound.

TLC's `Assert(condition, message)` evaluates both arguments, even on success. A condition other than `TRUE` stops the run with an evaluation error at the call site. Gotla omits the message value if rendering it would exceed 4,096 bytes.

A variable-free module can omit behavior directives. In this case `check` evaluates assumptions and configured constant invariants and properties, then reports zero states. A variable or a partial `INIT`/`NEXT` pair still requires a complete behavior. Empty configuration lists and unused unqualified literal assignments are allowed. Unknown replacement operators and missing constant assignments are errors.

For variable-free checks, `RandomElement(S)` samples from a nonempty finite set that fits the collection limits. A pass covers the selected inputs only. The text output and JSON `message` identify sampled runs. An empty set is an evaluation error. Stateful checks that need a draw return incomplete.

The parser accepts proof-local `DEFINE`, `TAKE` and `PICK` steps and preserves subexpression selectors. The resolver checks the names in these proofs. During execution `Inv!2` can select the second item of a bulleted list, and `T!:` can select the statement of a named theorem without local assumptions. Other executable selectors produce an incomplete result. The checker can evaluate recursive `LET` definitions and binary definitions of `**` and `\preceq`.

The safety engine handles configured constants, model values, overrides and nested instances. It evaluates bounded quantifiers, finite sets, sequences, records, functions and successive `EXCEPT` updates. Binary set union accepts `\cup` and `\union` in the same chain. Unary `UNION` takes a set of sets. Intersection accepts `\cap` and `\intersect`.

An ungrouped product such as `A \X B \times C` contains triples `<<a,b,c>>`. Grouping `(A \X B) \X C` creates nested pairs `<<<<a,b>>,c>>`. A product membership test can check each factor without building the whole product. For finite functions, `k :> v` maps just `k` to `v`. In `f @@ g`, the value from `f` wins when both functions contain the same key.

Use `SYMMETRY Sym` in the configuration when every permitted renaming preserves the initial states, transition relation, constraints and checked properties. Gotla trusts this declaration. An invalid symmetry can hide a violation. See the [TLA+ guide to model values and symmetry](https://tla.msr-inria.inria.fr/tlatoolbox/doc/model/model-values.html).

```tla
EXTENDS TLC
CONSTANTS Nodes, Values
Sym == Permutations(Nodes) \cup Permutations(Values)
```

Each group can be selected conditionally. The helper below skips a singleton or empty domain. Only the selected branch runs. Both branches must describe a supported group or `{}`, and guards and domains must be free of effects.

```tla
EXTENDS Naturals, FiniteSets, TLC
CONSTANTS Nodes, Values
Group(S) == IF Cardinality(S) > 1 THEN Permutations(S) ELSE {}
Sym == Group(Nodes) \cup Group(Values)
```

Supply finite, disjoint sets of model values such as `Nodes = {n1, n2}` and `Values = {v1, v2}`. A single `Permutations` call also works. Empty and singleton sets have no effect. Overlapping nontrivial sets, custom permutation functions and products above 5,040 permutations yield an incomplete result. The limit applies to the product of factorials of the group sizes.

Safety runs count one state per group of equivalent states, called an orbit. Traces retain concrete values.

Use `f \in [D -> Nat]` to check that a function has exactly the finite keys in `D` and a natural number at each key. Gotla checks the existing values directly. For example, `[D -> {n \in Int : n > 0}]` accepts only positive integers. A type such as `[slots: [D -> Int \cup {Null}], active: SUBSET Nat]` also accepts a model value `Null` in a slot. The same tests support `\notin` and finite left operands of `\subseteq`.

The checker evaluates finite operands once per test. It evaluates a filter only for candidates in its base set. Boolean and string values raise an error when tested against `Nat` or `Int`. Unconfigured integer domains cannot supply keys for enumeration. Creating all functions of type `[D -> Nat]` still gives an incomplete result.

Use `LAMBDA` to pass an inline operator to a definition that takes an operator argument.

```tla
Find(S, P(_)) == CHOOSE v \in S : P(v)
Selected == Find(1..3, LAMBDA n : n = x)
```

The parameter `n` belongs to the lambda. It can read the state variable `x` at each call. Declare a two-argument parameter as `P(_, _)` and pass `LAMBDA a, b : a = b`. An operator argument may also be a named definition or a forwarded parameter. A lambda cannot serve as a standalone value or use a bounded parameter list.

### Rendering values

The expression `ToString(<<1..3, {1,2,3}>>)` produces `"<<1..3, {1, 2, 3}>>"`. The two elements compare equal. The spelling can still determine whether a transition runs. Empty intervals print as `{}`. A direct range does not need to be enumerated to print it. For [#94](https://github.com/korya/gotla/issues/94), substituting the set for the interval in the counterexample would change the guard.

When order matters, gotla uses the pinned TLC identifier order for supported imports and tracks when a record has been normalized. Dynamically generated strings, model values and nested comparisons can require ordering information the checker lacks. A check that needs missing evidence returns exit 2 (`unsupported:rendering evidence`). This also applies to safety symmetry reduction with tracked rendering and to a temporal action that could observe a different spelling on a merged edge. Effects in `VIEW` remain unsupported.

Tracking applies to the whole check. Gotla can reuse a helper at the same call site if its result depends only on scalar arguments and fixed inputs. It reuses scalars directly and makes a fresh copy of small, plain sets of scalars. Gotla can also reuse a pure scalar computation or a filter over a product of two scalar sets. For example, in `{p \in A \X B : Eligible(p, n)}`, suppose `Eligible` is expensive and depends only on its arguments. A change to an unrelated variable can leave the result reusable. A change to `n` or to the spelling of either input set invalidates that match. The evaluator rebuilds the pairs on each hit and still enumerates them in TLC order. Tracking can slow down other predicates in the same model. See the [measurements and limits](../experiments/milestone-6.5/rendering-reuse.md#tracked-filter-and-scalar-results).

Tracking has a separate 64 MiB metadata budget per worker. Exhaustion leaves the check incomplete (`unsupported:rendering storage`). A counterexample field that exceeds the 8 MiB rendering bound also leaves the check incomplete. An `ALIAS` that alone needs unavailable spelling information can fall back to the original fields with `_ALIASEvalError`. Compare unfamiliar order-sensitive models with TLC. See the [tested scenarios](../experiments/milestone-6.5/rendering.md#implementation-results).

### Configured predicates

Gotla resolves direct `CONSTRAINT`, `ACTION_CONSTRAINT`, `INVARIANT` and `PROPERTY` requests after collecting all assignments. Their order in the configuration does not matter. For example, the following configuration admits every state even if the module defines `EnabledStates == FALSE`.

```text
CONSTRAINT EnabledStates
CONSTANT EnabledStates = TRUE
```

A directly assigned `TRUE` satisfies that predicate. Other checks still run. A direct `FALSE` or non-Boolean value makes the configuration invalid. A literal assignment to a directly requested parameterized definition can require an unsupported signature. Gotla then returns an incomplete result.

An operator replacement such as `CONSTANT C <- Deny` selects an executable definition. If `Deny == FALSE`, a state constraint can admit zero states. An action constraint can admit the initial state and prevent every transition. An invariant can fail on the initial state. TLC rejects the same replacement as a trivially false property.

The [predicate checks](milestones/configured-predicates.md) recognize literal values through simple aliases and top-level property conjunctions. General constant evaluation can still differ from TLC. For example, TLC rejects the unassigned constraint `C == 1 = 2` before search, while gotla can report an empty search. Keep [reference comparisons](compatibility.md) separate from these configuration errors.

### INSTANCE overrides

Suppose Support defines `F == FALSE` and `Use == F`. Import it under `I` and `J`. The following settings have different effects.

| Setting in the configuration | `I!F` | `J!F` | `I!Use` |
| --- | --- | --- | --- |
| `CONSTANT I!F = TRUE` | TRUE | FALSE | FALSE |
| `CONSTANT F = [Support] TRUE` | TRUE | TRUE | TRUE |
| Both `I!F = FALSE` and `F = [Support] TRUE` | FALSE | TRUE | TRUE |

The exact export wins regardless of configuration order. A helper resolves its own references where it was defined. A parameter-free anonymous import shares the original declaration. An anonymous import with substitutions has a distinct export. See the [nested examples](milestones/instance-overrides.md#selection-examples).

Each use of `I(k)!G(v)` binds its own arguments. With `I!G <- Replacement`, the replacement takes `k` followed by `v`. A configured literal skips unused arguments. A replacement can call the original through another named instance. Missing arguments in configuration names, incompatible signatures and cycles are configuration errors.

For a property shared with TLC, define `Check == I!Goal` and set `PROPERTY Check`. Gotla also accepts `PROPERTY I!Goal` directly. TLC 2.19 rejected that directive in the [comparison](../experiments/milestone-6.5/instance-overrides.md#implementation-results).

Gotla stops incomplete if an operator replacement would receive excess parent arguments, a configured callback requires partial application, a literal supplies the predicate of `SelectSeq`, or competing re-exports leave the applicable setting ambiguous. Keep [direct constant constraints](https://github.com/korya/gotla/issues/92) separate from overrides inside a constraint body.

A module imported through `EXTENDS` contributes its assumptions. As in TLC, `INSTANCE` supplies definitions without automatically checking the imported assumptions. To check a named assumption explicitly, refer to it from the calling module.

### Recursive operators with operator parameters

A recursive definition can pass the same operator parameters to itself in their original positions.
The compiler binds them at the call site. Nested calls can supply different named operators, local definitions or lambdas.
Each invocation keeps its own captured variables.

```tla
RECURSIVE Sum(_, _)
Sum(F(_), n) == IF n = 0 THEN 0 ELSE F(n) + Sum(F, n - 1)
Sq(i) == i * i
Example == Sum(Sq, 3) = 14
```

Run `bin/gotla check testdata/models/Fold.tla --config testdata/models/Fold.cfg` to check a nested sum over five states.
Inside recursion, gotla can [reuse a completed helper result](milestones/recursive-constant-calls.md) at the same call site with the same scalar argument. The optimizer must prove that the helper depends only on its argument and fixed inputs. Reuse can let a check finish that previously reached the 256-frame limit. If two arguments share a slot, [eight additional slots](milestones/recursive-overflow.md) can preserve repeated results without displacing the first one. Reuse is optional. A cache miss still evaluates the helper normally. When another call reaches the limit, the diagnostic points to that call.

The [implementation plan](milestones/recursive-operators.md) explains the frame layout and tests.

Validation checks names, parameter arities and supported level constraints.
Checking can still return incomplete for changing or swapped callbacks, mutual higher-order recursion, recursive actions and calls across evaluation contexts.
Recursive frames take values eagerly. To preserve evaluation order, the compiler accepts a changing counter read first by an IF guard.
It can also forward a sequence already inspected by the guard, pass literals and omit unused arguments.
When it cannot prove that evaluating an argument is safe, it reports `lazy recursive argument`.

### Comparing tuples and strings

`<<"a", "b">> = "ab"` and `"ab" \in {<<"a", "b">>}` are true. A tuple on the left compares length first, then characters in order. This also applies inside proven nested tuples. A function indexed by `1..n` can have the same entries as a tuple while behaving differently against text.

The direction matters. A fresh enumeration or image compares the stored item first. A normalized singleton, such as a set read from state, compares the probe first. With `s = {"ab"}`, `<<"a", "b">> \in s` succeeds. Inlining `{"ab"}` changes the order and can cause a TLC error.

Larger stored sets of strings can depend on literal order. TLC sorts by whole string identifiers but compares a tuple by length and then by character identifiers. Gotla reproduces that search for known ASCII letters, digits and underscores in a single module with supported standard imports. Configured assignments, user imports, punctuation or missing character ranks can leave the search incomplete. See the [permutation tests](../experiments/milestone-6.5/tuple-comparisons.md#stored-string-sets-and-cartesian-products).

`"ab" \in ({"a"} \X {"b"})` succeeds. Each character must belong to the corresponding factor. A length mismatch returns false after evaluating the factors. For example, `"a" \in ({"a"} \X 1)` is false, while the same test with `"ab"` reaches the invalid factor and reports an input error. An expression such as `1 \div 0` fails even with a short string. A subset test reuses the prepared factors for every probe. Strings remain strings in the state and counterexample.

An unused definition can affect lookup order. TLC assigns string identifiers in the bounds of a set image before processing its body. A choice or an image with output may also depend on the order of its domain. If gotla needs a rank it cannot establish, it leaves the property pending under [TLA-003](product.md#tla-003-incomplete-runs). A pure image used only to compute a set can still work when its result is independent of that order.

Gotla stops with exit 2 when it encounters the reverse comparison, an unproven tuple origin or an ambiguous mixed lookup in a larger normalized set. Shared local definitions can also lose the original order. The same rules apply to finite subset tests, membership in a powerset and the supported set operations. Storage still distinguishes text from a tuple. General set equality and nested record equality remain outside this [comparison work](milestones/tuple-comparisons.md).

### Sequences and functions

For tuples and functions indexed by `1..n`, concatenate with `\circ` or `\o`. Both spellings can appear in one chain. `SubSeq(q, i, j)` extracts the inclusive range and renumbers the result from 1. It returns `<<>>` when `i > j` and reports an evaluation error for a nonempty range outside the sequence.

`SelectSeq(q, LAMBDA item: item /= 0)` keeps matching elements in order, including duplicates. You can also supply a named unary predicate or forward an operator parameter. For a standard operator such as `IsFiniteSet`, use `LAMBDA s: IsFiniteSet(s)`. TLC 2.19 rejects a bare standard operator when it has to call it.

Use `SortSeq` from the `TLC` module to sort a sequence by a binary predicate. For example, with `EXTENDS Integers, TLC`, both `SortSeq(<<3,1,2>>, <)` and `SortSeq(<<3,1,2>>, LAMBDA a,b: a<b)` return `<<1,2,3>>`. You can pass a named operator or forward it through another definition. Sorting a string returns a tuple of one-character strings.

Each comparison asks whether the incoming element belongs before its left neighbor. A strict comparison preserves the order of ties. Using `<=` reverses ties. The predicate must return a Boolean whenever called. Empty and singleton sequences need no comparisons. A literal number or string as the comparator body is invalid even then. Configured comparators that require extra instance arguments remain unsupported.

String operations preserve spaces, escape sequences and Unicode code points without normalization.
For example, `Len("éa")` is 2 and `Tail("éa")` is `"a"`.
Supplementary characters count as one code point in gotla. TLC 2.19 rejects some such inputs during parsing.

| Expression | Result |
| --- | --- |
| `"a" \o "bc"`, `"a" \circ "bc"` or `Append("a","bc")` | `"abc"` |
| `<<1>> \o "ab"` | `<<1,"a","b">>` |
| `Append(<<1>>,"ab")` | `<<1,"ab">>` |
| `SubSeq("abc",2,3)` | `"bc"` |
| `SubSeq("abc",6,2)` | `""` |
| `SelectSeq("aba",LAMBDA c: c # "b")` | `<<"a","a">>` |
| `"abc" \in STRING` | `TRUE` |

Concatenating or appending to a string requires a string suffix.
An empty string has length zero. Calling `Head` or `Tail` on it raises an evaluation error.
A reversed range returns empty text. Other ranges must stay within the string and start at index one or higher.
A filter invokes its predicate once per character in order. The tuple size limit applies to the matches.
Testing membership in `STRING` does not enable enumeration, indexing a string or taking its domain.

Direct left-associated chains store only the completed text in the worker's string pool.
Separate calls and right-hand subexpressions can still create durable strings.
The worker stops incomplete if a chain exceeds 64 MiB or the result exceeds the remaining generated text budget.
A result that already exists in the pool consumes no additional storage.

A `CASE` in an initial or next-state action can bind variables in the selected arm. The checker tries conditions in order and selects `OTHER` only if none hold. If no arm matches and there is no `OTHER`, evaluation fails.

For `Piece == SUBSET Pos`, the test `board \in SUBSET Piece` checks each piece against `Pos` without generating all possible pieces. Requesting the entire powerset still requires enumeration.

An ordinary function lookup checks the requested key and evaluates the body for that key. For example, `F[n \in 0..3] == 6 \div n` gives `F[2] = 3`. Requesting `F[0]` still fails. So does forcing the entire table. Direct applications support named functions, function constructors, local definitions, function arguments and simple operators that return a function constructor. Recursive operators still take materialized arguments.

A small constant lookup can reuse a complete table. This optimization applies to simple, pure bodies over literal sets or unions with at most 32 listed keys. A failed attempt leaves the table uncached. Later lookups check only the requested keys. The size threshold has no effect on the set of accepted keys.

Before checking assumptions, the worker tries to build finite constant functions that can print in the root module. A completed table is shared by that worker. If a key fails, earlier output remains visible and later lookups evaluate the requested keys individually. Local functions and state-dependent functions can print on every application. A local function already evaluated as a whole can reuse that value. Requesting `DOMAIN` after a local lookup can reuse a single key domain.

For a recursive function such as `F[n \in Nat] == IF n=0 THEN 0 ELSE n+F[n-1]`, `F[3]` checks each requested key and evaluates only those calls. The compiler shares the function body within a call site. Each call has its own parameter bindings and can produce model output. Calls share the existing limit of 256 active recursive frames. Exceeding the limit or requesting a whole function over an infinite domain gives an incomplete result. An out-of-domain key gives an input error.

The optimizer can reuse a completed result within one recursive function application over `Nat` or `Int`. The body must contain at least two self-references and have no observable effects. Repeating a call that prints still produces its output. See the [Echo comparison](../experiments/milestone-6.5/results.md#recursive-function-memoization) for measurements and controls.

Use `q \in Seq(S)` or `q \notin Seq(S)` to check an existing sequence. The evaluator accepts tuples, functions with domain `1..n` and strings of characters. Element domains include finite sets, `Nat`, `Int`, `STRING` and nested sequence spaces. It also checks `qs \subseteq Seq(S)`, `qs \in SUBSET Seq(S)` and `f \in [D -> Seq(S)]` for finite `D`. A sequence space may also appear inside nested function ranges or record fields, as in `[Node -> [Node -> Seq(Message)]]` and `[log:Seq(Node), counter:Nat]`.

A missing member makes the predicate false. A function with gaps in its indices raises an evaluation error. Binding a variable by enumerating the standard `Seq(S)` still yields an incomplete result. A configured replacement such as `Seq <- LimitedSeq` uses the model’s definition instead.

`IsFiniteSet` checks computed finite sets and accepts tuples, records and finite functions as TLC 2.19 does. Scalar arguments produce an evaluation error. For direct `Nat`, `Int`, `STRING` and `Seq(S)` arguments the predicate returns false, including `Seq({})`. This does not enable general enumeration of infinite sets. Expressions that require an unsupported infinite value, such as a set containing `Nat`, still produce an incomplete result.

A state predicate under `PROPERTY` checks seeds. A boxed state predicate or `INVARIANT` checks every new state. An action property checks every generated transition, including a transition to a known or excluded state. A constraint affects admission to the search queue. An excluded successor can still violate an invariant or action.

Use `ENABLED A` to test whether the current state admits a step satisfying `A`. For example, `ENABLED (x' = x)` is true, even when the model also has a variable `y` that the action leaves unspecified. `ENABLED <<A>>_v` requires a change in `v`. `ENABLED [A]_v` admits a stuttering step. This search uses `A` directly, independently of `Next`, state constraints and the visited states. A witness does not add a state to the search queue.

The checker tries alternatives in order and stops at the first witness. Use assignments or finite choices to supply primed values before reading them. For example, `ENABLED (x' \in 1..5 /\ x' > x)` can search five values. A bare `ENABLED (x' > x)` gives an incomplete result.

The same limit applies to unbounded choices such as `x' \in Nat`. Once bound, a value can be tested against `Nat`. A primed `ENABLED` test needs a complete source state.

`PrintT` and `Print(a, b)` preserve evaluation order, including repeated events. `Print` emits the two rendered values separated by two spaces and returns `b`. A single formal argument or local definition shares its value on repeated demand in the same context. See the [output protocol](acceptance.md#provisional-cli-contract).

Use `--max-states` for large searches. The evaluator uses signed 62-bit integers. Integer division (`\div`) rounds down for either sign of divisor. For example, `3 \div (-2)` gives `-2` and `(-3) \div (-2)` gives `1`. Division by zero and the TLC 32-bit overflow case `(-2147483647-1) \div (-1)` raise evaluation errors. The modulus operator (`%`) requires a positive divisor.

Integer exponentiation requires a nonnegative exponent and a signed 32-bit result. `0^0` raises an evaluation error. Finite sets can be tested for inclusion in `Nat`, `Int` and `Nat \ S` for finite `S`. A configuration can replace `Nat` with a finite domain for enumeration.

Pure filters over `[D -> R]` and `UNION {[D -> R] : i \in S}` can test functions as they are generated and reuse storage for rejected candidates. For example, a finite override of `Seq` can generate sequences of several lengths and keep only the sorted ones. The scan allows up to 256 keys per mapping and 1,048,576 candidates. The retained key budget is also 1,048,576 with a minimum charge of one per accepted mapping before duplicate removal.

The [quantified action optimization](milestones/quantified-actions.md) can avoid repeated updates in actions such as `\E i,j \in Jobs : ready[i] /\ done' = [done EXCEPT ![j] = TRUE] /\ UNCHANGED ready`. Here `Jobs` is a constant integer range. The checker evaluates each source guard, including later lookups that could fail. If the guard depends on `j` or the update uses `i`, the checker runs the ordinary enumeration. Use the [Dispatch and Bad fixtures](../experiments/milestone-6.5/quantified-actions/README.md) to test both a successful search and a late lookup error.

Three [finite filter optimizations](milestones/finite-spaces.md) apply automatically. Each requires a single bound value and closed integer ranges. When the compiler cannot establish the exact form and its safety, the usual evaluator and limits apply.

| Use | Supported form |
| --- | --- |
| Initial assignment | `Init == x \in {r \in D : r.a + r.b \in 1..n}` where `D` has exactly two integer fields. The checker streams records in canonical order. A state cap can stop the stream. |
| Boolean membership | Test the same filtered records directly, or use `x \in {f \in [1..5 -> 1..121] : f[1] = 1}`. Named filters and `\notin` work too. Function keys must form an interval of at most 256 elements containing the tested index. |
| Ordered functions | For `[1..P -> 1..N]` with positive constants, require the recursive sum over all keys to equal `N` and every earlier value to be at most every later one. The compiler checks the exact recursion and pairwise comparison used by CarTalkPuzzle. |

For oversized ordered products, the checker allows 1,048,576 visited prefixes, counting the root and leaves. The separate retained key limit still applies. Exceeding either limit returns an incomplete check. Streaming initial states can still require significant memory for the visited states and temporal graph.

Materialization has separate limits. For example, constructing a powerset supports up to 18 input elements. Checking membership can avoid constructing that powerset. Other limits include 256 nested recursive calls and a compilation expansion budget. Detected limits stop the run with an incomplete result.

Temporal checks support these forms with state predicates `P`, `Q` and `R`. A named property may combine several checks with `/\`.

| Formula | Requirement |
| --- | --- |
| `<>Q` | `Q` holds at least once, possibly initially. |
| `IF P THEN <>Q ELSE <>R` | For each initial state, `P` selects whether `Q` or `R` must eventually hold. |
| `P ~> Q` or `[](P => <>Q)` | Every occurrence of `P` has a response `Q` then or later. |
| `[]<>Q` | `Q` holds infinitely often. |
| `<>[]Q` | Eventually `Q` holds forever. |
| `[]<><<A>>_v` | Infinitely many transitions satisfy `A` and change `v`. |
| `P => <>Q` or `P => []Q` | If `P` holds initially, `Q` must hold eventually or always, respectively. |
| `([]P) => <>Q` | If `P` holds throughout a behavior, `Q` must hold at least once. |
| `[]<>P \/ []<><<A>>_v` | On each behavior, `P` recurs infinitely often or changing `A` steps do. |
| `[](P => <>[]Q)` | If `P` ever holds, `Q` must eventually hold forever. |
| `[](P => []Q)` | From the first occurrence of `P` onward, `Q` must always hold. |

For example, `\A r \in Readers : <>[]CaughtUp(r)` requires every reader to stay caught up from some point onward. A reader that falls behind and catches up forever satisfies `[]<>CaughtUp(r)` but violates `<>[]CaughtUp(r)`. Check the repeating part of the counterexample for a state where that reader is behind.

Use `WF_v(A)` and `SF_v(A)` as assumptions or checked properties. A qualified subscript such as `WF_R!vars(R!Next)` resolves in the named instance. For example, `\A i \in Workers : WF_vars(Step(i))` requires fairness separately for each worker. A conjunction such as `\A i \in Workers : WF_vars(Send(i)) /\ SF_vars(Receive(i))` keeps both assumptions and their respective strengths for every worker. The same per-member semantics apply to temporal goals such as `\A i \in Workers : requested[i] ~> served[i]`.

A `SPECIFICATION` may assume `<>[][A]_v`. After a finite prefix, each step must satisfy `A` or leave `v` unchanged. For example, `\A n \in Node : <>[][Execute(n)]_vars` requires every node's restriction on every edge of the repeating loop. This includes the closing edge. Using the same expression as a checked `PROPERTY` remains unsupported.

Finite universal quantifiers support shared variables, tuple patterns and independent groups such as `\A c \in Clients, r \in Resources`. Nest quantifiers to use an outer binding in the next domain. Domains must be free of state reads and output after configuration and instance substitutions, including in unreachable branches. Existential temporal quantifiers remain unsupported.

An empty domain adds no assumption. The checker evaluates remaining components of a mixed property. If expansion removes every requested temporal goal, the run is incomplete with the requests pending.

Each clause supports up to 256 nested groups and 256 bound slots in total. Each run allows 65,535 quantified instances across actions and goals and 1,048,576 units of expansion work. Each group visit, assignment, slot copy and temporary composite item visited for retention costs one unit. Labels for quantified state predicates, enabledness and action occurrences share a 256 MiB limit across the graph. Crossing one stops the run as incomplete.

The checker rejects other nested temporal formulas and effects inside temporal predicates, fair actions and projections. Ordinary model output from safety checks remains available. Unbounded enumeration, recursive actions and enabledness that needs an unsupported assignment search also return incomplete. The state limit counts distinct model states. Temporal analysis also needs memory for edges, labels and paths.

### Symmetry and liveness

With `SYMMETRY`, gotla can also prove `<>P`, `[]<>P` and `<>[]P` under weak or strong fairness. No flag or input change is needed. The [progress check](architecture.md#symmetry-reduction) checks every renaming before accepting a reduced pass. For example, [MCKVsnap](../experiments/milestone-6.5/temporal-symmetry/README.md) visits 32,293 orbits instead of 189,664 concrete states.

If the proof is inconclusive, gotla starts a fresh full search. Other temporal goals and models with output use the full graph directly. A concrete search can cost more and reach `--max-states` sooner. The same limit applies to each attempt. A limit or interruption ends the check as incomplete. A temporal violation always comes from the full graph when `SYMMETRY` is configured. To compare counts or investigate a questionable declaration, remove `SYMMETRY` from a copy of the configuration.

### Temporal checks with VIEW

Use `gotla check Model.tla --temporal-view` when the configuration defines a `VIEW` and you want to check the projected graph. The option has no effect without a view or a temporal goal. If distinct states merge, the result carries `"scope":"view"`. A pass covers the reachable representatives. A projected violation may require additional reasoning to show that it applies to the original model.

For example, `VIEW` can discard a prefix common to three replicated logs. Lengths `(2,5,2)` then have the same view as `(0,3,0)`. The checker records the actual extension and shows where the view repeats. No log shrinks. The [replicated log example](../experiments/milestone-6.5/temporal-view.md) explains why this particular loop can repeat indefinitely.

A projection can hide an enabled action or change a property. Check that the omitted information preserves the transitions, fairness conditions and properties you need. If that is uncertain, use the default mode. See the [JSON trace fields](acceptance.md#provisional-cli-contract).

### Test liveness and fairness

Run the local [scenario suites](acceptance.md#evidence-available-today) without downloaded tools. The last command uses cached [public inputs](#run-public-references) to check both EWD840 failures after removing a fairness assumption in disposable copies.

```sh
go test -count=1 -run '^(TestTemporal|TestActorCLI)' ./cmd/gotla ./cmd/reference
go test -count=1 ./internal/temporal
GOTLA_PUBLIC_INPUTS="$HOME/.local/share/gotla/inputs" go test -count=1 -run '^TestEWD840Controls$' ./cmd/reference
```

## Compare safety implementations

The optional `TestSafetyComparison` runs complete safety checks on a Mac with Apple Silicon. Install the [pinned reference tools](#run-public-references) first. This development test uses reviewed expectations and a separate directory per tool and model. It never qualifies a release.

Choose the comparison that matches the question.

| Goal | Builds | Instructions |
| --- | --- | --- |
| Repeat the published Milestone 4.5 comparison | `43e96ce`, `318f7e9`, Manyan 0.23.0 | [Reproduce the three-build comparison](../experiments/milestone-4.5/interpreter-results.md#repeat-the-comparison) |
| Measure a working tree against Milestone 4 | `e7dc436`, a membership control, Manyan and the current checkout | Use the commands below. |
| Evaluate a release candidate | gotla, Manyan, TLC and everystate across all four workloads | [Run the full suite locally](#run-the-full-suite-locally) after correctness checks pass. |

The published comparison pins both Go revisions from the merged history. It includes five trials per build and workload. The [experiment index](../experiments/milestone-4.5/README.md) explains the earlier prototypes and their baselines.

### Compare the working tree with Milestone 4

Run from the repository root. The Go overlay disables direct set membership only in the control build. The original files stay unchanged.

```sh
export GOTLA_COMPARE="$(mktemp -d)"
mkdir "$GOTLA_COMPARE/original"
git archive e7dc436 | tar -x -C "$GOTLA_COMPARE/original"
(cd "$GOTLA_COMPARE/original" && go build -o "$GOTLA_COMPARE/base" ./cmd/gotla)
go build -o "$GOTLA_COMPARE/candidate" ./cmd/gotla
python3 - <<'PYTHON'
import json, os
from pathlib import Path
root = Path(os.environ["GOTLA_COMPARE"]).resolve()
src = Path("internal/optimize/plan.go").resolve()
control = root / "control.go"
text = src.read_text()
assert text.count("DirectSets: true") == 1
control.write_text(text.replace("DirectSets: true", "DirectSets: false"))
(root / "overlay.json").write_text(json.dumps({"Replace": {str(src): str(control)}}))
PYTHON
go build -overlay "$GOTLA_COMPARE/overlay.json" -o "$GOTLA_COMPARE/without-membership" ./cmd/gotla
go test -count=1 -timeout=30m -v -run '^TestSafetyComparison$' ./cmd/reference
```

The default comparison covers MCPaxosTiny. To include both external workloads, pass the [private manifest](#run-the-full-suite-locally) only to this command.

```sh
GOTLA_COMPARE_PRIVATE="$MANIFEST" go test -count=1 -timeout=30m -v -run '^TestSafetyComparison$' ./cmd/reference
```

Five rounds alternate the order of the four processes. Each measured process uses one worker. The test checks the invocation, verdict, state count and requested checks before reporting medians. Keep all captures local. Unset `GOTLA_COMPARE` after the experiment so routine tests stay offline.

## Compare Counter during development

The [Counter probe](../experiments/milestone-3/results.md) measures the same completed checks on one Mac. Prepare the pinned tools with the [public reference setup](#run-public-references) first.

```sh
go build -o bin/gotla ./cmd/gotla
go run ./cmd/reference probe -case Counter-Bounded -candidate "$PWD/bin/gotla"
```

The driver checks the TLC verdict, then alternates Manyan and gotla for five rounds. The external directory holds individual captures, `probe.json` and `medians.json`. The probe cannot issue a release verdict. Keep `measure` for the four agreed workloads.

## Measure TLC verdict agreement

Run `python3 scripts/compatibility.py --details` for the local score. Every checker PR must [compare the base and candidate](compatibility.md#compare-a-checker-pr), report the results in the PR and refresh the README in that PR.

### Check the frozen reference

Follow the [reference replay instructions](compatibility.md#check-the-frozen-reference) to check the fixtures against pinned TLC.

## Survey TLC compatibility

The [Milestone 6.5 survey](../experiments/milestone-6.5/results.md) runs on Apple Silicon. Run the [public setup](#run-public-references) once for pinned Java, TLC and library files. Use the original Examples directory structure and skip submodule initialization. The [catalog](../testdata/compatibility/catalog.json) pins the selected files and excludes upstream scripts from staging.

```sh
export GOTLA_COMPAT_DIR="$HOME/.local/share/gotla/compatibility"
export GOTLA_EXAMPLES="$GOTLA_COMPAT_DIR/examples"
mkdir -p "$GOTLA_COMPAT_DIR"
git clone --no-checkout https://github.com/tlaplus/Examples.git "$GOTLA_EXAMPLES"
git -C "$GOTLA_EXAMPLES" checkout --detach e49bb98b42b19f73a9b9f449e6b6563a44156406
```

Collect a reference once per profile. Keep the printed directory basename and receipt SHA256 together in a trusted location outside the run. The test writes a new directory each time.

```sh
GOTLA_COMPAT=reference go test -count=1 -timeout 45m -v -run '^TestCompatibility$' ./cmd/reference
```

The [review manifest](../testdata/compatibility/reviews.json) binds each reviewed module and configuration to the pinned catalog. To add a review, read the source, configuration and both TLC captures first. Record the modules, effective constants, overrides, requested checks and expected completion. Record the source positions of inherited obligations and instance substitutions. For fairness, identify the subscript and action as well as the strength.

For a violation, add a versioned rule under [replay](../internal/conformance/replay/). Check both witnesses independently. Include a legal alternative and mutations that change an edge or the failing condition. Check the exact reviewed keys in `TestSurveyReviews` and register new critical tests and benchmarks in [workloads.json](../internal/testcheck/workloads.json). Keep the original release fixtures intact.

For a pass, establish the count basis before comparing totals. `ConstantsOnly` requires zero distinct states and explicit completion of initialization. A positive count with no checks requires a reviewed behavior with deadlock detection disabled. `Surplus` lists literal assignments without a declaration. `View` and `Symmetry` pin the selected expression in the source. State constraints have their own entries in `Bindings`.

For model output, record `EventPhase` and the number of values per event in `Events`. `PrintT` has one and `Print` has two. The survey compares events in order, including duplicates. Only the two reviewed TLC warnings can be excluded from model output. Keep cases that sample unrecorded inputs outside verified coverage.

Build a clean committed candidate from this checkout so that the binding inspection matches the binary. The survey checks the embedded revision, platform and Go version. Save the candidate receipt the same way. Changing a review requires a new candidate capture. You can reuse the frozen reference while its inputs and profile stay unchanged.

```sh
go build -trimpath -buildvcs=true -o "$GOTLA_COMPAT_DIR/gotla" ./cmd/gotla
GOTLA_CANDIDATE="$GOTLA_COMPAT_DIR/gotla" GOTLA_COMPAT=candidate \
  go test -count=1 -timeout 45m -v -run '^TestCompatibility$' ./cmd/reference
```

Run the deterministic MisraReachability control separately with the same paths. It uses Python 3 to check all 65,536 graphs independently. Both executables then check the same 130 recorded graphs and reject a deliberately incorrect count. The control writes only temporary copies. It cannot recover the original draws or change the frozen score.

```sh
GOTLA_CANDIDATE="$GOTLA_COMPAT_DIR/gotla" GOTLA_COMPAT=graphs \
  go test -count=1 -timeout 10m -v -run '^TestCompatibility$' ./cmd/reference
```

For offline reporting use the two saved `directory:sha256` values. The [frozen compatibility report](../experiments/milestone-6.5/extended/summary.md) gives a working example for a machine holding those captures. Regeneration needs both complete run directories and the matching repository pins. It does not run Java or the candidate.

```sh
export GOTLA_REFERENCE_RUN='reference-<id>:<receipt sha256>'
export GOTLA_CANDIDATE_RUN='candidate-<id>:<receipt sha256>'
GOTLA_COMPAT=report go test -count=1 -v -run '^TestCompatibility$' ./cmd/reference
```

Generate the report twice and compare both files byte for byte. Publish only the generated `summary.md` and `pairs.csv` after reviewing the diagnostics. Keep the logs, executables and original inputs outside git. Compare builds against a single reference receipt. Join by module and configuration and inspect gains and losses individually. A changed profile or new reference receipt starts a separate baseline. The release gates remain independent.

### Recheck unresolved configurations

Use the [latest list of pairs](../experiments/milestone-6.5/recheck-33/refresh-pairs.csv) to select follow-up work. Filter out rows whose `assessment` is `repeatable match`. Keep the complete module and configuration paths together. Several Toolbox models share the filename `MC.cfg`.

The [reproduction instructions](../experiments/milestone-6.5/recheck-33/refresh.md#reproduction) describe the inputs, tool versions, worker count and limits for these retries. Record each attempt, including timeouts. The [trial records](../experiments/milestone-6.5/recheck-33/refresh-trials.csv) distinguish an external stop from an incomplete result under [TLA-003](product.md#tla-003-incomplete-runs).

Count a pass when gotla and TLC each pass twice with matching checks and distinct state counts. Compare the gotla exit codes and complete JSON across runs. Keep count discrepancies visible even when all verdicts agree, as in [DijkstraMutex](../experiments/milestone-6.5/recheck-33/dijkstra.md). An empty queue can still leave temporal checks pending.

Report retries separately from the frozen survey and its independent verification count. Use Manyan as a diagnostic comparison. For [TLA-006](product.md#tla-006-performance) measurements, follow the [full comparison procedure](#run-the-full-suite-locally).

## Run public references

These commands target Apple Silicon Macs. The download step uses `curl` and `tar` to populate an external cache. It verifies the [tool pins](../testdata/tools.json) and [public inputs](../testdata/suites/public.json). The comparison uses a dedicated Temurin runtime inside the cache. No system installation or change to your Java settings is needed.

```sh
go run ./cmd/reference fetch
go run ./cmd/reference verify -suite public
```

Use `-cache` with the same absolute path on both commands to override `$HOME/.local/share/gotla`. Verification runs offline after setup. The public job runs on pushes to `master` and manual dispatches on that branch. It uploads only the public summary and analyzed results.

Each checker runs twice on 36 cases. Each launch uses a fresh copy with one worker and an explicit configuration. The harness hashes the original files before and after execution.

Use `-timeout 3m` to set the per-process deadline. The default is three minutes. Each output stream has a 16 MiB limit. A limit hit, missing trial or unexplained difference produces a gap and a failing exit.

### Interpret the results

Look for the run directory on the first line of standard output. Each run retains the following evidence.

| File | Contents |
| --- | --- |
| `run.json` | Versioned manifest snapshot, expectations, environment, tool identities, invocations, trial order, exit codes and raw timings |
| `NN-case-tool/stdout` and `stderr` | Original logs, retained separately for each launch |
| `results.json` | Decoded verdicts, completed and pending checks, witnesses, exclusions and measurements |
| `report.md` | Comparison by case or medians by workload |

Regenerate the analysis from the recorded inputs and logs without starting a checker.

```sh
go run ./cmd/reference report "$RUN_DIRECTORY"
```

The harness compares each observation against [reviewed expectations](../testdata/expected/public.json). Expected violations count as successful trials only after independent replay. The replay rules cover the small scalar fixtures in this suite. Missing or unsupported witnesses produce gaps.

The harness reads checks independently from the pinned configuration before launch. It repeats this step from the saved configuration when rebuilding a report. List checks in directive order and append `deadlock` when enabled. Missing snapshots and mismatches fail validation. Older 30-case reports can be regenerated only if they include the configuration snapshots.

The reference tools report aggregate success for a configured run. For those builds the adapter requires a matching configuration, successful exit, completion message and final state count with an empty queue. It rejects contradictory or skipped-check diagnostics. The report records these names under `Aggregate`. It reserves `Completed` for individually identified results. The harness checks printed values separately for the Report fixture.

The Inner fixture has one reviewed difference. TLC and Manyan reject a constant false invariant. Everystate reports a violation in the initial state. The harness preserves both classifications and checks the latter witness.

## Run the full suite locally

Keep the two additional workloads, their manifest, the cache and all reports outside the repository. Full reports can include original file names, configuration text, diagnostics and model output. Never upload them to public CI.

Point `MANIFEST` at an external JSON file. Use the public manifest as the schema example. Include these fields in the same file.

| Field | Meaning |
| --- | --- |
| `Directory` | Absolute directory containing the original flat module graph and configurations |
| `Files` | Map from filename to `SHA256` and optional `Imports` containing module names without extensions |
| `Cases` | Two entries with IDs `private-1` and `private-2`, in order. Each sets `Root`, `Config`, `Workload` to true and `Checks` to the requested names. |
| `Expected` | Map from each ID to independently reviewed facts such as `Kind` and `Count` for a pass |

List `deadlock` when enabled. Set `DisableDeadlock` for a command-line override. Use `Fairness` for assumptions. Built-in modules come from the pinned tools. Compute local file digests with `shasum -a 256`.

```sh
go run ./cmd/reference verify -suite full -private "$MANIFEST"
go run ./cmd/reference measure -suite full -private "$MANIFEST"
```

Verification covers 38 cases twice. Measurement selects the two private configurations, EWD840 and Paxos. It runs five rounds on one Mac and rotates tool order. Close competing workloads first. The runner measures the direct child from launch through exit and records its peak resident bytes. Keep wrappers out of the measured command.

A comparison requires five equivalent completed trials per tool. Review raw samples whenever a report identifies a gap. Only Manyan sets the [release limits](product.md#tla-006-performance). Allow the smaller of 25% of its median wall time and two seconds as extra time. On each workload, gotla’s median peak RSS may be at most 2.5 times Manyan’s median. Compare unrounded bytes.

Use `measure -candidate "$GOTLA"` with the full suite flags to include a native build. The report gives separate wall and memory decisions for every workload.

### Verify a packaged Mac build

Use the ZIP from the [manual release rehearsal](release.md#2-qualify-one-revision) on Apple Silicon. Use a clean checkout of the same commit with Go 1.27.5. Set `RUN_ID` and `VERSION` from the reviewed run. Copy the manifest SHA-256 from the builder's log into `MANIFEST_SHA256`. Keep downloads outside the checkout.

```sh
set -eu
test -z "$(git status --porcelain)" || exit 1
out=$(mktemp -d)
gh run download "$RUN_ID" -n gotla-archives -D "$out/dist"
RUNNER_TEMP="$out" GITHUB_SHA="$(git rev-parse HEAD)" MANIFEST_SHA256="$MANIFEST_SHA256" \
  python3 -B scripts/release.py test "v$VERSION" darwin_arm64
(
  cd "$out/dist"
  ditto -x -k "gotla_${VERSION}_darwin_arm64.zip" "$out/extracted candidate"
  cp SHA256SUMS "gotla_${VERSION}_darwin_arm64.zip" "$out/extracted candidate/"
  cd "$out/extracted candidate"
  shasum -a 256 -c SHA256SUMS
  codesign --verify --strict gotla
  go version -m gotla
)
export GOTLA_CANDIDATE="$out/extracted candidate/gotla"
export GOTLA_CANDIDATE_SHA256=$(awk '$2 == "gotla" {print $1}' "$out/dist/SHA256SUMS")
export GOTLA_PUBLIC_INPUTS="$HOME/.local/share/gotla/inputs"
go test -count=1 -run '^(TestSafetyCLI|TestTemporalCLI|TestTemporalScenarios|TestTemporalDelivery|TestEWD840Controls)$' ./cmd/reference ./cmd/gotla
```

For v0, disclose the absence of Developer ID signing and notarization. See [Apple’s first-launch guidance](https://support.apple.com/en-us/102445). Ensure the embedded revision matches the clean checkout. Provide both candidate variables to test the extracted bytes. Unset both to restore source builds. Use the extracted path for all [acceptance and measurement commands](acceptance.md#run-a-candidate).

On a clean Apple Silicon Mac, run `scripts/verify-macos.sh ZIP ZIP_SHA256 BINARY_SHA256` from the repository root. The script checks for a Java runtime and the Docker CLI before changing the environment. It verifies the archive and reruns the 82 offline trials and focused checks. Use a fresh host or disposable VM for each run.

On a separate, dedicated CI guest with the `gotla-clean` label, stage the same ZIP at `/opt/gotla/candidate.zip`. Dispatch [Check packaged macOS CLI](../.github/workflows/macos-artifact.yml) on master with the two reviewed digests. Both runs must succeed. A restricted search path on a development machine gives only preliminary evidence.

### Replay full comparison evidence

Keep private manifests, logs, receipts and their digests outside the repository. Before running the tools, copy the public manifest, public expectations, private manifest and tool pins into a separate snapshot directory. Name these files `public.json`, `expected.json`, `private.json` and `tools.json`. Review the requested checks and retain the four file digests and both artifact digests separately. Pin input bytes through the file hashes in the manifests.

Run full verification, unfiltered full acceptance and then full measurement with the same extracted executable. Each command prints a directory and a receipt digest. Retain those digests when the commands finish. The receipt binds the original JSON record, ordered invocations and both output streams. Regenerated reports cannot replace missing receipts.

Prepare an external JSON index with absolute paths. Use the original digest values and retain the index digest separately. The following placeholders show the structure.

```json
{
  "Revision": "<full candidate commit>",
  "Archive": "/external/gotla_0.1.0_darwin_arm64.zip",
  "ArchiveSHA256": "<zip digest>",
  "CandidateSHA256": "<binary digest>",
  "Snapshot": "/external/frozen",
  "Files": {
    "public.json": "<digest>",
    "expected.json": "<digest>",
    "private.json": "<digest>",
    "tools.json": "<digest>"
  },
  "Verify": {"Dir": "/external/runs/verify-ID", "SHA256": "<receipt digest>"},
  "Accept": {"Dir": "/external/accept-ID", "SHA256": "<receipt digest>"},
  "Measure": {"Dir": "/external/runs/measure-ID", "SHA256": "<receipt digest>"}
}
```

```sh
GOTLA_EVIDENCE="$INDEX" GOTLA_EVIDENCE_SHA256="$REVIEWED_SHA256" \
  go test -count=1 -v -run '^TestQualification$' ./cmd/reference
```

The test replays the 228 reference trials and 90 acceptance trials and checks all 80 scheduled measurements. It prints the two wall medians in nanoseconds, the wall decision, the two peak medians in bytes and the memory decision. Each pair lists gotla first and Manyan second.

A missing trial blocks qualification. A recorded TLC or everystate timing gap still fails ordinary reporting. Explain it in `SecondaryGapReason` in the reviewed index. The timing exception never excuses a correctness failure.

An ordinary report without a candidate remains pending. Even a passing comparison covers only the performance requirement. Review the clean-machine results, front-end trials, controls and release approval separately.

## Initial public measurements

Manyan set the smallest time and memory budgets on both public models. The table shows the initial local baseline from 2026-12-14. Each row summarizes five fresh one-worker processes on an Apple M4 Max with 128 GiB of memory and macOS 26.5.1. The harness rotated tool order and counted the full JVM startup for TLC.

| Configuration | Checker | Median wall (ms) | Median peak resident bytes |
| --- | --- | ---: | ---: |
| EWD840 | Manyan 0.23.0 | 7.058 | 4,620,288 |
| EWD840 | everystate 0.4.6 | 8.280 | 13,090,816 |
| EWD840 | TLC 2.19 | 705.381 | 279,953,408 |
| MCPaxosTiny | Manyan 0.23.0 | 164.297 | 7,585,792 |
| MCPaxosTiny | everystate 0.4.6 | 348.343 | 15,417,344 |
| MCPaxosTiny | TLC 2.19 | 1,677.830 | 954,597,376 |

The interim limit gives EWD840 a budget of 11,550,720 bytes using this Manyan median. Local development continued during the measurement session. Short timings can vary with background work. Repeat the comparison alongside gotla on an idle host before making a release decision.
