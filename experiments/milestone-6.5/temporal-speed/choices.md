# Reusing choices in the interpreter

[Measurements](choices.csv) compare the merged graph implementation (`base`, `1272546`), the general choice and sequence optimizations (`choice`, `414e251`) and Manyan 0.23.0 on the [same machine and inputs](README.md#checks-and-measurement-details). These are clean builds without the diagnostic overlays.

| Model | Build | CPU ms | Elapsed ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| EWD998Chan, N=2 | Base | 677.787 | 680.095 | 11.125 |
| | Choice | 253.940 | 254.144 | 11.156 |
| | Manyan | 260.562 | 263.596 | 8.406 |
| YoYoAllGraphs | Base | 993.767 | 995.935 | 18.953 |
| | Choice | 995.822 | 997.994 | 18.906 |
| | Manyan | 617.252 | 622.351 | 36.469 |

Five runs per build and model. EWD998Chan finished 62.6% sooner, within 4% of Manyan. YoYoAllGraphs changed by 0.2%. Both exhaustive checks passed with the same counts and identical gotla JSON. The four failure controls from the investigation produced identical counterexamples.

For the original N=3 input, the 50,000-state cap took 2,330 ms elapsed and 2,316 ms CPU on the base, compared with 1,156 ms elapsed and 1,151 ms CPU after the change. Median peak RSS rose from 14.50 to 15.31 MiB across three runs. Neither run completed liveness analysis. Both returned exit 2 with the same pending checks.

The [optimizer](../../../internal/optimize/functions.go) compares complete expression trees, including the order of bindings and which state each operand reads. The [worker](../../../internal/eval/objects.go) can reuse a successful result within a transition even when the target is temporary. A result that borrows scratch stays out of that cache. The longer-lived object cache requires stable inputs and checks the full key. Both caches can distinguish a zero witness from an empty entry.
