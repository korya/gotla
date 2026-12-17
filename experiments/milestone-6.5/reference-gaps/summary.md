# Investigating the 77 inconclusive TLC configurations

On December 17, 2026, we retried 76 configurations and kept one with a bundled Java class excluded. **31 yielded repeatable TLC results. Gotla matched nine passes and stopped before a verdict on 22.** No match gained independent verification. The [frozen survey](../results.md) remains at 111 agreements on 111 conclusive configurations, three independently verified.

| Original reason | Pairs | Matching passes | Gotla blocked | Still inconclusive |
| --- | ---: | ---: | ---: | ---: |
| Six-second deadline | 48 | 8 | 6 | 34 |
| Missing TLA+ modules | 24 | 1 | 13 | 10 |
| TLC rejected `ALIAS` | 4 | 0 | 3 | 1 |
| Bundled executable dependency | 1 | 0 | 0 | 1 |
| **Total** | **77** | **9** | **22** | **46** |

Pinned TLC 2.19 (v1.7.4) supplied **24** results, including all nine matches. A separate v1.8.0 probe supplied **seven** more, two with action composition enabled. Changing versions, options, dependencies and deadlines makes these diagnostic results unsuitable for extending the frozen score. Keep a single reference version for acceptance under [TLA-001 and TLA-002](../../../docs/product.md#tla-001-existing-project-inputs).

## Where retries helped

- **Deadlines.** At 30 seconds, ten of the 48 yielded repeatable results. Targeted 90-second retries added MCReachable, MCPaxosSmall, FastPaxos and MultiPaxos_MC_small. Of the remaining 34, 33 still hit a deadline in at least one round. SpanTreeRandom passed twice with different distinct-state counts of 6,473 and 6,312.
- **Dependencies.** Supplying the missing TLA+ sources resolved the import failures for all 24. Ten produced results on pinned TLC, including a match on MCtcp with 1,182 states. Four more yielded results with the newer jar and its optional composition setting.
- **Configuration parsing.** v1.8.0 accepted all four previously rejected `ALIAS` configurations. BufferedRandomAccessFile timed out. The other three reached verdicts. SlidingPuzzles also uses `ALIAS` but originally lacked a module, so it belongs in the dependency row.
- **Executable dependency.** The Tower of Hanoi Toolbox model includes `Bits.class`. We never loaded it. In a separate source-only copy, TLC twice reported a `NotSolved` violation using the TLA+ fallback. Gotla rejected `&`. Equivalence to the bundled implementation is unknown, so this pair remains excluded.

## What remains inconclusive

| Cause | Pairs | Next diagnostic |
| --- | ---: | --- |
| Deadline in one or both runs | 38 | Separate ongoing exploration, temporal analysis and memory exhaustion before allocating more time. |
| Source-only library evaluation | 4 | TestGraphs, TestMCReachability and EWD998ChanTrace attempted to enumerate `STRING` through IOUtils. SmokeEWD998_SC reached the `IOEnvExec` placeholder. Review the required overrides and effects. |
| Non-enumerable sequences | 2 | Inspect the bounds needed by YoYoAllGraphs and MCEWD687a. Changing those bounds would create different models. |
| Unstable state counts | 1 | Investigate SpanTreeRandom's sampling before considering it a repeatable reference. |
| Executable dependency | 1 | Establish whether the Hanoi source fallback is equivalent. |

A blanket timeout increase has limited value. In ElevatorLivenessLarge, TLC exhausted its exploration queue at 50,653 distinct states and still had temporal checks pending at 90 seconds. Both 240-second retries timed out. Gotla reported a pass at the same count, which cannot establish liveness agreement. CoffeeCan3000Beans showed a heap error during initialization. The deadline label alone does not identify the cause.

## What stops gotla

All 22 differences are refusals or errors before a verdict. None demonstrates an opposite verdict. The first diagnostic can hide further problems.

| First blocker | Pairs | Examples and follow-up |
| --- | ---: | --- |
| Syntax | 7 | `\prec` in Bakery and EWD998ChanID, `**` in a Quicksort proof, `^^` in two SDP models, `&` in Hanoi and a qualified fairness subscript in ParReach. |
| Name resolution | 3 | Both YoYo configurations import the same declaration twice. MCKVsnap passes `\intersect` as an operator argument. |
| Response properties | 2 | Both Byzantine broadcast models express leads-to as `[](P => <>Q)`. |
| Sequence domains | 2 | MCLamportMutex passes with 724,274 states. MCCheckpointCoordinationFailure violates `SafetyInvariant`. Both require reasoning about `Seq` without enumerating the whole set. |
| `ALIAS` | 3 | DiningPhilosophers, TokenRing and SlidingPuzzles need trace projection. Dropping the directive in scratch copies reproduced the two pass counts and the `KlotskiGoal` violation. Trace rendering still needs a check. |
| Symmetry | 1 | MultiPaxos selects a permutation group conditionally. Substituting the group selected for this configuration reproduced 343,796 states. |
| Runtime information | 1 | MCDieHardest reads `TLCGet("config")`. TLC finds a `NotSolved` violation. |
| Temporal assumptions | 2 | MCCRDT and MCReplicatedLog require action composition in TLC and use temporal formulas that gotla cannot compile. |
| Computed `VIEW` | 1 | MCDistributedReplicatedLog needs a liveness witness under a state projection. |

### First implementation candidates

A temporary build tried three changes on unchanged public inputs. Each matched the TLC pass and distinct-state count in one exploratory run. These results have no effect on the table above.

| Change | Models | Distinct states | Regression to guard against |
| --- | --- | ---: | --- |
| Lower `[](P => <>Q)` to `P ~> Q` for state predicates | bcastByz, bcastByzNoBcast | 14,424 and 45 | Preserve the separate meaning of eventual stabilization. Test a response that never arrives. |
| Recognize the same declaration through repeated parameter-free local instances | MCYoYoNoPruning, MCYoYoPruning | 60 and 102 | Keep conflicts for different declarations and substitutions. |
| Parse a qualified fairness subscript | MCParReach | 393 | Resolve both `R!vars` and `R!Next` in `WF_R!vars(R!Next)` and check the right instance. |

Start with these five cases, then exercise `Seq` membership with both the passing and failing models. Check the actual safety trace against the original inputs. Parsing `\prec` alone exposed another proof reference in Bakery and `++` in EWD998ChanID. Accepting `**` in the Quicksort proof led to a timeout. Neither probe establishes compatibility.

### Why the replicated-log result needs review

Pinned TLC reported a temporal violation twice without identifying the property. With the newer jar, the combined run named both `AllExtending` and `InSync` once and only `InSync` once. The survey recorded exit 13 for that profile. Running each property in isolation twice on each version gave a consistent split. `AllExtending` passed and `InSync` failed.

The first trace has log lengths `(0,0,0) → (0,3,0) → (0,3,2) → (2,3,2)`. An `Extend` step cannot literally shrink the logs back to `(0,3,0)`. A successor with lengths `(2,5,2)` has that view after `DropCommonPrefix` removes two entries from each log. A loop in the projected graph needs a separate check that the concrete behavior witnesses the violation. Keep this case outside verified credit.

## How to interpret the retries

The [original survey](../conclusive/summary.md) used a six-second process limit. These runs used the same [Examples snapshot](https://github.com/tlaplus/Examples/tree/e49bb98b42b19f73a9b9f449e6b6563a44156406), gotla `c3a9c6f90053c8e3667f1c84a564c8bfcb7916f7`, one worker per checker, a 512 MiB JVM heap and a 512 MiB Go memory target. Each side ran twice on independent input copies, including SANY or `validate`. Some batches overlapped. Use the results for compatibility investigation only.

Temporary Go test overlays adapted the [survey procedure](../../../docs/development.md#survey-tlc-compatibility). Select the module and config keys for each profile in [pairs.csv](pairs.csv) before scheduling, set the per-process deadline and job limit below, and load the indicated additional sources by digest with project files taking precedence. Use the indicated jar for both SANY and TLC and check its digest during replay. The repository's standard command still runs the frozen profile.

| Profile in selection order | Pairs | Seconds | Jobs | TLC release | Additional sources | Purpose |
| --- | ---: | ---: | ---: | --- | ---: | --- |
| extended | 52 | 30 | 8 | v1.7.4 | 0 | All timeouts and four configuration errors |
| sources | 24 | 30 | 8 | v1.7.4 | 14 | All missing imports |
| imports | 2 | 30 | 8 | v1.7.4 | 16 | Add `CSV` and `VectorClocks` for transitive imports |
| longer | 6 | 90 | 4 | v1.7.4 | 0 | Selected slower models and repeat controls |
| boundary | 1 | 90 | 4 | v1.7.4 | 0 | MultiPaxos finished once at 30 seconds |
| alternate | 28 | 30 | 8 | v1.8.0 | 16 | Recheck imports and `ALIAS` parsing |
| composition | 2 | 30 | 8 | v1.8.0 | 16 | Enable `-Dtlc2.tool.impl.Tool.cdot=true` as requested by the models |
| elevator | 1 | 240 | 2 | v1.7.4 | 0 | Let the temporal check continue after exploration |
| excluded | 1 | — | — | — | — | Original executable dependency row |

Filter `selected=yes` for one row per original module and configuration. Select the first conclusive profile, otherwise the final attempt. The remaining rows preserve overlaps, timeouts and cross-version differences. `baseline` is the original reason. `unverified` means matching verdicts awaiting independent review, `candidate-gap` means a gotla blocker, and `reference-gap` means there is no usable reference result for that attempt.

### Reproduction details

The additional modules came from [CommunityModules](https://github.com/tlaplus/CommunityModules/tree/1208ecff78e617762ca5d85d2bcdd75a06cc7a13/modules) and [TLAPM](https://github.com/tlaplus/tlapm/tree/3d9a552eaa963ed13473bdbe2313bc5dfdb31833/library) (`SequenceTheorems.tla` only). The [alternate release](https://github.com/tlaplus/tlaplus/releases/tag/v1.8.0) used `tla2tools.jar` with SHA-256 `b6cd3c359d6b9f5ee8af6699fb8e0e87606cbbff644954fbe79fd8f4b68da6f7`. The gotla executable built with `go build -trimpath -buildvcs=true` had SHA-256 `6b21d8e50ee6324fe6f0fa1e2b691ea8774e2cfd9cc8ef67cf126c1e32d73b9b`.

<details>
<summary>Additional module SHA-256 digests and survey receipts</summary>

```json
{
  "BagsExt.tla": "f33833f1c20ca97aee90129996180e179fd41cab4362b5a0333fcbb617b4b03c",
  "Bitwise.tla": "35e2ba7cd18f83232f1f5b5c6e6b2030aa7927eef5abd64ffffddbde12b3d66a",
  "CSV.tla": "ecb845154f558670d1e432fcb46ee013c6a64eedea8d8656ebbfbca06e63a7a3",
  "Combinatorics.tla": "c07c9ab36bb543332573258d57b5e5a1be9d96c982319aa0b92cd218025afc35",
  "DyadicRationals.tla": "ba382ab4c561af6f575649a93e050d57d6395a8314925950d0285715763223af",
  "FiniteSetsExt.tla": "dc5d6944395dd18e2f8acf696296808a9460cbbf1b9888f88c5ac4c83a5237f9",
  "FunctionTheorems.tla": "f89871fb5b35d2fc54f583b12adb489dd6660be7aced67ab295fba0d4999c116",
  "Graphs.tla": "df8e76bd5841dec1e578c68f7b41e65c88e30b2670b188c6f09bd1b534eba135",
  "IOUtils.tla": "c107b97b6fa302f0c84855eaa8b6b6cd536710302e7e2e5ebbbbbd47accad4ad",
  "Json.tla": "2c148bc47f20e6d2585029dcbeb9cdfc75fd423c7ce13fee2933cee84154c6cb",
  "Relation.tla": "89807adef4e91e63d1cb54bc91199063ec50c39106aa27373cf49e475dd828af",
  "SVG.tla": "a4d127c92ebc756b9f5c4bee354fd474f83a612e188915989212d197ab17747a",
  "SequenceTheorems.tla": "1fdbed9077bba9db329e499535be29f8d2e6fba3a2b338e364c3b0ec56596bf9",
  "SequencesExt.tla": "8b96d0ff74836cca2adfb7da3b32846ca64c4d466d543b55c8d05c32b64aa0f6",
  "UndirectedGraphs.tla": "396a93b959795f3057bed9ee88ffbb76e5f8364bc5c474e01f5a8ce3e1d73875",
  "VectorClocks.tla": "69cc7f09a0b1048495843778ba34afd3e1cb11881cd8e1ce7b725b376aeb9a6a"
}
```

Each retry profile includes the SHA-256 digest of Python's `json.dumps([ids, pins], sort_keys=True).encode()` before the catalog and tool digests. `ids` lists the zero-based data row positions in [the original CSV](../conclusive/pairs.csv) in ascending order. `pins` maps the extra filenames to their digests and is empty when no extra modules were loaded. Profiles using the alternate jar include its digest before the selection digest.

#### extended

- Profile retry-extended d0d1e4de1428aed049cdb4beffc5e043990dae4a7d2b7e1b31595859517cdfa4 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 30s workers=1 jobs=8 rounds=2 512MiB local-first
- Reference reference-3105956969:a89cedd265a994370e91b3be40e05c2a2e0c204557832b157784871940e47433 at 2026-12-17T14:20:26Z
- Candidate candidate-3003073605:0ebf83ef5bf497c76cc0991159f2d901b59203bf17759f2bd391d8393ffec8f1 at 2026-12-17T14:22:53Z

#### sources

- Profile retry-sources 88b42450cacf541614e9dbc70e29b4072ba30af9868de814bcb8470b974cfbb2 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 30s workers=1 jobs=8 rounds=2 512MiB local-first
- Reference reference-2763901026:68b687603bae09c94231f1e1af046c9f9faa24e3db5f22c4e9d50600c7689009 at 2026-12-17T14:21:05Z
- Candidate candidate-3852815921:bc939b6e578378e8454d4d8a709dd45461819a2b3d8f9e53c56365b2ce68e63c at 2026-12-17T14:21:03Z

#### imports

- Profile retry-imports 688e9fa5265ca4205afa977042b870657736b9e65865deb95826eeae4fe5e096 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 30s workers=1 jobs=8 rounds=2 512MiB local-first
- Reference reference-1303551756:e60b4c074a31e83e3aca0527ad43618bd0fb0da25967c64d8c262fb10033f9ec at 2026-12-17T14:21:57Z
- Candidate candidate-1679414755:c85ae03942169bc4cbc68ab86d5b633f74ac8ac91e42202864e6877635e55c50 at 2026-12-17T14:21:56Z

#### longer

- Profile retry-longer 5ab478eb527ce6b11f5789ced483fffd5a4a422348bc2f9083e3d9234f1d3e33 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 1m30s workers=1 jobs=4 rounds=2 512MiB local-first
- Reference reference-1459337991:dc3dfc8ac23e9cd05736f798739ea8fba8ac33879ded02700237639b517529ac at 2026-12-17T14:25:40Z
- Candidate candidate-2400666779:62c253f428588c74a02f60b47709bf5e41fc8ef2fefcbd93c5753dcb40caaff7 at 2026-12-17T14:25:23Z

#### boundary

- Profile retry-boundary 42dfe3a5576abf11a9adeac0d9ae60f4a182fafca5167af1826c527315e26b91 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 1m30s workers=1 jobs=4 rounds=2 512MiB local-first
- Reference reference-3860800217:a581c69b7ccb6767881c98b816fbd50637cce0a2f68ada4c0e15ff62282bf227 at 2026-12-17T14:26:50Z
- Candidate candidate-1462221416:484eab98217b3771789736edc4d65d484ebd370b7360e7d62c67339aeb5404c9 at 2026-12-17T14:26:49Z

#### alternate

- Profile retry-alternate b6cd3c359d6b9f5ee8af6699fb8e0e87606cbbff644954fbe79fd8f4b68da6f7 e6b7d9cc1b4c2c35397915ca5f99fea3ea8195b24001a18c734020f9330cb7df 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 30s workers=1 jobs=8 rounds=2 512MiB local-first
- Reference reference-2917533620:3137d55bf49447387c379299710d0012bb54b7b6065d7f591f12851c8a4de3bc at 2026-12-17T14:22:01Z
- Candidate candidate-505046560:db77688917ab9c5fba671a8cecdc2d907017de1d84b4e28c6118ed1cc21e8b2a at 2026-12-17T14:21:59Z

#### composition

- Profile retry-composition-cdot b6cd3c359d6b9f5ee8af6699fb8e0e87606cbbff644954fbe79fd8f4b68da6f7 e55e87d67330b0d7ba8a0239b187b0d77a4cc637ace54c27385055269b3bd4f8 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 30s workers=1 jobs=8 rounds=2 512MiB local-first
- Reference reference-2905097423:78dffdadd29aa5d23a785a248100d0997a9ebfa2ded4a67158fab7e69b0a87bd at 2026-12-17T14:22:44Z
- Candidate candidate-2694328520:16d6b8df42fc7b93af4b3a15db45db3269798794c958841d371b0187226a8f32 at 2026-12-17T14:22:43Z

#### elevator

- Profile retry-elevator e99effb667c86965143d8c991ae5f1a91a26f6f171772a81be2b3a085ac165cc 3f8b54aaedce514f0063ed8fc3376538ca42c27f5d4b0b3c7ee46e51d87af011 bb12ac4726afebfadb46302e5a528273b2a7b27c5e8fb34aac8f98b3fc96981a 4m0s workers=1 jobs=2 rounds=2 512MiB local-first
- Reference reference-1222937483:2b1b29db8631341695cc4608191b50787c5973e8bc953269a2dfc7c6874798ca at 2026-12-17T14:28:22Z
- Candidate candidate-4153838451:7f95f30af061d62a0dcc6de0b5ffa4596620dd3e90c8c2e93f15783e07778a4d at 2026-12-17T14:28:20Z

</details>
