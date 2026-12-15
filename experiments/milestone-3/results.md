# Milestone 3 results

The native checker passes all 38 [safety trials](../../docs/milestones/milestone-3.md#31-freeze-the-expected-behavior). On the three-state Counter model it finishes within the wall-time target and exceeds the memory target. The four release workloads still need language features before a performance comparison is meaningful.

## What the checker can establish

Run the [README examples](../../README.md#try-it) against unchanged files. Bounded passes after three distinct states. BelowTwo fails on `0 → 1 → 2`. Terminal deadlocks after `FALSE → TRUE` and passes with two states when deadlock checking is disabled. Switch shows the change from SetFlag to Done in the saved translation.

| Check | Result | What it establishes |
| --- | --- | --- |
| Focused native acceptance | 38/38 | Twelve model cases and seven CLI scenarios, twice each. Includes independent trace replay, interruption, limits and write errors. |
| Front end, local | 68/68 | Binding facts and expected process behavior for the local inputs. |
| Front end, public | 78/78 | Adds the public reference projects. |
| Front end, full | 88/88 | Includes both external configurations. Deferred features must report incomplete with the expected cause. |
| Unfiltered local release acceptance | 38/82 | All 44 remaining trials returned incomplete. This suite still fails. |

The Go-only checks passed with a restricted executable path on Apple Silicon and in a separate Intel run under Rosetta. The race detector also passed. Go reported 77.3% statement coverage across packages. That figure excludes execution inside separately built CLI processes.

The suites overlap. Count a deferred result as evidence of correct handling in the front-end tests only. The [release suite](../../docs/acceptance.md) requires the actual verdict and any requested output.

| Remaining cases | First feature blocking the check |
| --- | --- |
| Clip (3) | Constraints |
| Counter (3) | Action checks and `PrintT` |
| Mixed (4), Quiet (1), Switch (1) | Combined obligations, fairness and temporal checks |
| Progress (6), UseLimit (2) | Configuration assignments. Progress also requires temporal checks. |
| Choices (1), Values (1) | General membership and `DOMAIN` |

## First complete comparison with Manyan

I ran the [Counter probe](../../docs/development.md#compare-counter-during-development) on December 14, 2026. The Mac had an Apple M4 Max, 128 GiB, macOS 26.5.1 and Go 1.27.5. All three builds used local changes over `af07de3`. The identifiers below are SHA-256 prefixes of the native executables.

The driver checked TLC first. Each series then alternated gotla and Manyan 0.23.0 across five fresh processes each with one worker. Both completed Bounded and deadlock checking on three states. Each column uses its own median across the five valid samples. Ratios divide gotla by Manyan.

| Counter-Bounded | gotla wall | Manyan wall | Wall ratio | gotla peak RSS | Manyan peak RSS | RSS ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| First complete checker `f944f5040e00` | 3.552 ms | 3.711 ms | 95.7% | 4.80 MiB | 3.25 MiB | 147.6% |
| After language expansion `6b879471a872` | 3.741 ms | 3.989 ms | 93.8% | 4.98 MiB | 3.25 MiB | 153.4% |
| After releasing compiler data `cc3a2de04e5e` | 3.600 ms | 4.472 ms | 80.5% | 4.89 MiB | 3.27 MiB | 149.8% |

The first run was 14.3 percentage points below the 110% wall-time ceiling and 37.6 points above the memory ceiling. The last run was 29.5 points below on time and 39.8 points above on memory. Startup dominates this small example. Even the unchanged Manyan binary varied across runs. Avoid extrapolating throughput or attributing differences between series to a single change.

## Where the memory goes

I measured peak RSS with `wait4` in a separate startup experiment before expanding the language. The table gives medians of five fresh launches per command, rotating the starting command between rounds.

| Process | Peak RSS |
| --- | ---: |
| Empty Go main | 3.59 MiB |
| gotla help | 4.48 MiB |
| Validate Counter | 4.84 MiB |
| Milestone 2 check through binding | 4.84 MiB |
| First complete Counter check | 4.77 MiB |
| Same check built with `-ldflags '-s -w'` | 4.84 MiB |

The process already approaches its peak before search. Stripping symbols showed no improvement here. Packing three states alone cannot close this gap. Measure startup and peak memory again with larger inputs as they become executable.

I padded the compiler fixture with 16 MiB of text. Only the compiled program remained live across garbage collection. Returning a pointer into the compiler retained the whole source graph through its symbol table. Returning the program separately released that allocation in three repeated runs. [TestLower](../../internal/compile/lower_test.go) checks collection of the source file while the program stays live. Releasing memory after compilation cannot undo a peak already recorded by the OS.

## Costs inside the checker

These are medians of five 100 ms Go benchmark samples on the same Mac. See the [benchmark instructions](../../docs/development.md#compare-package-benchmarks). Each row measures one operation on prepared inputs. The Counter rows include worker creation, store creation and exploration of an already compiled model.

| Operation | ns/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Compile six instructions | 415 | 1,100 | 16 |
| Hash and compare scalar rows | 4.19 | 0 | 0 |
| Enumerate Next | 16.71 | 0 | 0 |
| Check a safety predicate | 4.66 | 0 | 0 |
| Insert 4,096 two-slot rows | 106,463 | 197,128 | 25 |
| Look up 4,096 known rows | 61,563 | 0 | 0 |
| Insert and look up all rows | 166,081 | 197,128 | 25 |
| Traverse 128 scripted states and 256 edges with a map | 12,197 | 21,632 | 290 |
| Reconstruct 32 states | 3,178 | 12,888 | 68 |
| Counter with exact rows | 386.7 | 912 | 15 |
| Counter with a one-byte test store | 301.4 | 640 | 13 |

I ran the same Counter benchmarks before expanding the language. Exact rows used 394.5 ns, 904 bytes and 17 allocations. Packing used 313.2 ns, 632 bytes and 15 allocations. Both stores agreed on the pass and violation. The test store rejects values outside a one-byte domain and scans rows linearly. Keep the exact indexed store for general models.

At 4,096 rows, the index and row blocks held 39.94 bytes per state including spare capacity. Looking up every row took 6,035 exact comparisons, averaging 1.47 per hit with a maximum of 22. The parent table held 5,120 slots of eight bytes each. The search walks consecutive IDs in discovery order, eliminating a second array for the queue. These storage counts exclude allocator overhead.

I compared the 18 existing benchmarks with `af07de3`. Seven showed more than 10% higher median times in separate runs. I repeated those seven with six alternating pairs of 300 ms samples. Median changes ranged from −1.2% to +1.1%. The initial slowdowns did not repeat.
