# gotla release checks

See [v0.2.0](#v020) for the current release results.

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

gotla v0.3.0 targets Apple Silicon. Linux and Windows builds for x86-64 and ARM64 remain experimental.

- Use `gotla validate` to load TLA+ modules and resolve names.
- Use `gotla check` with a TLC configuration to check invariants, actions, deadlocks and supported liveness and fairness properties.
- Use `--json` for CI. Exit 2 means the check was incomplete.
- Use [`--temporal-view`](../../docs/development.md#temporal-checks-with-view) to check liveness on a projected graph. A loop in the projection can pass through different concrete states.

The [compatibility report](../milestone-6.5/reassessment/README.md) separates repeatable TLC comparisons from open configurations. The [release procedure](../../docs/release.md) describes the platform checks.

The maintainer approved two exceptions for v0.3.0. No dedicated clean Mac runner was available for first-launch testing. The publisher checks the rebuilt archives against its own manifest before upload. We compare all seven public files with the rehearsal after publication.

The macOS binary has an ad hoc signature. It lacks Developer ID signing and Apple notarization.
