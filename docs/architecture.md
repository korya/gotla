# gotla architecture

gotla formats TLA+ modules, validates projects and checks safety and liveness with one native Go executable. See the [milestone status](plan.md#milestone-status) for coverage.

The [product requirements](product.md) define the contract and the [implementation plan](plan.md) sets release order. This design revises the parser recommendation in the [illustrated discussion](../go-tla-architecture.pdf).

[Module boundaries](#module-boundaries) · [Component benchmarks](#component-tests-and-benchmarks) · [Architecture diagram](#1-separate-the-reference-suite-from-the-cli) · [Parser](#2-preserve-the-source-and-resolve-the-model) · [Evaluator](#3-compile-once-and-enumerate-successors) · [Search](#4-separate-transition-checks-from-state-discovery) · [Liveness](#5-find-fair-counterexamples) · [Formatter](#7-format-source-and-translate-pluscal) · [Measurements](#assumptions-validated) · [Decisions](#approved-decisions)

## Approach

The [CLI entry point](../cmd/gotla/main.go) wires three operations. Formatting parses one snapshot. Validation and checking load imports and resolve names. A check also binds the configuration and compiles the model before exploration.

### Implemented execution pipeline

| Stage | Responsibility |
| --- | --- |
| Format | `app/formatfile` coordinates `format`, `layout` and `verify` through injected operations. Only a verified write request can replace the source. |
| Load and validate | `app/load` reads immutable file snapshots through an adapter. `parser` retains source ranges and `resolve` checks names and module dependencies. |
| Bind and compile | `app/project` combines the resolved project and parsed configuration. `bind` selects obligations and `compile` lowers supported ones into a program. |
| Prepare execution | `optimize` selects reusable expressions and specialized paths. `eval` creates a worker with its own scratch values and caches. |
| Explore | `search` enumerates states breadth first. `safety` evaluates constraints and properties. `store` remembers distinct states and `trace` supports path reconstruction. |
| Analyze behaviors | `temporal` labels admitted transitions and checks each temporal property for a fair counterexample. |
| Report | `app/check` returns a typed result. `report` renders text or JSON and `cli` chooses the exit status. |

The package names above are relative to [`internal/`](../internal/). The worker checks action properties even when a transition returns to a known state. Search retains parent links for safety traces. Only temporal checks also retain the admitted graph.

The [worker](../internal/eval/fairness.go) expands finite universal goals and fairness assumptions once before model output. The compiled program shares domain expressions, predicates and action code across participants. Each worker installs its own bindings when testing state predicates, enabledness and action occurrences. A transition can satisfy several overlapping actions. Each binding restricts the same loop for an assumption or becomes a separate check under the original property name. Safety-only runs validate the domains and discard each binding.

The [temporal monitor](../internal/temporal/monitor.go) keeps paths to triggers and failed conditions separately from the repeating part of a counterexample. Recurrence can hold in the prefix and fail on the loop. An initial condition restricts the starting states only. The [witness check](../internal/temporal/witness.go) replays the resulting path and closing transition before reporting a violation.

The [compiler](../internal/compile/temporal.go) separates fairness assumptions from checked properties. It rejects unsupported temporal shapes before exploration. See [compatibility limits](development.md#compatibility-limits) and [acceptance results](acceptance.md#evidence-available-today).

### Planned extensions

The PlusCal compiler reuses the TLA+ expression parser and immutable source snapshots.

Owning the parser costs more work on language compatibility. It gives us control over source fidelity and memory use. The full Go SANY loader exceeded our measured memory budget.

## Module boundaries

A change to a CLI flag must leave the formatting engine and its tests untouched. The same rule applies when replacing a parser, evaluator, state store, or reporter behind an unchanged contract. Each critical component must run its own tests and benchmarks without building the executable or running another stage first.

Use one Go module with internal packages. The composition root in `cmd/gotla` chooses concrete implementations and passes them to the operations that need them. Keep flags, file access, output streams, and exit codes outside the engines.

The arrows below show permitted imports, distinct from the runtime data flow in step 1. The diagram groups packages by role.

```mermaid
flowchart TD
    Root["cmd/gotla · wiring"] --> UI["CLI and reporters"]
    Root --> Ops["Application operations"]
    Root --> IO["File adapters"]
    Root --> Engine["Parser, formatter and checker packages"]
    UI --> Requests["Operation requests and results"]
    Ops --> Requests
    Ops --> Data["Source, syntax, model, program and state types"]
    Engine --> Data
    IO --> Data
    Requests --> Shared["Diagnostics and source locations"]
    Data --> Shared
    Engine --> Shared
    Ops --> Shared
    IO --> Shared
```

Within the data group, allow one-way imports such as `syntax → source`, `model → resolved`, and `state → value`. Keep `program` independent of parser and resolver types. Store the resolved project in `internal/resolved` and parsed settings in `internal/settings` so the binder imports neither implementation.

### Rules for dependencies

- **Composition.** Keep each operation in a separate package under `internal/app/`. Pass a typed function for a single operation or a small interface defined by the consumer. Avoid a shared registry of services.
- **CLI.** `internal/cli` translates arguments into requests and calls injected operations. `internal/report` consumes structured results. Neither package constructs a parser, formatter, or checker.
- **Data.** Give each shared representation one owner. Keep the source snapshot, syntax tree, bound model, executable program, state views, and results in distinct packages. They expose no engine implementations, filesystem handles, or CLI options.
- **Engines.** Depend only on the data and operations a stage consumes. No engine imports the CLI, application, reporters, filesystem adapters, reference tools, or test harness. Keep mutable state local to a run or worker.
- **Effects.** Inject module reads, output sinks, and file replacement at the application boundary. An engine returns values and diagnostics or emits model events through a supplied callback. It never writes a file, prints a message, or exits the process on its own.

The formatting command illustrates this boundary. A CLI test substitutes a recording function and verifies the request. The application receives parser, renderer, verifier and file operations at startup. The file adapter returns a replacement closure only in write mode.

```go
// Package cli. The request carries an operation and path, never raw flags.
type FormatFile func(context.Context, authoring.Request) (authoring.Result, *source.Error)
```

The composition root adapts concrete functions to consumer signatures. For example, it can supply a closure that constructs an evaluator and store, then calls `search.Explore`. The application sees the operation and its result without importing those implementations.

A stable contract includes meaning, ownership, error behavior, and side effects. Run the same behavioral tests against every implementation of a replaceable component. When a contract must change, identify the affected consumers and update their tests together. A new grammar construct may legitimately require parser, formatter, and resolver changes.

### What a change should touch

| Change | Expected edits | Independent proof |
| --- | --- | --- |
| Rename a formatting flag | CLI mapping, help, and CLI tests | An injected operation receives the same request. Existing formatter tests run unchanged. |
| Change wrapping rules | Layout code and expected output fixtures | The verifier rejects structural changes. Checking still accepts the original files. |
| Replace the parser | New parser and wiring | Run both parsers against the same syntax, source-range, and diagnostic suite. Formatter and resolver code stay unchanged. |
| Replace the state store | Store implementation and wiring | Reuse collision, lifetime, and duplicate tests. Search and temporal code stay unchanged. |
| Add a report format | Reporter, selection flag, and wiring | Render saved results without executing a model. |

### Enforcing the boundaries

The [dependency test](../internal/archtest/imports_test.go) builds separate import graphs for production and test code with `go list`. It checks direct and transitive imports against [packages.json](../internal/archtest/packages.json). CI rejects unclassified packages and forbidden paths. The [test registry](../internal/testcheck/workloads.json) lists required tests and benchmarks for each critical package.

For example, reject `format → helper → cli` and `search → store`. Check test imports separately using `go list -deps -test -json ./...`. Fixture builders must not reintroduce unrelated stages. Keep reference executables outside the isolated test environment and run comparisons in a separate job.

## Out of scope

The first release targets macOS and requires safety, liveness, weak fairness, and strong fairness. Milestone 2 established the source representation and round-trip tests. Milestone 7 delivers formatting and PlusCal translation alongside manual Linux testing.

- The checker reads existing PlusCal translations. It never translates or reformats files implicitly.
- Java and other reference tools run in the comparison suite only. Custom Java operators and Java checkpoint imports have no first-release requirement.
- The initial Go packages stay internal. Public embedding APIs, distributed search, and durable checkpoint formats need separate design work.
- The [CLI contract](acceptance.md#provisional-cli-contract) covers the current commands. Interfaces for planned components remain proposals.

## Design and implementation order

### 1. Separate the reference suite from the CLI

Start with `testdata/` for small models and `internal/conformance/` for development-only comparisons. Record the module graph, file hashes, configuration, checks, tool builds, and worker count with each result. Keep expected outcomes separate from newly generated output.

Use TLC for verdicts and validate witnesses independently. Compare named properties and legal behaviors even when two tools find different traces. Measure the entire process against Manyan and use everystate as a secondary comparison.

In the [compatibility survey](development.md#survey-tlc-compatibility), `cmd/reference` joins observations by module, configuration and round. The `frontend` package inspects the loaded model against the [review manifest](../testdata/compatibility/reviews.json). The `adapter` package reads TLC output and `compatibility` checks the gotla JSON contract. Each decoder supplies a separate `record.Witness` to `replay`. Replay rules check values and transitions without importing the product parser, evaluator or search engine. Mutate one witness at a time to test this boundary. Only the comparison step combines the two reviews.

```mermaid
flowchart TD
    Files["Original module bytes"] --> Syntax["Syntax tree and byte ranges"]
    Syntax --> Fmt["Formatter"]
    Fmt --> Verify["Reparse, compare structure and render again"]
    Verify --> Output["Preview, check or write"]
    Syntax --> Sem["Resolve names and imports"]
    Sem --> Bind["Bind model"]
    Cfg["Configuration"] --> Bind
    Bind --> Program["Executable program"]
    Program --> Plan["Analyze dependencies and select execution paths"]
    Plan --> Eval["Enumerate and evaluate predicates"]
    Eval --> Search["Explore and check safety"]
    Search <-->|Lookup and insert| Store["Distinct states"]
    Search --> Parents["Parent IDs and actions"]
    Search -->|Temporal checks only| Graph["Behavior graph and cycle checks"]
    Search --> Result["Check result"]
    Graph --> Result
    Result --> Render["Text or JSON"]
```

The application coordinates both paths. Only the outer adapters interpret flags, print diagnostics, and set the process status. A safety failure can end a run early. A safety pass alone cannot complete a run with pending temporal checks.

The application uses the following operations.

| Caller | Go call | Contract |
| --- | --- | --- |
| Validate or check | `parser.Parse(ctx, file)` | Return syntax tied to one immutable snapshot. |
| Validate or check | `resolve.Project(ctx, graph)` | Resolve the parsed modules. |
| Check | `config.Parse(ctx, file)` | Read the selected model settings. |
| Check | `bind.Model(ctx, project, cfg, disableDeadlock)` | Select operators and obligations. |
| Check | `compile.Lower(ctx, model)` | Return a program that can outlive the syntax and resolution tables. |
| Check | `optimize.Analyze(ctx, code)` | Prepare a read-only execution plan with unchanged source identities. |
| Check | `eval.NewPlanned(plan)` | Create an independent worker. Keep `eval.New(code)` as the control. |
| Check | `search.Explore(ctx, program, steps, visited, checks)` | Explore through supplied operations and invoke completion after safety exhaustion. |
| Check | `temporal.Check(ctx, graph, monitor)` | Analyze a completed graph and return a fair witness or a completed obligation. |
| Format | `format.Render(ctx, tree)` | Return candidate bytes without reading or writing files. |
| Format | `verify.Compare(before, after)` | Compare syntax trees and their source snapshots. Report any drift. |

### 2. Preserve the source and resolve the model

Build our own parser and semantic analyzer in Go. Use the Java syntax and semantic analyzer, SANY, as a development reference. The checker and formatter use the same grammar and tree traversal routines.

| Proposed package | Owns | Hands to its callers |
| --- | --- | --- |
| `internal/source` | Immutable file bytes, line starts, paths | File IDs and half-open byte ranges |
| `internal/syntax` | Tree, token, grouping, and comment representations | A read-only tree tied to one source snapshot |
| `internal/parser` | Scanning, grammar and layout-sensitive grouping | A syntax tree and diagnostics |
| `internal/app/load` | Module discovery through injected readers and parsers | Parsed modules indexed by identity |
| `internal/resolve` | Module graph, scopes, arity, substitution and expression levels | Declarations with stable identities within the project |
| `internal/config` | Configuration grammar and locations | Named settings with their original ranges |
| `internal/bind` | Configuration binding and feature checks | A description and obligations defined in `internal/model` |
| `internal/compile` | Slot assignment and instruction selection | An immutable `program.Program` and a source map |
| `internal/optimize` | Pure expression analysis, argument forwarding and operand specialization | A `program.Plan` with checked reuse sites |

Compare nested instances, shadowing, substitutions, proof syntax, comment attachment, and source ranges against the reference corpus. Keep SANY outside the shipped executable.

**Syntax.** Store tokens and nodes in contiguous arrays indexed by integers. Each node covers a range of tokens. Recover whitespace, comments, and text outside the module from the untouched source, including the final gap after the last token. Keep both byte offsets and a way to compute layout columns across tabs and Unicode.

Use precedence ranges and associativity for infix operators. Track the starting column of each nested conjunction or disjunction list. Preserve parentheses, proof steps, labels, and the attachment of comments to surrounding tokens. The first parser test reconstructs every input byte without formatting.

**Resolution.** The loader follows `EXTENDS` and `INSTANCE` through the project and standard modules. Report missing modules and import cycles with the referencing spans. Distinguish a declaration from its spelling and pair it with the substitutions for its instance. Two instances of the same operator can bind different constants.

**Binding.** An explicit configuration takes priority over a matching file beside the root module. Bind constants, model values, overrides, constraints, and named properties.

The [override index](../internal/model/overrides.go) belongs to one bound model. Resolution records a lexical path and a separate environment for each qualified use. Binding builds an immutable index from configured paths before selecting any obligations. For `I!J!F`, lookup starts at `F`, then follows `J` and `I`. An outer module setting can supersede an inner match. A root setting wins only on a complete path match. The binder retains ordered assignments for independent verification.

Binding and compilation share this selection rule. A replacement uses its own environment and receives the caller’s actual arguments. Shortcuts that cannot prove the same selection use ordinary lowering. A deferred diagnostic stops lowering before exploration and preserves the names of pending checks. The runtime holds no configuration index. See the [scope and argument examples](milestones/instance-overrides.md#selection-examples).

The binder records applicable `ASSUME` clauses. The check operation uses the evaluator to test them after substitution and before exploration. Report a failed assumption with its source. Accept `INIT` with `NEXT` or decompose a supported `SPECIFICATION` into initial conditions, actions, allowed stuttering, and temporal assumptions.

A single requested property can produce several obligations. Keep its configured name and source span on each component. Distinguish initial predicates, state invariants, action checks, and temporal obligations. Configure deadlock checking separately.

The [EWD840 example](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/ewd840/EWD840.tla#L173-L174) checks a second specification through an instance. Its [abstract specification](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/ewd840/SyncTerminationDetection.tla#L53-L54) requires an initial predicate, an action property, and weak fairness. Fairness in the model restricts behaviors. Fairness in the requested property must be checked. Treating it as another assumption could hide a violation.

A legal but unsupported construct makes the check incomplete. Reject unsupported combinations of reductions and temporal checks before exploring. See the [TLC configuration reference](https://docs.tlapl.us/using:tlc:config_file).

**Lifetime.** A check can drop syntax and resolution tables once compilation finishes. Retain only the program, source mapping, names, and diagnostic data needed during execution. Formatting never requires a configuration, a state graph, or successful resolution of other modules.

### 3. Compile once and enumerate successors

Lower the model to a compact instruction stream before exploring states. Assign slots to constants, variables, bound names, and temporary results. Keep distinct operations for reading a current value, testing a candidate next value, and binding an unassigned next value.

The compiler records operator boundaries and delays argument evaluation. Instructions and locations grow together at larger sizes. The control interpreter runs the original instructions directly.

The composition root selects the optimized path for ordinary checks. The optimizer and evaluator depend on the program package. Neither imports the other. A plan can serve several independent workers.

```mermaid
flowchart LR
    C["compile.Lower"] --> P["program.Program"]
    P --> R["eval.New · control"]
    P --> O["optimize.Analyze"]
    O --> V["program.Plan · immutable"]
    V --> W["eval.NewPlanned"]
    R --> S["Safety predicates and search"]
    W --> S
```

The compiler can attach a [finite filter description](milestones/finite-spaces.md) to a filter instruction. It checks the lowered operations, slots, range bounds and recursive call target. The description holds only IDs and scalar values. The original instructions remain available when a worker cannot use the shortcut. Both evaluator modes read the same immutable descriptions.

A direct initial assignment borrows one record through the synchronous search callback. Search promotes admitted values before the callback returns. The worker rolls back the assignment, restores the locals and checks for borrowed scratch before reuse. Membership binds only the supplied candidate. Neither operation caches a partial set.

Membership lowering resolves the domain shape before choosing a structural check. For a named call or filter, the compiler keeps the original symbol so repeated uses can share a fixed value. Each worker evaluates a closed constant on first demand. A state read, a captured local or model output prevents ordinary constant reuse.

An ordered function filter builds a concrete set because its caller may enumerate or print it. The worker visits only prefixes that can reach the required sum. It checks the original predicate at each leaf and charges work and retained keys separately. The enclosing constant becomes ready only after the complete set returns.

The optimizer copies the instruction slice on the first rewrite. It preserves instruction IDs and follows the original body for diagnostics. Stable references can bypass redundant argument slots. Recursive parameters keep their own slots. The planner chooses the lookup, comparison and Boolean paths once.

It specializes a record filter only when both clauses compare fields of the bound record with literals or locals. The second comparison still runs only if the first succeeds. Other predicates retain their original evaluation order.

[Action dispatch](../internal/optimize/actions.go) requires every arm to test the same program counter against a distinct string. A scalar match resumes at the original action mark, preserving the trace label and guard. An indexed match proves the participant's guard, so the worker resets the arm's arguments and continues after that guard. Missing keys, unknown labels, overlapping arms and enabledness probes use ordinary evaluation. The optimizer can also collapse forward jumps on a private copy of the instruction tape. It keeps every instruction address stable.

An existential search can reuse work across several bindings. The optimizer marks the prefix of each alternative that is independent of the final bound variable. An empty inner domain never triggers a prefix. The first element evaluates each needed prefix in source order. Subsequent elements can skip alternatives whose prefix already failed. Unknown dependencies and effects prevent this optimization.

An action can [skip impossible subsets](milestones/powerset-actions.md) when a single choice from `SUBSET U` immediately tests `r ⊆ A`. The planner checks that the upper bound is pure and independent of the choice. The worker runs the guard and continuation on the empty set and each singleton in order. Only elements whose singleton passes can appear in a larger choice. Each binding has its own list of eligible elements. The original size limit applies to `U`.

| Reused value | Identity | Lifetime and fallback |
| --- | --- | --- |
| Derived function | Ordered expression tree, state direction, fixed slots and local binding order | One predicate on one worker. Skip generation, post-state interpretation, free locals, effects and unknown forms. Clear borrowed handles before scratch reset. |
| Recursive function result | Full integer key within one active function application | One worker, 32 entries. Skip effectful bodies and deeper calls. Drop borrowed values before scratch reuse and clear the cache on return or error. |
| Constant operator result | Instruction site and up to four available scalar arguments. Closed single-argument operators can share a compiler-assigned definition ID. | One worker, up to 512 direct entries and 2,048 entries in the fallback map. Skip post-state interpretation. At positive recursion depth use only the isolated table below. Retain scalars or flat collections of at most twelve words. |
| [Constant operator inside recursion](milestones/recursive-constant-calls.md) | Exact instruction and one available tagged scalar argument across positive depths. Require the same closure proof. | Allocate 512 slots on first use per worker. Keep the same result limits. Skip nested call probes. Preserve primary entries. On collision, use [eight replaceable overflow slots](milestones/recursive-overflow.md) per worker. Copy flat collections into the slot and back to scratch on hits. Never insert into the ordinary fallback map. |
| Record, function, `CHOOSE` witness or collection from a function lookup | Instruction ID and up to three complete stable inputs, distinguishing current, successor and local slots | One worker, 16,384 buckets and up to 32,768 results that grow the pool. Skip borrowed keys and bound each new tree to 96 words. |
| [Ordinary filter](milestones/projection-reuse.md) | Expression ID and up to six exact source, destination or local values | Allocate 8,192 buckets on first use. Keep only complete sets. Skip borrowed locals. |
| Multi-input successor invariant | Whole expression ID and two to six exact current values | Allocate 2,048 buckets on first use. Remember only passes. Preserve parent inheritance, split clauses and changed-pair checks. |
| Pure powerset filter | Instruction ID and up to three inputs, including assigned candidate slots | Share the worker’s object table. Intern temporary candidate keys up to 96 words and results up to 512 words. Charge new storage against a separate 65,536-word budget. Fall back to evaluation for unassigned or unstable keys. |
| Equivalent `CHOOSE` expressions | Ordered expression tree with bound variables numbered by introduction order and separate current and successor reads | One `Pair` call. Only share successful, stable results. Clear on return or error. Free locals, effects and unknown forms prevent sharing. |
| Source predicate | Instruction slot and up to two free scalar locals | One successor expansion or one batch of outgoing temporal edges. Invalidate all answers on every source start, even when the buffer address repeats. [Clear the 256 entries](milestones/deferred-predicate-clearing.md) on the first eligible lookup. Only predicates independent of the destination qualify. |
| False action occurrence | Expanded action index, including its quantified binding | One source during temporal labeling. Store a bit for each of the first 256 actions. Evaluate higher indices normally. |
| [Invariant result](../internal/eval/invariant.go) | One pure single-input predicate and the ordinal of its retained composite | An 8 KiB bitset holds true results for the first 65,536 ordinals. Clear on pool replacement or rollback. Evaluate unsupported inputs normally. |
| [Single-key function update](../internal/value/update.go) | Exact base mapping, value offset and replacement | The worker pool has 4,096 entries. Only promotion publishes a hit. Discard pending scratch on reuse and clear the table on rollback. |
| [Temporal label](../internal/eval/labels.go) | Expanded column, check kind, read mask and up to two exact source values | One labeling pass with 32,768 entries. Unknown or unstable inputs require evaluation. |
| Field position | Instruction or scalar key and domain size | One worker. Check the actual key after a hint hit. A mismatch falls back to checked lookup. |

When [labeling edges](milestones/edge-cache.md), a successful false test independent of the destination can reject later edges from that source. If it read exactly one destination slot, it can reject an edge from the same source only when that slot has the same stable value. A [failed enabledness test](milestones/fairness-guards.md) alone cannot rule out an error on a concrete edge.

The optional label batch handles graphs of at least 256 states with two to four variables, two to 256 expanded actions and up to 256 predicates. It excludes VIEW, symmetry, effects, composed actions and special action forms. Keep all state reads in the evaluator behind `current` and `destination`, including shortcuts and nested probes. Record the reads that selected a branch. A nested cache hit must report its inputs or conservatively prevent reuse. Failed evaluations propagate in source order. The graph still owns stuttering, borrowed row lifetimes and witness replay.

An instance can use the label cache when its projection permutes every state slot exactly once. The worker saves the caller’s read mask and builds the projected row in a reusable frame. It starts recording dependencies after the copy. On return it maps the probe’s reads back to the caller’s slots and restores the previous mask. Computed substitutions and repeated variables use ordinary labeling. The frame belongs to one worker and releases borrowed values on every exit.

For a nonrecursive indexed function with one scalar key and that same local as its body, the [identity plan](../internal/optimize/functions.go) avoids creating a binding. The evaluator still prepares the domain, evaluates the key and checks membership in that order. Local functions and prepared tables keep the ordinary path.

For an ordinary function lookup, track the key expression, all domains and the body. Only the body binds the key variables. Recursive calls, local functions and prepared tables follow their own evaluation rules. For `SelectSeq` and `SortSeq`, the element parameters are bound only inside the predicate. Include dependencies of both the sequence and the predicate when caching the enclosing function.

`SortSeq` evaluates the input once and copies it to worker scratch. It inserts each new item from right to left, binding the item and its left neighbor to consecutive local slots. This preserves [TLC's comparison order](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/module/TLC.java#L377-L424) for ties, errors and model output (TLA-010). Check for cancellation inside the inner loop. A reverse-ordered sequence of length n takes n(n−1)/2 comparisons.

The [projection planner](../internal/optimize/projections.go) walks all branches, including lazy arguments. The planner leaves expressions with fewer than 96 visits on their existing paths. The planner allows at most 512 visits per filter and 4,096 per invariant. Both share a limit of 4,096 sites and a visit budget of 64 times the instruction count. An incomplete proof leaves the ordinary evaluation path intact.

The [worker](../internal/eval/projections.go) charges both new tables against a separate cumulative promotion budget of 65,536 words. A temporary state input may cost up to 96 words and a completed set up to 512. Eviction never refunds this budget. A change of pool or revision invalidates both tables before lookup. The powerset cache keeps its own allowance.

The [constant operator cache](milestones/constant-calls.md) admits indexed lookups when the enclosing operator covers the key, all domains and the body. The resolver checks each domain in the outer scope. Only the body sees the function binders. Recursive functions, local function slots and prepared tables still prevent this optimization.

When building a unary key, the worker can read a matching result from another shared unary site. It checks the full argument and definition ID within the existing probe depth. Missing entries and collisions leave evaluation to the original call. The relation filter never follows cached calls.

A cache key must never force an unused argument. A hash selects a bucket and the complete key decides equality. Only successful evaluations can populate slots. Closed literal sets can use bit masks. Membership with dynamic elements preserves errors and events in source order. Direct constructors can fill canonical scratch storage without sorting again when the domain already establishes that order.

Workers read cancellation on the first inner poll of an evaluation and every 32 polls thereafter. Action instructions, recursive entry and output keep immediate checks. This bounds the number of skipped poll sites. Time between sites depends on the operation.

The [integrated safety measurements](../experiments/milestone-4.5/interpreter-results.md) compare the default CLI with the earlier prototypes and Manyan. The [original Milestone 4.5 results](../experiments/milestone-4.5/evaluator-results.md) record the initial rollout.

Search defines the capabilities it needs. A test can supply an explicit graph and a small store. The evaluator and production store satisfy these interfaces without importing search.

```go
// Package search. The callback borrows its candidate until it returns.
// state.Emit is a shared function type used by both sides.
type Steps interface {
    Initial(context.Context, state.Emit) error
    Next(context.Context, state.View, state.Emit) error
}

type Visited interface {
    Intern(state.View) (id state.ID, fresh bool, err error)
    Lookup(state.ID) (state.View, error)
}
```

Define `state.Emit` as `func(state.ActionID, state.View) error`. Use an explicit initial action marker for seeds. A successful insertion owns a frozen copy. A lookup returns a read-only view valid through the current expansion, including intervening insertions.

Supply separate operations for constraints, initial predicates, invariants, and action properties. Search accepts an optional graph recorder for admitted seeds, vertices and edges. The temporal engine reads the completed graph through its own read-only interface. It never reaches into the frontier or the store's index.

Keep replaceable boundaries around complete operations. Within an expression or hash loop, prefer concrete data and direct calls. Measure dispatch costs and allocations before specializing a boundary. Any faster implementation must pass the same contract tests.

The evaluator owns the current frame and temporary storage. For a disjunction or bounded existential, save the assignment position, explore one choice, and undo its assignments before trying another. Propagate cancellation and callback failures immediately.

A false guard ends one branch. A satisfied initial or next-state branch that leaves variables unassigned is an input error. Stop before filtering the candidate and identify the missing variables and source. This rule applies even with deadlock checking disabled.

The compiler tracks operators with observable effects, including `PrintT`. Preserve evaluation order, lazy branches, and the number of observable calls. Evaluate a demanded argument once within its binding. Never cache effects across separate calls or replay them speculatively.

Keep model events distinct from diagnostics and verdicts in one result. The application collects owned, ordered spellings before scratch reuse. The reporter counts encoded bytes for the 8 MiB limit and renders the events separately in text or under `values` in JSON.

#### Configuration queries and startup registers

The compiler resolves supported fields of `TLCGet("config")` from the single-worker breadth-first engine and the model's effective deadlock setting. It checks the resolved TLC operator before substituting a field. An unsupported query cannot silently become a partial record.

Numeric `TLCSet` and `TLCGet` calls compile only inside assumptions. Both are effectful so the compiler cannot cache register reads across writes. Each worker allocates its register map on the first write and retains composite values beyond the current predicate's scratch lifetime. Registers never participate in state identity. Allowing search-time writes could change the successors of a state already expanded.

#### Values and state identity

The compiler records [comparison facts](milestones/tuple-comparisons.md) before expansion discards the difference between a named constant and its inline body. After lowering, it joins possible assignments per variable, preserves tuple positions and keeps tentative writes out of the state proof. Expression and action indices use separate tables. Unknown origins stay unknown.

The evaluator uses these facts for directional equality, lookup, repeated assignments and change tests. A fresh set retains evaluation order for a membership probe. A stored singleton compares the probe first. For larger normalized string sets, the worker can sort a temporary copy by TLC token rank and search it with a tuple probe. Workers keep their own tentative assignments and reuse a closed call's set for text probes only after proving the result contains only text. Fairness falls back to checking actual pairs when nested equality could differ from exact identity. Hashes, visited states and trace keys always use exact values.

The [lookup plan](milestones/tuple-lookup.md) uses the same token discovery as rendering. The compiler visits identifiers and numerals first. When visiting quoted literals, it processes the bounds of each set image before its body, including unused definitions. A comparison alone never enables rendering. Bound groups distinguish choices and effects that observe each visit from pure images that can discard iteration order. When ranks are missing, a pure image can still produce a canonical set if no mixed pair requires an ordering decision. A fresh probe needs construction order. Workers sort private copies and leave canonical slices intact.

The [product evaluator](../internal/eval/text_product.go) resolves transparent arguments and selected branches before materializing a domain. It carries normalization across named references. It evaluates factors once in source order, then checks arity and probes each character. An expression fault occurs during preparation. An invalid factor type can matter only when reached. The tuple, sequence and recursive key paths keep their existing rules.

Use compact tagged values in `internal/value`. Store small scalars directly and refer to immutable composite values by handles. New candidates can borrow scratch values from one worker. Promote only the data needed by retained states, witnesses, emitted output or bounded worker-local caches before resetting that scratch space.

The [rendering analysis](milestones/rendering.md) decides separately whether a model needs TLC enumeration order and whether composite spellings can reach `ToString`. Tracked workers use the interpreter and direct temporal edge tests. For [closed calls](milestones/rendering-reuse.md), each worker keys successful calls by compiled site and scalar arguments. It invalidates entries when the pool or its revision changes. A hit returns a scalar or recreates a small plain set in scratch memory. Returning the retained set itself could make two equal occurrences share an identity and bypass a required comparison. Ordered membership, iteration and constructor evaluation retain their usual checks. Scratch entries record constructors, field order and normalization. The pool can tag a retained occurrence with bit 61 and refer back to its canonical word. Hashing, equality, packed rows and visited IDs continue to use the canonical value.

For [selected filters and scalar helpers](milestones/rendering-projections.md), the planner identifies which inputs can affect the result. Each worker compares the full values and their constructor tags at the same site. It reads live recursive arguments before entering a helper and leaves unevaluated arguments alone. A hit returns a scalar or rebuilds a fresh set of fresh scalar pairs. If an input is unavailable, the key exceeds its budget or an identity shortcut could hide a comparison error, the worker skips reuse. Each worker invalidates its tables on a pool change or rollback. It can remember the constructor signature of an immutable occurrence by its full handle. Scratch values can change in place, so the worker always inspects them again. The value pool caches successful TLC rank lookups by text ID and drops those entries when it borrows another string table for display.

Quantified expressions record the last 32 temporary argument saves in shared worker bindings. Each nested evaluation marks its own starting position. Before releasing scratch memory the worker checks which saved values can still refer to that memory. If the history has overflowed, it checks all outer slots.

The [rendering store](../internal/store/rendering.go) wraps the outer store, including `VIEW`. It normalizes the candidate before insertion and saves occurrence data only after the store has chosen the first representative. This avoids speculative metadata on duplicate insertion. A projected edge can carry its own concrete target. A conflicting spelling on an ordinary edge that needs action labels leaves the check incomplete. Traces recover the stored spelling. A separate display pool isolates `ALIAS` evaluation from the search and from other rows. Models without tracking allocate no extra state columns.

Before evaluating a predicate, the worker records the scratch position and the number of arguments it has saved. An argument read for the first time inside the predicate can keep a temporary value alive. If the count changes, check the outer slots for both current and successor values before resetting scratch. Nested `ENABLED` probes share the counter with the enclosing bindings. Derived functions and recursive results need separate lifetime checks on every reset. See the [scratch reuse measurements](../experiments/milestone-6.5/scratch/README.md).

Each worker stores retained composite contents in 4,096-word blocks. Larger values use a separate array. Each stored slice ends at its own capacity. Rollback restores hash chains and discards cached handles before the evaluator can reuse storage. Within the same pool, stable handles identify complete canonical values. Borrowed inputs still require structural equality.

The [value pool](../internal/value/pool.go) stores each payload slice, hash and collision link in `blocks.Compact[entry]`. The payload words stay in separate arrays. The [compact table](../internal/blocks/compact.go) allocates four slots on first use and doubles the first block to 1,024. Each later block adds 1,024 slots without moving earlier records.

Choose the table by how callers keep references. Each type has one owner and starts empty. Never copy a live table.

| If the caller needs | Use | What survives growth |
| --- | --- | --- |
| Small initial allocation or removal from the tail | `blocks.Compact[T]` | Live indices. Borrow a pointer only until the next `Append` or `Pop` on that table. |
| Stable pointers across appends | `blocks.Table[T]` | Both indices and pointers. The table only appends. |

Both tables check `At` against the live count. `Compact.Pop` clears the entire removed record and keeps its slot available for refill. Run `go test -bench . -benchmem ./internal/blocks` to compare append, read and reuse costs. See the [design and measurements](../experiments/milestone-6.5/retention/compact-tables/README.md).

The ordinal in a handle selects the block and slot. Rollback clears decoded relation views and cached canonical handles that refer to discarded entries. Borrowed scratch values remain valid. For each discarded entry, the pool repairs its hash chain and rewinds the active payload when possible before popping the record. A later value can reuse that ordinal. See the [memory and timing comparison](../experiments/milestone-6.5/retention/entry-blocks.md#production-results).

The [value index](../internal/value/index.go) stores one handle per bucket. Each entry links to the next older value in its bucket. Matching requires the full hash, kind and exact contents. At 1.5 entries per bucket, the next insertion doubles the directory and copies the heads. Each insertion then splits one chain until all buckets are active. Lookups use the old bucket for any chain awaiting its split. Both halves preserve insertion order so rollback can remove each discarded value from the head of its chain. See the [VIEW and value index measurements](../experiments/milestone-6.5/retention/storage.md).

For sets of 8 to 128 ordered pairs, the worker can store a two-word bitset. Each bit identifies one complete, interned pair in a worker-local dictionary of up to 128 entries. A separate index groups the pairs by first endpoint. Iteration reconstructs the ordinary sorted set, even if the worker saw its members in a different order. Rollback discards decoded views and positions introduced by discarded values. Sets outside these bounds retain their ordinary representation.

The optimizer recognizes `{y \in D : <<x,y>> \in R}` when the predicate is pure and both `x` and `R` are independent of `y`. The evaluator may filter `D` in order using one row of the index if the relation is already available and all required endpoints have stable identities. Otherwise it evaluates the original predicate. Independent [measurements](../experiments/milestone-6.5/relations/README.md) distinguish storage savings from the time saved by these lookups.

Hash and compare values by TLA+ meaning. A set's construction order cannot affect its identity. Equivalent tuples and functions must agree when they represent the same mapping. Never use raw allocation addresses or worker-local handles as global identities.

`internal/store` uses a hash to find candidates and exact comparison to confirm equality. A collision can cost another comparison. It must never hide a reachable state. Start with compact integer IDs and checked capacity limits. Overflow must stop the check safely.

The [visited-state index](milestones/visited-index.md) keeps one 32-bit word per slot. Zero means empty. At most half the slots hold states. For a power-of-two table, the low bits selected by the table mask therefore fit every one-based state ID. The remaining bits hold a tag from the high bits of the hash. A mismatch skips the row read. A match still requires exact comparison. At 2³² slots or more the tag disappears and every occupied probe compares the row.

Growth reads the unique rows in discovery order and inserts each ID at the first vacancy under the new mask. Recompute the tag for the new table size. Keep the original index available until the rebuild succeeds. Only decoded IDs leave the index, including when probing a frozen packed prefix.

For ordinary composite searches with two to eight variables, [compact storage](../internal/store/compact.go) inspects the first 65,536 distinct states. If their varying bits fit in one word, the store rebuilds the index once in discovery order and checks every ID before switching. The packed word encodes the complete state relative to a fixed base per variable. Each insertion checks every omitted bit. The first value outside the layout freezes the packed prefix. Later states use full rows with IDs continuing after that prefix. A fitting candidate still probes the prefix before entering the suffix. VIEW and symmetry retain their own representations.

A decoded row remains valid across insertions until the next lookup. Temporal labeling copies the source before reading destinations. Trace reconstruction saves the adjacent row and the loop target when it needs them to evaluate `ALIAS` or display projected successors. See the [measurements and fallback tests](../experiments/milestone-6.5/compact-rows/README.md).

This design combines [Manyan's direct hashing and selective encoding](https://github.com/soasme/manyan/blob/v0.23.0/docs/optimizations.md) with [everystate's slot-based execution](https://github.com/mattzcarey/everystate/blob/v0.4.6/ARCHITECTURE.md). Exact comparison costs memory. Measure packed state bytes against shared composite values using the same verdicts, traces, and output.

#### State identity with a view

The binder resolves `VIEW` to a state expression. A variable or tuple of distinct variables uses a slot index. A computed expression uses a separate evaluator sharing the value pool. The store interns the computed key before releasing temporary values. A view cannot be combined with symmetry reduction.

`store.Projected` retains the first complete state for each key for expansion and replay. Each fresh ID addresses a full row in the [same block layout as symmetry representatives](../internal/store/representatives.go). The key store checks both widths before allocating a new block. Merged successors have no fresh ID and keep separate storage.

When temporal checks require an exact graph, each repeated key triggers a comparison of every concrete variable. By default a collision between distinct states stops the check before the graph records the edge. See the [store tests](../internal/store/view_test.go).

For [opt-in temporal checks](development.md#temporal-checks-with-view), the store retains each merged successor before the evaluator resets its scratch space. The graph indexes these exceptions by edge. State predicates and enabledness use the chosen representative. Action occurrences and `ALIAS` use the representative and the actual successor. This includes changes that map back to the same vertex.

Two transitions can share the same source, action and destination view and still satisfy different fairness conditions. Each predecessor records the selected outgoing edge index. Witness validation uses that index to recover the exact transition, including a projected self-loop that supplies a required fairness occurrence. The trace distinguishes a repeated view from a repeated concrete state.

#### Symmetry reduction

The binder resolves the configured symmetry definition. The compiler lowers each term of a union to its generator domain. It uses the ordinary argument bindings for helper calls and keeps `IF` lazy, so the evaluator checks only the selected domains. The empty set contributes no permutations. The evaluator checks disjointness and the permutation budget before search. The CLI selects `store.WithSymmetry` for safety checks and eligible progress proofs. The search interface stays unchanged.

The store indexes one canonical key per orbit. A single renaming applies to every slot, including nested set members, function keys and values. Order atoms by decreasing occurrence count within each group. A renaming preserves the multiset of those counts, so the store only needs to compare exact rows for ties. If counting would expand a large shared value, try all permutations instead.

A [per-store cache](../internal/store/rename_cache.go) reuses renamed immutable subvalues across candidates. Every hit requires the exact retained handle and permutation index. The table has 8,192 slots. A promotion may charge up to 128 words for one node with retained children.

The cumulative budget is 262,144 words including entry charges, excluding the table and index overhead. Eviction never refunds that budget. Promotion precedes the candidate rollback mark. Borrowed keys and temporal image enumeration bypass the cache.

For one sorted group of at least three atoms, the store can [order the atoms directly](../internal/store/symmetry_columns.go). Each field must be independent of the group, a subset of it or a total function on it with independent results. Among atoms with equal counts, compare fields in row order. Place members before nonmembers for subsets and smaller results first for functions. Exchanging two atoms tied on every field leaves the row unchanged.

Unrecognized shapes and rows outside the scratch limits use the usual permutation search. The [comparison](../experiments/milestone-6.5/symmetry/renaming.md) measures both paths.

`Lookup` returns the first concrete state that reached the key. This keeps each trace edge legal and lets action checks inspect actual successors. A quotient edge can connect representatives whose original names differ. Temporal counterexamples therefore still require concrete exploration under `SYMMETRY` ([TLA-015](product.md#tla-015-liveness-traces)).

Each orbit has a four-byte entry in the [representative index](../internal/store/representatives.go). Zero selects the canonical row. A positive entry selects a one-based row in separate blocks of retained words. Only fresh IDs consume index slots. Only a nonidentity winner needs an extra row.

Both sequences use the [state store’s block addressing](../internal/store/store.go). Their blocks grow independently from 16 to 4,096 rows. Existing rows stay in place while the search admits successors. The canonical block bounds the size of any saved block because saved rows never outnumber admitted states. The [measurements](../experiments/milestone-6.5/symmetry/packed.md#production-results) compare memory and lookup costs.

For `<>P`, `[]<>P` and `<>[]P`, `temporal.Progress` tries a sufficient condition for a pass. As in safety reduction, the configured permutations must preserve the transition system, constraints and safety checks. This is a user declaration. Gotla does not establish it.

1. Record whether each orbit has a generated edge to itself. If an admitted edge decreases the discovery ID, restart with the concrete graph. Otherwise the orbit IDs along any infinite behavior are bounded and nondecreasing. The behavior eventually stays in one orbit.
2. After safety exhaustion, `store.Symmetric.Images` supplies each renaming of every representative. The evaluator borrows the row and releases only its own temporary values. Check all goal targets on that row.
3. If any target is false, rule out an infinite suffix there. With no internal edge, only stuttering could keep the behavior there. One enabled changing action under an assumed `WF` or `SF` excludes that suffix. An internal edge may change process identity, so this reasoning cannot exclude a suffix in that orbit.
4. If every remaining suffix satisfies all targets, all three goal forms hold. Otherwise discard the proof and restart with fresh visited states, parents and a full temporal graph. Limits, cancellation and evaluation errors propagate immediately. The search never replays model output. Models with output or sampling bypass the proof.

The proof can reject a valid optimization. For example, an eventuality may already hold in the initial state and fail in the final orbit. The concrete monitor handles that prefix. The [experiment](../experiments/milestone-6.5/temporal-symmetry/README.md) includes a fair cycle that becomes a misleading self-loop under naive reduction.

### 4. Separate transition checks from state discovery

[Invariant planning](../internal/optimize/invariants.go) records the current variables read by each eligible conjunct. [Safety](../internal/safety/invariants.go) can inherit a true result from the parent when every input word is unchanged. For a universal over two keys of the same fixed domain, [the evaluator](../internal/eval/invariants.go) can recheck only pairs affected by changed function entries. It preserves the original iteration order and falls back on unexpected shapes or more than 64 keys. Initial states always take the full state-check path. Unknown dependencies keep their original checks. The [measurements](../experiments/milestone-6.5/interpreter-reuse/README.md) cover each technique separately and in combination.

`internal/search` owns a breadth-first frontier of state IDs. The store assigns consecutive IDs starting at one. A head and a tail identify the queued range without a separate array.

For each fresh state, search appends the predecessor ID and incoming action to the [trace table](../internal/trace/trace.go). State ID `k` owns slot `k-1`. Initial states use predecessor zero. The visited store knows nothing about paths. A repeated destination keeps its first parent. A failing transition to a repeated or excluded destination supplies its actual final step separately.

Each traversal owns one [append-only table](../internal/blocks/table.go) through `trace.Table`. The first append allocates 256 records. Further allocations add 2, 4, 8 and then 16 pages at a time. Only the directory copies pointers during growth. A batch holds at most 32 KiB of eight-byte links and leaves at most 4,095 spare slots. Total memory still grows with the number of states.

Trace reconstruction validates the parent chain and counts its links before filling the result backwards. Successful checks never follow these links. Temporal witnesses use the monitor's walk. The [stable table](../internal/blocks/table.go) preserves parent pointers across every append. See the [trace comparison](../experiments/milestone-6.5/retention/hybrid-blocks/README.md#production-results).

```mermaid
flowchart LR
    A(("0")) --> B(("1"))
    B --> C(("2"))
    C -->|"NoWrap fails"| A
```

The counter in [TLA-011](product.md#tla-011-state-and-action-violations) returns to zero. Its shortest path to zero contains no steps. The evidence for the violation is the path through two followed by the edge back to zero.

The compiler lowers `A \cdot B` to two successor generators and a continuation. The [worker](../internal/eval/composition.go) gives each operand its own tentative assignments and backtracking stack. Each result of `A` supplies the input to `B`. Only complete results of `B` return to the enclosing action, which checks any other conjuncts against the original source and final candidate. The search engine sees a single transition, so [TLA-011](product.md#tla-011-state-and-action-violations) applies to its endpoints.

For each generated successor, keep three decisions separate.

1. **Does a successor exist?** Count generated steps for deadlock detection before filtering or deduplicating them. An implicit temporal stutter cannot mask a deadlock.
2. **Which safety checks apply?** Check action properties even on edges to known states. Evaluate invariants on new states and preserve TLC's checks on candidates excluded by constraints.
3. **What must survive?** Admit only eligible states to the frontier. Temporal runs also save transitions between admitted states, including back edges and self-loops. Copy a rejected candidate if it ends a counterexample.

The [quantified action planner](../internal/optimize/quantified_actions.go) recognizes two variables bound over one constant integer range. It proves that the first controls only the guards and the second controls only the assignments. Each assignment must belong to the same straight-line action. The planner follows named ranges and saved arguments, checks every conditional branch and rejects unknown dependencies. The proof budget is 512 expression visits per candidate, with a shared allowance of 64 times the program expression count.

Only the [search adapter](../internal/eval/quantified_actions.go) can omit duplicate lists of successors. It emits the first successful list immediately and checks each remaining source guard in order. A callback failure stops the entire traversal before any later guard runs. Ordinary `Worker.Next` still emits every list. Search keeps the first discovery order, duplicate edges within the first list and edges from different actions.

The temporal graph can therefore contain fewer parallel edges. Each omitted edge repeats an earlier source, destination, action and set of temporal observations. The label budget applies to the retained graph. Action properties, constraints, effects, sampling, composition, generated fairness observations, symmetry and views prevent this reduction. Recheck this proof before introducing any observer of transition counts or individual bindings.

Use the [TLC successor order](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/tool/Worker.java#L335-L369) as the reference for competing failures. Evaluate constraints before the visited lookup. Check applicable invariants before action properties. Only enqueue a new state once those checks succeed.

For [initial states](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/tool/ModelChecker.java#L1112-L1166), apply state constraints and check invariants and initial predicates. Check initial predicates only on seeds, including excluded seeds. Never run action checks without a predecessor.

### 5. Find fair counterexamples

The [temporal engine](../internal/temporal) checks for an infinite behavior that satisfies the specification and violates a requested property. Build a compact graph only when the bound model requires temporal analysis. Register every admitted initial ID and every reachable vertex, even when it has no outgoing edges.

The [graph](../internal/temporal/graph.go) stores a range of edge indices per vertex and a destination ID and action ID per edge. Vertices and transitions use independent [compact tables](../internal/blocks/compact.go) with 1,024 slots per full block. Record a fresh vertex before borrowing the source vertex. Appending transitions keeps that vertex pointer valid because only the edge table grows. On 64-bit systems the records occupy 16 bytes per vertex and 8 bytes per edge. [Memory measurements](../experiments/milestone-6.5/temporal-memory/README.md) cover both large and small graphs.

The monitor uses `OutDegree` and `Edge` to read a row by local index, even when it crosses a block boundary. Index zero denotes a synthetic stutter. A generated self-loop keeps its own action and any concrete VIEW target. Labels occupy separate arrays indexed by vertex or edge. Reading a row returns views into those arrays without copying the transitions.

The graph reader supplies initial IDs, outgoing transitions, and the facts required by the monitor. Include state predicates, enabledness, and action predicates for real and permitted stuttering steps. The evaluator computes facts after safety exhaustion. A separate assignment frame tests enabledness in the defining module, including abstract variables supplied through an instance. A test can supply them directly without a store or evaluator.

The compiler lowers an optional `ALIAS` separately from search instructions. It shares variable slots and literal IDs. The trace builder supplies the current and successor states to an optional projection callback. Each evaluation uses fresh frames and copies display fields into `result.Trace.Aliases`. Unsupported display operations and evaluation faults stay local to the projection. The concrete witness, property and exit status stay intact.

Keep the graph and read-only state lookup available until analysis and witness reconstruction finish. The result owns its trace values before the run releases the store. No borrowed scratch memory can cross that boundary.

For each remaining temporal obligation, combine the model’s temporal assumptions with the negation of that obligation. Use a generalized Büchi automaton as the monitor. Each acceptance set represents an obligation that a qualifying run must visit infinitely often. Explore pairs of model states and monitor states, including legal stuttering. The same model state can appear with different pending obligations.

Search the reachable product graph for strongly connected components containing an accepting cycle. Require a real cycle, including a self-loop for a singleton. Construct a closed walk that visits every required acceptance set. Reconstruct its prefix in the product graph, since ordinary search parents can lose the monitor history.

The [monitor](../internal/temporal/monitor.go) stores separate predecessor tables before and after a leads-to trigger. The second search avoids the response predicate from the trigger onward. This allows the repeating part to start later. Eventuality checks avoid the target from the initial state.

For recurrence (`[]<>Q`), a counterexample must avoid `Q` throughout its loop. For eventual stability (`<>[]Q`), a counterexample needs just one false state on the loop. The monitor requires an internal edge from such a state alongside the fairness requirements. The walk can cross states satisfying `Q` to meet them. Replay checks the loop independently and ignores any failures confined to the prefix.

For each `<>[][A]_v` assumption, the compiler records an action label required on every loop edge. The evaluator expands finite bindings before labeling. Stutters satisfy every such label. The [monitor](../internal/temporal/monitor.go) permits any edge in the prefix, then requires every label during component search, loop construction and witness validation. This preserves transient steps in [TLA-015](product.md#tla-015-liveness-traces) counterexamples.

For strong fairness, a component with no occurrence can only contain a fair loop where the action stays disabled. Exclude enabled vertices from that suffix and recompute components. They remain available to the prefix. This avoids enumerating every combination of strong fairness assumptions. [Witness replay](../internal/temporal/witness.go) checks the complete walk against the labels before rendering.

Fairness concerns a step satisfying `A` that changes the specified variables. Evaluate enabledness from the action's semantics and occurrence from the state pair. An action label alone cannot establish either condition.

For fairness on the exact resolved next action, the compiler can mark `FullNext` when the subscript contains every variable exactly once. This requires a concrete graph, no quantified or instance binding and consistent assignment kinds across the generator. A changing generated edge then proves occurrence and enabledness. If the first generated edge stutters or the row has no generated edge, run the ordinary enabledness search. Constraints can hide changing successors. Synthetic stutters and concrete self-loops never witness a changing step. Keep the original evaluator instructions for every fallback.

For [matching branches of Next](milestones/fairness-reuse.md), the compiler identifies complete alternatives by resolved declaration, domain and binding. The optimizer excludes filtered or projected searches and plans that can skip branches. The worker maps each emitted assignment to a bit per matching fairness action while its argument is live. The graph records the mask separately from the action ID used for replay.

After exhaustive search, combine masks for all edges with the same source and destination. For example, if A and B both take state 1 to state 2, both edges satisfy both actions. A changing edge also proves enabledness at its source. Self-loops contribute no bits. Keep ordinary predicate evaluation. If a binding is missing, a variable changes type tag or the extra tables exceed their budget, discard the masks and evaluate the entire graph normally.

| Assumption | A repeating behavior that never takes the required step is allowed when… |
| --- | --- |
| Weak fairness | The step is disabled in at least one state of the loop. |
| Strong fairness | The step is disabled in every state of the loop. |

Encode these obligations in the monitor. A single fairness test over an entire component can miss a smaller qualifying loop. Validate the selected prefix and loop against all assumptions and the failed property. The [TLC liveness overview](https://docs.tlapl.us/codebase:liveness) describes the related behavior graph and cycle search.

### 6. Report one result and enforce the resource limits

`cmd/gotla` wires `internal/cli` to the application operations. The check operation owns cancellation, limits, and the final decision. `internal/report` renders the same typed result as text or versioned JSON. Report the distinct state count separately from values the model prints. A trace contains the actual states and source references. Internal IDs stay inside the checker.

| Outcome | Required evidence |
| --- | --- |
| Pass | Exhausted frontier and completed checks for every requested property |
| Violation | Failing check and replayable trace, with a loop for liveness |
| Incomplete | Cancellation, a detected limit, or an unsupported feature and its location when known |
| Input error | Invalid module or configuration and the relevant source location |
| Execution error | Failed operation and available diagnostic |

Keep requested, completed, and pending checks distinct. A validated violation can finish a run early. A write failure must reach the caller even when the normal result destination fails. Reserve a separate process status for that case.

**Budget.** Measure launch through exit and peak resident memory using [TLA-006](product.md#tla-006-performance). Pin the two representative configurations alongside Paxos and EWD840 before running the suite. Run every tool five times on the same Mac with one worker, identical inputs, and identical checks.

Require completed checks and matching verdicts before comparing medians. A missing configuration, failed run, or invalid comparison for gotla or Manyan fails the gate. Record gaps for TLC and everystate separately.

Apply the [TLA-006 limits](product.md#tla-006-performance) independently to each configuration. Compare the difference between wall-time medians in nanoseconds against the smaller of one quarter of Manyan's median and two seconds. Compare peak RSS medians in bytes. The interim ceiling is 2.5 times Manyan’s median on each workload.

Profile parsing, binding, compilation, successor generation, state storage, and temporal analysis separately to explain misses. Phase timings never replace the end-to-end comparison. Check peak memory as soon as the front end can load each benchmark.

**Parallelism.** Start with one worker. If profiles justify parallel search, split a frontier into batches and give each worker private scratch space. Coordinate exact insertion and parent assignment, then advance when the current depth finishes. Keep effectful paths serial until equivalent output is demonstrated. Measure scaling separately from release acceptance.

### 7. Format source and translate PlusCal

`internal/app/formatfile` parses a snapshot, calls `internal/format`, reparses the candidate, and asks `internal/verify` to compare the trees. Only a verified candidate can reach a caller or a file writer. The layout engine can run from a prepared tree without loading the parser, resolver, or evaluator.

The CLI maps preview, check, and write modes onto the same operation. A check compares verified bytes with the original. A write delegates replacement to the file adapter. `internal/pluscal` owns algorithm parsing, compilation, source mappings and Java tree serialization. `internal/translation` holds the generated result, marker ranges and body checksum logic. Only `internal/app/translate` assembles a replacement. The formatter and translator share the snapshot and replacement adapter in `internal/files`.

The internal PlusCal engine has three entry points. `Parse` reads either syntax and retains source spans. `Bind` resolves names and macro invocations into labeled steps. `Compile` returns a generated body and byte ranges relative to that body. Each call owns its mutable data. `Generate` pairs the result with the algorithm checksum. File access, translation markers and user consent stay outside the compiler. The application compares the standalone definitions to the reparsed module, checks each planned action's name and arity, checks for collisions in the primary scope and requires byte equality on a second pass.

The compiler splits a routine at labels. Each block records where execution resumes. Right-hand sides in one simultaneous assignment share a snapshot. Later statements in that action read primed values for variables already written. At a branch join, each path preserves variables written only by its siblings. These rules let the checker explore one transition per atomic action. The emitter keeps conjunctions as ordered lists so positional proof selectors can address individual clauses.

```mermaid
flowchart TD
    A["Parse and protect source regions"] --> B["Choose layout and render"]
    B --> D["Reparse candidate"]
    D --> E{"Structure and protected bytes match?"}
    E -->|Yes| H["Render the reparsed candidate"]
    H --> I{"Byte-identical to the first render?"}
    I -->|Yes| F["Return verified candidate"]
    I -->|No| G
    E -->|No| G["Diagnostic, leave file untouched"]
```

**Why grouping matters.** These expressions use identical tokens. TLC evaluated the first as false and the second as true. Moving the final disjunction changes which list contains it.

```tla
P == \/ /\ FALSE
        /\ \/ FALSE
           \/ TRUE
```

```tla
P == \/ /\ FALSE
        /\ \/ FALSE
     \/ TRUE
```

For [TLA-020](product.md#tla-020-deterministic-and-safe-formatting), make rendering a pure transformation from an immutable tree and its source snapshot to bytes. The formatter builds a document of text, conditional breaks, groups, indentation, alignment and verbatim spans. The layout engine renders that document independently of TLA+ syntax. Traverse in source order, use invocation-local scratch space and measure columns with fixed rules. Choose a flat group when it fits and has no mandatory breaks. Otherwise use its prescribed breaks. Never use map order, timing, terminal settings or incidental editable whitespace to break ties.

Use four spaces per indentation level and a soft 80-column target. Align the bullets of each list as a group. A line can exceed the target to preserve parsing, comments, proof structure, or an indivisible token.

1. Preserve comment text, annotations, and their token anchors. Protect embedded PlusCal, translation markers, generated TLA+, and checksums as byte ranges. Preserve the preamble and everything after the module terminator byte for byte.
2. Render from syntax, retaining original operator spellings and parentheses. Copy protected ranges verbatim. Refuse ambiguous or overlapping boundaries.
3. Reparse the candidate. Compare node kinds, token spellings, grouping, proof structure, comment anchors, and protected bytes while ignoring layout offsets. Reject any unexpected difference.
4. In every mode, render the reparsed candidate tree again and compare the two byte slices exactly. Reject a mismatch even for unchanged input. Only after both checks pass may the operation emit source, report drift or authorize a write. Never iterate until the output stabilizes.

**Permanent formatting harness.** Build it alongside the structural verifier before implementing layout rules. Test the verifier with intentionally altered grouping, comments and protected spans. Inject an oscillating renderer to test second-pass rejection in every mode. Keep reviewed golden outputs independent of the implementation.

Generate whitespace variants and retain only those with equivalent syntax, comment placement, protected content and file conventions for canonicalization checks. Compare bytes across independent processes and scheduler settings. Fuzz malformed bytes and structured inputs, retain minimized regressions and run concurrent tests under the race detector. Benchmark rendering and verification separately.

A shared parser defect can escape runtime checks. Independently parse both sources with SANY and compare TLC behavior under identical configurations for eligible deterministic models. Account for moved source locations and alternative valid witnesses. Keep Java in the development harness. Report corpus size, parse successes, formatting successes, refusals, failures and independent comparison outcomes separately.

| Proposed invocation | File behavior |
| --- | --- |
| `gotla check Spec.tla` | Use the matching configuration and leave all inputs intact. |
| `gotla check Spec.tla --config Large.cfg` | Use the selected configuration without changing either file. |
| `gotla validate Spec.tla` | Parse and resolve the project, report diagnostics, and leave source untouched. |
| `gotla translate Spec.tla` | Preview the translated module without writing it. |
| `gotla translate Spec.tla --check` | Compare the entire verified preview with the saved bytes. |
| `gotla translate Spec.tla --write` | Insert a missing translation or update metadata without changing an existing body. |
| `gotla translate Spec.tla --write --replace` | Allow replacement of the generated body after verification. |
| `gotla fmt Spec.tla` | Print verified source to standard output. |
| `gotla fmt Spec.tla --check` | Report formatting drift for CI and distinguish it from invalid input. |
| `gotla fmt Spec.tla --write` | Replace only the requested file after verification. |

The file adapter performs writes only when the application authorizes them. In write mode, stage verified bytes beside the original, preserve permissions, check that the source still matches the snapshot, then rename. Refuse symbolic links and nonregular targets in write mode. Skip unchanged files. Refuse a detected concurrent edit and clean up temporary output on failure.

A rename prevents readers from seeing a partial file. An unrelated writer could still edit the file between the final comparison and rename. Coordinate cooperating writers with a per-file lock and recommend preview mode when another editor may save concurrently.

For `check`, `load.ForCheck` observes each source snapshot before parsing. The injected PlusCal inspector skips plain modules and records checksum evidence by file and module token. After discovery, `project.Prepare` follows imports from the root to select required modules. If discovery fails, it preserves the original error and any identifiable discrepancies. The check operation copies locations and statuses into the result before search. Neither the search engine nor `validate` depends on PlusCal.

Translation supports both PlusCal syntaxes. Check generated definitions and markers against the reference translator and compare model behavior after translation. Reject missing required translations. Report mismatched or unverifiable metadata in text and JSON and identify the saved TLA+ the checker evaluated. Formatting never repairs stale translations.

### 8–10. Extend the same boundaries

- **Milestone 8.** `internal/simulate` consumes the same successor stream. `internal/trace` validates witnesses. `internal/checkpoint` versions saved state and rejects incompatible models or configurations. Simulation results remain separate from exhaustive verdicts.
- **Milestone 9.** Use the workflow inventory to define adapters for interactive evaluation, XML, typesetting, and distributed checking. Test each format against its consumer before claiming compatibility.
- **Milestone 10.** Run the full inventory through native binaries in clean environments. Record each workflow's inputs, expected behavior, and observed outcome in the compatibility matrix.

## Assumptions validated

The [reproduction notes](../experiments/architecture/probes.md) include the temporary examples, source snippets, and raw memory measurements.

### Isolation is testable before the checker exists

**Confirmed for a temporary Go prototype.** A formatter stub consumed a prepared tree. A discovery function used the same test with a linear store and a map-backed store. Both packages passed their tests and ran their benchmarks with a deliberately broken CLI package. A dependency check detected both direct and indirect imports of the CLI.

The two stores also passed a check for borrowed input and stable views across insertions. The [production search tests](../internal/search/search_test.go) now exercise the boundary. The [integrated benchmarks](../experiments/milestone-4.5/interpreter-results.md) include the production store.

### Memory can rule out a front end before exploration

**Refuted for the full Go SANY loader.** A development probe loaded and semantically checked the public roots using [tlago v0.1.10](https://github.com/glycerine/tlago/tree/v0.1.10). It called `LoadSanySpec` and `CheckSpec` and exited before model exploration. Manyan completed the corresponding checks with substantially less peak resident memory.

| Public configuration | Manyan 0.23.0 full check | Historical ceiling (110%) | Go SANY load and semantic checks only |
| --- | ---: | ---: | ---: |
| MCPaxosTiny | 7,440 KiB | 8,184 KiB | 135,840 KiB |
| EWD840 | 4,560 KiB | 5,016 KiB | 36,496 KiB |

These are median process peaks over five fresh launches on an Apple M4 Max running macOS 26.5.1. The probe used Go 1.27.5. The macOS `time -l` measurement reports maximum resident set size in bytes. Divide by 1,024 for KiB. Manyan used one worker and the public inputs from TLA-006. The stages differ, so these measurements only test whether the loader alone fits the observed budget.

The [syntax-only API](https://github.com/glycerine/tlago/blob/v0.1.10/sany_parser.go#L47-L58) also exceeded both ceilings in isolation. A Go probe called `ParseSanySyntax` on each root without loading imports. Median peaks over five launches were 19,280 KiB for MCPaxos and 19,728 KiB for EWD840. These numbers include package initialization. They leave open the cost of reusing individual scanner routines.

**Partial for the proposed representation.** A separate Go process read the three EWD840 source files and touched a 12-byte record per three input bytes. Its median peak was 4,336 KiB over five launches. That leaves only 680 KiB against this observed ceiling. The allocation experiment omits parsing, execution, and the graph.

If loading alone exceeds the limit, measure startup, retained source, and temporary allocations separately before expanding coverage. If the smallest working checker still exceeds it, revisit representation and runtime costs before adopting more optimizations. Keep the approved thresholds unchanged.

### Syntax must retain grouping and source bytes

**Confirmed for the layout example.** TLC 2.19 distinguished the two expressions in step 7. A token-only equivalence check would have accepted a change in meaning. The [Go SANY scanner](https://github.com/glycerine/tlago/blob/v0.1.10/sany_token_manager.go#L255-L262) skips whitespace, while its [module representation](https://github.com/glycerine/tlago/blob/v0.1.10/ast.go#L23-L44) retains the original source. Round-trip tests must cover both structure and bytes.

### Discovery alone cannot drive property checks

**Confirmed for the tested cases.** TLC 2.19 reported the counter's action violation on the return to zero. A second probe started at zero, incremented by one, and constrained exploration to `x < 1`. TLC retained one distinct state and reported no deadlock. Separate runs still detected an invariant violation at one and an action violation on that transition.

TLC rejected a two-variable successor that assigned only one variable, even with deadlock checks disabled. Keep that case separate from a model whose guards allow no transition.

**Confirmed for a composite property.** A Boolean example checked an initial predicate, a next-state condition, and weak fairness under one property name. The matching model passed. Independent changes produced an initial violation, a transition violation, and a stuttering counterexample when the specification dropped its fairness assumption.

**Partial for temporal coverage.** TLC reproduced all six verdicts in [TLA-013](product.md#tla-013-progress-under-fairness-assumptions). The alternating example with weak fairness repeated two clock states. The stronger assumption excluded that loop. These observations establish expected behavior for the examples.

A separate model started with a false Boolean, disabled deadlock checks, and had no explicit successor. TLC refuted eventual truth by stuttering forever in the initial state. A graph built solely from explicit edges would lose that state.

## Project conventions to follow

- [README.md:5](../README.md) describes a documentation-only project. At `d478bc0` there are no Go callers, package manifest, task runner, test framework, mocks, or CI workflows. Step 1 establishes the test harness.
- [docs/product.md:36–40](product.md#rules-for-every-check) requires exhaustive passes and unchanged inputs. Steps 2–7 separate reading, checking, and explicit writing.
- [Implementation plan, milestone 3](plan.md#3-check-safety-and-measure-the-first-working-model) calls for early single-worker measurements. Steps 1, 3, and 6 keep the same process boundary.
- [Implementation plan, milestone 7](plan.md#7-support-linux-formatting-and-pluscal-translation) places formatting in milestone 7. Steps 2 and 7 share syntax tests.
- The [illustrated discussion](../go-tla-architecture.pdf), pages 3–4 and 10–12, sketches the package boundaries and CLI. Steps 2–7 refine those contracts. The [development guide](development.md#check-a-change) lists the required local checks.
- The initial CLI has no server, database migrations, remote execution service, or background jobs. It needs no ports or deployment conventions.

## Test plan

### Component tests and benchmarks

Every critical package ships with independently runnable correctness tests and Go benchmarks in the same milestone as its implementation. Use package-local `*_test.go` files and small deterministic inputs. Build inputs directly at the boundary under test. Keep cross-package pipelines and reference tools in separate integration suites.

| Component | Isolated correctness test | Timed operation and workload |
| --- | --- | --- |
| Scanner and parser | Source bytes with comments, proof syntax and nested lists | Scan bytes and parse modules separately. Report bytes per second. |
| Loader and resolver | In-memory imports, cycles, shadowing and substitutions | Load a fixed module graph with fake reads. Resolve prebuilt trees separately. |
| Configuration and binding | Overrides, missing constants, composite obligations | Parse configuration bytes. Bind prepared settings to a resolved project separately. |
| Compiler | Hand-built models with known slots and source maps | Lower a bound model and report time per instruction produced. |
| Values and evaluator | Equal representations, branch rollback, unassigned variables and effects | Hash and compare values. Enumerate successors of a prepared program with a counting callback. |
| State store | Forced collisions, mutations of borrowed input and duplicate states | Measure new insertions, existing lookups, and mixed loads separately. Track retained bytes per state. |
| Safety checks and search | Scripted graphs with excluded seeds, initial-only predicates, failing transitions, cycles, deadlocks and cancellation | Time predicate checks on state pairs and exploration with scripted successors separately. Report transitions per second. |
| Temporal analysis | Hand-built graphs with fair and unfair subcycles | Build a monitor and search a prepared product graph separately. Vary graph density. |
| Trace and reporting | Known parent chains, loops, source spans and all five outcomes | Reconstruct a trace, then render prepared results in separate benchmarks. |
| Layout and verification | Prepared trees, protected regions and candidates with changed grouping | Render a tree. Compare two prepared trees separately. Measure bytes per second. |
| PlusCal | Both syntaxes, checksums, generated definitions and mappings | Parse, bind and compile a prepared recursive algorithm independently. |

CI runs package tests and checks that each critical package exposes a runnable benchmark. Record the expected tests, benchmarks, and workloads per package in the test harness. Fail on missing entries, skipped checks, or a benchmark filter that matches nothing.

Run the complete benchmark suite on a controlled host for comparisons. Keep quick CI runs separate from measured baselines. These commands illustrate independent runs once the packages exist.

```sh
go test ./internal/format
go test -run '^$' -bench . -benchmem ./internal/parser
go test -run '^$' -bench . -benchmem ./internal/search
```

Keep fixture construction and unrelated setup outside the timed loop. Reset mutable state between trials so an insertion benchmark cannot turn into a lookup benchmark. Consume outputs and check expected work counts to detect skipped work.

Record time, allocated bytes, and allocations per operation alongside workload size, Go version, hardware, and revision. Compare repeated samples against the same workload on the base revision. Investigate regressions before merging. Allocation totals and retained memory measure different costs. Neither replaces whole-process peak memory in TLA-006.

### Integration and release tests

| Level | Scenarios | Failure signal |
| --- | --- | --- |
| Unit | Token gaps, tabs, Unicode, CRLF, nested lists, substitutions, rollback, value equality, deliberately identical hashes | Lost bytes, wrong binding, leaked assignments, or merged unequal states |
| Integration | Configuration overrides, false assumptions, incomplete assignments, disabled deadlocks, excluded successors, duplicate destinations, cancellation and failed output | Different obligations, verdicts, output, or trace |
| Model output | Repeat TLA-010 and independently compare the distinct count with three and the unique printed values with `{0, 1, 2}` | Either measurement differs, even if the other matches |
| Temporal | Isolated root with legal stuttering, alternating enabledness, fair subcycles, self-loops and independent enumeration on tiny graphs | Missing witness, unfair loop, or false violation |
| Authoring | Validate broken imports, translate both syntaxes, check missing translations and mismatched metadata | Incorrect diagnostics, unidentified checked source, or behavior differing from the reference translation |
| Formatting | Preambles, trailing text, comments, annotations, proofs, PlusCal, invalid sources, repeated formatting, symbolic links, competing edits and write failures | Changed grouping, bytes in protected regions, second-pass drift, or damaged file |
| End to end | Original projects on clean macOS, human and CI results, five-run comparisons, manual Linux checks in milestone 7 | Changed inputs, missing verdicts, invalid witnesses, or a missed resource limit |
| Manual | Inspect a failing transition and loop against source, then review formatter diffs for a proof-heavy module | A reader cannot locate the failure or explain an edit |

Keep independent expected outcomes for hand-built examples. Differential tests alone could allow two implementations to agree on the same mistake. A replay check must evaluate each step and property independently of the stored action label.

## Risks and mitigations

- **Language coverage.** A new parser can reject valid modules. Compare against pinned SANY results and minimize each mismatch into a regression test.
- **Memory growth.** Composite values, product graphs, and caches can dominate state storage. Track each separately, bound optional caches, and report detected exhaustion as incomplete.
- **Hidden work.** A small expression can enumerate an enormous set. Check cancellation during enumeration and cycle search. Never report a partial traversal as a pass.
- **Source integrity.** The formatter and parser can share a mistake. Independently parse formatted fixtures, compare TLC behavior, and keep writes opt-in.
- **Untrusted inputs.** Limit recursive expansion, detect import cycles, and keep module loading local. Never execute Java overrides or model-provided host commands implicitly.

## Counterfactual

**Modularity check.** A CLI rename must leave formatter tests and benchmarks runnable in isolation. A store replacement must pass the same discovery tests without edits to search. A new critical stage needs an explicit dependency rule, contract tests, and its own benchmark before its milestone can close.

**Confirmed with gaps.** Every acceptance criterion has a planned verification step. The temporal suite passes. Under the [interim ceiling](../experiments/milestone-6/probes.md#interim-memory-limit), all four recorded workloads fit their memory budgets. The [prerelease comparison](../experiments/milestone-6/results.md) met all eight numerical limits. Quiet-host confirmation, clean-Mac checks and broader language coverage remain open.

| Product criteria | Design steps | Evidence required |
| --- | --- | --- |
| TLA-001, TLA-008, TLA-018 | 2, 6 | Unmodified files, correct configuration selection, located diagnostics |
| TLA-002, TLA-010, TLA-011, TLA-012, TLA-014 | 1, 3, 4 | Matching verdicts, model output, and valid safety traces |
| TLA-003, TLA-004, TLA-009, TLA-016 | 3, 6 | Native local and CI runs with all five outcomes |
| TLA-005, TLA-019, TLA-020 | 2, 7 | Deterministic and idempotent formatting, protected regions, equivalent translations, and read-only previews |
| TLA-006 | 1, 3, 6 | Both medians within budget for every configuration |
| TLA-007 | 8–10 | Consumer-verified workflow inventory |
| TLA-013, TLA-015, TLA-017 | 2, 5, 7 | Fair cycles and stuttering on saved translations before translation ships |

## Approved decisions

- **First release.** Keep the Go toolchain’s ad hoc signature for Apple Silicon in v0. Defer Developer ID signing and notarization. Publish the ZIP with SHA-256 checksums on GitHub Releases. Retain Intel CI package checks.

- **Front end.** Build a native Go parser and semantic analyzer for gotla. Use SANY as a development reference.
- **Formatting.** Use one style with four spaces per indentation level and a soft 80-column target. Preserve meaning and protected text when a line must run longer.
- **CLI.** Name the executable `gotla`. Formatting and translation preview their results by default. Writing to the source file requires an explicit request.
- **Milestone 2 commands.** Expose `gotla validate` for configuration-free project validation and `gotla check` for configured models. The [safety checker](../experiments/milestone-4/results.md) runs the supported fragment and reports an incomplete result on deferred requests.
