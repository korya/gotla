# Deferred clearing probes

On 2026-12-19, deferred clearing preserved the expected answer after a worker reused its source buffer. The [blueprint](../../../docs/milestones/deferred-predicate-clearing.md) describes the proposed change.

## Reproduce the probes

Start from `ac19465`. For the deferred variant add a Boolean field named `pendingClear` before `results` in `internal/eval/plan.go`. Replace the clear in `beginSource` with `e.pendingClear = true`. In `projected`, insert this block immediately before taking the address of the saved answer.

```go
if e.pendingClear {
    clear(e.results[:])
    e.pendingClear = false
}
```

For the broken control, remove just the clear from this block. Run the following test in `internal/eval/dispatch_test.go` against all three versions.

```go
func TestScopeProbe(t *testing.T) {
	w := sourcePredicateWorker()
	row := state.View{value.True}
	w.locals[0] = value.True
	for j := range 3 {
		row[0] = []value.Word{value.True, value.True, value.False}[j]
		err := w.Next(t.Context(), row, func(_ state.ActionID, to state.View) error {
			if j == 1 {
				return nil
			}
			if j == 2 {
				if _, err := w.test(2, row); err != nil {
					t.Fatal(err)
				}
				if *w.exec.results == [256]answer{} {
					t.Fatal("cleared before eligible read")
				}
			}
			if ok, err := w.Pair(2, row, to); err != nil || ok != (j == 0) {
				t.Fatal("wrong answer", ok, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
```

Master failed the timing assertion. Deferred clearing passed. The broken control returned true after the row changed to false.

In `TestTemporalEdgeLabels`, replace `x # i` with `(x + 1 + 1 + 1) # (i + 3)`. Require a nonempty `plan.Tests` after analysis. The optimizer produced two slots. Deferred clearing passed and the broken control missed the transition from state value one to zero for action zero.

## Whole processes

The [trials](trials.csv) cover every matched, exhaustive run of the deferred variant and master. Each run used a fresh process on an M4 Max with Go 1.27.5, one worker and `GOMEMLIMIT=2GiB`. All runs returned matching JSON including completed checks and state counts. The harness measured user plus system CPU with wait4, monotonic elapsed time and peak RSS. Each percentage in the blueprint compares the two medians over matching run numbers.

The [catalog](../../../testdata/compatibility/catalog.json) pins the Examples revision and hashes. Paths start under `specifications/`.

| CSV model | Module | Configuration in the same directory |
| --- | --- | --- |
| Dijkstra | dijkstra-mutex/DijkstraMutex.toolbox/Safety-4-processors/MC.tla | MC.cfg |
| Substring | LeastCircularSubstring/MCLeastCircularSubstring.tla | MCLeastCircularSubstringMedium.cfg |
| Elevator | MultiCarElevator/Elevator.tla | ElevatorLivenessLarge.cfg |
| YoYo | YoYo/YoYoAllGraphs.tla | YoYoAllGraphs.cfg |
| bosco | bosco/bosco.tla | bosco.cfg |

The large workloads ran concurrently with other processes. Shorter models rotated serially alongside them. Host load varied, so repeat these trials in isolation before adopting the change.

## Cache activity

Separate counters in the combined prototype counted successful source starts and physical clears. The combined build also specialized lookup and variable binding. Its timings do not enter the cache-only comparison.

| Model | Starts | Clears |
| --- | ---: | ---: |
| Dijkstra at the one million state limit | 748267 | 0 |
| Substring | 1007232 | 0 |
| Elevator | 101306 | 50653 |
| YoYo | 53461 | 0 |

The limited Dijkstra run stopped incomplete. It contributes only to activity counts.
