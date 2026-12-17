# Temporal checking with a projected log

Gotla `c68602d` reproduced the `InSync` violation in `FiniteMonotonic/MCDistributedReplicatedLog.cfg` with `--temporal-view`. The [default retry results](composition/retries/summary.md) remain at 29 agreements out of 31. They use the strict mode, which reports an incomplete check for this configuration.

## Reproduction

Use the `sources` profile from the [reference investigation](reference-gaps/summary.md#reproduction-details). It supplies the extra modules for Examples `e49bb98b42b19f73a9b9f449e6b6563a44156406`. The gotla executable SHA256 was `879b39f6a1dedcaa1ba18488e4c0d2feb743896606262cfbb5b27856e0802b6c`.

```sh
gotla check MCDistributedReplicatedLog.tla --config MCDistributedReplicatedLog.cfg --temporal-view --json
```

The two gotla runs returned identical JSON. The two original TLC 2.19 captures reported a temporal failure without naming the property. We also ran each property separately on both tools using scratch configurations that removed only the other property.

| Properties | TLC | Gotla with `--temporal-view` |
| --- | --- | --- |
| Both, original files | Temporal violation | `InSync` violation |
| `AllExtending` | Pass, 37 views | Pass, 37 views |
| `InSync` | Temporal violation | `InSync` violation |

## Why the loop is possible

There are three servers, one possible log entry and a maximum lag of three. Each log is a sequence of identical entries, so its length determines its contents. `DropCommonPrefix` subtracts the shortest length from all three lengths.

| Position | Representative lengths | Actual successor | Next position under VIEW |
| ---: | --- | --- | ---: |
| 1 | 0,0,0 | 1,0,0 | 2 |
| 2 | 1,0,0 | 2,0,0 | 3 |
| 3 | 2,0,0 | 2,1,0 | 4 |
| 4 | 2,1,0 | 2,1,1 | 5 |
| 5 | 1,0,0 | 1,0,1 | 6 |
| 6 | 1,0,1 | 3,0,1 | 7 |
| 7 | 3,0,1 | 3,1,1 | 8 |
| 8 | 2,0,0 | 2,1,0 | 9 |
| 9 | 2,1,0 | 2,1,1 | 2 |

For replay, we checked each changing step against the length rules below. We also checked the view of each destination against the next position, including the closing edge.

- `Extend(i)` advances a longest log by at most three minus the current maximum lag.
- `Copy(i)` chooses a longer log and advances by the gap or one less than the gap.

Positions 4, 7 and 9 each discard one common entry in the view. Restoring those offsets gives a concrete path from `(1,0,0)` to `(4,3,3)` over one loop. Adding three to all lengths preserves the guards, step sizes, equality tests and lag. The same sequence of actions can therefore repeat forever. Servers 1 and 2 have different lengths throughout the loop, violating `InSync`.

Server 1 extends, and servers 2 and 3 copy. Each remaining action is disabled somewhere on the loop. This satisfies all six weak fairness assumptions. The two saved TLC loops also satisfy these rules. They each advance all three logs by two entries per repetition.

This argument depends on the singleton value domain and the specific actions. Gotla reports the projected witness separately from the concrete loops required by [TLA-015](../../docs/product.md#tla-015-liveness-traces). See the [trace fields](../../docs/acceptance.md#provisional-cli-contract).

## Why the default is strict

A counter alternates between 0 and 1. Weak fairness prevents stuttering forever. The invariant `OK` holds everywhere. The temporal property `Settles` says that eventually the counter stays at zero.

```tla
---- MODULE Toggle ----
EXTENDS Integers
VARIABLE x
Init == x=0
Next == x'=1-x
Spec == Init /\ [][Next]_x /\ WF_x(Next)
OK == x \in {0,1}
Settles == <>[](x=0)
V == x % 1
====
```

We ran `SPECIFICATION Spec`, `INVARIANT OK` and `PROPERTY Settles` with and without `VIEW V`. Both counter values map to the same key. The projected graph retains 0 as its representative.

| Check | Observed result | Exit |
| --- | --- | ---: |
| Without `VIEW` | `Settles` fails on the cycle 0 → 1 → 0 | 1 |
| With `VIEW`, default | Incomplete at the first merge | 2 |
| With `VIEW` and `--temporal-view` | Pass over one view, `"scope":"view"` | 0 |

A CI job that checks only the exit status would accept the projected pass. Requiring a flag makes that choice explicit.

## Regression checks

The [frozen survey](temporal-view/summary.md) retained all 111 conclusive agreements, including three independently verified matches. All 90 native acceptance trials passed.

Two cases without a conclusive reference reached the six-second deadline more often. MCNanoMedium timed out twice and MCCheckpointCoordinationFailure once. Each ran twice in isolation with a longer deadline. MCNanoMedium passed with 530,587 states both times. MCCheckpointCoordinationFailure violated `SafetyInvariant` both times. The [survey rows](temporal-view/pairs.csv) retain the original timeouts.
