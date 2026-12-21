# Recursive operator comparisons

The new checker finished all three recursive callback models faster than TLC. Manyan used less CPU on each.
The ordinary recursive control also shows a gap. We deferred tuning and kept the release thresholds unchanged.

## Measurements

These are five-run medians from the [raw samples](samples.jsonl) on 2026-12-21.
The Mac used an Apple M4 Max and Go 1.27.5. We built master `7141333` and the checker from `f94783a` with `-trimpath -buildvcs=false`.
The reference tools were Manyan 0.23.0 and TLC 2.19 on Temurin 21.0.13.1+2.
These measurements include startup. System load varied and the deterministic graph check overlapped some trials.
Treat small differences as inconclusive.

| Model | Tool | CPU ms | Wall ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| named | gotla | 150.577 | 152.193 | 10.781 |
| named | manyan | 110.399 | 112.444 | 8.109 |
| named | tlc | 1324.513 | 1074.531 | 722.391 |
| nested | gotla | 107.637 | 108.753 | 10.750 |
| nested | manyan | 64.192 | 66.159 | 8.016 |
| nested | tlc | 1161.287 | 884.945 | 642.906 |
| multiple | gotla | 169.363 | 169.748 | 10.750 |
| multiple | manyan | 134.431 | 136.457 | 8.031 |
| multiple | tlc | 1566.809 | 1325.293 | 738.906 |
| ordinary | gotla | 107.095 | 107.698 | 10.719 |
| ordinary | manyan | 53.299 | 55.162 | 8.031 |
| ordinary | tlc | 1109.964 | 868.173 | 612.000 |
| ordinary | master | 107.709 | 108.905 | 10.578 |
| cycle | gotla | 18.438 | 19.161 | 10.516 |
| cycle | manyan | 14.893 | 16.560 | 8.000 |
| cycle | tlc | 686.665 | 674.142 | 269.641 |
| cycle | master | 18.388 | 19.059 | 10.500 |

The [driver](measure.go) rotates tool order across five rounds with one worker per tool.
Every accepted run completed the invariant and deadlock checks and visited 100,001 distinct states.
Master rejected the nested example during validation, so the driver compares master on the controls only.

The named and nested models exceeded the diagnostic wall-time target from [TLA-006](../../../docs/product.md#tla-006-performance).
The multiple-callback example met it. All three met the memory target.
This was a development comparison. It does not qualify a release.

- **Named** sums a state-dependent expression over 16 indices.
- **Nested** calls the same recursive definition from a callback that captures an outer index.
- **Multiple** supplies two callbacks with different arities.
- **Ordinary** computes the nested sum using two recursive definitions with value parameters.
- **Cycle** visits the same states and checks a simple upper bound.

Use absolute paths to the two gotla builds and the [pinned references](../../../testdata/tools.json).
Run from the repository root.

```sh
go run experiments/milestone-6.5/recursive-operators/measure.go \
    "$CANDIDATE" "$BASE" "$MANYAN" "$JAVA" "$TLC_JAR" > /tmp/recursive-samples.jsonl
```

## Shared inputs and differences

We ran the original modules from 50 CLI scenarios through TLC separately.
The sample included the positive and invalid cases in `testRecursiveOperators` and the models in `testRecursiveChecks`.
We compared outcome categories. This check does not independently certify the traces.

| Outcome | Cases |
| --- | ---: |
| Both pass | 31 |
| Both report a violation | 5 |
| Both reject invalid input or evaluation | 11 |
| gotla passes and TLC rejects during semantic analysis | 3 |

TLC 2.19 rejected a forward reference with an operator argument.
It also rejected the two tested definitions ending in an operator parameter with a recursive arity diagnostic.
The multiple-callback benchmark places the value parameter last, which all three tools accept.
No failed reference invocation contributes a timing sample.


## Regression checks

The pinned survey covered 188 configurations. During the first run, SimpleRegular exceeded the six-second budget once while package tests ran.
The repeat ran separately and matched the complete v0.5.0 table byte for byte.
SimpleRegular completed both trials with 277,726 distinct states.
The survey retained 110 independently verified cases out of 111 conclusive references.
The deterministic graph control also passed.

Run the [survey](../../../docs/development.md#survey-tlc-compatibility) with the same [reference capture](../extended/summary.md).
Run the [offline cases](../../../docs/acceptance.md#recursive-operator-parameters) to check recursion, formatting, translation and diagnostic behavior.
