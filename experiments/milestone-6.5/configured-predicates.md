# When a configured predicate hides a violation

On 2026-12-29, [ce7174b](https://github.com/korya/gotla/commit/ce7174b6e9f43934659889cbc9ee804a6b4bed33) discarded a literal assignment when checking a direct constraint. The [blueprint](../../docs/milestones/configured-predicates.md) uses the cases below to distinguish literal assignments from executable operators.

## Reproduce the missed invariant

Save this module as `Audit.tla` in an empty directory.

```tla
---- MODULE Audit ----
EXTENDS Integers, Sequences, FiniteSets, TLC
VARIABLE x
Init == x=0
Next == x'=(x+1)%3
Check == x<=1
Allow == TRUE
Deny == FALSE
C == FALSE
Use == C
====
```

Save the following configuration as `Audit.cfg`.

```text
INIT Init
NEXT Next
CONSTRAINT C
CONSTANT C = TRUE
INVARIANT Check
```

Run with the [pinned tools](../../docs/compatibility.md#check-the-frozen-reference). The reference is TLC 2.19 at `5a47802`.

```sh
gotla check Audit.tla --config Audit.cfg --workers 1 --max-states 1000 --json
java -cp "$TLA2TOOLS_JAR" tlc2.TLC -workers 1 -config Audit.cfg Audit
```

| Change to the configuration | Base gotla | TLC |
| --- | --- | --- |
| None | Pass, zero states | Invariant Check at 0 → 1 → 2 |
| Use `ACTION_CONSTRAINT C` | Pass, one state | Same violation |
| Name `Use` as the constraint | Same violation as TLC | Same violation |
| Replace the assignment with `CONSTANT C <- Allow` | Same violation as TLC | Same violation |

TLC exits 12 on these violations. Gotla uses exit 1. The [frozen configuration cases](../../testdata/compatibility/score-v1/configuration.json) also exercise both directive orders.

## Why the replacement body matters

Replace `C == FALSE` and `Use == C` with `C == TRUE` and `D == 1=2`. Keep the two behavior directives. Replace the rest of the configuration with the following lines.

```text
CONSTANT C <- D
PROPERTY C
```

TLC exits 13 with an initial violation at zero. Changing the body of `D` to `FALSE` makes TLC reject the property with exit 151. Using `INVARIANT C` with that false body gives an invariant violation at zero.

The [reference processor](https://github.com/tlaplus/tlaplus/blob/5a47802b5c391f59ecdd44117981f4ff8c0656ba/tlatools/org.lamport.tlatools/src/tlc2/tool/impl/SpecProcessor.java#L1299-L1396) follows zero-argument references and inspects conjunctions when processing a property. It leaves other initial expressions for evaluation against a state. The [blueprint table](../../docs/milestones/configured-predicates.md#assumptions-validated) lists the other replacement bodies.

The print case revealed a separate difference in output. TLC emitted `42` twice for `D == PrintT(42) /\ 1=2`. The base and third overlay emitted it once. Preserve the existing event when checking this fix. Full agreement on preprocessing effects remains open.

## Frozen results from local prototypes

All overlays changed the same base without editing its tracked files. These results record experiments only. Compare the actual implementation against its PR base again. The [score procedure](../../docs/compatibility.md#compare-a-checker-pr) describes both suites.

| Variant | Binary SHA-256 prefix | Default matches | Expanded matches | Expanded misses |
| --- | --- | ---: | ---: | ---: |
| Base | `cc1a8fd6a2e8` | 328/353 | 372/405 | 13 |
| 1. Handle direct constraint literals and guard other literal roots | `85c907fd81aa` | 333/353 | 377/405 | 8 |
| 2. Also handle literal invariants and properties | `e202f0160d82` | 338/353 | 382/405 | 8 |
| 3. Preserve the origin of replaced invariants | `19546b9595a8` | 340/353 | 384/405 | 8 |
| 6. Also check constant expressions before search and inspect simple false conjuncts | `b420d5503c01` | 340/353 | 384/405 | 8 |

The frozen totals alone would allow the sixth variant. The six replacement expressions in the blueprint all produced initial violations on the base and third variant. The sixth rejected all six. None belongs to the frozen scores.

The third variant recovered all twelve scored configuration gaps.

| Previous result | Cases |
| --- | --- |
| Missed violation | `state-literal-first-direct`, `state-literal-last-direct`, `action-literal-first-direct`, `action-literal-last-direct`, `override-constraint` |
| Extra violation | `constant-PROPERTY-False`, `root-PROPERTY-F-TRUE` |
| Input error instead of a pass | `check-true`, `constant-INVARIANT-False`, `root-INVARIANT-F-TRUE` |
| Input error instead of a violation | `direct-INVARIANTref`, `override-bad2` |

Check the unscored controls separately. The third variant still reported violations for some rejected properties. It also changed two postcondition outcomes outside the intended scope. Neither behavior is a target for implementation.

## Implementation results

The [checker change](https://github.com/korya/gotla/commit/e95c08f6a97590a0bae21bc7cd0682929c4f9bee) recovered all 12 scored configuration gaps on 2026-12-29. It preserved every previously matching verdict. The base is [ce7174b](https://github.com/korya/gotla/commit/ce7174b6e9f43934659889cbc9ee804a6b4bed33). Both builds ran against the same [frozen expectations](../../docs/compatibility.md).

| Metric | Base | Candidate |
| --- | ---: | ---: |
| Configuration matches | 31/43 | 43/43 |
| Default matches | 328/353 | 340/353 |
| Default missed violations | 9 | 4 |
| Default extra violations | 6 | 4 |
| Expanded matches | 372/405 | 384/405 |
| Expanded missed violations | 13 | 8 |
| Expanded extra violations | 10 | 8 |
| Missing candidate verdicts in either suite | 10 | 5 |

The suites overlap. Each recovered case appears in the [prototype breakdown](#frozen-results-from-local-prototypes). All five missed violations now report `Check` at 0 → 1 → 2. The 23 changed cases without a TLC verdict now report input errors. All four postcondition controls still report incomplete checks.

### Additional probes

The implementation also preserved all six initial violations that the broader prototype lost. We replayed 426 trials against pinned TLC observations. These include the frozen configuration cases, closely related variants and invalid inputs. We counted completed passes with matching state counts when available. For these single-variable violations we compared the kind, x values and invariant name when TLC reported one.

| Probe family | TLC verdicts | Base matches | Candidate matches |
| --- | ---: | ---: | ---: |
| Frozen configurations | 43 | 31 | 43 |
| Predicate variants | 57 | 23 | 55 |
| Directive order and effects | 19 | 11 | 19 |
| Replacement chains and wrappers | 34 | 18 | 22 |
| Evaluation order and TLCGet | 39 | 27 | 27 |
| Shared definitions, effects and signatures | 38 | 9 | 34 |
| Replacement expressions and nested properties | 35 | 26 | 34 |
| Total | 265 | 145 | 234 |

The other 161 trials had no ordinary TLC verdict. Keep them outside these totals. For example, a constant expression like `1 = 2` can still cause a different outcome from TLC when used directly as a constraint.

The 31 disagreements include 16 incomplete checks, 14 input errors and one naming difference. The incomplete cases cover TLCGet and parameterized assignments. The rejected inputs include duplicate assignments and replacements that change the original level or affect only an indirect reference. For `C == []E`, gotla kept the requested name `C` under TLA-016. TLC named `E`. Both reported the same initial state.

### Whole-process performance

Each cell gives median **CPU ms / wall ms / peak RSS MiB** for five completed trials. All tools used one worker on the same Apple M4 Max. We used Go 1.27.5, [pinned references](../../testdata/tools.json) and the same four workload configurations. We measured the candidate before committing the same checker source. The base and candidate binary SHA-256 prefixes were `a81859317315` and `638d4211a8ba`.

We alternated the order of the base, Manyan and the candidate. We measured everystate and TLC separately. Other work on the Mac varied during measurement. Treat small differences cautiously.

The system killed two TLC processes during the first comparison. We repeated all TLC measurements with `-Xmx1g` and kept only that series here. The smaller heap changes garbage collection and memory use.

| Model | Base | Candidate | Manyan | everystate | TLC |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | 6.306 / 7.456 / 7.391 | 6.416 / 7.454 / 7.203 | 5.047 / 7.003 / 4.406 | 7.187 / 8.705 / 12.484 | 1,119.247 / 725.959 / 142.828 |
| MCPaxosTiny | 152.377 / 153.255 / 11.109 | 153.222 / 154.327 / 11.109 | 158.171 / 160.420 / 7.188 | 362.533 / 378.622 / 14.734 | 2,842.564 / 1,605.683 / 463.500 |
| Private 1 | 4,293.227 / 4,303.649 / 16.234 | 4,338.532 / 4,345.093 / 16.141 | 8,218.122 / 8,261.612 / 6.266 | 29,743.088 / 30,025.607 / 16.953 | 56,123.396 / 53,377.240 / 512.328 |
| Private 2 | 3,708.803 / 3,709.081 / 16.062 | 3,686.193 / 3,688.529 / 16.109 | 4,978.995 / 4,992.961 / 6.125 | 16,786.087 / 16,894.295 / 17.172 | 24,247.349 / 22,797.533 / 455.922 |

**[TLA-006](../../docs/product.md#tla-006-performance) remains unmet.** The candidate passed every wall-time limit and both public memory limits. The base also exceeded both private memory limits. The candidate exceeded them by 0.48 MiB and 0.80 MiB.

| Model | CPU change | Wall change | Peak RSS change | Base RSS / Manyan | Candidate RSS / Manyan |
| --- | ---: | ---: | ---: | ---: | ---: |
| EWD840 | +1.74% | −0.03% | −2.54% | 1.68× | 1.63× |
| MCPaxosTiny | +0.55% | +0.70% | 0.00% | 1.55× | 1.55× |
| Private 1 | +1.06% | +0.96% | −0.58% | 2.59× | 2.58× |
| Private 2 | −0.61% | −0.55% | +0.29% | 2.62× | 2.63× |

### Direct examples

We also ran each example five times in fresh directories. We alternated process order, measured the same three quantities and checked each verdict against TLC. For passes we checked counts, and for violations we checked the kind, property and sequence of x values. A cell with an exit code indicates a mismatched result. We excluded these runs from speed comparisons.

| Case | Base | Candidate | Manyan | TLC |
| --- | ---: | ---: | ---: | ---: |
| State constraint | Exit 0 | 2.932 / 3.708 / 6.047 | 3.068 / 4.398 / 3.328 | 647.825 / 618.585 / 104.922 |
| Action constraint | Exit 0 | 2.893 / 4.607 / 5.969 | 3.181 / 4.797 / 3.344 | 657.656 / 624.702 / 105.156 |
| Wrapped state constraint | 2.921 / 4.095 / 5.906 | 2.791 / 4.071 / 6.031 | 3.127 / 4.652 / 3.312 | 618.679 / 625.671 / 106.203 |
| Disabled invariant | Exit 3 | 2.821 / 3.961 / 5.891 | 2.901 / 4.367 / 3.266 | 643.909 / 619.481 / 105.078 |
| Replaced invariant | Exit 3 | 2.700 / 3.631 / 5.984 | Exit 151 | 642.312 / 624.298 / 104.688 |
| Replaced equality property | 2.856 / 3.666 / 5.953 | 2.800 / 3.782 / 5.906 | Exit 151 | 654.304 / 615.557 / 104.812 |
| Empty initial set | 2.864 / 3.718 / 5.812 | 2.748 / 3.700 / 5.922 | 2.831 / 4.205 / 3.188 | 649.484 / 626.838 / 104.391 |
| Replaced state constraint | 2.894 / 3.864 / 5.906 | 3.024 / 3.971 / 6.062 | Exit 151 | 665.236 / 624.843 / 104.594 |

The first five examples use `state-literal-first-direct`, `action-literal-last-direct`, `state-literal-first-wrapped`, `check-true` and `direct-INVARIANTref` from the frozen suite. The other examples use the replacement property above, a state filter `C == x = 1` and `CONSTANT C <- Deny` with `CONSTRAINT C`.

### Package benchmarks

The first series slowed sharply midway through both builds under competing load. We repeated the comparison using prebuilt test binaries and `GOMAXPROCS=1`. Each row shows medians from seven alternating runs of 250 ms per benchmark. Binding and lowering run once before search.

| Benchmark | Base ns/op | Candidate ns/op | Base B/op | Candidate B/op | Base allocations | Candidate allocations |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Bind | 674.1 | 694.4 | 1,456 | 1,488 | 15 | 14 |
| BindInstances | 48,751 | 50,378 | 114,712 | 114,744 | 578 | 577 |
| Lower | 847.3 | 834.0 | 2,828 | 2,828 | 18 | 18 |
| LowerInstances | 1,571 | 1,594 | 3,644 | 3,644 | 24 | 24 |
| BindPredicates | New | 45,735 | New | 117,712 | New | 262 |

The new benchmark binds 128 predicates that share a body. Literal assignments satisfy half of them. The two comparable binding benchmarks each used one fewer allocation and 32 more bytes per operation.

### Verification

The package checks passed across 46 packages with tests. The focused race tests covered binding, lowering and front-end evidence. All 82 local acceptance trials passed. Formatting, vet and the release metadata check passed.
