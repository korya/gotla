# VIEW rows and the retained value index

On 2026-12-18 we compared gotla `208f123` with [blocked VIEW rows](../../../internal/store/view.go) in `822de37` and the [value index](../../../internal/value/index.go) added on top in `4fed985`. The CLI and model inputs stayed the same. The CSVs keep the original build IDs. The published commits `937d669` and `ac661b8` have the same respective source trees as `822de37` and `4fed985`.

## What changed

- A fresh `VIEW` state ID now addresses its first concrete row directly in a block. A merged edge can have a different concrete target. Keeping it separate preserves counterexamples and the existing temporal merge policy.
- The worker now stores one handle per hash bucket. Entries in each chain reuse the hash and link already stored with the value. A match still requires equal kinds and contents. The prototype redistributed every chain at once. The implementation copies the bucket heads on growth and splits one chain per insertion. Each half stays newest first so a canceled or rejected state can unwind its promotions.

## Searches with a state limit

BPConProof stops at 15,000,000 states. MCNanoLarge stops at 14,000,000. Each cell gives **CPU seconds / elapsed seconds / peak RSS in MiB**. The baseline and three prototypes are five-run medians from the earlier comparison. We then measured the finished binary on the same machine. For BPConProof we kept the initial run and added four more after the first peak exceeded the baseline median. The table shows the median of all five. MCNanoLarge uses a single run to check the scale of the effect. The two measurement periods had different background loads. A short isolated lookup experiment also ran during the second BPConProof trial. Small differences are inconclusive.

| Configuration | Base | VIEW prototype | Index prototype | Both prototypes | Both implemented |
| --- | ---: | ---: | ---: | ---: | ---: |
| BPConProof | 189.132 / 82.808 / 2,046.62 | 192.486 / 80.217 / 2,090.88 | 74.062 / 69.900 / 1,896.67 | 74.587 / 72.224 / 1,991.44 | 74.724 / 69.229 / 2,028.78 |
| MCNanoLarge | 163.253 / 165.231 / 2,332.36 | 158.525 / 159.661 / 1,293.42 | 162.697 / 163.850 / 2,014.88 | 160.427 / 162.953 / 1,313.20 | 162.777 / 164.426 / 1,128.95 |

BPConProof used 60.5% less median CPU time and finished 16.4% sooner. CPU time ranged from 74.1 to 75.9 seconds. Peak RSS ranged from 1,889 to 2,109 MiB. The median was 0.9% lower than the baseline, with two of five runs above 2 GiB.

MCNanoLarge used 51.6% less peak RSS in the final run. CPU and elapsed time were both within 1% of the baseline medians. The separate prototype runs show that the largest saving came from the VIEW layout.

All runs returned identical JSON within each model, with exit 2 and every check pending under [TLA-003](../../../docs/product.md#tla-003-incomplete-runs). Neither check established a verdict. Manyan 0.23.0 lacks an equivalent state cap.

Separate instrumented runs compared the first 250,000 states of each model against the baseline. All seven SHA-256 digests matched. They covered state words in ID order, retained value hashes and payloads, parent IDs and actions, plus the concrete rows for MCNanoLarge. These runs are excluded from the timings.

## Exhaustive public checks

Each cell gives median **CPU milliseconds / elapsed milliseconds / peak RSS in MiB** over five rounds. The first executable rotated each round. Only MCNanoSmall uses `VIEW` among these four workloads. All tools passed with matching state counts. Every gotla build returned the same JSON within each configuration.

| Configuration | States | Base | VIEW implemented | Both prototypes | Both implemented | Manyan 0.23.0 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 302 | 6.837 / 7.966 / 6.48 | 6.924 / 7.746 / 6.38 | 6.893 / 7.727 / 6.45 | 6.918 / 7.918 / 6.53 | 5.166 / 6.770 / 4.42 |
| MCPaxosTiny | 3,921 | 152.368 / 152.943 / 9.97 | 152.648 / 153.572 / 10.27 | 151.514 / 152.655 / 10.23 | 154.891 / 156.443 / 9.97 | 160.593 / 167.526 / 7.22 |
| MCNanoSmall | 3,003 | 29.307 / 30.014 / 9.30 | 29.031 / 29.438 / 9.17 | 28.392 / 29.013 / 7.86 | 28.261 / 29.384 / 7.94 | 19.607 / 21.242 / 5.14 |
| SlushSmall | 274,678 | 1,384.532 / 1,394.104 / 35.20 | 1,388.772 / 1,398.492 / 35.45 | 1,395.026 / 1,400.162 / 33.97 | 1,414.480 / 1,427.111 / 34.08 | 919.753 / 930.902 / 19.73 |

Relative to the base, median elapsed time with both changes ranged from 2.1% lower on MCNanoSmall to 2.4% higher on SlushSmall. Median peak RSS fell 14.6% on MCNanoSmall and 3.2% on SlushSmall, stayed level on MCPaxosTiny and rose by 0.05 MiB on EWD840. Manyan used less memory on all four. It finished faster on three of them. Gotla finished faster on MCPaxosTiny.

## Package benchmarks

The [package samples](storage-packages.csv) use five repetitions with identical benchmark bodies on both revisions. The VIEW benchmark borrows one input buffer across all 16,384 admissions. The value benchmarks use 16,384 singleton sets for insertion and lookup and 4,097 for rollback. Each cell gives median **time in µs / bytes allocated / allocations per batch**.

| Operation | Base | With change |
| --- | ---: | ---: |
| Admit VIEW rows | 1,023.44 / 2,858,691 / 16,444 | 757.40 / 1,251,299 / 57 |
| Read VIEW rows | 42.49 / 0 / 0 | 32.67 / 0 / 0 |
| Insert sets | 1,135.16 / 2,013,314 / 181 | 895.54 / 1,092,532 / 46 |
| Look up existing sets | 362.51 / 0 / 0 | 486.73 / 0 / 0 |
| Insert and roll back sets | 265.67 / 33,468 / 1 | 101.99 / 32,934 / 1 |

The value index reduced allocation volume for insertion by 45.7%. Reconstructing an existing set and finding its handle took 34.3% longer, about 7.6 ns extra per lookup. Reading payloads by known handle stayed within 1%. The distinction matters for checks that repeatedly rebuild identical composite values.

## Measurement conditions

The [process samples](storage-processes.csv) came from an Apple M4 Max running macOS 26.5.1 and Go 1.27.5. We built gotla with `CGO_ENABLED=0 go build -trimpath -buildvcs=true`. Each process ran with one checker worker on unchanged [Examples inputs](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications). Both MCNano configurations, SlushSmall and BPConProof used `GOMEMLIMIT=2GiB`. This is a soft Go memory target. EWD840 and MCPaxosTiny used runtime defaults.

Elapsed time includes startup. CPU time includes user and system time across all threads. Peak RSS comes from macOS `wait4`. The host was shared. The CSV includes CPU idle percentages where measurable. Short checks are especially sensitive to startup and scheduling noise. We excluded preliminary warmups and retained every measured round. These diagnostics cover part of the [TLA-006 release suite](../../../docs/product.md#tla-006-performance).
