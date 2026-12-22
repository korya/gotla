# Reusing constant operator results

The indexed lookup change reduced CPU on Echo. Reading cached arguments reduced CPU on the nested sum.
Each optimization also works without the other.

## Independent changes

Median CPU time in milliseconds across five launches per variant. The [blueprint](../../../docs/milestones/constant-calls.md) defines both models.

| Model | States | Master | Indexed only | Nested only | Both | Manyan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Echo with four nodes | 3,415 | 28.275 | 16.965 | 28.730 | 16.578 | 379.515 |
| Echo with five nodes | 1,080,435 | 12,045.734 | 6,113.492 | 11,987.953 | 6,216.673 | 5,021.987 |
| Nested sum | 5,000 | 39.326 | 39.478 | 8.259 | 8.131 | 8.719 |

## Whole processes

Each cell gives median CPU ms / elapsed ms / peak RSS MiB. The [individual samples](production.csv) include all variants.
The [prototype samples](prototype.csv) cover earlier exploratory runs with different guards.

| Workload | Master | Both changes | Manyan |
| --- | ---: | ---: | ---: |
| Echo with four nodes | 28.275 / 29.548 / 7.938 | 16.578 / 17.701 / 7.969 | 379.515 / 384.356 / 41.719 |
| Echo with five nodes | 12,045.734 / 12,345.513 / 104.281 | 6,216.673 / 6,307.355 / 104.500 | 5,021.987 / 5,069.142 / 101.406 |
| Nested sum | 39.326 / 40.482 / 6.562 | 8.131 / 9.321 / 6.594 | 8.719 / 10.312 / 3.656 |
| EWD840 | 6.360 / 7.477 / 7.250 | 6.440 / 7.595 / 7.359 | 5.133 / 6.868 / 4.422 |
| MCPaxosTiny | 148.555 / 149.376 / 10.781 | 148.782 / 149.391 / 10.641 | 161.782 / 163.971 / 7.219 |

The public controls passed both [TLA-006 limits](../../../docs/product.md#tla-006-performance).
Small CPU differences on these controls need caution. Other workloads ran concurrently and some first launches had long startup delays.

## Method

The comparison used Apple M4 Max, macOS arm64, Go 1.27.5 and Manyan 0.23.0.
The baseline was `aa9e3e3`. The indexed and combined builds used the production code in `dfd4226` and `9e17f30`.
The nested-only build used the combined evaluator and the baseline optimizer.
The timed builds preceded the local commits. The survey used the same combined tree before commit messages changed.

Use the Echo inputs from Examples `e49bb98`. For the nested sum, use `INIT Init`, `NEXT Next` and `INVARIANT Check` from the blueprint.
Run one worker per process and rotate the starting tool by one position each round.
Capture output in a temporary file. Measure elapsed time from before launch until process exit.
Collect user plus system CPU and peak RSS from the child with `wait4`.

Compare complete gotla JSON across variants and require exhaustive passes.
Check Manyan’s verdict, distinct count and empty queue before counting the trial.
The two public controls used the same configuration and checks across tools.

## Compatibility

The [survey](../../../docs/development.md#survey-tlc-compatibility) covered 188 configurations.
All 111 conclusive TLC results agreed. Independent verification covered 110.
The other 77 reference runs remained inconclusive. The deterministic graph control passed separately.

## Reproduce the model comparison

The [measurement driver](measure.py) takes the pinned Examples checkout and five binary paths in the order shown below.
Build each Go variant with `go build -o BINARY ./cmd/gotla`.
For the nested-only build use the baseline optimizer with the combined build’s evaluator.
The driver stages copies of the inputs and leaves the checkout untouched.

```sh
python3 experiments/milestone-6.5/constant-calls/measure.py \
    "$GOTLA_EXAMPLES" "$MASTER" "$INDEXED_ONLY" "$NESTED_ONLY" "$CANDIDATE" "$MANYAN" > trials.csv
```

Use `--model echo4`, `--model echo5` or `--model nested` to select one workload.
The public release controls use the [standard comparison suite](../../../docs/development.md#run-the-full-suite-locally).
