# Finite-space feasibility checks

On 2026-12-18, all three original inputs stopped at `unsupported:function space size` on `cfe2e34`. See the [implementation results](results.md) for the unchanged models. These probes test the [design](../../../docs/milestones/finite-spaces.md). They leave the [compatibility count](../reassessment/README.md) unchanged.

## Controls

Use the [original staging and commands](../reassessment/README.md#reproduction) with commit `cfe2e34` and Go 1.27.5 on Apple Silicon. Use separate scratch directories for changed inputs. Keep every configuration entry unless a substitution appears below.

Run checks with one worker. The TLC controls used `-Xmx1g` and a 50-second deadline. The 3,000-bean generator and full CarTalk overlay used `GOMEMLIMIT=2GiB`. Other gotla probes used `1GiB`.

| Control | Result |
| --- | --- |
| Unmodified CoffeeCan100Beans | gotla and TLC 2.19 passed with 5,150 distinct states. |
| CoffeeCan1000Beans and CoffeeCan3000Beans | gotla exited 2 at `CoffeeCan.tla:47:8`. |
| CarTalkPuzzle Toolbox Model_3 | gotla exited 2 at `CarTalkPuzzle.tla:65:17`. |
| Model_3 with `(N,P)` changed to `(4,2)` or `(13,3)` in `MC.tla` | Both tools passed with zero states. Each printed the corresponding singleton solution below. |
| Model_3 with `(40,4)` | gotla exited 2 at the same function-space limit. TLC passed twice with zero states and the same single output event. |

A one-state invariant isolated the missing membership path. Set `CHECK_DEADLOCK FALSE` and check `INVARIANT Inv`. Use `Init == x = candidate`, `Next == UNCHANGED x` and `Inv == x \in D`. Repeat with `x \in {z \in D : predicate}` and a separate definition naming that filter.

| Candidate | Domain `D` | Predicate |
| --- | --- | --- |
| `[a \|-> 1, b \|-> 0]` | `[a : 0..3000, b : 0..3000]` | `z.a + z.b \in 1..3000` |
| `<<1, 2, 3, 4, 5>>` | `[1..5 -> 1..121]` | `z[1] = 1` |

Both direct probes passed. All four filtered probes returned `unsupported:function space size`.

## Compiled instructions

In a separate diagnostic build, inspect `code.Flow` before `code.Next` and follow each filter's bound domain in `New` at `internal/eval/eval.go:62`. CoffeeCan1000Beans starts with `Each → Bind → Emit`. Its initializer filters a `Fixed` record space. The type invariant uses `Contains` directly on a record space.

In the named function membership probe, `Fixed` wraps both the filter and its domain. CarTalkPuzzle has no initial action. Its inner filter ranges directly over a function space. Its outer filter consumes the cached inner set through `Fixed`.

To isolate recursion depth, use CarTalkPuzzle's recursive `Sum` in the one-state control with `x = 1`. Check `Sum([i \in 1..256 |-> 1], 1..256) = 256` as the invariant. It passed. Changing all three occurrences of 256 to 257 returned `unsupported:recursion depth`. The initial call consumes no recursive frame.

## CoffeeCan

In a temporary copy, replace only `Init` with the following bounded generator.

```tla
Init == \E b \in 0..MaxBeanCount :
            \E w \in 0..(MaxBeanCount-b) :
                b+w > 0 /\ can = [black |-> b, white |-> w]
```

The candidate pairs have exactly the same positive totals as the original filter. Each total `t` admits `t+1` pairs. All transitions preserve the bounds and decrease the total by one or stutter. All reachable states are consequently initial states. White parity stays fixed. Weak fairness prevents perpetual stuttering above one bean because a changing move is always enabled there.

| Bound | Full record space | Expected and observed distinct states | Result |
| ---: | ---: | ---: | --- |
| 100 | 10,201 | 5,150 | Pass |
| 1,000 | 1,002,001 | 501,500 | Pass |
| 3,000 | 9,006,001 | 4,504,500 | Pass |

The eager record constructor charges one unit per field of every mapping in the full space (`internal/eval/sets.go:258`). At 1,000 beans the 1,002,001 records cost 2,004,002 units, exceeding the 1,048,576 limit.

The checker completed `EventuallyTerminates`, `MonotonicDecrease`, `LoopInvariant`, `TerminationHypothesis`, `TypeInvariant` and deadlock checking. Both larger probes returned `state-limit` with `--max-states 5`. The 3,000-bean probe took 14.369 seconds elapsed and 14.790 CPU seconds, with 1,824.58 MiB peak RSS. This includes the temporal graph and all initial states.

## CarTalkPuzzle

A temporary Go overlay replaced candidate generation inside `internal/eval/filter.go` for this one experiment. It assumed five keys and 121 values. It bypassed the raw product guard and used this recurrence instead of looping over ranks. The production compiler still needs to prove the predicate and enforce budgets.

```text
visit(prefix, remaining):
    k = 5 - length(prefix)
    if k == 0: emit prefix and return
    lower = last(prefix) or 1
    if k == 1: lower = remaining
    for d from lower through floor(remaining / k):
        visit(prefix followed by d, remaining - d)
```

Start with an empty prefix and 121 remaining. Each recursive choice leaves enough for every later value to be at least that choice. At each leaf allocate the ordinary mapping and run the original filter. Keep its accepted mappings in canonical order. Evaluate the unchanged outer `IsSolution` and `ASSUME PrintT`.

The filter accepted all 80,631 leaves. The run took 60.161 seconds elapsed and 59.797 CPU seconds, with 38.89 MiB peak RSS. This single run and the CoffeeCan timings measure feasibility. They cannot establish a speedup.

The model passed with zero states and exactly one output event.

```text
<<"$!@$!@$!@$!@$!", {<<1, 3, 9, 27, 81>>}>>
```

For the proposed CI case, repeat the overlay with four keys and 40 values. The raw product is 2,560,000. The overlay accepted 478 leaves and matched both TLC runs on the reduced input. All three emitted exactly one event.

```text
<<"$!@$!@$!@$!@$!", {<<1, 3, 9, 27>>}>>
```

## Independent calculation

Run `python3 -B experiments/milestone-6.5/finite-spaces/oracle.py` from the repository root. The [calculation](oracle.py) uses no checker output. It compares the narrowed record iterator with exhaustive enumeration for all 117,649 choices of six endpoints from −3 to 3, including empty ranges. Every pair and its position agreed.

For CarTalkPuzzle it enumerates nondecreasing prefixes using combinations with replacement and derives the last part by subtraction. A separate integer partition recurrence checks the count. Comparing consecutive tuples in lexicographic order counts distinct prefixes, including the empty root and the leaves.

Each piece can contribute its weight, its negative or zero to a difference. A bit set tracks every attainable difference. Symmetry and the empty choice make coverage of `-N..N` equivalent to representing every weight from one through `N`.

| N | P | Partitions | Prefixes | Only solution |
| ---: | ---: | ---: | ---: | --- |
| 4 | 2 | 2 | 5 | `<<1, 3>>` |
| 13 | 3 | 14 | 33 | `<<1, 3, 9>>` |
| 40 | 4 | 478 | 1,034 | `<<1, 3, 9, 27>>` |
| 121 | 5 | 80,631 | 166,755 | `<<1, 3, 9, 27, 81>>` |
