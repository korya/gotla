# Milestone 4 experiments

A safety check sometimes needs the transition that search would discard. The pinned TLC run also distinguishes repeated effects from repeated references to one argument. Both results change what the [blueprint](../../docs/milestones/milestone-4.md) must test.

## Baseline and method

I ran these experiments on macOS arm64 on December 14, 2026 at `5740144`. The unfiltered local command in [acceptance](../../docs/acceptance.md#run-a-candidate) returned exit 1 with 38/82 native trials passing. All numbers below for new verdicts come from TLC unless the experiment explicitly names Go.

Use the [reference setup](../../docs/development.md#run-public-references) and the [tool pins](../../testdata/tools.json). The jar from release v1.7.4 identifies itself as TLC2 Version 2.19, revision `5a47802`. Each run used a fresh directory with copies of the original modules and configuration. I used the one-worker invocation from `internal/conformance/adapter/prepare.go:21-33`. No Java installation was necessary.

| Original case | TLC result | Evidence to check |
| --- | --- | --- |
| Counter-NoWrap, Counter-Combined | Action violation, exit 13 | NoWrap on `0 → 1 → 2 → 0` |
| Counter-Report | Pass, exit 0 | Four generated, three distinct. Output `0, 1, 2` |
| Clip-Clip | Pass | Two generated, one distinct. No deadlock |
| Clip-Invariant | Invariant violation, exit 12 | Small on `0 → 1` |
| Clip-Action | Action violation | Stay on `0 → 1` |
| UseLimit-UseLimit, UseLimit-Override | Pass | Three and four distinct states respectively |
| Choices-Choices | Pass | Nine generated, four distinct |
| Values-Values | Pass | Four generated, three distinct |
| MCPaxos-MCPaxosTiny | Pass | 23,563 generated, 3,921 distinct, empty queue |

Use TLC exit codes only to interpret its logs. The native [CLI contract](../../docs/acceptance.md#provisional-cli-contract) uses exit 1 for both violations. Generated counts help diagnose duplicate handling. The acceptance contract compares distinct counts on passes.

## Differential examples

Start a new `Probe.tla` for each row. Add definitions before the closing delimiter. Use `INIT Init` and `NEXT Next` in `Probe.cfg` with the indicated directives. Run the jar in the staged directory with `-workers 1 -config Probe.cfg Probe`. Replace definitions where specified.

```tla
---- MODULE Probe ----
EXTENDS Naturals, TLC
VARIABLE x
Init == x = 0
Next == x' = (x+1) % 3
Stay == [][x'=x]_x
Small == x < 1
Limit == x' < 1
Log == PrintT(x)
====
```

| Configuration or variation | Observed behavior |
| --- | --- |
| `ACTION_CONSTRAINT Limit` | One distinct state, pass. A filtered step still enables Next. |
| Also request `PROPERTY Stay` | Stay fails on the excluded edge `0 → 1`. |
| `CONSTRAINT Small`, `INVARIANT Small` and `PROPERTY Stay` | Small fails first on that same edge. |
| `CONSTRAINT Small` and `INVARIANT Log` | Prints `0, 1` with one distinct state. |
| Same, starting at `x = 1` | Prints `1` with zero distinct states. Replacing Log with Small fails at that seed. |
| `PROPERTY Stay` with `Init == x \in {0,1}` and `Next == x'=0` | The witness starts at 1 and ends at the known seed 0. |
| `PROPERTY A` with `A == [][y'=0]_x` | With both variables initially zero and `Next == x'=x /\ y'=1`, the two-state model passes. Declare both variables. |
| `PROPERTY Ref` with `Ref == [][V'=V]_V` and `V == x % 2` | The projected expression changes and the property fails. |
| `PROPERTY P` with `P == [][TRUE]_(1 \div 0)` | Pass. A true action skips the subscript expression. |

### What counts as a model event

Use `INVARIANT H` unless indicated. Sequences below show events in observation order. Preserve this order during execution. Only the TLA-010 comparison sorts and removes duplicates.

| Definition or variation | Observed events |
| --- | --- |
| `H == PrintT(x) /\ PrintT(x)` or `H == Log /\ Log` | `0, 0, 1, 1, 2, 2` |
| `H == IF TRUE THEN PrintT(x) ELSE PrintT(10)` | `0, 1, 2` |
| `Twice(p) == p /\ p` and `H == Twice(PrintT(x))` | `0, 1, 2` |
| `Ignore(v) == TRUE` and `H == Ignore(PrintT(x))` | None |
| `Use(a,b) == b /\ a` and `H == Use(PrintT(x),PrintT(x+10))` | `10, 0, 11, 1, 12, 2` |
| `H == LET Y == PrintT(x) IN Y /\ Y` | `0, 1, 2` |
| `H == PrintT(42)` | One `42` for the constant invariant |
| `H == PrintT(x) /\ x<2` | `0, 1, 2` before the violation |
| `Next == x'=1 \/ x'=1`, `INVARIANT Log` and `PROPERTY Step` with `Step == [][PrintT(<<x,x'>>)]_x` | `0`, `1`, twice `<<0,1>>`, twice `<<1,1>>` |
| `Next == x'=x` and `PROPERTY Step` with `Step == [][PrintT(x) /\ x'=1]_x` | One `0`. The action runs even on a stuttering edge. |

I also inserted `ASSUME PrintT(41)` before the variable declaration and requested `INVARIANT Log`. TLC printed `41, 0, 1, 2`. Changing the assumption to `PrintT(41) /\ (1=2)` printed only `41` and failed before enumeration.

The result rules out both eager argument evaluation and textual expansion of repeated arguments. Preserve a binding's first evaluation in its own frame. Separate calls to a named operator still have separate effects. A cache shared across calls changes the output.

### Value and substitution checks

- TLC accepted `<<1,2>> = [i \in 1..2 |-> i]`, `[a |-> 1] = [i \in {"a"} |-> 1]` and `{} = 1..0`. It also accepted equality of the empty tuple and an empty function.
- Use `Init == x \in {<<1,2>>, [i \in 1..2 |-> i]}` with `Next == UNCHANGED x`. TLC found one distinct state and printed one tuple under Log.
- For `r == [a |-> 0]`, `[r EXCEPT !.a = @ + 1, !.a = @ + 1].a` equaled 2. The second update saw the first.
- `PrintT(CHOOSE y \in {3,1,2} : y>x)` printed `1, 2, 3`. Test stable selection independently of insertion order.

I also ran a Go probe against the actual `store.New(ctx, 1, 2)` from `internal/store/store.go:28-33`. I sorted and compacted each integer set and used the spare low-bit tag for an experimental handle. One version assigned a new handle per construction. The other reused a handle after full slice equality. I overwrote each input buffer after insertion and checked retained contents through `Lookup`.

| Input | New handle each time | Exact canonical handle |
| --- | --- | --- |
| `{2,1,2}` | ID 1 | ID 1 |
| `{1,2}` | ID 2 | ID 1 |
| `{3}` | State limit | ID 2 |
| `{3,3}` | State limit | ID 2 |

This confirms that the row store can stay unchanged if it receives canonical words. The linear experiment establishes correctness for this example only. It provides no performance evidence for nested values, indexing or promotion under load.

## Overrides and projections

Using the counter in Probe, I added the following definitions. I ran each configuration separately.

```tla
H == x<1
K == x<3
A == [][x'>=x]_x
B == [][x'<=2]_x
P == Init /\ A
P2 == Init /\ B
Both == A /\ B
Inc == \E y \in 0..2 : y = x' /\ UNCHANGED (x % 1)
Inv == [][Inc]_x
```

| Settings in addition to Init and Next | TLC result |
| --- | --- |
| `CONSTANT H <- K` and `INVARIANT H` | Pass |
| `CONSTANT A <- B` and `PROPERTY A` | Pass |
| `CONSTANT A <- B` and `PROPERTY P` | Pass through the nested alias |
| `CONSTANT P <- P2` and `PROPERTY P` | Pass through the replaced root |
| `PROPERTY Both` without replacements | Violation of inner A on wraparound |
| `PROPERTY Inv` | Pass. Changing `x % 1` to `x % 2` fails on the first step. |

Replacement must precede classification of the selected expression. The last pair checks read-only existential evaluation and `UNCHANGED` on a derived expression.

## Which workloads belong here

I walked bound expressions starting from behavior, assumptions, constraints, replacements and requested checks. I followed resolved definitions, instance bindings and children, including branches that may never execute. This conservative inventory guides implementation. An unchanged end-to-end run must decide compatibility.

The [Paxos inputs](../../testdata/suites/public.json) require model values, a global override and an override scoped to Voting. In the pinned `Paxos.tla:274-284`, `votes` is a derived function passed through an implicit instance substitution. The action in `Voting.tla:218-234` primes it. Looking up a primed variable slot alone cannot check that refinement. The [reviewed bindings](../../testdata/frontend/public.json) also split one configured property into initial and action parts.

Paxos and both external configurations have safety obligations only. EWD840 requires temporal checks and fairness. The external inputs, configurations, facts and captures stay outside the repository. The implementation must cover finite comprehensions, products, function spaces, bounded choice and conditional expressions beyond the small local cases.

## Memory cost of output

The JSON size alone understates the cost of storing a Go string header per event. I tested the proposed budget with the shortest ordinary spelling, a counter printing the integer zero. A JSON array with N such entries uses `4N + 1` bytes. The largest array within 8 MiB holds 2,097,151 events and occupies 8,388,605 bytes.

I ran three fresh Go 1.27.5 arm64 processes per layout. Each process appended the same literal to a growing string slice and kept it live while building the alternative. I sampled `runtime.MemStats.HeapAlloc` after collection between phases and took the median delta. The chunked versions used 32 KiB blocks and `jsontext.AppendQuote` as in `internal/report/report.go:69-106`.

| Layout | Median live heap increase |
| --- | ---: |
| Growing `[]string` sharing one literal, first series | 34,744,112 bytes |
| Encoded events with separators | 8,396,832 bytes |
| Growing `[]string` sharing one literal, second series | 34,749,224 bytes |
| Single-line spellings with one newline per event | 4,198,400 bytes |

The three heap deltas for encoded blocks were 8,402,120, 8,396,816 and 8,396,832 bytes. The single-line blocks used 4,198,400, 4,198,400 and 4,198,416 bytes. The first string slice series used 34,733,344, 34,744,112 and 34,754,656 bytes. The second used 34,744,032, 34,749,224 and 34,759,960 bytes.

This experiment compares storage for one repeated value. It excludes the checker, scratch space, final rendering and peak process RSS. Real events can be much larger. Keep the JSON contract independent of internal layout and test escaped values across block boundaries. The proposed 8 MiB threshold remains a product choice.
