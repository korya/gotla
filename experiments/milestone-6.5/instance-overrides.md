# Why gotla missed violations under INSTANCE

Gotla checked the original definition after accepting a configuration that replaced it. Copied symbols can lose assignments and shared symbols can collapse two different assignments. Use the [same scoped lookup](../../docs/milestones/instance-overrides.md) during binding and compilation.

The investigation below describes `3ca624b`. See the [implementation results](#implementation-results) for the candidate.

## Symptom and scope

The [weak fairness example in #91](https://github.com/korya/gotla/issues/91) passes incorrectly on builds from v0.3.0, v0.5.0, v0.6.0, v0.7.0 and `3ca624b`. Those are the revisions tested. The first affected release is unknown.

To reproduce, stage the three files in `missed-progress-WF` from [instances.json](../../testdata/compatibility/score-v1/instances.json) in an empty directory. Use the [pinned tools](../../docs/compatibility.md#check-the-frozen-reference) and run these commands there.

```sh
gotla check Audit.tla --config Audit.cfg --workers 1 --max-states 1000 --json
java -cp "$TLA2TOOLS_JAR" tlc2.TLC -workers 1 -config Audit.cfg Audit
```

Gotla returned exit 0.

```json
{"version":1,"outcome":"pass","pending":[],"completed":["Check","deadlock"],"exhaustive":true,"count":3}
```

TLC 2.19 returned exit 13 and printed the following states.

```text
State 1: <Initial predicate>
x = 0

State 2: Stuttering
```

I reran all 57 instance inputs on Apple Silicon with one worker. TLC returned 55 verdicts and two configuration errors. Gotla missed 11 invariant violations and two temporal violations. It also reported two extra temporal violations. One independent case, `expr-enabled`, stopped with `unsupported:ENABLED assignment`.

## Causal chain

1. **Why did progress appear inevitable?** The checker explored the cycle through 0, 1 and 2 under fairness. **Evidence.** The run counted three states. The fixture increments modulo three only on the false branch.
2. **Why did the false branch run?** Lowering retained `F == FALSE` despite `I!F = TRUE`. **Evidence.** Changing the source to true and removing the assignment reproduced the loop at zero under both fairness strengths.
3. **Why did lookup miss?** The target and reference had different symbol addresses. **Evidence.** An instrumented build logged `hit=false bypass=true` for the same module and declaration ID. Even a pointer hit would encounter the qualified bypass in [bindings.go](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/bindings.go#L92-L130).
4. **Why were the addresses different?** The binder copied the export to carry context. Resolution attached that context to a reference instead. **Evidence.** Compare [find](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/bind/bind.go#L23-L43) with [lookup](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolve/project.go#L332-L386). The trace showed matching instance frames on this direct call.
5. **Why can a copy change semantics?** The model lacks a shared identity for configured exports. **Evidence.** Commit `a5539f1` introduced contextual copies. Commit `647b96a` indexed replacements and assignments by pointer. Commit `058ef35` protected original calls through named instances. Its qualified bypass also excludes explicit replacements if applied indiscriminately.

The **symptom** is a wrong verdict. The **proximate cause** is the missed assignment. The **root cause** is using a symbol address for both declaration identity and configuration scope.

## Siblings and falsification

- **Critical, anonymous imports.** The resolver copies exports at [project.go](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/resolve/project.go#L151-L168). Module assignments miss the copy. Root assignments on that copy can miss references inside the original helper. Both traces showed `hit=false bypass=false`.
- **Critical, conflicting scopes.** [Lowering](https://github.com/korya/gotla/blob/3ca624bf3dbd5bb28e7fea06e81a345cc3ea5c44/internal/compile/lower.go#L474-L482) overwrites earlier settings on the same pointer. With `EXTENDS Integers, Support` and `I == INSTANCE Support`, set `F = FALSE` and `F = [Support] TRUE`. Reverse their order. In the safety fixture, gotla changed from violation to pass for `I!F`. TLC reported a violation both times.
- **High, operator calls.** With `F(v) == v` and `I!F <- Yes`, direct `I!F(FALSE)` stayed false in gotla. TLC used `Yes(v) == TRUE`. A helper calling the original stayed false in both tools.
- **Audit separately.** Directives, temporal splitting and compiler shortcuts also inspect symbols. Their exposure warrants tests. The frozen counts do not establish a defect in every caller.

A fairness bug would survive an isolated change to definition selection. Both fairness counterexamples returned after changing only compilation. A name-only rule would change `J!F` and a helper's internal `F` when only `I!F` was configured. TLC preserved both controls.

## Fix proposals

**Containment.** In the binder, stop before checking an unresolved instance assignment and report an incomplete result. Test exit 2, cause and pending checks. This prevents false passes for detected forms but rejects working cases and leaves collisions elsewhere. Revert the guard once scoped selection covers them.

**Recommended.** Bind distinct export paths and defining modules once. Use that selection in all consumers. Test sibling isolation, precedence and trace replay before rollout. Keep the conformance checks if reverting the lookup. Fall back to explicit incompleteness for affected valid forms until repaired.

### Counterfactual

**Confirmed for the captured failures.** Keeping both settings and selecting by scope breaks link five. The diagnostic selected true for `I!F`, so `Next` kept zero. Gotla returned exit 1 with `loop: 1` and one state under both fairness strengths. The safety variant produced 0 → 1 → 2.

I compared every recovered default violation with the TLC state sequence. Both loop markers and all 11 safety paths agreed. Both reversed progress controls passed exhaustively with three states.

| Frozen suite | Base matches | Diagnostic matches | Missed before → after | Extra before → after |
| --- | ---: | ---: | ---: | ---: |
| score-v1 | 292/353 (82.72%) | 307/353 (86.97%) | 30 → 17 | 11 → 9 |
| score-v2, including v1 | 316/405 (78.02%) | 343/405 (84.69%) | 38 → 21 | 31 → 21 |

The [comparison procedure](../../docs/compatibility.md#compare-a-checker-pr) found only recovered matches. Each suite retained 20 cases without a gotla verdict. The two builds had SHA-256 prefixes `8855e6980a10` and `209978e64029`.

The first probe still lost a setting on shared exports. Keeping all assignments corrected both failing order tests. The revised diagnostic agreed on pass versus violation in 117 additional conclusive trials across four batches (27, 32, 26 and 32). These overlap and include controls. They carry no score or independent replay claim. TLC errors on separate syntax and directive probes supply no verdict evidence.

I used disposable worktrees and restored the original checkout before drafting the plan. The diagnostic scanned assignments during compilation. It tested semantics only. No product code, reference expectations or performance estimates come from the probe.

### Reproduce the 32 precedence trials

Use the safety example in #91 with `F == FALSE` and `Use == F` in Support. Keep `I == INSTANCE Support` in Audit. Import Support a second way, through either `EXTENDS` or an anonymous `INSTANCE Support`. Replace the guard in `Next` with each column below. Test both orders of the two assignments in each row.

| Root F | F in [Support] | F | Use | I!F | I!Use |
| --- | --- | --- | --- | --- | --- |
| FALSE | TRUE | pass | pass | violation | pass |
| TRUE | FALSE | violation | violation | pass | violation |

The two import choices, two polarities, two orders and four guards give 32 runs. Both TLC and the revised probe gave the displayed results in either order for each import choice. Master differed in 15 runs. The earlier batch of 32 covered substitution and control variants separately.

### Parameterized exports

Follow-up probes tested argument passing separately from the 117 trials. Declare `CONSTANT K`, `F == K` and `G(v) == K /\ v` in Support. Use `I(k) == INSTANCE Support WITH K <- k` in Audit. As above, a true guard leads to an invariant violation.

| Configuration | Guard pair | TLC 2.19 results in order |
| --- | --- | --- |
| `I!F = TRUE` | `I(FALSE)!F`, `I(TRUE)!F` | violation, violation |
| `I!F <- Neg` with `Neg(v) == ~v` | same | violation, pass |
| `I!F <- Allow` with `Allow == TRUE` | same | arity error, arity error |
| `I!G <- First` with `First(a,b) == a` | `I(FALSE)!G(TRUE)`, `I(TRUE)!G(FALSE)` | pass, violation |
| `I!G <- Second` with `Second(a,b) == b` | same | violation, pass |
| `I!G <- Unary` with `Unary(a) == a` | same | arity error, arity error |
| `I!G = TRUE` | same | violation, violation |

Master rejected the matching unary and binary replacements. With `H == FALSE` in Audit, TLC rejected `H <- I!F` with exit 255. TLC rejected `INVARIANT I!F` with exit 151. These diagnostics do not establish a verdict. The diagnostic compiler did not implement argument forwarding. Verify it in production before claiming support.

### Follow-up on nested exports

A setting in an intermediate module can override the defining module. The initial probe only distinguished an exact export from the original declaration. These additional runs used the unchanged `3ca624b` binary and pinned TLC 2.19. They test the reference rules separately from the diagnostic scores.

| Batch of paired runs | TLC pass | Invariant failure | Configuration error | TLC exception |
| --- | ---: | ---: | ---: | ---: |
| Parent arguments, lazy literals and mixed settings | 12 | 11 | 5 | 2 |
| Reversed assignments, helpers and nested scopes | 9 | 12 | 2 | 2 |
| Three levels of precedence | 10 | 8 | 0 | 0 |
| Intermediate operator replacements and state arguments | 6 | 5 | 4 | 2 |
| Total | 37 | 36 | 11 | 6 |

These 90 runs include repetitions. They produced 73 ordinary verdicts, 11 configuration errors (exit 151) and six exceptions (exit 75). None change the score denominators.

#### Baseline and repeat procedure

The unmodified checker gave the same verdict class as TLC on 31 of the 73 conclusive trials. I compared exit categories and violation kinds here. The frozen scorer separately checks counts and trace structure.

| Batch | Same verdict | Missed | Extra | Input error on a conclusive model |
| --- | ---: | ---: | ---: | ---: |
| Parent arguments | 5 | 0 | 3 | 15 |
| Reversed assignments | 14 | 3 | 2 | 2 |
| Three levels | 10 | 2 | 6 | 0 |
| Intermediate replacements | 2 | 4 | 0 | 5 |
| Total | 31 | 9 | 11 | 22 |

On all 90 runs, the root passed `validate` before and after formatting a copy. A second `fmt` preview returned identical bytes. These operations read the module independently of the configuration.

<details>
<summary>Reconstruct the four batches</summary>

Use `EXTENDS Integers`, `VARIABLE x`, `Init == x=0`, `Next == x'=IF guard THEN (x+1)%3 ELSE 0` and `Check == x<=1`. Select `INIT Init`, `NEXT Next` and `INVARIANT Check`. Substitute each guard directly. Use the same commands as the reproduction above. Each definition below belongs to Audit unless specified otherwise.

Define `Allow == TRUE`, `Deny == FALSE`, `Neg(a) == ~a` and `Pos(a) == a`. Define First and Second as binary projections and One, Two and Three as ternary projections. Use the parameterized Support module above with `Use == F`. Use `I(k) == INSTANCE Support WITH K <- k` unless a row changes it.

| Batch | Guard and setting combinations | Runs |
| --- | --- | ---: |
| 1 | With `I!F <- Neg`, use the two-call conjunction below, `I(x=2)!F`, `I(FALSE)!Use` and `I(FALSE)!F`. For the last one change the substitution to `K <- ~k`. | 4 |
| 1 | Use `I(FALSE)!G(FALSE)` with `G <- [Support] Neg` or First. Use `I(FALSE)!F` with `F <- [Support] Allow` or Neg. Also try `I!F <- Neg` together with `Neg <- Pos` on the latter guard. | 5 |
| 1 | Both unused division expressions and the nine projections below. | 11 |
| 1 | Use the five pairs below with both `I!F` and `I!Use`. | 10 |
| 2 | Use the last two pairs below and the first pair on `I!F`, each in both orders. | 6 |
| 2 | Try `K = TRUE`, `F = [Support] TRUE` and `F <- [Support] Allow` on `I(FALSE)!F`. Try `G <- [Support] Neg` and `G = [Support] TRUE` on `I(FALSE)!G(FALSE)`. Repeat each through `I(FALSE)!Test` with `Test == F` or `Test == G(FALSE)` in Support. | 10 |
| 2 | First three rows of the scope table below. | 9 |
| 3 | Last three rows in both orders. | 18 |
| 4 | Use the direct and helper expressions in the exception example with each of First, Second, One and Neg as the replacement. | 8 |
| 4 | Use `I(x=0)!F`, `I(x=1)!F` and their equality. Try `I!F <- Neg`, `I!F = TRUE` and `I!F = FALSE` separately. | 9 |

For the five pairs use `I == INSTANCE Support WITH K <- FALSE`. Write each pair on consecutive lines under CONSTANT.

1. `I!F = FALSE` and `F <- [Support] Allow`
2. The reverse of pair 1
3. `I!F <- Deny` and `F <- [Support] Allow`
4. `I!F <- Allow` and `Allow <- Deny`
5. `I!F <- Allow` and `Allow = FALSE`

</details>

#### Scope order

Use the same modulo-three safety check. Define `CONSTANT K`, `F == K` and `Use == F` in Support. Define `J == INSTANCE Support WITH K <- FALSE` and `H == J!F` in Middle. In Audit declare `I == INSTANCE Middle`. For each column, substitute the column expression into the guard. A true guard violates the invariant at two.

| Settings under CONSTANT | I!J!F | I!H | I!J!Use |
| --- | --- | --- | --- |
| `I!J!F = TRUE` | violation | pass | pass |
| `J!F = [Middle] TRUE` | violation | violation | pass |
| `F = [Support] TRUE` | violation | violation | violation |
| `I!J!F = FALSE` and `J!F = [Middle] TRUE` | pass | violation | pass |
| `J!F = [Middle] FALSE` and `F = [Support] TRUE` | pass | pass | violation |
| Both settings above plus `I!J!F = TRUE` | violation | pass | violation |

The last three rows ran in forward and reverse order. Both orders gave the displayed results. These 18 trials form the third batch. The first three rows belong to the second batch. Gotla missed both violations in the second row on master.

#### Argument order and evaluation

Keep `G(v) == K /\ v` in Support. In Middle use `CONSTANT W` and `J(j) == INSTANCE Support WITH K <- W /\ j`. In Audit declare `I(k) == INSTANCE Middle WITH W <- k`. Replace `I!J!G` with each of three operators returning a different argument. Set exactly one of the three arguments to true.

| Replacement body for parameters (a,b,c) | I(TRUE)!J(FALSE)!G(FALSE) | I(FALSE)!J(TRUE)!G(FALSE) | I(FALSE)!J(FALSE)!G(TRUE) |
| --- | --- | --- | --- |
| a | violation | pass | pass |
| b | pass | violation | pass |
| c | pass | pass | violation |

The original conjunction is always false on these inputs. This distinguishes forwarding the original arguments from forwarding the substituted expression. The current binder rejected all nine matching signatures.

Use the single-parent example above with `I!F <- Neg`. The guard `I(FALSE)!F /\ ~I(TRUE)!F` violated the invariant. The guards `I(x=0)!F` and `I(x=1)!F` both passed, with one and two distinct states respectively. This checks that an export has a stable identity while its actual arguments vary by use and state.

With `I!G = TRUE`, the guard `I(FALSE)!G(1 \div 0 = 0)` violated the invariant. With `I!F = TRUE`, so did `I(1 \div 0 = 0)!F`. TLC skipped the unused arguments. The literal path must avoid evaluating them.

#### Where the reference stops

Use `I == INSTANCE Support WITH K <- FALSE`, `Allow == TRUE` and `Deny == FALSE` in Audit. Use `I!F` as the guard. All three definitions take zero arguments.

TLC rejected both orders of `I!F <- Allow` and `Allow <- Deny`. TLC named Allow on both sides of the replacement chain. Replacing the second setting with `Allow = FALSE` produced a pass in either order. Keep these checks separate from module replacements.

A direct call can give TLC more arguments than a module replacement accepts. In the nested example use `J!G <- [Middle] First` with `First(a,b) == a`. TLC accepted the two-argument signature. Then it threw `ArrayIndexOutOfBoundsException` evaluating `I(TRUE)!J(FALSE)!G(TRUE)`. It also threw for `Second(a,b) == b`.

With `H == J(FALSE)!G(TRUE)` in Middle, the guard `I(TRUE)!H` passed for First and failed for Second. The call written in Middle supplies exactly two arguments. TLC rejected unary and ternary replacements for this setting at configuration time. A Java exception establishes no expected verdict. Keep direct calls with excess parent arguments outside the supported subset until independently verified.

### Indirect references

These paired controls use the modulo-three safety example. They supplement the 90 runs above.

**Implicit substitutions.** Import `INSTANCE Support WITH K <- FALSE`. In Middle declare `CONSTANT F` and `Call == F`. In Audit test `M!Call` with `M == INSTANCE Middle` and with `M == INSTANCE Middle WITH F <- F`.

| Setting | TLC for both | Master implicit | Master explicit |
| --- | --- | --- | --- |
| `F = TRUE` | violation | pass | violation |
| `F <- Allow` | violation | pass | violation |
| `F = [Support] TRUE` | violation | violation | pass |

**Operator arguments.** Use `I == INSTANCE Support WITH K <- FALSE`, `Apply(Op(_),u) == Op(u)` and `Via(Op(_),u) == Apply(Op,u)`. Extend Sequences for the last column. Declare `Neg(a) == ~a` and `G(v) == K /\ v` in their previous modules.

| Setting | Apply(I!G,TRUE) | Apply(I!G,FALSE) | Via(I!G,FALSE) | `SelectSeq(<<FALSE>>,I!G) = <<FALSE>>` |
| --- | --- | --- | --- | --- |
| `I!G <- Neg` | pass | violation | violation | violation |
| `I!G = TRUE` | violation | violation | violation | TLC exit 255 |
| `I!G = FALSE` | pass | pass | pass | TLC exit 255 |

The last column asks whether the sequence keeps its element. TLC also rejected `Apply(I(FALSE)!G,TRUE)` with a parameterized I during semantic analysis (exit 150). Keep these errors separate from conclusive results.

**Directives.** Use `Next == x'=(x+1)%3` and `Check == I!F \/ x<=1`. Compare `INVARIANT Check` with `PROPERTY T` for `T == [] (I!F \/ x<=1)`.

TLC passed both under `I!F = TRUE` or `I!F <- Allow`. Both failed under `I!F = FALSE`. Directly naming `I!F` as the invariant or property instead yielded configuration errors (exit 151). This supplies no verdict for a bare directive.

## Prevention

Use one lookup contract, paired positive and negative CLI controls and independent trace checks. Preserve both assignment orders. Document the difference between the exported name and a lexical reference in the defining module.

## Implementation results

The candidate uses the [shared index](../../internal/model/overrides.go) for settings in each configuration. The base at `3ca624b` failed 25 of the first CLI regression cases. The tests cover both assignment orders, implicit suppliers, applied operators, indexed values and callbacks. They check a violation on the return edge to zero, emitted values and pending checks. The independent front-end tests reject deliberately swapped paths even when both exports share a declaration.

The comparison used the [frozen suites](../../docs/compatibility.md#compare-a-checker-pr) without changing inputs or expectations. The SHA-256 prefixes were `8855e6980a10` for the base and `b5be47e40f35` for the development build.

A clean build of `0a82085` reproduced every case result on both suites. Its SHA-256 prefix was `330ac8fc7fdb`. The performance table uses the original development build.

| Suite | Agreement before → after | Missed violations | Extra violations | No gotla verdict | No TLC verdict |
| --- | --- | --- | --- | --- | --- |
| Default | 292/353 → 307/353 (86.97%) | 30 → 17 | 11 → 9 | 20 | 93 |
| Expanded, including default | 316/405 → 343/405 (84.69%) | 38 → 21 | 31 → 21 | 20 | 101 |

No match was lost. Neither suite gained a missed violation or changed an unscored observation. TLC and the candidate agreed on the state sequences for all 17 recovered violations, including the two one-state stuttering loops. The two default progress controls completed with three distinct states each. The eight additional passing controls each visited one state.

| Cases | Recovered violations | Recovered passes |
| --- | ---: | ---: |
| Named and anonymous literal or operator settings | 4 | 0 |
| Sibling isolation | 4 | 0 |
| Anonymous helper and qualified path controls | 3 | 0 |
| Weak and strong fairness | 2 | 2 |
| Expanded guard and invariant matrix | 4 | 8 |

The candidate also matched the verdicts on 117 earlier trials and 73 conclusive argument and precedence trials. All 90 inputs in the latter group validated before and after formatting with an identical second preview. These experiments overlap and add no score credit. The unrelated `expr-enabled` case still returns incomplete.

Three temporal checks used `Check == I!Goal` with `PROPERTY Check`. Both tools found the one-state loop after replacing the exact export or its module definition. Both passed when only a sibling changed. TLC 2.19 rejected all three `PROPERTY I!Goal` variants with exit 151. Gotla accepts those direct names as an extension. The direct cases provide no agreement evidence.

### Re-exports and standard operators

Another 70 trials varied the import method, setting scope, assignment order and helper calls. A setting on Middle’s shared export can supersede a setting on Support. A substituted export keeps its own identity. If two other modules both configure the same shared export, the checker stops incomplete with the requested checks pending.

Fifteen conclusive trials covered `Len` imported through Sequences. With `Zero(s) == 0`, the setting `I!Len <- Zero` affects the named call alone. The setting `Len <- [Support] Zero` also affects the other instance and the helper. All 85 conclusive re-export and standard operator trials agreed with TLC. The [CLI tests](../../cmd/gotla/overrides_test.go) retain both patterns.

### Performance

I measured both gotla binaries on the same Apple M4 Max with Go 1.27.5. The [pinned references](../../testdata/tools.json) were Manyan 0.23.0, everystate 0.4.6 and TLC 2.19 on Temurin 21.0.13.1+2. All tools ran the same checks on the same four inputs with one worker.

The private working files had changed since pinning. I staged the four original files from local Git history outside the repository and verified every SHA-256 against the original manifest. The working files and pins stayed unchanged.

A temporary Go test overlay extended the [comparison runner](../../cmd/reference/comparison_test.go). It included EWD840, recorded process CPU time and selected two groups. TLC and everystate ran first. The base, Manyan and candidate ran together in a separate series. Each group ran serially and reversed order on alternate rounds. The tables give medians of five validated runs per tool and workload.

The Mac had other work running. One Private 1 base run took 8.76 s of wall time for 4.36 s of CPU. Some reference runs overlapped local tests. Treat small timing differences as noise. These results cover checker performance on the usual workloads. They do not measure a speedup on an input whose verdict changed.

| Workload | Metric | Base | Candidate | Manyan | everystate | TLC |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | CPU (ms) | 6.823 | 6.485 | 5.315 | 7.276 | 873.010 |
| EWD840 | Wall (ms) | 7.381 | 7.329 | 6.692 | 9.156 | 853.732 |
| EWD840 | Peak RSS (MiB) | 7.266 | 7.281 | 4.375 | 12.484 | 254.953 |
| MCPaxosTiny | CPU (ms) | 154.351 | 152.622 | 162.683 | 345.928 | 3,024.999 |
| MCPaxosTiny | Wall (ms) | 155.582 | 154.762 | 166.394 | 348.194 | 1,839.454 |
| MCPaxosTiny | Peak RSS (MiB) | 10.562 | 10.859 | 7.234 | 14.750 | 905.078 |
| Private 1 | CPU (ms) | 4,161.541 | 4,100.266 | 8,368.951 | 29,642.161 | 76,261.894 |
| Private 1 | Wall (ms) | 4,181.695 | 4,112.193 | 8,414.937 | 29,743.940 | 82,003.807 |
| Private 1 | Peak RSS (MiB) | 15.172 | 15.172 | 6.297 | 17.109 | 10,149.375 |
| Private 2 | CPU (ms) | 3,647.654 | 3,616.388 | 5,176.154 | 17,114.779 | 29,404.323 |
| Private 2 | Wall (ms) | 3,718.246 | 3,721.049 | 5,295.216 | 18,112.113 | 30,897.874 |
| Private 2 | Peak RSS (MiB) | 15.281 | 15.203 | 6.156 | 17.109 | 9,119.984 |

All four workloads met both [TLA-006 limits](../../docs/product.md#tla-006-performance), calculated before rounding. The candidate used 2.41× Manyan’s peak RSS on Private 1 and 2.47× on Private 2. The limit is 2.5×. EWD840 was the only workload with higher median wall time than Manyan, by 0.64 ms.

Compared with the base, median CPU time fell by 0.9% to 5.0%. Median wall time changed by less than 2% on each model. Peak RSS changed by at most 0.30 MiB. The Mac was 37% idle at the start of the three-tool group and 22% idle at the end. These measurements give no clear evidence of a whole-process regression or speedup.

### Package benchmarks

The first benchmark run overlapped other checks and showed substantial timing variation. I repeated the package measurements separately with one logical processor, five samples and 400 ms per benchmark. The base and candidate alternated order between rounds. The new workloads only exist on the candidate.

| Benchmark | Base ns | Candidate ns | Base bytes | Candidate bytes | Base allocations | Candidate allocations |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Resolve | 774.6 | 775.1 | 1584 | 1696 | 19 | 19 |
| InstanceArguments | 529.6 | 579.2 | 800 | 1024 | 8 | 10 |
| Bind | 807.9 | 809.8 | 1584 | 1456 | 13 | 15 |
| Lower | 1014.0 | 1018.0 | 2828 | 2828 | 18 | 18 |
| Substitutions | 1937.0 | 1881.0 | 4844 | 3644 | 26 | 24 |
| ResolveInstances | — | 14766.0 | — | 16385 | — | 384 |
| BindInstances | — | 57143.0 | — | 114712 | — | 578 |
| LowerInstances | — | 1721.0 | — | 3644 | — | 24 |
| OverrideLookup | — | 156.2 | — | 0 | — | 0 |

Resolving two parameterized uses cost 49.6 ns more per pair, about 9%. Recording their paths added two allocations and raised the total by 224 bytes. The small binding fixture also gained two allocations while using 128 fewer bytes. The substitution fixture now receives the index before lowering, so part of that work moved to binding.

The new resolution and binding benchmarks process 128 sibling paths with two qualifiers. The lowering benchmark selects one configured path among 128. A lookup iteration makes six selections covering an empty index, direct and module hits, a depth-17 hit, a sibling fallback and an unknown declaration. The six lookups together allocated zero bytes.

### Verification

The candidate passed 82/82 local and 90/90 full acceptance trials. The full set includes the local scenarios. Package checks, vet, the release script checks, 40 Python tests and focused Go race tests passed. The race run covered resolution, binding, the override index, compilation and independent front-end verification. The [focused CLI commands](../../docs/acceptance.md) exercise the override scenarios separately from acceptance.
