# Quantified fairness probes

TLC and gotla agreed on the explicit conjunctions in the four-state controls. Combining all actions into one fairness obligation changed a pass into a violation. These are diagnostic experiments on gotla 1f5f221 and the [pinned TLC 2.19](../../testdata/tools.json). The [188-pair survey](updated/summary.md) remains the baseline.

## A starvation counterexample

Use this module as `Actors.tla` with `SPECIFICATION Spec` and `PROPERTY Goal` on separate lines in `Actors.cfg`.

```tla
---- MODULE Actors ----
VARIABLES turn, done
vars == <<turn, done>>
Init == /\ turn = TRUE /\ done = FALSE
Tick == /\ turn' = ~turn /\ UNCHANGED done
Serve == /\ ~done /\ (TRUE) /\ done' = TRUE /\ UNCHANGED turn
Step(i) == IF i = 1 THEN Tick ELSE Serve
Next == \E i \in {1,2}: Step(i)
Base == Init /\ [][Next]_vars
Fair == \A i \in {1,2} : WF_vars(Step(i))
Spec == Base /\ Fair
Goal == <>done
====
```

Run the [pinned tools](../../docs/development.md#run-public-references) in disposable directories. Use the [survey settings](../../docs/development.md#survey-tlc-compatibility) of one worker and a six-second deadline. Run each variant with the original quantified formula, then expand `Fair` into `WF_vars(Step(1)) /\ WF_vars(Step(2))`. For strong fairness change both operators to `SF_`.

| Variant | TLC quantified | TLC explicit | gotla explicit |
| --- | --- | --- | --- |
| Service always available while waiting, weak | Pass, 4 states | Pass, 4 | Pass, 4 |
| Replace `(TRUE)` with `(turn)`, weak | Temporal violation | Temporal violation | Temporal violation |
| Same alternating guard, strong | Pass, 4 | Pass, 4 | Pass, 4 |
| Check `PROPERTY Fair` under `SPECIFICATION Base`, always available, weak | Temporal violation | Temporal violation | Temporal violation |
| Use the integers 1 through 65 as the set, weak | Pass, 4 | Pass, 4 | Pass, 4 |

The current gotla build returned `incomplete` for every quantified variant. In the last control, change only the domain of `Fair`, list the integers explicitly and emit one clause per integer. Every member from 2 to 65 can take credit for the same `Serve` step.

Replacing `Fair` with `WF_vars(Next)` allowed an infinite loop of ticks. Both tools reported a temporal violation even with continuous service availability. That loop satisfies fairness of the combined action while starving the second actor.

## The last participant

Use `Next == Tick \/ Serve` and `Step(i) == IF i = 65 THEN Serve ELSE Tick`. Keep service continuously available and check `<>done`. Give only participant 65 the action that can finish the request. Enumerate the integers explicitly in `Fair`.

| Participants with weak fairness | TLC quantified | TLC explicit | gotla explicit |
| --- | --- | --- | --- |
| 1 through 65 | Pass, 4 states | Pass, 4 | Pass, 4 |
| 1 through 64 | Temporal violation | Temporal violation | Temporal violation |

The same transitions are available in both runs. Dropping the last obligation lets ticks starve service forever. This catches a checker that tracks only the first 64 obligations.

## Boundary probes

| Change to the default model | TLC observation |
| --- | --- |
| `Fair == \A i \in {} : WF_vars(Step(i))` | Temporal violation. Both tools also reported a violation under `Base` alone. |
| Same empty formula as `PROPERTY Fair` under `Base` | Exit 77. TLC reported a tautology. Adding `WF_vars(Tick)` to `Base` gave the same diagnostic. |
| Under `Base`, check `Goal == Fair /\ <>done` with empty `Fair` | Temporal violation. Using `<>turn` instead passed with 4 states. Requesting `Fair` and the eventuality as separate properties gave the same two verdicts. |
| `Fair == \A i \in (IF turn THEN {1,2} ELSE {1}) : WF_vars(Step(i))` | Exit 255. TLC could not handle the temporal formula. |
| `Fair == \E i \in {1,2} : WF_vars(Step(i))` | Temporal violation. Distributing it as a conjunction would produce a false pass. |
| `Fair == \A i \in {1,2}, j \in {i} : WF_vars(Step(j))` | Exit 150. SANY reported an unknown operator `i`. |
| `Fair == \A i \in {1,2} : \A j \in {i} : WF_vars(Step(j))` | Pass, 4 states. The inner domain can reference the outer binding. |
| `Fair == \A <<i,j>> \in {<<1,2>>,<<2,1>>} : WF_vars(Step(i))` | Pass, 4 states. |
| Use `PROPERTY Fair` under `Spec` with the default nonempty domain | Pass, 4 states. |

Two additional controls used `Fair == \A i \in Participants : WF_vars(Step(i))`. Both passed with four states under TLC.

- Set `Participants == IF turn THEN {1,2} ELSE {1}` and `Both == {1,2}`. Add `CONSTANT Participants <- Both` to the configuration. The substitution removes the state dependency.
- Set `Participants == IF TRUE THEN {1,2} ELSE (IF turn THEN {1} ELSE {2})` without a substitution. TLC never reads `turn` in this domain. The proposed static check rejects that read even in an unreachable branch.

For the empty assumption, adding `TRUE` as a separate conjunct gave gotla an unrelated multiple-initial-predicates error. Removing the empty conjunction entirely produced the intended control.

## Public models

The [case table](updated/pairs.csv) records the first blocker. Of the 28 pairs with a quantified fairness diagnostic, TLC timed out on seven. Among the 21 with a conclusive reference result, 20 diagnostics name weak fairness and one names strong fairness. Individual models can require both. The pinned `MultiCarElevator/Elevator.tla` has both kinds at lines 226–230.

In temporary copies, I expanded the quantified clause into a conjunction over the configured members. I left the original inputs intact. TLC confirmed the same counts as the original models.

| Configuration | TLC states | gotla after expansion | Additional probe |
| --- | ---: | --- | --- |
| Prisoner | 16 | Unsupported `\union` | Both passed with `\cup`, 16 states |
| PrisonerLightUnknown | 62 | Unsupported `\union` | Both passed with `\cup`, 62 states |
| PrisonerSolo | 2 | Unsupported `\union` | Both passed with `\cup`, 2 states |
| PrisonerSoloLightUnknown | 4 | Unsupported `\union` | Both passed with `\cup`, 4 states |
| DiningPhilosophers | 58 | Unsupported `ENABLED` | Other temporal shapes also remain outside this plan |
| 2PCwithBTM | 1,245 | Pass, 1,245 states | Safety checks only |

For Prisoner use the quoted strings in each configuration. For DiningPhilosophers substitute the integers 1 through 5. For 2PCwithBTM declare fresh constants `RMOne`, `RMTwo` and `RMThree` and assign them the existing model values `rm1`, `rm2` and `rm3`. Use one `WF_vars(RManager(...))` clause per constant. Keep the unquantified clauses intact.

These experiments demonstrate how to isolate a blocker. Only results on unchanged inputs count toward compatibility.
