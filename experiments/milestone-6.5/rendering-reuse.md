# Which call results can a tracked evaluator reuse?

On 2026-12-29, a temporary build recovered repeated helper calls while preserving four independent controls. Three shortcuts changed checker outcomes. Keep ordinary iteration and reconstruct fresh sets on hits.

## Reproduction

Use the [four models and configuration](../../docs/milestones/rendering-reuse.md#1-capture-the-failure-and-the-independent-safety-control) in separate directories. Save each in `Audit.tla` with `EXTENDS Integers, TLC` and use `Audit.cfg`. Run the [pinned reference commands](rendering.md#reproduction-and-scope) with one worker. For timing, omit the state cap.

I used Go 1.27.5 on Apple Silicon with temporary Go overlays on `1273591`. I alternated the launch order for nine pairs on the ring. CPU includes user and system time from process accounting. Wall time includes startup and exit. Peak memory uses the process maximum resident set size.

| Ring, one worker | CPU median ms | Wall median ms | Peak RSS median MiB |
| --- | ---: | ---: | ---: |
| Draft, SHA-256 prefix `2bf84c0699fb` | 113.36 | 114.85 | 6.58 |
| Separate sites and fresh sets, prefix `05376687fcea` | 4.19 | 5.02 | 6.59 |

The following measurements came from a repeat with individual timings enabled. Pair numbers start at one. The draft ran first in odd pairs. The candidate ran first in even pairs. Take the fifth sorted value in each column.

| Pair | Draft CPU ms | Candidate CPU ms | Draft wall ms | Candidate wall ms | Draft RSS MiB | Candidate RSS MiB |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 114.460 | 3.792 | 116.930833 | 4.727209 | 6.515625 | 6.546875 |
| 2 | 112.453 | 3.891 | 113.356125 | 4.625542 | 6.671875 | 6.812500 |
| 3 | 113.534 | 4.725 | 115.540250 | 5.523333 | 6.312500 | 6.484375 |
| 4 | 112.514 | 4.509 | 114.306208 | 5.535917 | 6.687500 | 6.656250 |
| 5 | 112.964 | 4.678 | 114.461792 | 5.423042 | 6.656250 | 6.781250 |
| 6 | 113.180 | 4.216 | 114.139792 | 5.016916 | 6.718750 | 6.515625 |
| 7 | 113.357 | 3.725 | 114.849000 | 4.674833 | 6.500000 | 6.593750 |
| 8 | 113.396 | 3.556 | 114.865292 | 4.478291 | 6.500000 | 6.671875 |
| 9 | 113.846 | 4.190 | 115.427000 | 5.167458 | 6.578125 | 6.546875 |

Both binaries reported an exhaustive pass, 1,000 distinct states and no model events. TLC reported 1,000 distinct states. This ring measures a repeated predicate. It cannot predict gains for models with different workloads.

## What changed between trials

1. **Empty execution record.** Keep an empty plan but initialize the worker execution record. Omit static values and domain layouts. This still activates simple quantifier loops. The full filter printed `1..3` and produced a violation. TLC and the draft passed and printed `{1, 2, 3}`.
2. **Shared flat set.** Enable only `analysis.calls` on tracked programs. Disable simple quantifier and function loops and the text membership cache. Allow scalar results and small known plain sets of scalars. Return the canonical set after promotion. The nested comparison changed from incomplete to pass. This skipped a check for missing order evidence.
3. **Fresh set replay.** Also require a temporary set result. Return the original on a miss. Retain a private copy and reconstruct a fresh set on each hit. Recursive overflow already copies the items. This restored the incomplete result. TLC passed the third model. Gotla still lacks general ordering evidence for those nested sets.
4. **Additional guards.** Check the pool and revision on tracked call entry. Invalidate stale caches. Refuse a warm set as a nested argument probe. This variant retained the incomplete result and matched all 144 existing rendering controls against the draft.
5. **Separate call sites.** Use the compiled site plus one as the unary identity in tracked workers. Propagate it to fallback lookup and nested probes. On the fourth example, definition sharing returned a pass. The final overlay kept the draft's incomplete outcome for both call orders. TLC passed. Removing `ToString` still exposes the existing order dependence on the ordinary path.

The final variant kept 349/353 on score-v1 and 401/405 on score-v2. It matched the draft on all 144 [rendering controls](rendering-reuse.tsv). An earlier variant with unsafe iteration also matched every original control. Keep the full-filter test even if both scores stay flat.

For each row in [the original trials](rendering.tsv), extract the JSON files into a separate directory. Run each binary there with `check Audit.tla --json --workers 1 --max-states 1000`. Compare process exit codes and SHA-256 digests over standard output, including its final newline. The table records the outputs of these specific builds. Prototype binaries and source overlays are outside the repository.

## Recursion depth

I added `TLC` and a `ToString` conjunct to a copy of [RecursiveCalls](../../testdata/models/RecursiveCalls.tla) as described in the blueprint. The draft stopped at the recursion limit. The final overlay reached the invariant violation with `x` equal to zero, one and then two.

TLC 2.19 reported a Java stack overflow with `-Xss1024k`. That run supplies no reference verdict. A diagnostic retry with `-Xss16384k` exited 12 and produced the same three states. This retry does not change the frozen score.

## Filter experiment

I compared calls alone with calls plus `analysis.filters`. Both used ordinary iteration and the earlier shared-set policy. The second variant rejected temporary keys and accepted only plain sets of scalars as filter results. It restricted saved inputs to direct locals, state reads, literals, fixed inputs and chains of saves.

Three alternating pairs on each of two private generators showed no consistent gain. Raw measurements and models remain outside Git. This trial cannot establish filter safety or predict performance with fresh set replay. Recheck filters independently before expanding the scope.

## Implementation results

The working build on `1273591` (SHA-256 prefix `e0f2a844eae2`) enables only closed helper calls in tracked plans. It preserves ordinary quantifier iteration and ordered membership. The cache key includes the call site and scalar arguments. Each eligible set hit constructs a fresh occurrence. There is no filter or general predicate cache in this change.

The implementation matched the draft's exit status and exact JSON for all 144 original inputs and 15 additional probes. The [original comparison](rendering-reuse.tsv) still describes the prototype. The local acceptance run passed 82/82 trials. The focused planner, evaluator and CLI race tests passed.

| Compatibility suite | Master `bf17258` | Draft `1273591` | Implementation | Missed violations on implementation |
| --- | ---: | ---: | ---: | ---: |
| score-v1 | 340/353 | 349/353 | 349/353 | 0 |
| score-v2 | 384/405 | 401/405 | 401/405 | 0 |

Neither suite changed any case status, outcome or exit code relative to the draft. The gains over master come from the rendering correction. The cache also allows the warm recursive example above to reach the violation before hitting the frame limit.

### Repeated helper calls

I ran the first reproduction above with and without the conversion on the same Apple M4 Max. For the control, replace `IF n = 1 THEN ToString(v) = "{1, 2}" ELSE TRUE` with `TRUE`. All runs finished with 1,000 states. Each row reports the median of ten one-worker runs, rotating the starting binary across the five variants. Other jobs ran concurrently. Treat elapsed times and small differences as noisy.

| Model | Binary | CPU ms | Wall ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| Control | Master | 3.927 | 6.636 | 6.383 |
| Control | Draft | 4.095 | 6.549 | 6.391 |
| Control | Scalar results only | 4.450 | 7.596 | 6.461 |
| Control | Implementation | 4.035 | 7.238 | 6.414 |
| Control | Manyan 0.23.0 | 3.747 | 6.859 | 3.688 |
| With `ToString` | Master | 4.742 | 8.019 | 6.367 |
| With `ToString` | Draft | 116.260 | 120.842 | 6.508 |
| With `ToString` | Scalar results only | 4.891 | 8.128 | 6.633 |
| With `ToString` | Implementation | 4.816 | 8.763 | 6.602 |
| With `ToString` | Manyan 0.23.0 | 3.838 | 6.194 | 3.688 |

The repeated predicate returns a Boolean, so even scalar reuse recovers most of the lost time. The planner benchmark took a median 268.4 ns per operation with 1,776 bytes in five allocations. A warm singleton set hit took 18.42 ns with no heap allocations. Both package benchmarks used five runs with `-benchmem`.

Checks that repeatedly construct and filter products still take substantially more CPU than on master. A separate investigation found two reasons to keep the other optimizations disabled.

- In [the recursive argument test](../../cmd/gotla/rendering_test.go), `Walk(4)` reaches `Safe(1)` while the model state stays at `x = 0`. A cache keyed by state and the original argument expression returned the earlier answer for `Safe(4)` and missed the violation. The live recursive argument must be part of the key. TLC 2.19 reported an initial violation (exit 12). Gotla reported it with exit 1.
- In the empty product test in the same file, a shortcut evaluated the first domain and then fell back to ordinary evaluation. That printed `"domain"` twice. TLC and the implemented build print it once. Any fallback must preserve evaluation count and order, including on an empty factor.

Both failures escaped the original rendering controls. Keep the new cases independent of the compatibility score.

### Standard workload checks

All 80 trials in the full reference run validated their outputs. The four workloads met the [TLA-006](../../docs/product.md#tla-006-performance) elapsed limits. Both private workloads exceeded the 2.5× peak RSS ceiling, as they did on master. The overall performance check failed. These results concern the implemented build only.

Each cell shows CPU ms / wall ms / peak RSS MiB. Each metric is the median of five one-worker trials. The paired trials alternated which gotla build ran first and compared both output streams against the recorded master output. The last four columns use the full reference run. Concurrent work affected the timings. Paired CPU differences of 0–1.7% are too small to distinguish from noise here.

| Workload | Master paired | Candidate paired | Candidate full | Manyan | TLC | everystate |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 7.061 / 10.957 / 7.328 | 7.060 / 9.943 / 7.359 | 7.756 / 12.276 / 7.453 | 5.642 / 9.998 / 4.406 | 1,077.567 / 1,043.995 / 266.469 | 7.716 / 11.267 / 12.500 |
| MCPaxosTiny | 161.048 / 177.669 / 10.922 | 163.165 / 174.424 / 10.859 | 161.047 / 166.848 / 11.156 | 161.820 / 164.588 / 7.250 | 2,842.371 / 2,070.103 / 835.906 | 352.370 / 366.674 / 14.781 |
| Private 1 | 4,406.309 / 4,739.013 / 15.938 | 4,482.919 / 4,749.074 / 15.938 | 4,519.993 / 4,661.511 / 16.062 | 8,397.113 / 8,646.663 / 6.266 | 67,426.798 / 76,977.334 / 10,175.312 | 30,143.586 / 35,759.273 / 16.875 |
| Private 2 | 3,830.332 / 4,527.550 / 15.891 | 3,873.803 / 4,129.313 / 15.875 | 3,829.638 / 3,944.311 / 16.203 | 5,124.818 / 5,269.950 / 6.141 | 30,829.429 / 36,694.571 / 10,160.031 | 17,374.353 / 17,626.942 / 17.188 |

## Tracked filter and scalar results

The [three changes](../../docs/milestones/rendering-projections.md) supplement the closed call cache. They reduce scratch scans, reconstruct selected filtered sets of scalar pairs and reuse pure scalar helpers. A recursive caller supplies the current arguments. The same rule covers ordinary callers.

The combined build (`8c7497d`, binary SHA-256 prefix `edf6a34cc65f`) matched the closed call build (`e0f2a844eae2`) on both compatibility suites. There were no newly missed violations, changes of verdict or changes of exit code. Against master (`bf17258`), score-v1 rose from 340/353 to 349/353 and score-v2 rose from 384/405 to 401/405. The rendering correction accounts for the recovered cases. The combined build missed zero violations and returned no verdict on four scored inputs in each suite. The unscored `text-rec` case still changed from a pass on master to an input error.

All 144 rendering controls matched the original correction in exit code and JSON. Fifteen additional controls agreed across all eight combinations. The pinned TLC run for `TestRenderingProductReuse` printed each of the three expected sets twice, including the empty set. To repeat the focused checks, run the following from the repository root.

```sh
go test -count=1 ./cmd/gotla ./internal/eval ./internal/optimize ./internal/value \
  -run 'Rendering|Tracked|ArgumentHistory|NestedScratch|EnabledScratch|InputForms'
```

### Ring controls

Use the ring from the [reproduction](#reproduction) with and without its `IF n = 1 THEN ToString(v) = "{1, 2}" ELSE TRUE` clause. Replace the clause with `TRUE` for the plain case. Every process completed 1,000 states. Each cell gives median CPU ms / elapsed ms / peak RSS MiB for ten rotating one-worker runs on an Apple M4 Max.

| Ring | Master | Closed calls | Combined | Manyan |
| --- | ---: | ---: | ---: | ---: |
| plain | 4.037 / 5.831 / 6.359 | 4.070 / 5.688 / 6.508 | 4.026 / 5.881 / 6.547 | 3.633 / 6.468 / 3.688 |
| tracked | 4.396 / 5.638 / 6.320 | 4.524 / 5.936 / 6.602 | 4.621 / 6.455 / 6.625 | 3.617 / 5.783 / 3.688 |

### Standard workloads after all three changes

Five rotating one-worker trials per gotla build compared stdout and stderr against master. The final four columns use a separate full reference run with 80 validated trials. Each cell shows median CPU ms / elapsed ms / peak RSS MiB.

| Workload | Master paired | Closed calls paired | Combined paired | Combined full | Manyan | TLC | everystate |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 7.002 / 10.516 / 7.359 | 7.564 / 10.893 / 7.312 | 6.599 / 7.302 / 7.547 | 7.536 / 10.813 / 7.438 | 6.894 / 11.389 / 4.406 | 1,115.438 / 984.172 / 265.938 | 8.496 / 11.752 / 12.484 |
| MCPaxosTiny | 158.547 / 159.227 / 10.984 | 160.915 / 161.665 / 11.375 | 158.326 / 158.616 / 10.984 | 164.012 / 189.541 / 11.016 | 167.042 / 172.165 / 7.219 | 2,998.935 / 1,935.654 / 904.266 | 359.349 / 412.428 / 14.766 |
| Private 1 | 4,383.141 / 4,565.692 / 16.125 | 4,498.942 / 4,627.371 / 16.344 | 4,507.853 / 4,556.177 / 16.094 | 4,479.920 / 4,484.395 / 16.281 | 8,197.591 / 8,218.550 / 6.297 | 63,928.739 / 65,776.409 / 10,209.672 | 29,905.572 / 30,023.964 / 17.125 |
| Private 2 | 3,849.386 / 4,164.188 / 15.938 | 3,952.185 / 4,347.253 / 16.094 | 3,910.368 / 4,165.893 / 16.031 | 3,789.653 / 3,800.654 / 16.281 | 5,039.789 / 5,064.518 / 6.141 | 27,843.313 / 27,899.398 / 10,179.188 | 16,851.487 / 17,858.655 / 17.172 |

All four workloads met the [TLA-006](../../docs/product.md#tla-006-performance) elapsed limit. Both private workloads still missed the peak RSS limit. Gotla used 2.59× and 2.65× Manyan’s peak RSS respectively against a 2.5× ceiling. The reference command exited 1.

The first paired run measured 2.8% and 1.6% higher CPU than master on the private workloads. A second set of five rotating trials per build gave the results below. The differences shrank to 1.05% and less than 0.01%. A small slowdown on Private 1 remains possible. Wall time varied substantially on Private 2. These repeat trials do not change the release assessment.

| Workload | Master | Closed calls | Combined | CPU vs master |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 7.319 / 9.209 / 7.469 | 7.153 / 9.398 / 7.453 | 7.303 / 9.451 / 7.453 | -0.22% |
| MCPaxosTiny | 163.127 / 165.256 / 11.172 | 164.436 / 167.113 / 10.859 | 164.052 / 165.168 / 10.688 | +0.57% |
| Private 1 | 4,504.125 / 4,537.183 / 16.234 | 4,501.259 / 4,529.263 / 16.156 | 4,551.528 / 4,616.892 / 16.328 | +1.05% |
| Private 2 | 3,898.331 / 5,242.482 / 16.016 | 3,892.203 / 3,909.223 / 16.172 | 3,898.359 / 3,931.424 / 16.188 | +0.00% |

## Filter capacity and input reuse

The [follow-up](../../docs/milestones/rendering-projections.md#cache-capacity-and-ownership) increases the tracked product filter table from 8,192 to 32,768 entries. Scalar capacity stays at 8,192. Workers cache constructor signatures for retained values and known TLC text ranks. The latter cache must expire when a display pool borrows another string table. In the prototype, the same ID in two successive tables could produce the old rank. `TestTokenRankLifetime` reproduced that failure. The CLI already uses a fresh display worker for each row.

We rotated four executables over five one-worker runs per workload on an Apple M4 Max with Go 1.27.5. Previous is the build above (`edf6a34cc65f`), integrated is `b14e671d161e`, master is `bf17258` and Manyan is 0.23.0. All 80 processes matched both recorded output streams for their tool. Each cell shows median CPU ms / elapsed ms / peak RSS MiB. CPU change compares the integrated build with the previous build.

| Workload | Previous | Integrated | Master | Manyan | CPU change |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 6.581 / 7.992 / 7.406 | 6.646 / 8.175 / 7.547 | 6.193 / 7.706 / 7.391 | 5.389 / 7.308 / 4.391 | +1.0% |
| MCPaxosTiny | 156.612 / 157.374 / 11.031 | 156.330 / 157.089 / 11.406 | 156.268 / 157.477 / 11.000 | 160.148 / 161.893 / 7.203 | -0.2% |
| Private 1 | 4,396.109 / 4,404.502 / 16.109 | 4,364.073 / 4,408.706 / 16.500 | 4,337.281 / 4,343.585 / 16.078 | 8,249.589 / 8,266.218 / 6.266 | -0.7% |
| Private 2 | 3,749.653 / 3,753.742 / 16.250 | 3,760.920 / 3,764.886 / 16.219 | 3,707.189 / 3,714.613 / 16.172 | 5,023.182 / 5,031.461 / 6.156 | +0.3% |

The standard workload CPU changes ranged from −0.7% to +1.0% relative to the previous build. All four elapsed medians were within the TLA-006 limits. Both private peak RSS medians still exceeded 2.5× Manyan. This comparison measures the incremental change. A release still requires the full reference run.

Both frozen suites kept the previous verdicts and exits. The integrated build matched 349/353 on score-v1 and 401/405 on score-v2 with zero missed violations. All 144 rendering cases and 15 additional controls preserved their exact output and exit status.
