# Formatter qualification

On 2026-12-20 gotla formatted 414 of 430 pinned public files (96.3%). The other 16 failed during parsing. All 414 outputs preserved the checked structure and reproduced identical bytes on the second pass. These checks do not establish semantic equivalence for every input.

The [permanent harness](../../docs/development.md#test-the-formatter) ran on Apple Silicon with Go 1.27.5. It used the [Examples catalog](../../testdata/compatibility/catalog.json) at `e49bb98`, the [pinned references](../../testdata/tools.json) and a local build based on `7f2228d`. The tested executable had SHA256 `03d809b9f66f2f64bc0eb1b5a8e44f9559c44de7af5babc37a706be8254ec3fd`.

## Results

| Check | Result |
| --- | --- |
| Catalog preview | 411 changed, 3 already clean, 16 parse failures |
| Separate processes with GOMAXPROCS 1 and 4 | Identical previews on 414 files |
| Mutations preserving structure and attachment | All 1,072 eligible variants converged to the same bytes as their originals |
| SANY on both catalog versions | 348 paired successes and 66 inconclusive original runs. No newly rejected candidates. |
| Public suite with SANY and TLC | 35 of 35 eligible cases passed both before and after formatting. The intentionally invalid syntax fixture stays in the negative tests. |
| Separate write exercise on disposable copies | All 414 saves matched preview, retained permission bits and passed the next formatting check. A second write preserved file identity. All 16 rejected files stayed intact. |

The 35 configurations come from the [public suite](../../testdata/suites/public.json). They use [reviewed outcomes](../../testdata/expected/public.json), including expected violations. The harness checks both witnesses independently where applicable. It changes spacing outside the Switch translation to exercise an actual edit. Inner and Outer retain their opposite outcomes despite identical expression tokens.

SANY could not find dependencies for 58 originals. The other eight emitted duplicate declaration warnings that the strict decoder rejects. The harness stages pinned libraries and gives each concurrent SANY process its own temporary directory. An earlier discrepancy on MultiPaxos did not recur in isolation or on either subsequent survey.

The parser gaps cover Prob, three BNFGrammars files, TLAPlusGrammar, ConfigFileGrammar, six SpecifyingSystems standard modules and four proof files. The harness records each path and diagnostic in its external report.

## Component measurements

Medians of five Go benchmark runs on an Apple M4 Max. Each benchmark ran with a 200 ms target. The file operations include reading, both parses, verification and both renders. They exclude CLI startup and disk replacement. There was no prior formatter baseline.

| Workload | ns/op | Bytes allocated/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Layout of a tuple and fixed suffix | 334.3 | 200 | 3 |
| Render a prepared conditional | 1,048 | 3,496 | 10 |
| Compare a prepared tree with itself | 237.5 | 32 | 2 |
| Operation with injected stubs | 131.9 | 464 | 10 |
| Generate whitespace variants | 202.8 | 48 | 5 |
| Preview Counter | 27,166 | 29,976 | 92 |
| Preview Switch | 32,765 | 40,120 | 104 |
| Preview Values | 47,960 | 55,880 | 130 |

```sh
go test -count=5 -run '^$' -bench '^Benchmark(Layout|Render|Compare|Guard|Variants|FormatFile)$' \
  -benchtime=200ms -benchmem -p 1 ./internal/layout ./internal/format ./internal/verify \
  ./internal/app/formatfile ./internal/conformance/formatting ./cmd/gotla
```

## Expanded formatter tests

On 2026-12-20 the [reviewed corpus](../../testdata/format/) grew to 143 inputs with 79 expected layouts. All passed in the engine and CLI. The inputs exercise all 48 syntax kinds reachable in the current parser's node vocabulary. The offline model test passed 33 configurations after formatting and confirmed the expected syntax rejection on the remaining case. Two 30-second fuzz runs completed 4,624,773 source mutations and 993,480 expression trials without a failure.

The renderer, layout, verification and formatting application packages each reached 100% Go statement coverage. The CLI formatting function also reached 100%. The filesystem snapshot and replacement functions reached 81.2% and 88.0% respectively. Six error returns remain uncovered, including a concurrent change during open, operating system failures and cancellation immediately before rename. Syntax kinds and statements measure different things. Neither enumerates all combinations of syntax and source layout.

After fixing the gap between a standalone comment and its declaration, the public survey on a local build based on `3ba33e1` (SHA256 `dc8d8b8233f9a579b658d3bbb2a3751416c82e63ca9512be533c4e30d5debafc`) reproduced the catalog, variant, SANY and TLC counts above. The separate write exercise belongs to the earlier build.
