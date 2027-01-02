# gotla release checks

See [v0.9.0](#v090) for the current release results.

## v0.1.0 prerelease

[gotla v0.1.0](https://github.com/korya/gotla/releases/tag/v0.1.0) is a prerelease. It lets macOS, Linux and Windows users try the CLI while [Milestone 6](../../docs/milestones/milestone-6.md) qualification continues.

### Apple Silicon artifact

Built from a clean checkout of [cfea2d5](https://github.com/korya/gotla/commit/cfea2d5706bed700bffe723e93ac1e2d4877e6e7) on December 15, 2026. The command was `go build -trimpath -o "$out/gotla" ./cmd/gotla` with Go 1.27.5 on macOS arm64. The prerelease retains the toolchain’s ad hoc signature. Developer ID signing and notarization are deferred for v0.

| Download | SHA-256 |
| --- | --- |
| [gotla_0.1.0_darwin_arm64.zip](https://github.com/korya/gotla/releases/download/v0.1.0/gotla_0.1.0_darwin_arm64.zip) | `d66ef0ee24f3e428df23c9960b063317ecbc0427aec701b74f163662979c7c0c` |
| Extracted `gotla` | `cca806634fc87ea678a93c82f5360fcdbb84996713824f7e4035d6bdd6bc8702` |

The [published checksums](https://github.com/korya/gotla/releases/download/v0.1.0/SHA256SUMS) and downloaded archive matched the local files byte for byte. The executable retained its permissions after extraction into a directory with spaces.

### Apple Silicon correctness

The test driver used the extracted executable. It ran on a reference Mac with Java and Docker available. The [clean Mac checks](../../docs/development.md#verify-a-packaged-mac-build) remain open locally and in CI. No dedicated clean runner was registered at publication.

| Check | Result |
| --- | --- |
| Native acceptance | 82/82 local, 86/86 public and 90/90 full. The suites overlap. |
| Front end | 88 trials with zero gaps |
| Pinned reference tools | 228/228 across 38 models, two rounds and three reference tools. Includes the [reviewed exception](../../docs/development.md#run-public-references). |
| Focused checks | Safety, temporal scenarios, delivery and both EWD840 controls passed. |
| Clean source revision | `go vet ./...` and `go run ./cmd/checkci` passed. |

After publishing, the downloaded CLI passed Counter with Bounded in three states. BelowTwo failed on the third state with exit 1. Progress with WeakFALSE failed on ProgressMade with exit 1 and a loop to state 1.

### Experimental cross-builds

The [archive checksums](https://github.com/korya/gotla/releases/download/v0.1.0/SHA256SUMS-archives) cover all five downloads. Each ZIP contains one executable. All five downloads matched the locally tested files and contained the expected revision and architecture.

| Platform | Verification |
| --- | --- |
| Linux ARM64 | Four smoke checks in a read-only Linux container |
| Linux x86-64 | The same checks under emulation |
| Windows ARM64 and x86-64 | Confirmed the PE32+ console header and target architecture. Windows runtime checks remain open. |

The Linux checks used Bounded, BelowTwo, WeakFALSE and StrongFALSE. Each returned the expected exit code. The passes reached three and four states respectively. The violations named the expected properties and distinguished a finite trace from a repeating one.

Reproduce each cross-build from the clean tag. Choose `linux` or `windows` and `amd64` or `arm64`. Use an external output directory. Add `.exe` to the output name for Windows.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=true -o "$out/gotla" ./cmd/gotla
```

### Four-tool comparison on the reference Mac

All 80 scheduled launches produced valid results. The packaged macOS executable met the wall and peak RSS limits on each model. Offline replay matched all three receipts and reproduced the eight decisions.

Treat these results as preliminary. The Mac reported 65% idle CPU just before launch. Cross-compilation and container smoke tests overlapped part of the comparison. All five rounds count, including cold launches. Repeat the entire comparison on a quiet Mac before using it for a regular release.

The Apple M4 Max had 128 GiB of memory and ran macOS 26.5.1. The comparison used Manyan 0.23.0, everystate 0.4.6 and TLC 2.19. Each tool ran one worker per process. The harness rotated launch order each round and measured elapsed time and peak resident bytes independently.

| Model | Tool | Median wall (ms) | Median peak RSS (MiB) |
| --- | --- | ---: | ---: |
| EWD840 | gotla | 9.169 | 6.312 |
| EWD840 | Manyan | 7.868 | 4.406 |
| EWD840 | everystate | 9.082 | 12.484 |
| EWD840 | TLC | 738.447 | 269.562 |
| MCPaxosTiny | gotla | 139.758 | 10.734 |
| MCPaxosTiny | Manyan | 165.943 | 7.188 |
| MCPaxosTiny | everystate | 352.130 | 14.750 |
| MCPaxosTiny | TLC | 1,696.564 | 906.219 |
| Private 1 | gotla | 10,063.021 | 13.562 |
| Private 1 | Manyan | 8,400.855 | 6.297 |
| Private 1 | everystate | 30,061.607 | 17.172 |
| Private 1 | TLC | 65,288.045 | 10,241.297 |
| Private 2 | gotla | 5,657.558 | 13.500 |
| Private 2 | Manyan | 5,088.522 | 6.156 |
| Private 2 | everystate | 17,177.748 | 17.156 |
| Private 2 | TLC | 27,241.620 | 10,263.000 |

The [limits](../../docs/product.md#tla-006-performance) use unrounded medians. The following table shows the maximum allowed for gotla on this run.

| Model | Maximum wall (ms) | Maximum peak RSS (MiB) | Wall | Memory |
| --- | ---: | ---: | --- | --- |
| EWD840 | 9.835 | 11.016 | Pass | Pass |
| MCPaxosTiny | 207.429 | 17.969 | Pass | Pass |
| Private 1 | 10,400.855 | 15.742 | Pass | Pass |
| Private 2 | 6,360.653 | 15.391 | Pass | Pass |

## v0.2.0

The [v0.2.0 release](https://github.com/korya/gotla/releases/tag/v0.2.0) targets Apple Silicon. Linux and Windows downloads for x86-64 and ARM64 remain experimental.

- Use `gotla validate` to load modules and resolve names.
- Use `gotla check` with a TLC configuration to check invariants, action properties, deadlocks and supported liveness and fairness properties.
- Use `--json` to collect results in CI. Exit 2 indicates an incomplete check.

The [compatibility survey](../milestone-6.5/results.md) distinguishes independently verified results from agreements awaiting review. The [release procedure](../../docs/release.md) covers the Linux build, native tests and comparison of the archives.

The maintainer approved two exceptions for v0.2.0. No dedicated clean Mac runner was available. The publisher verified its own manifest before upload. We compared the public files with the rehearsal files after publication.

The macOS executable has an ad hoc signature. It lacks Developer ID signing and Apple notarization.

### Release evidence

The [rehearsal](https://github.com/korya/gotla/actions/runs/49980909281) tested [677d8a5](https://github.com/korya/gotla/commit/677d8a5a642368f44e123ef5b024ca4bb18df7ed) on all five targets. Ubuntu cross-compiled the binaries with Go 1.27.5. Each platform ran four smoke tests. Apple Silicon and Linux x86-64 also ran the offline acceptance suite.

| Local check on Apple Silicon | Result |
| --- | --- |
| Signature and build metadata | Ad hoc signature verified. The executable identified the clean tagged revision. |
| Front end | 88 trials, zero gaps |
| Reference correctness | 228 trials, zero gaps |
| Full acceptance | 90 of 90 trials passed |
| Performance | 80 valid measurements. Offline replay confirmed all eight decisions. |

### Performance of the packaged Mac executable

gotla met both [performance limits](../../docs/product.md#tla-006-performance) on all four workloads. It finished MCPaxosTiny faster than Manyan. Manyan used less peak memory on every workload.

Each row shows the median of five launches on an Apple M4 Max with one worker per process. The harness rotated tool order and included startup time. The comparison used Manyan 0.23.0, everystate 0.4.6 and TLC 2.19.

| Workload | Tool | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: |
| EWD840 | gotla | 8.474 | 6.531 |
| EWD840 | Manyan | 7.745 | 4.375 |
| EWD840 | everystate | 9.061 | 12.484 |
| EWD840 | TLC | 715.215 | 271.125 |
| MCPaxosTiny | gotla | 148.255 | 11.141 |
| MCPaxosTiny | Manyan | 163.741 | 7.188 |
| MCPaxosTiny | everystate | 347.110 | 14.703 |
| MCPaxosTiny | TLC | 1,696.800 | 910.328 |
| Private 1 | gotla | 10,020.124 | 13.797 |
| Private 1 | Manyan | 8,258.970 | 6.297 |
| Private 1 | everystate | 29,606.571 | 17.172 |
| Private 1 | TLC | 75,261.668 | 10,156.703 |
| Private 2 | gotla | 5,552.330 | 13.906 |
| Private 2 | Manyan | 5,048.974 | 6.125 |
| Private 2 | everystate | 16,802.477 | 17.156 |
| Private 2 | TLC | 29,409.011 | 10,170.297 |

### Published files

The [publication run](https://github.com/korya/gotla/actions/runs/49984157857) rebuilt all five ZIPs from the annotated tag. All five public ZIPs and both checksum files matched the rehearsal byte for byte. The downloaded Mac binary passed the ten README commands.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.2.0_darwin_arm64.zip` | `16a412b6c085cbfbb5be62bb3fda79da45285ecfc67f8dfd0d80f94029540e6a` |
| `gotla` | `5074b32b9899a9755a770790d04fe78e7837502cfa2c22a23f476128e01861a0` |
| `SHA256SUMS-archives` | `65f83dc5d82cca5520a6e86a8790af364214fb41d27b4e4cc9a9c1b8af3f8a5f` |

## v0.3.0

The [v0.3.0 release](https://github.com/korya/gotla/releases/tag/v0.3.0) targets Apple Silicon. Linux and Windows builds for x86-64 and ARM64 remain experimental.

- Use `gotla validate` to load TLA+ modules and resolve names.
- Use `gotla check` with a TLC configuration to check invariants, actions, deadlocks and supported liveness and fairness properties.
- Use `--json` for CI. Exit 2 means the check was incomplete.
- Use [`--temporal-view`](../../docs/development.md#temporal-checks-with-view) to check liveness on a projected graph. A loop in the projection can pass through different concrete states.

The [compatibility report](../milestone-6.5/reassessment/README.md) separates repeatable TLC comparisons from open configurations. The [release procedure](../../docs/release.md) describes the platform checks.

The maintainer approved two exceptions for v0.3.0. No dedicated clean Mac runner was available for first-launch testing. The publisher checked the rebuilt archives against its own manifest before upload. We compared all seven public files with the rehearsal after publication.

The macOS binary has an ad hoc signature. It lacks Developer ID signing and Apple notarization.

### v0.3.0 qualification

[CI](https://github.com/korya/gotla/actions/runs/50236039425) passed the Intel Mac package checks and public comparisons on [`33d855d`](https://github.com/korya/gotla/commit/33d855d68bec617d19db4f5789d88a32cd0077f0). The [rehearsal](https://github.com/korya/gotla/actions/runs/50236391359) cross-compiled all five archives on Ubuntu with Go 1.27.5.

Each target passed four native smoke cases. Linux x86-64 and Apple Silicon also ran the offline acceptance suite. We extracted the rehearsed Mac executable for the local checks below.

| Local check on Apple Silicon | Result |
| --- | --- |
| Signature and metadata | Ad hoc signature verified, v0.3.0, clean revision `33d855d` |
| Front end | 88 trials, zero gaps |
| Reference correctness | 228 trials, zero gaps |
| Acceptance | 82/82 offline and 90/90 full, with overlapping cases |
| Performance | 80 valid trials. Offline replay confirmed all eight decisions. |

### v0.3.0 performance

The packaged Mac executable met both [TLA-006 limits](../../docs/product.md#tla-006-performance) on all four safety workloads. It finished MCPaxosTiny 9.3% faster than Manyan. Its largest slowdown was 19.6% on Private 1. Peak RSS was higher on all four workloads and reached 2.28 times Manyan’s on Private 2.

Each figure is the median of five launches on an Apple M4 Max. Each tool used one worker. The harness rotated tool order and included startup time. CPU time combines user and system time. The comparison used Manyan 0.23.0, everystate 0.4.6 and TLC 2.19.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 7.653 | 8.502 | 6.594 |
| EWD840 | Manyan | 5.950 | 7.952 | 4.375 |
| EWD840 | everystate | 7.267 | 8.781 | 12.484 |
| EWD840 | TLC | 1,093.144 | 784.247 | 270.672 |
| MCPaxosTiny | gotla | 145.290 | 146.244 | 10.234 |
| MCPaxosTiny | Manyan | 158.785 | 161.297 | 7.188 |
| MCPaxosTiny | everystate | 338.379 | 340.044 | 14.750 |
| MCPaxosTiny | TLC | 2,914.875 | 1,708.503 | 904.312 |
| Private 1 | gotla | 9,715.642 | 9,718.950 | 13.953 |
| Private 1 | Manyan | 8,115.339 | 8,127.959 | 6.266 |
| Private 1 | everystate | 29,001.456 | 29,062.318 | 17.125 |
| Private 1 | TLC | 61,411.848 | 61,821.588 | 10,262.422 |
| Private 2 | gotla | 5,511.970 | 5,525.823 | 13.953 |
| Private 2 | Manyan | 4,962.862 | 4,971.260 | 6.109 |
| Private 2 | everystate | 16,588.410 | 16,606.370 | 17.234 |
| Private 2 | TLC | 26,801.104 | 26,377.140 | 10,242.703 |

### v0.3.0 downloads

The [publisher](https://github.com/korya/gotla/actions/runs/50239667657) rebuilt the archives from the annotated tag. All five public ZIPs and both checksum files matched the rehearsal byte for byte. We verified each executable’s platform and embedded revision. The downloaded Mac binary passed all 11 README commands and the exit status checks from 0 through 4.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.3.0_darwin_arm64.zip` | `afdd33cefad331749650628618f756d78fa7ce9746ed96be3eb52dbf8ace568d` |
| `gotla` | `b06c702ce2f604434545b81ce2f317f00447fc1fc500d316d538e17ab336faec` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.3.0/SHA256SUMS-archives) | `8a4ccaa124039880d77c711b14e4cfdfa233a0c212c28309c7dec8867f4b0c37` |

## v0.4.0

The release targets Apple Silicon. Linux and Windows builds for x86-64 and ARM64 remain experimental.

Use `gotla validate` to load modules and resolve names. Use `gotla check` for finite safety, deadlock, liveness and fairness checks. See the [compatibility limits](../../docs/development.md#compatibility-limits).

The [v0.4.0 release](https://github.com/korya/gotla/releases/tag/v0.4.0) has two approved verification gaps. We could not test first launch on a dedicated clean Mac. The publisher checked its own manifest before upload. We compared the public downloads with the rehearsal after publication.

The Mac executable has an ad hoc signature. It lacks Developer ID signing and Apple notarization.

### v0.4.0 qualification

[CI](https://github.com/korya/gotla/actions/runs/50672563479) passed the Intel Mac package checks and public comparisons on [`8640f56`](https://github.com/korya/gotla/commit/8640f56993619708cdb3ba162f4d6941246d27de). The [rehearsal](https://github.com/korya/gotla/actions/runs/50672855835) cross-compiled all five archives on Ubuntu with Go 1.27.5.

Each target passed four native smoke cases. Linux x86-64 and Apple Silicon also ran the offline acceptance suite. We extracted the rehearsed Mac executable for the local checks below.

| Local check on Apple Silicon | Result |
| --- | --- |
| Signature and metadata | Ad hoc signature verified, v0.4.0, clean revision `8640f56` |
| Front end | 88 trials, zero gaps |
| Reference correctness | 228 trials, zero gaps |
| Acceptance | 82/82 offline and 90/90 full, with overlapping cases |
| Performance | 80 valid trials. Offline replay confirmed all eight decisions. |

A separate clean build of the same revision matched all 111 conclusive verdicts in the [frozen survey](../milestone-6.5/extended/summary.md). All 188 classifications matched the earlier report. Of the 111 matches, 110 have independent verification. The original random graph inputs were unavailable. The separate deterministic graph control passed.

### v0.4.0 performance

The packaged Mac executable met both [TLA-006 limits](../../docs/product.md#tla-006-performance) on all four safety workloads. It finished faster than Manyan on three workloads. EWD840 took 9.5% longer. Peak RSS was higher on all four workloads, reaching 2.40 times Manyan’s on Private 2.

Each figure is the median of five launches on an Apple M4 Max. Each tool used one worker. The harness rotated tool order and included startup time. CPU time combines user and system time. The comparison used Manyan 0.23.0, everystate 0.4.6 and TLC 2.19. The shared Mac had a median of 61% idle CPU during the run.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 7.449 | 8.350 | 6.766 |
| EWD840 | Manyan | 6.215 | 7.623 | 4.406 |
| EWD840 | everystate | 8.002 | 9.190 | 12.484 |
| EWD840 | TLC | 1,132.455 | 746.420 | 266.375 |
| MCPaxosTiny | gotla | 149.299 | 149.943 | 10.219 |
| MCPaxosTiny | Manyan | 161.458 | 165.034 | 7.203 |
| MCPaxosTiny | everystate | 346.052 | 348.789 | 14.750 |
| MCPaxosTiny | TLC | 3,006.899 | 1,703.862 | 910.031 |
| Private 1 | gotla | 4,527.048 | 4,538.370 | 14.656 |
| Private 1 | Manyan | 8,249.904 | 8,308.992 | 6.297 |
| Private 1 | everystate | 29,576.386 | 29,739.105 | 17.188 |
| Private 1 | TLC | 64,081.745 | 64,951.902 | 10,187.984 |
| Private 2 | gotla | 3,624.982 | 3,656.187 | 14.781 |
| Private 2 | Manyan | 5,053.399 | 5,080.366 | 6.156 |
| Private 2 | everystate | 17,048.174 | 17,210.163 | 17.125 |
| Private 2 | TLC | 28,413.612 | 28,402.314 | 10,169.797 |

### Comparison with v0.3.0

We compared the published v0.3.0 Mac executable with a source build of the v0.4.0 revision and Manyan 0.23.0. Each tool used one worker for five rotating rounds on a shared Apple M4 Max. The last round overlapped local smoke tests. The packaged performance comparison ran separately.

Each cell gives median CPU ms / elapsed ms / peak RSS MiB. Small differences can reflect background load.

| Workload | v0.3.0 | v0.4.0 source | Manyan | CPU vs v0.3.0 |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 6.892 / 8.117 / 6.531 | 7.039 / 8.383 / 6.719 | 5.217 / 7.191 / 4.406 | +2.1% |
| MCPaxosTiny | 152.807 / 163.947 / 10.156 | 153.234 / 155.908 / 10.266 | 162.368 / 166.996 / 7.234 | +0.3% |
| Private 1 | 10,001.787 / 10,065.232 / 14.031 | 4,597.760 / 4,647.119 / 14.594 | 8,296.505 / 8,401.946 / 6.281 | -54.0% |
| Private 2 | 5,689.505 / 5,724.562 / 13.984 | 3,723.952 / 3,931.910 / 14.516 | 5,157.607 / 5,263.404 / 6.125 | -34.5% |

### v0.4.0 downloads

The [publisher](https://github.com/korya/gotla/actions/runs/50675497485) rebuilt the archives from the annotated tag. All five public ZIPs and both checksum files matched the rehearsal byte for byte. We verified each executable’s platform and embedded revision. The downloaded Mac binary passed all 11 README commands and the exit status checks from 0 through 4.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.4.0_darwin_arm64.zip` | `24b009a55c001ec1860177f8e4b5848a40f9fe05a2d193c9afd18c6ef10eb902` |
| `gotla` | `5353535f7529468da51ac525b6a67b4fa8c503fbfc284bd3e962191dd9b74b2b` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.4.0/SHA256SUMS-archives) | `56cfc04d37e2c99543ebc2e981f76f948d037986040b1d95ea2451ce687ecaf4` |

## v0.5.0

[gotla v0.5.0](https://github.com/korya/gotla/releases/tag/v0.5.0) adds TLA+ formatting and PlusCal translation to validation and finite model checking. Both commands preview changes by default. Review the [translation workflow](../../README.md#translate-pluscal) before replacing saved TLA+.

### v0.5.0 qualification

[CI](https://github.com/korya/gotla/actions/runs/50820334963) and the [release rehearsal](https://github.com/korya/gotla/actions/runs/50820987274) passed on [ab93206](https://github.com/korya/gotla/commit/ab9320676373db9edf2e67df73361cfe0bfdf94d). Ubuntu built five archives. Each platform passed the native smoke checks. Linux AMD64 and Apple Silicon also passed the offline suite.

| Apple Silicon check | Result |
| --- | --- |
| Front end | 88 trials with zero gaps |
| Reference correctness | 228 trials with zero gaps |
| Acceptance | 82/82 offline and 90/90 full, with overlapping cases |
| Performance | Two runs of 80 valid trials. Seven of eight limits passed on each replay. |

A clean build of this revision matched all 111 conclusive verdicts from the [frozen survey](../milestone-6.5/extended/summary.md). Independent verification covers 110. The original random graph inputs were unavailable. The deterministic control passed separately.

The [PlusCal qualification](../milestone-7.3/qualification.md) covered 35 public configurations. All 30 conclusive cases agreed on both translations. Five reached resource limits. The offline CLI suite passed 108 PlusCal cases. The packaged Mac executable passed all 78 translation scenarios.

### v0.5.0 performance

**[TLA-006](../../docs/product.md#tla-006-performance) failed on EWD840 elapsed time in both runs.** The maintainer approved an exception for v0.5.0 only. The thresholds remain unchanged. All four peak memory checks passed. The packaged Apple Silicon executable finished faster than Manyan on the other three workloads.

| EWD840 run | gotla (ms) | Manyan (ms) | Limit (ms) | Over limit (ms) | Median host CPU idle |
| --- | ---: | ---: | ---: | ---: | ---: |
| First | 9.296 | 7.074 | 8.843 | 0.453 | 61.6% |
| Repeat | 9.185 | 6.953 | 8.691 | 0.494 | 59.6% |

The comparison below uses the complete repeat run. Each figure is the median of five trials on an Apple M4 Max. We used one worker for gotla and Manyan. Elapsed time includes startup. CPU time combines user and system time. We evaluated limits before rounding.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 8.194 | 9.185 | 7.188 |
| EWD840 | Manyan | 5.446 | 6.953 | 4.391 |
| EWD840 | everystate | 7.226 | 9.108 | 12.469 |
| EWD840 | TLC | 1,105.713 | 725.461 | 268.484 |
| MCPaxosTiny | gotla | 146.820 | 147.871 | 10.844 |
| MCPaxosTiny | Manyan | 161.102 | 163.570 | 7.188 |
| MCPaxosTiny | everystate | 347.194 | 349.538 | 14.750 |
| MCPaxosTiny | TLC | 2,943.991 | 1,702.268 | 904.781 |
| Private 1 | gotla | 4,514.609 | 4,519.545 | 15.156 |
| Private 1 | Manyan | 8,208.875 | 8,278.878 | 6.266 |
| Private 1 | everystate | 29,649.490 | 29,899.827 | 17.172 |
| Private 1 | TLC | 65,121.468 | 66,258.216 | 10,159.375 |
| Private 2 | gotla | 3,607.475 | 3,629.057 | 15.109 |
| Private 2 | Manyan | 5,036.879 | 5,055.692 | 6.125 |
| Private 2 | everystate | 16,811.649 | 16,877.157 | 17.156 |
| Private 2 | TLC | 27,083.780 | 27,835.790 | 10,244.047 |

### v0.5.0 downloads

All seven [published files](https://github.com/korya/gotla/actions/runs/50829349975) matched the rehearsal byte for byte. We verified the release notes, five targets, embedded revisions and Apple Silicon signature. The downloaded Mac executable passed the README examples, including preview, drift detection, verified writes and exit codes 0 through 4.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.5.0_darwin_arm64.zip` | `259c9ecabfaa87f3a95e8b9b427c959da6ff2d71e4cf4ee04a3c5eceef80905c` |
| `gotla` | `dcae4d7351e4e34ddbe460fb37b4afd16735a0c91d38daa11f38f483c32dda0f` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.5.0/SHA256SUMS-archives) | `b7721ea14096ad998acf7f1f3d294b6e373b1b5aa71775c6b9e88ea8b3a31912` |

The Mac binary has an ad hoc signature without Developer ID signing or notarization. A dedicated clean Mac was unavailable for browser download and first launch. The publisher verifies its own rebuild before upload. We compared it with the rehearsal after publication. Linux and Windows builds remain experimental.

## v0.6.0

[gotla v0.6.0](https://github.com/korya/gotla/releases/tag/v0.6.0) supports validation, model checking, formatting and PlusCal translation. The release uses [5ac25de](https://github.com/korya/gotla/commit/5ac25de4c9ed9392748e6a427366d167585a3a56). All four workloads met both TLA-006 limits without exceptions.

### v0.6.0 qualification

[Package checks and public comparisons](https://github.com/korya/gotla/actions/runs/50969976786) passed. The [rehearsal](https://github.com/korya/gotla/actions/runs/50970443661) tested all five targets natively.

| Check | Result |
| --- | --- |
| Apple Silicon acceptance | 82/82 local and 90/90 full, with overlapping suites |
| Front end | 88 trials with zero gaps |
| Pinned references | 228 validated trials with zero gaps |
| Focused checks | Safety, temporal scenarios, delivery and EWD840 controls passed |
| Compatibility survey | A build of the tagged revision matched all 111 conclusive TLC verdicts across 188 pairs. Independent verification covered 110. TLC left 77 pairs inconclusive. |
| Graph control | All 65,536 four-node graphs passed. The deterministic TLC and gotla comparisons also passed. |

### v0.6.0 performance

All 80 trials passed validation. Each figure is the median of five trials on an Apple M4 Max. Median host CPU idle time was 70.2%. Elapsed time includes startup. CPU time combines user and system time. We compared gotla and Manyan with one worker and evaluated limits before rounding.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 7.626 | 8.463 | 7.219 |
| EWD840 | Manyan | 7.642 | 9.399 | 4.406 |
| EWD840 | everystate | 8.058 | 9.730 | 12.500 |
| EWD840 | TLC | 1,093.164 | 729.332 | 270.156 |
| MCPaxosTiny | gotla | 143.734 | 144.478 | 10.812 |
| MCPaxosTiny | Manyan | 162.237 | 164.830 | 7.188 |
| MCPaxosTiny | everystate | 342.460 | 344.052 | 14.750 |
| MCPaxosTiny | TLC | 2,932.786 | 1,651.157 | 905.156 |
| Private 1 | gotla | 3,916.729 | 3,917.245 | 15.156 |
| Private 1 | Manyan | 8,116.616 | 8,137.362 | 6.266 |
| Private 1 | everystate | 28,982.544 | 29,040.007 | 17.172 |
| Private 1 | TLC | 61,852.617 | 61,999.683 | 10,223.594 |
| Private 2 | gotla | 3,398.572 | 3,398.831 | 14.922 |
| Private 2 | Manyan | 4,966.569 | 4,978.547 | 6.125 |
| Private 2 | everystate | 16,570.238 | 16,585.900 | 17.156 |
| Private 2 | TLC | 26,972.671 | 27,332.140 | 10,257.125 |

### v0.6.0 downloads

All seven [published files](https://github.com/korya/gotla/actions/runs/50973827348) matched the rehearsal byte for byte. We verified the notes, target architectures and embedded revisions. The downloaded Mac binary passed signature verification and the README examples.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.6.0_darwin_arm64.zip` | `29e01ca3d7fe3eb465d350f5ae977069da9a99b8432e23bf94477574fac25a3a` |
| `gotla` | `1085bc3ff769a9abeec772d5a33a5ab12118afcec17f024deacc167b165751c0` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.6.0/SHA256SUMS-archives) | `a7214d5ff13be3e3abe05438d27483f6378f5ce585c1764fbfb0ad503207c2bd` |

The Mac binary has an ad hoc signature without Developer ID signing or notarization. A dedicated clean Mac was unavailable for browser download and first launch. The publisher verifies its own rebuild before upload. We compared the public downloads with the rehearsal after publication. Linux and Windows builds remain experimental.

## v0.7.0

[gotla v0.7.0](https://github.com/korya/gotla/releases/tag/v0.7.0) supports validation, model checking, formatting and PlusCal translation. The release uses [521a0d3](https://github.com/korya/gotla/commit/521a0d376b2d18b980898800f3841be38fff8c92). All four workloads met both TLA-006 limits without exceptions.

### v0.7.0 qualification

[Package checks and public comparisons](https://github.com/korya/gotla/actions/runs/52430767215) passed. The [rehearsal](https://github.com/korya/gotla/actions/runs/52431770307) tested all five targets natively.

| Check | Result |
| --- | --- |
| Apple Silicon acceptance | 82/82 local and 90/90 full, with overlapping suites |
| Front end | 88 trials with zero gaps |
| Pinned references | 228 validated trials with zero gaps |
| Focused checks | Safety, temporal scenarios, delivery and EWD840 controls passed |
| Compatibility survey | A build of the tagged revision matched all 111 conclusive TLC verdicts across 188 pairs. Independent verification covered 110. TLC left 77 pairs inconclusive. |
| Graph control | All 65,536 four-node graphs passed. The deterministic TLC and gotla comparisons also passed. |

### v0.7.0 performance

Both runs passed all eight time and memory limits. Median host CPU idle time rose from 36.8% to 65.3% on the repeat. The table reports the quieter run. All 80 trials in that run passed validation.

Each figure is the median of five runs with one worker on an Apple M4 Max. Elapsed time includes startup. CPU time combines user and system time. We evaluated limits before rounding. The private models and configurations matched the original pinned hashes.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 8.066 | 9.407 | 7.188 |
| EWD840 | Manyan | 6.354 | 8.187 | 4.391 |
| EWD840 | everystate | 8.024 | 9.474 | 12.469 |
| EWD840 | TLC | 1,102.572 | 777.061 | 271.719 |
| MCPaxosTiny | gotla | 147.918 | 149.444 | 10.672 |
| MCPaxosTiny | Manyan | 161.996 | 164.152 | 7.188 |
| MCPaxosTiny | everystate | 344.548 | 346.558 | 14.750 |
| MCPaxosTiny | TLC | 3,029.308 | 1,759.592 | 909.234 |
| Private 1 | gotla | 4,012.437 | 4,014.223 | 15.094 |
| Private 1 | Manyan | 8,144.607 | 8,172.759 | 6.281 |
| Private 1 | everystate | 29,188.667 | 29,219.373 | 17.141 |
| Private 1 | TLC | 69,602.664 | 72,692.565 | 10,143.359 |
| Private 2 | gotla | 3,448.866 | 3,448.623 | 15.000 |
| Private 2 | Manyan | 4,973.578 | 4,984.899 | 6.172 |
| Private 2 | everystate | 16,680.285 | 16,699.146 | 17.172 |
| Private 2 | TLC | 29,312.831 | 29,889.251 | 10,058.047 |

### v0.7.0 downloads

All seven [published files](https://github.com/korya/gotla/actions/runs/52436743680) matched the rehearsal byte for byte. We verified the notes, target architectures and embedded revisions. The downloaded Mac binary passed signature verification and the README examples.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.7.0_darwin_arm64.zip` | `c55027f1b91b36f9c2cd8056d8e3c6b95c7814f73d8be828f4422a3f3b5078a5` |
| `gotla` | `e90b8750460575b6609e68546f2799fe0c3fff97701dec30800674297d7f91f7` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.7.0/SHA256SUMS-archives) | `ef4626f2441ad1b75564dc279c884a80fd56ccc42d93a25f8e845488869c68c1` |

The Mac binary has an ad hoc signature without Developer ID signing or notarization. A dedicated clean Mac was unavailable for browser download and first launch. The publisher verifies its own rebuild before upload. We compared the public downloads with the rehearsal after publication. Linux and Windows builds remain experimental.

## v0.8.0

[gotla v0.8.0](https://github.com/korya/gotla/releases/tag/v0.8.0) fixes incorrect verdicts in four areas. Rerun affected checks with the same inputs. The maintainer approved a performance exception for this release only. The [limits](../../docs/product.md#tla-006-performance) remain unchanged.

### v0.8.0 qualification

The Apple Silicon ZIP contains revision [c5448a0](https://github.com/korya/gotla/commit/c5448a096ec0f87c4bc293b3f083c6d0e6f94ec9). It supports validation, model checking, formatting and PlusCal translation. [Master CI](https://github.com/korya/gotla/actions/runs/52681465346) passed the Intel package checks and public comparisons. All five targets passed the [native rehearsal](https://github.com/korya/gotla/actions/runs/52681889707).

| Check | Result |
| --- | --- |
| Apple Silicon acceptance | 82/82 local and 90/90 full. The suites overlap. |
| Front end | 88 trials with zero gaps |
| Pinned references | 228 validated trials with zero gaps |
| Focused checks | Safety, temporal scenarios, delivery and both EWD840 controls passed |
| [TLC verdict agreement](../../docs/compatibility.md) | 349/353 on score-v1 and 401/405 on score-v2. Zero missed violations and four inputs without a gotla verdict on each suite. |

### v0.8.0 performance

**Both full comparisons failed [TLA-006](../../docs/product.md#tla-006-performance).** Each run validated all 80 trials. Median host CPU idle time rose from 41.9% to 63.3% on the repeat. The first run missed the EWD840 elapsed limit. The repeat met all four elapsed limits. Both runs exceeded the 2.5× Manyan peak memory limit on both private workloads.

| Limit exceeded | First run | Repeat |
| --- | ---: | ---: |
| EWD840 elapsed time, gotla / Manyan | 9.896 / 7.195 ms | 8.497 / 9.178 ms |
| Private 1 peak RSS, gotla / Manyan | 2.54× | 2.59× |
| Private 2 peak RSS, gotla / Manyan | 2.64× | 2.68× |

The table reports the quieter repeat. Each cell gives the median of five trials on an Apple M4 Max with one worker. CPU time includes user and system time. Elapsed time includes startup. The comparison used unrounded values and the original pinned input hashes.

| Workload | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 7.220 | 8.497 | 7.469 |
| EWD840 | Manyan | 7.280 | 9.178 | 4.375 |
| EWD840 | everystate | 8.646 | 10.163 | 12.469 |
| EWD840 | TLC | 1,103.401 | 756.769 | 267.609 |
| MCPaxosTiny | gotla | 157.819 | 158.719 | 11.047 |
| MCPaxosTiny | Manyan | 163.460 | 170.022 | 7.188 |
| MCPaxosTiny | everystate | 344.994 | 348.925 | 14.750 |
| MCPaxosTiny | TLC | 3,035.699 | 1,727.673 | 910.172 |
| Private 1 | gotla | 4,414.279 | 4,416.206 | 16.281 |
| Private 1 | Manyan | 8,142.399 | 8,161.434 | 6.281 |
| Private 1 | everystate | 29,317.396 | 29,424.729 | 17.188 |
| Private 1 | TLC | 60,726.607 | 60,595.158 | 10,271.281 |
| Private 2 | gotla | 3,796.821 | 3,800.194 | 16.375 |
| Private 2 | Manyan | 5,001.888 | 5,012.170 | 6.109 |
| Private 2 | everystate | 16,905.722 | 16,982.023 | 17.141 |
| Private 2 | TLC | 27,779.846 | 28,572.771 | 10,260.703 |

### v0.8.0 downloads

All seven [public files](https://github.com/korya/gotla/actions/runs/52687467963) matched the rehearsal byte for byte. We checked both checksum files, all five architectures and the embedded revisions. The downloaded Mac binary passed signature verification and all 17 README command checks.

| Artifact | SHA-256 |
| --- | --- |
| `gotla_0.8.0_darwin_arm64.zip` | `5d537638787caa0974e056c92bf1bc5fad2ad6fec530eccc5f46f6bda0a8be5c` |
| `gotla` | `97d5d1d3c5191f02ddf36d6168066b23ffbd81b0b1e348e396e7ff0d64b37371` |
| [`SHA256SUMS-archives`](https://github.com/korya/gotla/releases/download/v0.8.0/SHA256SUMS-archives) | `3f8d48bbfdfe264ea4d131dd90f753d7c525cbed6e4519b13ae9d26a8f37ddae` |

The Mac binary has an ad hoc signature without Developer ID signing or notarization. A dedicated clean Mac was unavailable for browser download and first launch. The publisher verifies its own rebuild before upload. We compared all downloads with the rehearsal after publication. Linux and Windows builds remain experimental.

## v0.9.0

[gotla v0.9.0](https://github.com/korya/gotla/releases/tag/v0.9.0) supports validation, checking, formatting and PlusCal translation. The maintainer approved a one-release exception to [TLA-006](../../docs/product.md#tla-006-performance). Peak RSS reached **2.61× and 2.62× Manyan** on the two private workloads. The limit remains 2.5×. All four elapsed times and both public memory measurements passed.

### v0.9.0 qualification

[Master CI](https://github.com/korya/gotla/actions/runs/53237110032) passed after retrying the cancelled public comparison. All five platforms passed the [native rehearsal](https://github.com/korya/gotla/actions/runs/53253527883) for [70de7fd](https://github.com/korya/gotla/commit/70de7fdb34990eb2ba41989765239bd4b3e95023).

| Check | Result |
| --- | --- |
| Apple Silicon acceptance | 82/82 local and 90/90 full. The suites overlap. |
| Front end | 88 trials with zero gaps |
| Pinned references | 228 validated trials with zero gaps |
| Focused checks | Safety, temporal scenarios, delivery and both EWD840 controls passed |
| [TLC verdict agreement](../../docs/compatibility.md) | 352/353 on score-v1 and 404/405 on score-v2. No missed violations. Both suites include `expr-enabled`, where TLC passed and gotla reported unsupported. |

### v0.9.0 performance

All 80 trials validated. Each row shows whole-process medians from five rounds with one worker on the same Apple Silicon Mac. The comparison reused the pinned private inputs from v0.8.0. Median CPU idle time was 60.2%. Offline replay confirmed the two memory failures.

| Model | Tool | CPU (ms) | Elapsed (ms) | Peak RSS (MiB) |
| --- | --- | ---: | ---: | ---: |
| EWD840 | gotla | 7.369 | 8.317 | 7.328 |
| EWD840 | Manyan | 7.697 | 9.654 | 4.406 |
| EWD840 | everystate | 7.056 | 8.544 | 12.516 |
| EWD840 | TLC | 1,104.383 | 742.274 | 268.453 |
| MCPaxosTiny | gotla | 153.666 | 154.911 | 11.047 |
| MCPaxosTiny | Manyan | 164.899 | 167.487 | 7.219 |
| MCPaxosTiny | everystate | 345.885 | 348.783 | 14.750 |
| MCPaxosTiny | TLC | 3,001.084 | 1,690.132 | 906.953 |
| Private 1 | gotla | 3,986.275 | 3,992.644 | 16.359 |
| Private 1 | Manyan | 8,191.767 | 8,220.430 | 6.266 |
| Private 1 | everystate | 29,161.169 | 29,211.530 | 17.469 |
| Private 1 | TLC | 66,190.843 | 68,871.757 | 10,146.156 |
| Private 2 | gotla | 3,444.690 | 3,451.777 | 16.141 |
| Private 2 | Manyan | 5,015.165 | 5,036.519 | 6.172 |
| Private 2 | everystate | 16,867.625 | 16,958.048 | 17.203 |
| Private 2 | TLC | 27,162.653 | 27,593.060 | 10,101.516 |

### v0.9.0 downloads

The [publisher](https://github.com/korya/gotla/actions/runs/53256055610) checked its own rebuild before upload. After publication, all five public ZIPs and both checksum files matched the rehearsal byte for byte. Each executable had the expected architecture and revision. The downloaded Apple Silicon binary passed signature verification, four smoke cases and the README examples, including exit codes 0 through 4.

| Artifact | SHA-256 |
| --- | --- |
| [Archive manifest](https://github.com/korya/gotla/releases/download/v0.9.0/SHA256SUMS-archives) | `54b37079e562898745bbb6efaa0e61038950d4fc8dfedeb69ac43c94ad2582ff` |
| [Apple Silicon ZIP](https://github.com/korya/gotla/releases/download/v0.9.0/gotla_0.9.0_darwin_arm64.zip) | `e25a6d4e714064f8a8e5f59f322218a373f2efc7471de046d1139790cd289bf2` |
| Extracted `gotla` | `2967e73d8c474bad3484603abd88a3f0149cca8afb416b48a6fd73dc96bdef83` |

The Mac binary has an ad hoc signature without Developer ID signing or notarization. A dedicated clean Mac was unavailable for browser download and first launch. Linux and Windows builds remain experimental.
