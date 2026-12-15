# Milestone 2 probes

These experiments test the design of the [project loader](../../docs/milestones/milestone-2.md). They ran on the merged Milestone 1 tree at `3b3c821` on macOS arm64. The Go memory experiment measures storage choices only.

## Reference setup

Use the [public setup](../../docs/development.md#run-public-references) and the exact [tool pins](../../testdata/tools.json). The observed digests matched the pinned Temurin executable and TLA+ Tools JAR. Set `JAVA` and `JAR` to their absolute paths in the cache. Use a fresh scratch directory per root and copy its declared dependencies there. Run each command from that directory.

```sh
"$JAVA" -cp "$JAR" tla2sany.SANY Pair.tla
"$JAVA" -cp "$JAR" tla2sany.xml.XMLExporter -o Pair.tla
"$JAVA" -cp "$JAR" tlc2.TLC -workers 1 -config Pair.cfg Pair
```

Capture both streams separately. [The pinned exporter](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/tla2sany/xml/XMLExporter.java#L51-L62) supports `-o` for offline export. The default invocation failed during external schema validation here. Offline export skips that validation. Check the XML structure, root identity and diagnostics before comparing anything.

## Which results can serve as evidence?

Follow `Imports` from each root in the [public manifest](../../testdata/suites/public.json). Verify each source digest and let SANY supply standard modules. Run SANY once per distinct root. Export successful roots separately.

| Observation | Result |
| --- | --- |
| Public inventory | 36 root and configuration pairs, 17 distinct roots, 29 module files and 34 configuration files |
| SANY | 16 roots succeeded. Syntax failed at line 3, column 13. |
| XML | All 16 successful roots produced parseable XML with the expected root name. |
| Public module closures, excluding standard modules and configurations | EWD840 loaded 3 files totaling 37,644 bytes. MCPaxos loaded 10 totaling 139,717 bytes. |
| Additional local check | The external project passed SANY. Keep its inputs, identifiers and results outside the repository. |

SANY accepts Bad and Inner. The [TLC expectations](../../testdata/expected/public.json) include an incomplete assignment and a constant false invariant. A successful semantic analysis therefore leaves both checker outcomes open.

**Compare structure.** In each XML document, find the `UserDefinedOpKind` with `uniquename` equal to `P`. Walk the `operands` elements in its body in preorder and count direct children. The two [layout fixtures](../../docs/architecture.md#7-format-source-and-translate-pluscal) produce different trees despite identical expression tokens.

| Module | Operand counts in preorder |
| --- | --- |
| Inner | 1, 2, 0, 2, 0, 0 |
| Outer | 2, 2, 0, 1, 0, 0 |

**Keep source tests independent.** The XML for Switch omits the algorithm comment. UseLimit omits the nested comment. The following proof parsed, but the export contained no element with `proof` in its tag name. Neither successful export nor semantic equality verifies those bytes or proof steps.

```tla
---- MODULE Scopes ----
A(x) == x
B(x) == LET Id(y) == y IN Id(x)
THEOREM \A x \in {1} : A(x) = B(x)
PROOF
<1>1. TRUE
  OBVIOUS
<1>2. QED
  BY <1>1
====
```

## Instances need different environments

Copy [Envelope](../../testdata/models/Envelope.tla) and [Bounds](../../testdata/models/Bounds.tla) beside this new `Pair.tla`. Use `INIT Init`, `NEXT Next` and `INVARIANT Different` on separate lines in `Pair.cfg`.

```tla
---- MODULE Pair ----
Small == INSTANCE Envelope WITH Max <- 1
Large == INSTANCE Envelope WITH Max <- 3
A == Small!Valid(2)
B == Large!Valid(2)
VARIABLE x
Init == x = 0
Next == UNCHANGED x
Different == ~A /\ B /\ x = 0
====
```

The XML definitions `Small!Valid` and `Large!Valid` each have arity one. The definitions `A` and `B` take no parameters. Their substitution nodes contain different integer values, 1 and 3. TLC completed with one distinct state and an empty queue. Sharing a binding by declaration alone would make both calls agree and violate `Different`.

## One module with two configurations

Stage UseLimit with Envelope and Bounds. Run the pinned checker against the same source with each configuration. These runs verify the [reviewed counts](../../testdata/expected/public.json) independently of the proposed binder.

```sh
"$JAVA" -cp "$JAR" tlc2.TLC -workers 1 -config UseLimit.cfg UseLimit
"$JAVA" -cp "$JAR" tlc2.TLC -workers 1 -config Override.cfg UseLimit
```

| Settings | Bound | Distinct states reported by TLC |
| --- | --- | ---: |
| UseLimit.cfg | Literal 2 | 3 |
| Override.cfg | Ceiling, defined as 3 | 4 |

Milestone 2 checks the binding and its source. The checker milestones reproduce the state counts.

## Error probes

Wrap each body in a module header on line one and a closing `====` on its own line. Use CRLF. The symbol `↵` below stands for a line break. Copy Envelope and Bounds for the substitution test. The leading tab in the tab test is one literal character.

| Body | SANY process exit | Diagnostic |
| --- | ---: | --- |
| `P == Missing` | 0 | Unknown operator, line 2, columns 6 through 12 |
| `F(x) == x ↵ P == F(1,2)` | 0 | Arity error at line 3, column 7 |
| `VARIABLE x ↵ P == (x')'` | 0 | Level error at line 3, column 6 |
| `CONSTANT x ↵ P(x) == x` | 0 | Conflicting symbol at line 3, column 3, referring to line 2, column 10 |
| `I == INSTANCE Envelope WITH Bad <- 1` | 0 | Missing substitution for Max |
| Tab followed by `P == Missing` | 0 | Unknown operator at line 2, column 14 |
| `P == (* é *) Missing` | 0 | Unknown operator at line 2, column 14 |
| `P == (* 😀 *) Missing` | 0 | Unknown operator at line 2, column 15 |
| `EXTENDS Nowhere` | 255 | Missing module with unknown source location |
| Two modules that each extend the other | 255 | Circular dependency |

The column examples agree with eight-column tab stops and UTF-16 code units. Keep a separate byte index for slicing. Test the actual converter against mixed inputs before adopting this rule beyond the fixtures. When SANY lacks a location, review the native span against the import token.

## Memory experiment

A scratch program retained source bytes across a single launch. The second mode added line starts and approximate token spans. The third also touched one record per span. It deliberately scans comments as ordinary text. It does no TLA+ parsing, resolution, binding or exploration.

| Median peak RSS in bytes | Read files | Add spans | Add placeholder nodes | Initial Manyan full check |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 4,063,232 | 4,472,832 | 4,669,440 | 4,620,288 |
| MCPaxosTiny | 4,308,992 | 5,226,496 | 5,849,088 | 7,585,792 |

These measurements show the scale of the risk. The [initial reference medians](../../docs/development.md#initial-public-measurements) came from a different run. A separate first probe with only the final mode reached 4,882,432 bytes on EWD840. Changes in the executable and run conditions matter at this scale. Neither experiment qualifies a release or predicts the final peak.

<details>
<summary>Reproduce the three modes outside the checkout</summary>

Build the following scratch program as `layout` using Go 1.27.5 on Apple Silicon. Pass the mode followed by the sorted absolute paths of the module closure and selected configuration. Use the same executable for all modes. Run five rounds, rotating the first mode each round in the order `read`, `scan`, `nodes`. Use the [reference process environment](../../cmd/reference/main.go) and measure each direct child's `ru_maxrss` in bytes on macOS.

```go
package main

import (
	"os"
	"runtime"
	"unicode/utf8"
)

type span struct{ start, end uint32 }
type entry struct{ start, end, kind uint32 }
type file struct {
	b     []byte
	words []span
	nodes []entry
	lines []uint32
}

func word(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}
func main() {
	var files []file
	mode := os.Args[1]
	for _, name := range os.Args[2:] {
		b, err := os.ReadFile(name)
		if err != nil {
			panic(err)
		}
		if mode == "read" {
			files = append(files, file{b: b})
			continue
		}
		f := file{b: b, words: make([]span, 0, len(b)/3)}
		for i := 0; i < len(b); {
			if b[i] == '\n' {
				f.lines = append(f.lines, uint32(i+1))
			}
			if b[i] <= 32 {
				i++
				continue
			}
			start := i
			if word(b[i]) {
				for i < len(b) && word(b[i]) {
					i++
				}
			} else {
				_, n := utf8.DecodeRune(b[i:])
				i += n
			}
			f.words = append(f.words, span{uint32(start), uint32(i)})
		}
		if mode == "scan" {
			files = append(files, f)
			continue
		}
		f.nodes = make([]entry, len(f.words))
		last := uint32(0)
		for i, s := range f.words {
			if s.start < last || s.end <= s.start {
				panic("range")
			}
			last = s.end
			f.nodes[i] = entry{s.start, s.end, 1}
		}
		files = append(files, f)
	}
	runtime.KeepAlive(files)
}
```

</details>

## First native implementation

The native front end completed the [front-end comparison](../../docs/development.md#test-the-native-front-end) on December 14, 2026. The measured build used Go 1.27.5 on an Apple M4 Max with 128 GiB running macOS 26.5.1. The executable digest started with `7d5777eec58a`. The working tree included Milestone 2 changes on top of `3b3c821`.

| Suite | Trials | Gaps |
| --- | ---: | ---: |
| Offline | 68 | 0 |
| Public with SANY | 78 | 0 |
| Full local with SANY | 88 | 0 |

The full run measured each native process from launch to exit with one worker and JSON output. Each row gives the independent medians of five launches. Every valid check exited incomplete with the expected pending properties. Only the earlier Manyan measurements include exploration.

The planning budgets below equal 110% of the initial Manyan medians for a complete check. Times are rounded to three decimals and memory budgets are rounded down to whole bytes.

| Public workload | Native load (ms) | Time budget (ms) | Native peak RSS (bytes) | Memory budget (bytes) |
| --- | ---: | ---: | ---: | ---: |
| EWD840 | 3.957 | 7.764 | 5,439,488 | 5,082,316 |
| MCPaxosTiny | 4.979 | 180.727 | 6,520,832 | 8,344,371 |

EWD840 exceeded the [initial memory allowance](../../docs/development.md#initial-public-measurements) by about 357 KB before evaluation. A separate experiment on EWD840 measured a median peak of 5,980,160 bytes with generic JSON encoding. Direct encoding with standard JSON string escaping reduced the observed median to 5,423,104 bytes. A stripped build still exceeded the allowance. Profile startup, source storage and symbol lifetimes again before adding search memory. Repeat all four checks alongside Manyan once verdicts are available.

### Component baselines

These are medians of five samples. Benchmark setup prepares inputs outside the timed loop. The [workload registry](../../internal/testcheck/workloads.json) names each fixture. The last two columns report heap allocation per operation.

```sh
go test -run '^$' -bench . -benchmem -benchtime=100ms -count=5 ./...
```

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Index | 3,576 | 2,112 | 10 |
| Scan | 20,860 | 13,944 | 10 |
| Parse | 1,856 | 2,400 | 18 |
| Discovery | 893 | 1,928 | 38 |
| Resolve in internal/resolve | 479 | 1,408 | 16 |
| Config | 1,447 | 2,208 | 8 |
| Bind | 458 | 952 | 9 |
| Render | 64 | 192 | 1 |
| SANY XML decoding | 5,156 | 5,240 | 129 |

The nine existing benchmarks retained their median allocation counts relative to `3b3c821`. These short samples establish a development baseline. Repeat measurements under controlled conditions before drawing conclusions from small timing differences.
