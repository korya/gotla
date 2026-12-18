# Reusing scratch space in quantified expressions

The [relation experiments](../relations/README.md#remaining-cpu-costs) found that `Worker.releaseBody` spent 10.1% of CPU samples scanning saved arguments directly. A filter can evaluate the same predicate thousands of times without saving another argument. The worker now skips that scan whenever the count of saved arguments stays unchanged during the predicate.

## Comparison with master

The [comparison trials](master.csv) cover the entire branch against remote master `d91121c` and Manyan 0.23.0. The candidate includes all four optimizations. The next section isolates scratch reuse against the previous local build.

- For R3, combine the master trial in the [relation study](../relations/README.md) with four more runs of that same binary. The five candidate and Manyan trials come from the comparison below. The builds ran in separate batches.
- For R2, use five fresh master and candidate runs, plus the five Manyan results below. The five-round control compares both gotla builds at 25,000 states.
- EWD840 and MCPaxosTiny use a fresh five-run comparison of all three builds with rotating order.
- For MCInnerSerial, compare the five candidate runs below with the [earlier master timeout and Manyan pass](../powersets/README.md#original-mcinnerserial). Those two long reference trials overlapped other work.

All measurements use the same Mac and one worker. The comparison file repeats the selected earlier trials so readers can recompute the medians directly.

## Whole-process comparison

Each row gives separate medians of five runs. Baseline is the previous local build with compact relations. Candidate adds the argument counter. Both use the earlier powerset and composite storage changes on top of `d91121c`.

| Workload | Build | CPU ms | Elapsed ms | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| TLCSailfish2 R3 | Baseline | 33,013.124 | 33,303.665 | 160.797 |
|  | Candidate | 28,030.255 | 28,173.397 | 160.344 |
|  | Manyan | 29,956.660 | 30,613.495 | 90.109 |
| TLCSailfish2 R2 | Baseline | 29.119 | 30.354 | 7.656 |
|  | Candidate | 27.986 | 29.161 | 7.719 |
|  | Manyan | 29.975 | 31.673 | 4.688 |
| TLCSailfish2 | Baseline | 737.381 | 738.180 | 15.266 |
|  | Candidate | 657.418 | 658.518 | 15.469 |
| MCInnerSerial | Baseline | 594.427 | 596.709 | 11.141 |
|  | Candidate | 546.232 | 546.855 | 11.859 |

On three-round Sailfish, the candidate cut CPU time by **15.1%** and elapsed time by **15.4%**. It finished 2.44 s ahead of Manyan and used 1.78 times its peak RSS. Applying [TLA-006](../../../docs/product.md#tla-006-performance) to this workload gives limits of 32.613 s and 225.27 MiB. These experiments do not qualify the four release configurations.

- R3 and R2 restrict the rounds to `1..3` and `1..2`. Every build passed with 560,415 and 1,143 distinct states respectively.
- The original five-round TLCSailfish2 trials stopped at 25,000 states. They measure throughput only. Gotla reported an incomplete result with all four checks pending under [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). Manyan lacks an equivalent cap.
- Both gotla builds passed the original MCInnerSerial configuration with 195 states. The [earlier Manyan trial](../powersets/README.md#original-mcinnerserial) took 205.62 s with a peak of 50.53 MiB. We did not repeat that long run here.

## Public controls

These two public [release configurations](../../../docs/product.md#tla-006-performance) also ran five times each, with the same files, one worker and rotating build order. Both gotla builds produced identical JSON on each model, and Manyan agreed on the verdicts and state counts. Process startup accounts for a larger share of the short EWD840 trials.

| Workload | Build | CPU ms | Elapsed ms | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| EWD840 | Baseline | 7.138 | 8.097 | 6.609 |
|  | Candidate | 7.189 | 8.084 | 6.531 |
|  | Manyan | 5.427 | 7.086 | 4.422 |
| MCPaxosTiny | Baseline | 148.695 | 150.103 | 10.531 |
|  | Candidate | 149.386 | 150.251 | 10.344 |
|  | Manyan | 160.616 | 162.874 | 7.203 |

## When a scan is necessary

A predicate returns a Boolean. Most objects it creates can disappear immediately. One exception is an argument first evaluated inside a nested expression, such as a tuple still needed by the next iteration. Each body remembers both the pool position and a counter shared by the workers that can fill the same lazy argument slots.

1. A successful first evaluation of an ordinary or primed argument increments the counter. A cache hit leaves it unchanged.
2. At a scratch reset, equal counts mean the outer arguments predate the new storage. A changed count triggers the existing check of all enclosing slots. Any live reference into the new batch keeps that batch alive.
3. Cached derived functions can still prevent the reset. The worker invalidates recursive results that borrow the reclaimed storage. These checks run independently of the counter.

Each nested body keeps its own snapshot. A nested `ENABLED` search shares the enclosing arguments, so its saves must be visible to the caller. The counter never forces evaluation, decides equality or changes the work needed to check a property.

### Instrumented runs

The counter prototype recorded the following counts. Each row covers one check. The denominator counts attempts to recycle scratch that exceeded the existing threshold and had allocated a temporary.

| Workload | Attempts | Scans still needed | Scans skipped | Exactly one save |
| --- | ---: | ---: | ---: | ---: |
| TLCSailfish2 at 25,000 states | 2,534,891 | 443,082 | 82.5% | 321,304 |
| MCInnerSerial | 1,447,420 | 1,848 | 99.9% | 1,620 |

### Alternatives

The first pilot used three trials per implementation. These are median CPU times in milliseconds. [Raw trials](trials.csv) also include elapsed time and peak RSS. Several short runs experienced scheduling delays.

| Strategy | Capped Sailfish | MCInnerSerial |
| --- | ---: | ---: |
| Baseline | 749.255 | 597.930 |
| Split the current and successor scans | 711.192 | 579.576 |
| Track the highest scratch position when saving a temporary | 666.511 | 549.225 |
| Count only saves of temporary composites | 654.550 | 555.912 |
| Count all saves | 652.370 | 545.675 |

Counting all saves avoids classifying every saved argument or tracking a position across pool resets. A second comparison tested a shortcut that checks only the last slot after exactly one save. The three-run medians were 656.683 ms on Sailfish and 553.026 ms on MCInnerSerial. Counting all saves and splitting the scans took 659.685 and 547.141 milliseconds. Counting all saves alone took 653.827 and 551.254 milliseconds. The extra paths gave no consistent improvement.

## Component costs

These are medians of five 200 ms Go benchmark runs per build. The baseline used the same test code with the earlier evaluator restored through a Go overlay. Its CLI binary matched the previous build byte for byte.

| Operation | Baseline ns/op | Candidate ns/op | Allocations/op in either build |
| --- | ---: | ---: | ---: |
| Filter 128 elements with 128 outer slots | 13,203 | 4,064 | 4 |
| Construct 1,024 temporary pairs with two local slots | 35,772 | 38,110 | 0 |
| Small nested quantifier, ordinary evaluator | 1,489 | 1,473 | 0 |
| Small nested quantifier, planned evaluator | 1,295 | 1,329 | 0 |

The wide filter benefits most. The shallow pair scan took 6.5% longer and the small planned quantifier took 2.6% longer. A counter snapshot has a cost even when the original scan would have been short.

We profiled the original Sailfish model at 180,000 states. `Worker.releaseBody` accounted for 0.10 s of 5.78 s of CPU samples directly (1.7%). The earlier profile at the same cap recorded 0.67 s of 6.65 s (10.1%). These are single profiles. The repeated whole-process trials above measure the overall change.

## Correctness checks

- Both builds returned identical JSON for the same inputs. The [negative controls](../powersets/README.md#reproduction-and-controls) preserved the five-state Sailfish and three-state MCInnerSerial counterexamples under [TLA-014](../../../docs/product.md#tla-014-safety-traces).
- The CLI suite checks rejected subsets and functions, runs nested successor reads across backtracking and forces a lazy argument inside `ENABLED`. The ordinary and planned evaluators must agree on the complete result, including the path to a failing invariant.
- A diagnostic build tagged scratch handles with a generation number and checked it on payload reads and promotion. It detected no stale access on three-round Sailfish, capped five-round Sailfish, MCInnerSerial or either negative control. Its JSON matched the candidate on each input. The timed binaries omit these diagnostics.
- In separate diagnostic builds we removed each counter increment. The current-state mutation failed both the nested and `ENABLED` tests. The successor-state mutation failed the isolated primed-argument test.

## Reproduction

Use the [same inputs and commands](../relations/README.md#reproduction) with one worker, `GOMEMLIMIT=512MiB` and Manyan 0.23.0. The Mac used Apple M4 Max, macOS 26.5.1 and Go 1.27.5. Gotla builds used `CGO_ENABLED=0` and `-trimpath`. CPU is user plus system time and elapsed time includes launch. Peak RSS comes from `wait4`.

For R3 we ran the first baseline and Manyan pair before integrating the change, then the candidate. Four more rounds rotated the three builds. The shorter comparisons also rotated the order. Background processes can affect wall time and resident memory. All five trials count.

```sh
go test ./internal/eval -run 'Test(NestedScratch|EnabledScratch|Quantifier|SelectorScratch)'
go test ./cmd/gotla -run 'TestFiniteCLI/(scratch_reuse|quantified)'
go test ./internal/eval -run '^$' -bench '^Benchmark(ScopedFilter|QuantifierScratch|Quantifiers)$' \
    -benchmem -benchtime=200ms -count=5
```
