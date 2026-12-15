# Reproducing the architecture probes

These small experiments test the [architecture](../../docs/architecture.md) before implementation. They exercise package isolation, memory costs, and property semantics. They do not establish gotla release performance.

## Package isolation

Use a disposable Go module named `example.org/probe` and the files below. The functions only exercise package boundaries. The formatter echoes a prepared input and each store accepts one integer per state.

**`internal/syntax/tree.go`**

```go
package syntax

type Tree struct{ Text string }
```

**`internal/format/render.go`**

```go
package format

import "example.org/probe/internal/syntax"

func Render(t syntax.Tree) string { return t.Text }
```

**`internal/format/render_test.go`**

```go
package format_test

import (
	"example.org/probe/internal/format"
	"example.org/probe/internal/syntax"
	"testing"
)

var out string

func TestRender(t *testing.T) {
	if format.Render(syntax.Tree{Text: "sample"}) != "sample" {
		t.Fatal("changed")
	}
}
func BenchmarkRender(b *testing.B) {
	tree := syntax.Tree{Text: "sample"}
	b.ReportAllocs()
	for b.Loop() {
		out = format.Render(tree)
	}
}
```

**`internal/state/view.go`**

```go
package state

type View []int
type ID int
type ActionID int
type Emit func(ActionID, View) error
```

**`internal/search/contracts.go`**

```go
package search

import (
	"context"
	"example.org/probe/internal/state"
)

type Steps interface {
	Initial(context.Context, state.Emit) error
	Next(context.Context, state.View, state.Emit) error
}
type Visited interface {
	Intern(state.View) (id state.ID, fresh bool, err error)
	Lookup(state.ID) (state.View, error)
}
```

**`internal/search/search.go`**

```go
package search

import (
	"example.org/probe/internal/state"
)

func Discover(v Visited, x state.View) (bool, error) { _, fresh, err := v.Intern(x); return fresh, err }
```

**`internal/search/search_test.go`**

```go
package search_test

import (
	"example.org/probe/internal/search"
	"example.org/probe/internal/state"
	"testing"
)

type linear []int
type indexed map[int]state.ID

func (l *linear) Intern(v state.View) (state.ID, bool, error) {
	for i, x := range *l {
		if v[0] == x {
			return state.ID(i), false, nil
		}
	}
	*l = append(*l, v[0])
	return state.ID(len(*l) - 1), true, nil
}
func (m indexed) Intern(v state.View) (state.ID, bool, error) {
	if id, ok := m[v[0]]; ok {
		return id, false, nil
	}
	id := state.ID(len(m))
	m[v[0]] = id
	return id, true, nil
}
func TestDiscovery(t *testing.T) {
	for _, v := range []search.Visited{&linear{}, indexed{}} {
		x := state.View{0}
		for i, n := range []int{0, 1, 2, 0} {
			x[0] = n
			fresh, err := search.Discover(v, x)
			if err != nil || fresh != (i < 3) {
				t.Fatal(n)
			}
		}
	}
}
func BenchmarkKnown(b *testing.B) {
	m := indexed{1: 0}
	v := state.View{1}
	b.ReportAllocs()
	for b.Loop() {
		if fresh, err := search.Discover(m, v); err != nil || fresh {
			b.Fatal("unexpected miss")
		}
	}
}
func (l *linear) Lookup(id state.ID) (state.View, error) { return state.View{(*l)[id]}, nil }
func (m indexed) Lookup(id state.ID) (state.View, error) {
	for v, i := range m {
		if i == id {
			return state.View{v}, nil
		}
	}
	panic("unknown")
}
func TestBorrow(t *testing.T) {
	for _, v := range []search.Visited{&linear{}, indexed{}} {
		x := state.View{1}
		id, fresh, err := v.Intern(x)
		if err != nil || !fresh {
			t.Fatal(err)
		}
		saved, err := v.Lookup(id)
		if err != nil {
			t.Fatal(err)
		}
		x[0] = 2
		newID, _, err := v.Intern(x)
		if err != nil || newID == id {
			t.Fatal(err)
		}
		again, err := v.Lookup(id)
		if err != nil || saved[0] != 1 || again[0] != 1 {
			t.Fatal("unstable state")
		}
	}
}
```

Deliberately break an unrelated CLI package and run only the packages under test. Both package runs must succeed. The discovery test visits zero twice and expects only the first three insertions to be fresh.

```sh
go mod init example.org/probe
mkdir -p internal/cli internal/helper
printf 'package cli\nfunc broken(\n' > internal/cli/cli.go
go test -count=1 -bench . -benchmem -benchtime=100ms ./internal/format ./internal/search
```

Restore the CLI and introduce a forbidden dependency through a helper. The import graph must now include `format → helper → cli`. Removing the import from `format` removes that path.

```sh
printf 'package cli\n' > internal/cli/cli.go
printf 'package helper\nimport _ "example.org/probe/internal/cli"\n' > internal/helper/helper.go
printf 'package format\nimport _ "example.org/probe/internal/helper"\n' > internal/format/indirect.go
go list -deps -f '{{.ImportPath}} {{.Imports}}' ./internal/format
```

## Memory measurements

Use a separate temporary module with Go 1.27.5 and `github.com/glycerine/tlago` at `v0.1.10`. Build the following programs individually and run them beside the [pinned public models and dependencies](../../docs/product.md#tla-006-performance). Use Manyan 0.23.0 with one worker. The original run used an Apple M4 Max with macOS 26.5.1.

**`loader.go`**

```go
package main

import (
	"fmt"
	"github.com/glycerine/tlago"
	"os"
)

func main() {
	s, d := tlago.LoadSanySpec(os.Args[1], tlago.LoadOptions{})
	if d.HasErrors() {
		fmt.Println(d)
		os.Exit(1)
	}
	if d = tlago.CheckSpec(s); d.HasErrors() {
		fmt.Println(d)
		os.Exit(2)
	}
	fmt.Println(s.Root.Name, len(s.Modules))
}
```

**`syntax.go`**

```go
package main

import (
	"github.com/glycerine/tlago"
	"os"
	"runtime"
)

func main() {
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	s, d := tlago.ParseSanySyntax(os.Args[1], string(b))
	if s == nil || d.HasErrors() {
		os.Exit(1)
	}
	runtime.KeepAlive(s)
}
```

**`sketch.go`**

```go
package main

import (
	"os"
	"runtime"
)

type token struct {
	lo, hi      uint32
	kind, flags uint16
}

func main() {
	var sources [][]byte
	var tokens [][]token
	for _, file := range os.Args[1:] {
		b, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		sources = append(sources, b)
		n := len(b) / 3
		data := make([]token, n)
		for j := range data {
			data[j] = token{lo: uint32(3 * j), hi: uint32(3*j + 3)}
		}
		tokens = append(tokens, data)
	}
	runtime.KeepAlive(sources)
	runtime.KeepAlive(tokens)
}
```

Build before measuring. Run each invocation five times in a fresh process and use the maximum resident set size from each run.

```sh
go build -o loader loader.go
go build -o syntax syntax.go
go build -o sketch sketch.go
/usr/bin/time -l manyan -workers 1 -config MCPaxosTiny.cfg MCPaxos
/usr/bin/time -l manyan -workers 1 -config EWD840.cfg EWD840
/usr/bin/time -l ./loader MCPaxos.tla
/usr/bin/time -l ./loader EWD840.tla
/usr/bin/time -l ./syntax MCPaxos.tla
/usr/bin/time -l ./syntax EWD840.tla
/usr/bin/time -l ./sketch EWD840.tla SyncTerminationDetection.tla TLAPS.tla
```

The five recorded peaks are in bytes. Divide the median by 1,024 for KiB. The sketch allocates synthetic records and never parses the files.

| Process | Model | Run 1 | Run 2 | Run 3 | Run 4 | Run 5 | Median KiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Manyan | MCPaxos | 7602176 | 7602176 | 7634944 | 7618560 | 7651328 | 7440 |
| Manyan | EWD840 | 4669440 | 4636672 | 4685824 | 4620288 | 4685824 | 4560 |
| Loader | MCPaxos | 144228352 | 141000704 | 128843776 | 139100160 | 127238144 | 135840 |
| Loader | EWD840 | 36601856 | 37552128 | 37371904 | 37224448 | 38060032 | 36496 |
| Syntax | MCPaxos | 19742720 | 19693568 | 19890176 | 20168704 | 19578880 | 19280 |
| Syntax | EWD840 | 20021248 | 20234240 | 20201472 | 20201472 | 20365312 | 19728 |
| Sketch | EWD840 | 4456448 | 4538368 | 4440064 | 4374528 | 4374528 | 4336 |

## TLC examples

Use TLC 2.19 from TLA+ Tools v1.7.4 in a separate reference environment. Save each module under its own name with the `.tla` extension. Run each row separately, replacing the sample root and configuration.

```sh
java -cp tla2tools.jar tlc2.TLC -workers 1 -config Layout.cfg Inner
```

### Inner

```tla
---- MODULE Inner ----
VARIABLE x
Init == x = FALSE
Next == x' = ~x
P == \/ /\ FALSE
        /\ \/ FALSE
           \/ TRUE
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Layout.cfg` | `INIT Init`<br>`NEXT Next`<br>`INVARIANT P` | False |

### Outer

```tla
---- MODULE Outer ----
VARIABLE x
Init == x = FALSE
Next == x' = ~x
P == \/ /\ FALSE
        /\ \/ FALSE
     \/ TRUE
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Layout.cfg` | `INIT Init`<br>`NEXT Next`<br>`INVARIANT P` | True |

### Clip

```tla
---- MODULE Clip ----
EXTENDS Naturals
VARIABLE x
Init == x = 0
Next == x' = x + 1
Small == x < 1
Stay == [][x' = x]_x
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Clip.cfg` | `INIT Init`<br>`NEXT Next`<br>`CONSTRAINT Small` | Pass, one distinct state |
| `Invariant.cfg` | `INIT Init`<br>`NEXT Next`<br>`CONSTRAINT Small`<br>`INVARIANT Small` | Invariant violation |
| `Action.cfg` | `INIT Init`<br>`NEXT Next`<br>`CONSTRAINT Small`<br>`PROPERTY Stay` | Action violation |

### Counter

```tla
---- MODULE Counter ----
EXTENDS Naturals, TLC
VARIABLE n
Init == n = 0
Next == n' = (n + 1) % 3
Bounded == n <= 2
BelowTwo == n < 2
NoWrap == [][n' >= n]_n
Report == PrintT(n)
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Bounded.cfg` | `INIT Init`<br>`NEXT Next`<br>`INVARIANT Bounded` | Pass |
| `BelowTwo.cfg` | `INIT Init`<br>`NEXT Next`<br>`INVARIANT BelowTwo` | Invariant violation |
| `NoWrap.cfg` | `INIT Init`<br>`NEXT Next`<br>`PROPERTY NoWrap` | Action violation on return to zero |
| `Report.cfg` | `INIT Init`<br>`NEXT Next`<br>`INVARIANT Report` | Pass, values zero through two |

### Bad

```tla
---- MODULE Bad ----
VARIABLES x,y
Init == x = 0 /\ y = 0
Next == x' = 0
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Bad.cfg` | `INIT Init`<br>`NEXT Next`<br>`CHECK_DEADLOCK FALSE` | Incomplete assignment to y |

### Mixed

```tla
---- MODULE Mixed ----
VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x
Advance == ~x /\ x' = TRUE
Correct == Init /\ [][Next]_x /\ WF_x(Advance)
WrongStart == (x = TRUE) /\ [][Next]_x /\ WF_x(Advance)
WrongStep == Init /\ [][~x']_x /\ WF_x(Advance)
FairSpec == Spec /\ WF_x(Advance)
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Correct.cfg` | `SPECIFICATION FairSpec`<br>`PROPERTY Correct` | Pass |
| `WrongStart.cfg` | `SPECIFICATION FairSpec`<br>`PROPERTY WrongStart` | Initial violation |
| `WrongStep.cfg` | `SPECIFICATION FairSpec`<br>`PROPERTY WrongStep` | Action violation |
| `NoFair.cfg` | `SPECIFICATION Spec`<br>`PROPERTY Correct` | Temporal violation by stuttering |

### Quiet

```tla
---- MODULE Quiet ----
VARIABLE x
Init == x = FALSE
Next == FALSE /\ UNCHANGED x
Spec == Init /\ [][Next]_x
Progress == <>x
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `Quiet.cfg` | `SPECIFICATION Spec`<br>`PROPERTY Progress`<br>`CHECK_DEADLOCK FALSE` | Temporal violation by stuttering |

### Progress

```tla
---- MODULE Progress ----
CONSTANT AlwaysReady
VARIABLES turn, done
vars == <<turn, done>>
Init == /\ turn = TRUE
        /\ done = FALSE
Tick == /\ turn' = ~turn
        /\ UNCHANGED done
Serve == /\ ~done
         /\ AlwaysReady \/ turn
         /\ done' = TRUE
         /\ UNCHANGED turn
Next == Tick \/ Serve
Base == Init /\ [][Next]_vars /\ WF_vars(Tick)
Weak == Base /\ WF_vars(Serve)
Strong == Base /\ SF_vars(Serve)
ProgressMade == <>done
====
```

| Configuration | Contents | Expected result |
| --- | --- | --- |
| `BaseFALSE.cfg` | `CONSTANT AlwaysReady = FALSE`<br>`SPECIFICATION Base`<br>`PROPERTY ProgressMade` | Temporal violation |
| `BaseTRUE.cfg` | `CONSTANT AlwaysReady = TRUE`<br>`SPECIFICATION Base`<br>`PROPERTY ProgressMade` | Temporal violation |
| `WeakFALSE.cfg` | `CONSTANT AlwaysReady = FALSE`<br>`SPECIFICATION Weak`<br>`PROPERTY ProgressMade` | Temporal violation |
| `WeakTRUE.cfg` | `CONSTANT AlwaysReady = TRUE`<br>`SPECIFICATION Weak`<br>`PROPERTY ProgressMade` | Pass |
| `StrongFALSE.cfg` | `CONSTANT AlwaysReady = FALSE`<br>`SPECIFICATION Strong`<br>`PROPERTY ProgressMade` | Pass |
| `StrongTRUE.cfg` | `CONSTANT AlwaysReady = TRUE`<br>`SPECIFICATION Strong`<br>`PROPERTY ProgressMade` | Pass |
