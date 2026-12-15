# Milestone 5 experiments

A fair action can be enabled even when no retained edge takes it. The [blueprint](../../docs/milestones/milestone-5.md) therefore separates enabledness from occurrence. A second experiment showed why a progress request and the start of a fair loop need separate positions.

## Reference runs

On December 15, 2026, I built `f8fb0df` with Go 1.27.5 on macOS arm64. The [public acceptance command](../../docs/acceptance.md#run-a-candidate) reproduced the gap.

```text
60/86 native trials passed (suite public, filter "")
```

I ran the 13 deferred configurations and both other Switch checks with TLC 2.19, revision `5a47802`. Each used a fresh directory and one worker. I checked the jar and runtime against [their hashes](../../testdata/tools.json). Use [the public setup](../../docs/development.md#run-public-references) and the arguments in `internal/conformance/adapter/prepare.go:21-33`.

| Configuration | TLC result | Evidence |
| --- | --- | --- |
| Progress, always ready | Base fails. Weak and Strong pass. | Four distinct states. The failure repeats the two turns. |
| Progress, alternating | Base and Weak fail. Strong passes. | Four distinct states. Both failures return to state 1 via Tick. |
| Mixed, Correct | Pass | Two distinct states |
| Mixed, WrongStart and WrongStep | Initial and action failures respectively | Both fail before a temporal verdict. |
| Mixed, NoFair | Temporal failure of Correct | Stutter at the initial state. |
| Quiet | Temporal failure of Progress | One state, no explicit successor |
| Switch, Pass.cfg and Switch.cfg | Boolean invariant passes. NeverSet fails. | Two states, including the assignment |
| Switch, Stutter | Temporal failure of Termination | Stutter before the assignment. |
| EWD840 | Pass | 192 initial states, 2,001 generated, 302 distinct, two temporal branches |

## Fair actions outside the graph

Use this model with `SPECIFICATION Behavior` and `PROPERTY P`. Replace the indicated definitions for each independent experiment.

```tla
---- MODULE Probe ----
VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x
Limit == ~x
A == ~x /\ x' = TRUE
Behavior == Spec
P == WF_x(A)
====
```

| Variation | TLC result | What the implementation must preserve |
| --- | --- | --- |
| Replace Next with `x'=x` | Temporal violation | A can change x even though Next never does. |
| Add `CONSTRAINT Limit` | Temporal violation | The only changing successor falls outside the constraint. |
| Keep Limit, assume `Spec /\ WF_x(A)`, check `<>x` | Pass, one distinct state | The remaining stutter violates the assumption. No fair counterexample exists. |
| Remove Limit from the previous row | Pass, two distinct states | The real step satisfies A even though Next has a different name. |
| Use `INIT Init` and `NEXT Next` instead of the specification, check `<>x` | Temporal violation | The initial state may stutter. |
| Set Next to `IF x THEN x'=x ELSE x'=TRUE`, assume `Spec /\ SF_x(A)`, check `~x ~> FALSE` | Temporal violation | Start false, advance to true, repeat true. The trigger precedes the permanently disabled part. |

With `Next == UNCHANGED x`, both checked fairness strengths fail without assumptions. Assuming strong fairness makes the weak fairness property pass. Assuming weak fairness still leaves an immediate failure for `INVARIANT P` with `P == x`. TLC also reports that initial failure for `PROPERTY P` with `P == []x`.

### A variable defined by an expression

I checked a separate module with `VARIABLE q`, `A == q' = TRUE` and `Fair == WF_q(A)`. In the outer module use `Next == UNCHANGED x`, define q, and write `AA == INSTANCE Abs`. Check `AA!Fair` through a local property name under Spec.

| q | Initial x | TLC |
| --- | --- | --- |
| `x` | FALSE | Violation |
| `~x` | TRUE | Violation |
| `x /\ ~x` | FALSE | Violation |
| `x = TRUE` | FALSE | Violation |
| `x` | TRUE | Pass |
| `~x` | FALSE | Pass |

The third row rules out searching concrete successors for an enabled abstract action. No concrete x can make that expression true. TLC still rejects stuttering when the abstract assignment can change q. These cases cover simple substitutions only.

## EWD840 behind the compiler guard

A temporary Go build skipped temporal obligations to isolate the existing safety path. It stopped at `EWD840.tla:12:29` with `unsupported:Nat`. Changing the two assumptions in disposable copies to `N > 0` let safety exploration reach 302 states.

A second temporary build kept the pinned input files unchanged. I handled membership in `Nat \ {0}` with the existing natural number test and exclusion of zero. I recorded admitted IDs after safety checks in `internal/search/search.go`. Neither build can establish a temporal verdict.

| Measured quantity | Count |
| --- | ---: |
| Seeds | 192 |
| Distinct model states | 302 |
| Generated transitions after initialization | 1,809 |
| Distinct ordered pairs | 1,349 |
| States with an explicit self-loop | 149 |
| Distinct pairs after adding all stutters | 1,502 |

I supplied facts from the pinned definitions to a separate graph experiment. For this configuration, a change in token position identifies System steps. I computed enabledness from the InitiateProbe and PassToken guards. Both the enabled state count and the distinct System edge count were 278.

Several true guard alternatives can generate the same System step. Counting successful alternatives gives 462 System candidates. The 449 active node occurrences each add two message choices and one deactivation. The total is `462 + 449 × 3 = 1,809`.

For the imported specification I projected each state onto `active` and `terminationDetected`. All 39 terminated states had no active node. One already reported detection. The abstract action could change the detection flag in the other 38 states. Only one distinct concrete pair took that abstract step.

The experiment found no counterexample to either property under weak fairness on System. Removing that assumption exposed a counterexample for each. I repeated both negative controls in TLC with separate configurations that kept the original invariants. Both reported a stutter after three states.

These hand-derived facts test the graph design. The production compiler must compute them from the expressions and instance bindings. The experiment provides no native timing or memory comparison.

## Stale values between choices

The current checker can lose a successor after a failed guard. Use `INIT Init` and `NEXT Next` with this module.

```tla
---- MODULE Probe ----
EXTENDS Naturals
VARIABLE x
Init == x=0
A(v) == (x'=0 \/ x'=1) /\ v'=1
Next == A(x+0)
====
```

| Alternative | gotla at `f8fb0df` | TLC | Temporary Go build |
| --- | --- | --- | --- |
| Original | Deadlock at zero | Pass, two states | Pass, two states |
| Reverse the branches | Pass, two states | Pass, two states | Pass, two states |
| Call `A(x)` | Pass, two states | Pass, two states | Pass, two states |
| Replace the disjunction with `x' \in {0,1}` | Deadlock at zero | Pass, two states | Pass, two states |

The first candidate caches zero for the primed argument. Rolling back that assignment leaves the cached argument ready for the next candidate. See `internal/eval/eval.go:125-137,252-257,297-306` and `internal/compile/bindings.go:165-171`.

In a disposable build I cleared `postSaved` when rollback removed assignments and the program used primed arguments. Both evaluator and CLI package tests passed. This isolated the cause. A production fix must also preserve shared evaluations and event order for unaffected arguments.

For a temporal control, use `Next == UNCHANGED x` and `Spec == Init /\ [][Next]_x`. Check `WF_x(A(x+0))` and `SF_x(A(x+0))` separately under Spec. TLC refuted both properties by initial stuttering for both branch orders and the membership variant. Missing the second candidate could incorrectly make all stutters fair.

## Independent checks of the monitor

The temporary monitor marked edges and tested mutual reachability within the product graph. I used the [pinned TLC fairness rules](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tlc2/tool/liveness/Liveness.java#L271-L290) to distinguish weak and strong fairness. I compared the result with a separate enumeration of finite paths and closing edges.

The first version applied permanent disabling too early. With an edge from 0 to 1, the fair action could be enabled only at 0 and never occur. Repeating 1 still satisfies strong fairness. Allowing a finite prefix fixed eventuality, but a leads-to trigger at 0 still failed to survive the transition.

The revised monitor remembers the trigger while waiting to enter the repeating suffix. It matched all six Progress outcomes on the two pending turns. A separate graph required a walk through two cycles to collect both acceptance marks. Another reached the same state with and without a previous trigger.

Reproduce the bounded comparison with the following enumeration. It exercises verdicts only. It cannot prove correctness for larger graphs or validate the eventual Go witness builder.

1. Start at 0 with states 0 and 1. Include both self-loops and each subset of the two changing edges.
2. Choose any subset of states for enabledness. Choose any subset of changing edges whose source is enabled for occurrence. Use each fairness strength as an assumption.
3. For each subset Q, check `<>Q` and `P ~> Q` for every subset P. Separately vary the checked action independently over the same legal assignments and check both fairness strengths.
4. Enumerate paths of one through five states starting at 0. Close each path to every possible position. Reject missing edges and unfair loops. Test each property directly on the resulting infinite repetition.
5. Compare existence of a failing repetition with the monitor result. The run printed `1676 tiny cases matched`.

A second run varied two fairness assumptions independently for each graph and each eventuality. With two states, a failing repetition can stay at one reachable state or alternate between both. I checked accessible singleton loops and both directions of the alternating loop. All 2,704 comparisons agreed.
