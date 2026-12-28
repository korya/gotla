# Reuse of pure helper calls inside recursion

The [design](../../../docs/milestones/recursive-constant-calls.md) isolates successful unary calls inside recursion from the ordinary cache. The worker keeps at most 512 entries. It skips a colliding key and evaluates that call normally.

## Correctness

[The generator](probes.py) compares a baseline and a candidate on 154 finite and diagnostic cases. The baseline at `f6517b1` resolved 113 cases. The candidate preserved their complete JSON and exit status, including model output. It resolved another 36 cases. TLC independently agreed on 16 passes, 11 violations and nine input errors during the design investigation. The final candidate matched the prototype on every case.

Five cases still hit the depth limit. Two walks now stop at the outer recursive call because the helper returns a cached answer. The test checks the new diagnostic location and preserves the cause. The other three diagnostics match the baseline exactly.

A separate comparison checked the same 188 public configurations on both builds with `--max-states 1000`. All JSON and exit statuses matched. The totals include 62 passes, 11 violations, 112 incomplete runs and three input errors. This comparison measures regressions against master. It cannot establish agreement with TLC on unfinished searches.

## Measurements

The [raw trials](trials.csv) cover whole processes on an Apple M4 Max with macOS 26.5.1, Go 1.27.5 and Manyan 0.23.0. Each cell gives median CPU milliseconds, wall milliseconds and peak RSS in MiB, in that order. Each tool used one worker. The runs rotated tool order. Other work ran on the host during measurements.

| Model | Master | Candidate | Manyan |
| --- | ---: | ---: | ---: |
| crowd | 5.882 / 6.876 / 6.891 | 5.811 / 6.809 / 6.953 | 4.140 / 5.688 / 4.828 |
| pressure | 13.891 / 14.919 / 7.422 | 14.134 / 15.258 / 7.328 | 7.892 / 9.508 / 7.297 |
| pressureFail | 9.455 / 10.016 / 10.328 | 9.627 / 10.185 / 10.406 | 22.923 / 25.189 / 16.594 |
| EWD840-EWD840 | 6.562 / 7.490 / 7.328 | 6.980 / 8.179 / 7.312 | 5.389 / 6.984 / 4.406 |
| MCPaxos-MCPaxosTiny | 149.693 / 150.247 / 10.812 | 150.662 / 151.441 / 10.828 | 162.319 / 165.339 / 7.250 |
| Huang-5000 | 489.795 / 490.550 / 12.469 | 283.419 / 293.490 / 12.672 | — |

The first three rows combine three five-run repetitions after noisy initial timings. The other rows use five runs each. The two public release controls meet the [TLA-006 limits](../../../docs/product.md#tla-006-performance). Neither exercised the new table. A separate 25-run repeat measured median CPU changes of +0.7% for EWD840 and −0.4% for MCPaxosTiny.

- **crowd** uses 2,100 distinct recursive inputs before 5,000 ordinary calls. The isolated cache preserves ordinary admission throughout.
- **pressure** uses 8,000 distinct keys for a cheap set helper. A diagnostic build counted 512 insertions, 1,536 hits and 29,952 collisions. Lookup overhead cost 0.243 ms of CPU in the median. The table never evicts a resident entry.
- **pressureFail** checks the complete trace from zero through 3,000 after saturation. The candidate used 0.172 ms more CPU than master.
- **Huang** stops at 5,000 states. Both builds reported incomplete with the same pending checks. This measures work up to the cap. It gives no verdict or equivalent Manyan timing.

## Reproduce

Build the original revision and the working tree with the same Go version. From the repository root, set `MASTER` and `MANYAN` to their executable paths and run the following commands.

```sh
go build -o bin/gotla ./cmd/gotla
study=experiments/milestone-6.5/recursive-constant-calls
python3 "$study/probes.py" "$MASTER" bin/gotla
python3 "$study/measure.py" "$MASTER" bin/gotla "$MANYAN"
go test ./internal/eval -run '^$' -bench '^BenchmarkRecursiveCall$' -benchmem
```

Each invocation of [measure.py](measure.py) runs five rounds of the three synthetic models on macOS. It verifies distinct state counts on passes and the invariant name and every trace state on violations. It also compares complete gotla JSON. Use the [reference input instructions](../../../docs/development.md#run-public-references) for the public release controls. For Huang, run each gotla binary with `check Huang.tla --config Huang.cfg --workers 1 --max-states 5000 --json` in the prepared example directory.
