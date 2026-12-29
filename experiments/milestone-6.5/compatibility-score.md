# TLC agreement measurements on 2026-12-29

Agreement rose while the checker missed more violations. The older release reported incomplete on four `ToString` cases where the newer checker passed despite TLC violations.

| score-v1 | v0.2.0 | Source at `5e5c65c` |
| --- | ---: | ---: |
| Matched / scored | 262/353 | 292/353 |
| Agreement | 74.22% | 82.72% |
| Missed violations | 26 | 30 |
| Extra violations | 7 | 11 |
| No gotla verdict | 58 | 20 |
| No ordinary TLC verdict | 93 | 93 |

I used the [score-v1 procedure](../../docs/compatibility.md#compare-a-checker-pr) on Apple Silicon. Both builds used the same 446 fixtures, TLC 2.19 expectations, one worker, a 1,000-state limit and a 20-second deadline per case. I used the published v0.2.0 binary and built the current checker from the checkout. The checkout contained documentation and scoring changes outside the checker.

| Input | SHA-256 |
| --- | --- |
| v0.2.0 darwin/arm64 | `5074b32b9899a9755a770790d04fe78e7837502cfa2c22a23f476128e01861a0` |
| Checkout binary | `02258145c72df3fdcc4c361e44298c22641c97a7be05c8fe5f0e3ef41a59dcc0` |
| Canonical fixture groups | `a1865915526fa5d6949e1b9754897c590beaa5852a3c0e18bfb5b8853345f4ca` |
| TLC jar | `936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88` |

## Reproduce the comparison

Pass the v0.2.0 executable to `--base-candidate` and build the checkout as the candidate. Use `--json` to inspect both captures and the changes by case name.

- `render-tuple-range`, `text-guard`, `text-inverse` and `text-record` changed from `unsupported:ToString` to an exhaustive pass.
- `text-nest` changed from incomplete to input error. Both outcomes counted as no verdict.
- The comparison found 43 changes in status, outcome or exit code, including four changes on unscored inputs.
- Six other unscored inputs kept their status, outcome and exit code but changed diagnostic cause. For example, `post-state` changed from `unsupported directive POSTCONDITION` to `unsupported:TLCGet`.

## Check reproducibility and sensitivity

A detached build of `5e5c65c` and two checkout runs returned identical case classifications. The detached binary took 3.474 seconds to score after compilation. The two checkout invocations took 2.671 and 2.515 seconds including their builds. These individual observations describe local workflow cost.

Swapping the observed outputs and exits of `action-excluded` and `action-literal-first-direct` in memory preserved all totals. Reclassification showed a new miss and a recovered match. In a separate copy, setting the last `x` of `action-excluded` to `9999` still earned a match. The scorer checks structure only. Use [independent replay](../../docs/milestones/independent-verification.md) to establish trace validity.

## Expanded matrix

The [second corpus](../../testdata/compatibility/score-v2/) adds targeted examples of five features. Direct expressions and calls through helpers produced the same outcomes in guards and invariants. TLC reproduced all 506 frozen expectations, including 101 inputs without a verdict.

| Additional cases | Matches | Missed violations | Extra violations | Unscored |
| --- | ---: | ---: | ---: | ---: |
| Arithmetic | 8 | 0 | 0 | 4 |
| Overrides | 0 | 4 | 8 | 0 |
| Rendering | 4 | 4 | 4 | 0 |
| Sequences | 4 | 0 | 8 | 0 |
| Typed values | 8 | 0 | 0 | 4 |
| **Total** | **24** | **8** | **20** | **8** |

- [Overrides](https://github.com/korya/gotla/issues/91) produced missed violations when the override disabled a predicate. Enabling it or substituting one sibling produced extra violations.
- [Rendering](https://github.com/korya/gotla/issues/94) reversed comparisons against the interval and explicit set spellings. Both tools agreed on the empty interval test.
- [Membership](https://github.com/korya/gotla/issues/93) produced extra violations for matching character tuples and empty strings. Unequal sequences agreed.
- TLC rejected mixed typed values and reported integer overflow. Gotla passed those additional boundary cases. The score excludes them.

The same checker source at `5e5c65c` produced both results below. The different percentages reflect case selection. The default remains score-v1 for continuity.

| Corpus | Matched | Agreement | Missed violations | Extra violations | No gotla verdict |
| --- | ---: | ---: | ---: | ---: | ---: |
| score-v1 | 292/353 | 82.72% | 30 | 11 | 20 |
| score-v2 | 316/405 | 78.02% | 38 | 31 | 20 |
