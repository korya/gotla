# Milestone 3 experiments

These experiments tested the design before implementation. At `af07de3` the merged binary returned `incomplete` on Counter. See the [implementation results](results.md) for the first complete runs.

I used `af07de3` on December 14, 2026, with Go 1.27.5 on a macOS arm64 M4 Max. I ran temporary probes outside the checkout against an archive of that revision. The [reference pins](../../testdata/tools.json) supplied the binaries. The [blueprint](../../docs/milestones/milestone-3.md) describes the permanent tests to add.

## What reaches the compiler

I called `project.Operations.Check` with the production wiring from `cmd/gotla/main.go:24-26`. I followed definition references from each behavior and obligation through `resolved.Module.Refs`. The following distinctions survive binding.

| Probe | Observation | Consequence |
| --- | --- | --- |
| Counter with Bounded or BelowTwo | The root of `next` is equality at 5:12. Its left operand primes `n`. The right operand contains grouping, addition and remainder. | Lower the direct action. Keep the source of the failed predicate separately. |
| Terminal with Terminal or Allow | The same guarded assignment has two requested checks or one. | Respect the effective deadlock policy. |
| Switch with Pass or Switch | The root of `next` is `[]` at 26:17. Its action contains a reference to `Next` and a reference to `vars`. | Resolve both references. The actual action branches between SetFlag and Terminating. |
| Seeds | The left side of membership is an unprimed variable. The right side contains three literal elements. | Enumerate seeds and check each one. |
| Bad | The model requests zero checks. Its next action assigns only `x`. | Still enumerate successors and diagnose missing `y`. |
| Inner and Outer | The outer disjunction has one child in Inner and two in Outer. | Preserve nested lists and distinguish a constant false invariant from a state violation. |
| Counter with Combined | The model requests Bounded, NoWrap and deadlock. NoWrap is an action obligation. | Preflight the entire request before executing Bounded. |
| Mixed with Correct | The behavior includes fairness. The requested property splits into initial, action and fairness parts. | Check both lists for deferred semantics. |

The selected safety examples need only scalar state values. The Switch tuple identifies variables and the Seeds set supplies choices. Neither example stores a composite value. This evidence says nothing about the cost of general functions or sets.

## Independent verdicts

I ran the pinned TLC separately on copies of the checked-in inputs. Each run used the single-worker arguments from `internal/conformance/adapter/prepare.go:21-34`. The results matched the [reviewed facts](../../testdata/expected/public.json).

| Input | TLC observation |
| --- | --- |
| Counter-Bounded | Four generated states including the seed. Three distinct states. Pass. |
| Counter-BelowTwo | BelowTwo fails after 0 → 1 → 2. |
| Seeds-Seeds | BelowTwo fails in the initial state with `n = 2`. |
| Terminal-Terminal | Deadlock after FALSE → TRUE. The same input passes with the command override. |
| Terminal-Allow | Two distinct states. Pass. |
| Switch-Pass | Two distinct states. Pass. |
| Switch-Switch | NeverSet fails when flag becomes TRUE and pc becomes `"Done"`. |
| Bad-Bad | The successor lacks an assignment for y. |
| Inner-Layout and Outer-Layout | TLC rejects the constant false invariant P in Inner. Outer passes with two distinct states. |

I changed only `Next` in this additional fixture. Each run selected `SPECIFICATION Spec` and `INVARIANT Bool` in a fresh directory.

```tla
---- MODULE Probe ----
VARIABLE x
Init == x = FALSE
Next == FALSE /\ x' = TRUE
Spec == Init /\ [][Next]_x
Bool == x \in BOOLEAN
====
```

| Next expression | TLC outcome |
| --- | --- |
| `FALSE /\ x' = TRUE` | Deadlock. Implicit stuttering adds no enabled action. |
| `UNCHANGED x` | Pass. Two generated states and one distinct state. |
| `x' = TRUE /\ x' = FALSE` | Deadlock. The second equality tests the bound value. |
| `x = FALSE` | Missing assignment for x. |
| `x' = TRUE \/ x = TRUE` | Missing assignment for x on a later branch. The earlier assignment cannot carry over. |

I tested empty and duplicate seeds separately with `INIT Init`, `NEXT Next` and `INVARIANT Bool`. The module extended Naturals. Each case below used `Next == x' = TRUE`.

| Init expression | TLC outcome |
| --- | --- |
| `x = FALSE /\ x = TRUE` or `x \in {}` | Pass with zero distinct states. |
| `x = FALSE \/ x = FALSE` | Two generated seeds with one distinct seed. Pass with two distinct reachable states. |
| `TRUE` | Input error. TLC rejects a constant initial predicate. |

With `Init == x = FALSE`, the expression `x' = x + 1` triggered a type error in TLC. Keep Boolean and integer tags distinct. A type error cannot disable a branch silently.

### Predicate roles and labels

I repeated the Counter check with temporary definitions and configurations. Each copy kept the original Init and Next. The native CLI stopped after binding. TLC established the following distinctions.

| Change | TLC outcome |
| --- | --- |
| `PROPERTY BelowTwo` | Pass with three states. BelowTwo holds at the seed. |
| `AlwaysBelow == []BelowTwo` and `PROPERTY AlwaysBelow` | Violation at 2. TLC names the inner BelowTwo predicate. Retain the configured AlwaysBelow name for coverage in gotla. |
| `Positive == n > 0` and `PROPERTY Positive` | Initial property violation at 0. |
| Add `ASSUME FALSE` or `ASSUME TRUE` with Bounded | The false assumption fails at line 10, column 8 before any seeds. The true assumption permits a pass. |
| `deadlock == n <= 2` and `INVARIANT deadlock` | Pass with either deadlock policy. The current Go binder lists the same name twice when detection is enabled. |

The last case is a valid model. The proposed label distinguishes the built-in check without forcing a source edit. The pinned configuration reader rejects that spelling, so use a separate native regression.

## Can the harness tell the difference?

The merged CLI failed both `Counter-Bounded` acceptance trials as expected. The driver expected a pass with three distinct states and received `incomplete` with cause `exploration unavailable`. The separate front-end test still passed. The existing `frontend` process assertion would reject every completed safety check.

I encoded reviewed examples as synthetic version 1 results and passed them through `adapter.Native`, `compare.Match` and `replay.Check`. All four passes and all four violations from the table passed validation. I then removed the middle state from the BelowTwo trace. Replay rejected the shortcut.

The release command rejects a Counter filter. It also requires four workload identities in `cmd/reference/main.go:203-209`. The [Milestone 1 procedure](../../docs/milestones/milestone-1.md) protects those identities. The first comparison needs a separate development path.

I tested that path in a temporary copy of `cmd/reference`. I selected the public manifest and found Counter-Bounded by ID. I used `session.one` and `analyze` for TLC once and Manyan five times. The existing `compare.Summarize` accepted all five Manyan trials.

| Tool | Median wall time | Median peak RSS |
| --- | ---: | ---: |
| Manyan 0.23.0 | 3,968,334 ns | 3,407,872 bytes |
| Same runner with individual samples recorded | 4,663,041 ns | 3,440,640 bytes |

This tests the reference side of the proposed comparison. The first run retained only the summary. Rerun both tools together when the native verdict is available.

## Cost of loading

Startup already accounts for much of the observed peak. Five fresh launches per row used rotating order and direct children. I captured peak RSS with the child usage record and checked the exit status and output. These medians describe separate processes. Subtracting peaks cannot identify an allocation site.

| Process | Result | Median peak RSS in bytes |
| --- | --- | ---: |
| gotla help | Usage | 4,653,056 |
| gotla Counter-Bounded | Incomplete after binding | 4,964,352 |
| gotla EWD840 | Incomplete after binding | 5,406,720 |
| Manyan 0.23.0 Counter-Bounded | Pass with three distinct states | 3,407,872 |

The EWD840 load exceeds the [initial allowance](../milestone-2/probes.md#first-native-implementation) of 5,082,316 bytes. Releasing a tree after compilation cannot undo an earlier peak. Measure launch, binding, compilation and search separately. The Counter rows represent different amounts of work.

## Exact state storage

A two-slot row takes 16 bytes with two 64-bit words. At half occupancy, a table of 32-bit IDs adds eight bytes per state. The synthetic queue adds four and the parent plus action adds eight. That predicts 36 bytes per state before allocator rounding. Packing both values into a checked 32-bit key reduces this estimate to 24.

I compared fresh, presized stores with the same ordered rows, parent records and queue. Each batch inserts N rows, repeats every lookup and reads back each retained state by ID. The Go map indexes full rows and also needs reverse lookup. Both flat tables probe linearly and confirm equality. The benchmark checks the final distinct count and a checksum of IDs, rows and parents.

| N | Index and payload | Median ns per batch | Heap bytes per batch | Allocations |
| ---: | --- | ---: | ---: | ---: |
| 4,096 | Go map and rows | 155,947 | 333,121 | 20 |
| 4,096 | Flat index and rows | 66,659 | 147,456 | 4 |
| 4,096 | Flat index and packed keys | 62,376 | 98,304 | 4 |
| 65,536 | Go map and rows | 2,888,106 | 5,330,054 | 260 |
| 65,536 | Flat index and rows | 1,791,357 | 2,359,298 | 4 |
| 65,536 | Flat index and packed keys | 2,321,119 | 1,572,911 | 4 |

Each row reports five samples with 150 ms per sample. The first comparison mixed the packed key directly and combined full words before mixing. A second comparison used the same hash input for both stores. Seven samples of 200 ms each gave the following medians.

| N | Full rows in ns | Packed keys in ns |
| ---: | ---: | ---: |
| 4,096 | 68,514 | 60,577 |
| 65,536 | 1,880,644 | 1,749,352 |

The speed ranking changed on the larger batch. Keep full rows as the baseline. Packing saves space for this bounded domain. Growth, arbitrary widths, collision distribution and the cost of proving bounds remain open performance tests.

To repeat the experiment, generate row `i` from `k = (40507 * i) % N` and split k into its low byte and remaining bits. Pack only after checking each word fits 16 bits. Reserve zero for an empty index slot and allocate IDs from one. Mix the first word with the second rotated left by 33 bits. Use the SplitMix64 finalizer and select high bits for the initial slot.

I forced all 1,024 distinct rows into the same initial slot in each flat index. Both passed the distinct count and checksum checks. The production contract must also exercise resizing and exact row equality under collisions.

## Evaluation and borrowed state

A three-instruction loop added one, took remainder modulo three and checked the upper bound. A direct Go operation computed the same step. A separate probe passed one reusable candidate through an interface to a counting callback. Its two variants differ only in where the worker binds the method value.

| Operation | Median ns per operation | Heap bytes | Allocations |
| --- | ---: | ---: | ---: |
| One interpreted step | 4.563 | 0 | 0 |
| One direct step | 2.452 | 0 | 0 |
| 4,096 callbacks with one saved method value | 7,758 | 0 | 0 |
| 4,096 callbacks with a fresh method value each time | 32,298 | 65,536 | 4,096 |

I took five samples of 150 milliseconds each. The evaluator probe used four integer slots. It omitted tags, overflow checks and search. The callback probe checked the sum of emitted values. These are isolated costs. They cannot predict end-to-end speed.

I overwrote the candidate immediately after each callback in a separate lifetime test. All 512 borrowed slices exposed the overwritten value. All 512 copied rows preserved their original values. Save the callback once per worker and copy retained state before returning.

## Measurement records

The samples below preserve the timing variation between runs. Compute the median independently for each metric. The first four rows give peak resident bytes from the rotating process experiment. The last two rows give the second Manyan series from the Go runner.

| Process or metric | Samples in launch order |
| --- | --- |
| Usage | 4653056, 4620288, 4587520, 4751360, 4653056 |
| Counter load | 4964352, 4882432, 4980736, 5013504, 4915200 |
| EWD840 load | 5537792, 5324800, 5406720, 5357568, 5603328 |
| Manyan Counter | 3407872, 3407872, 3457024, 3424256, 3407872 |
| Manyan wall time in ns | 5226708, 4477917, 4882583, 4410083, 4663041 |
| Manyan peak RSS in bytes | 3407872, 3440640, 3457024, 3473408, 3440640 |

<details>
<summary>Individual Go benchmark samples</summary>

Each triple gives ns/op, B/op and allocs/op. Each operation in the storage experiment is a complete batch. The control uses identical hash inputs. The last two rows each cover 4,096 callbacks per operation.

```text
first Batch/map4096  154425/333121/20  157554/333120/20  155947/333122/20  158480/333122/20  153908/333121/20
first Batch/word4096  64941/147458/4  66881/147456/4  66391/147456/4  66900/147456/4  66659/147456/4
first Batch/pack4096  63783/98304/4  62376/98304/4  61841/98304/4  60533/98304/4  62421/98304/4
first Batch/map65536  2985849/5330061/260  3024119/5330049/260  2888106/5330059/260  2762288/5330049/260  2825826/5330054/260
first Batch/word65536  1791357/2359297/4  1897518/2359298/4  1784200/2359296/4  1772578/2359299/4  1849108/2359301/4
first Batch/pack65536  1852564/1572868/4  1938414/1572887/4  2321119/1572911/4  2874179/1572929/4  2882082/1572954/4
first VM  4.563/0/0  4.438/0/0  4.736/0/0  4.635/0/0  4.554/0/0
first Direct  2.218/0/0  2.452/0/0  7.748/0/0  2.556/0/0  2.084/0/0
control Batch/word4096  69892/147460/4  69124/147456/4  65422/147456/4  67054/147458/4  68689/147456/4  68514/147456/4  68062/147456/4
control Batch/pack4096  61555/98304/4  61367/98304/4  58541/98304/4  56421/98304/4  60362/98304/4  61949/98304/4  60577/98304/4
control Batch/word65536  1865549/2359302/4  1916010/2359299/4  1804837/2359298/4  1803123/2359301/4  1880644/2359301/4  1916633/2359300/4  1882775/2359303/4
control Batch/pack65536  1771963/1572864/4  1689348/1572866/4  1719717/1572867/4  1720869/1572864/4  1773460/1572868/4  1749352/1572864/4  1794805/1572868/4
callback Callback/once  7758/0/0  7663/0/0  7754/0/0  7859/0/0  7959/0/0
callback Callback/each  32416/65537/4096  32359/65536/4096  32215/65536/4096  32110/65537/4096  32298/65536/4096
```

</details>

<details>
<summary>Standalone storage and instruction probes</summary>

This is the temporary Go benchmark source for the first series. For the control, remove the assignment `hash = uint64(key)` and its surrounding condition. Use the same test package for the callback probe. These examples stay outside the product packages.

```go
package micro

import (
	"fmt"
	"math/bits"
	"testing"
	"unsafe"
)

type row [2]uint64
type id uint32
type parent struct{ from, action id }

func slot(key uint32, shift uint) uint32 { return key * 2654435761 >> shift }

var sink uint64

func rows(n int) []row {
	xs := make([]row, n)
	for i := range xs {
		k := uint64((i * 40507) % n)
		xs[i] = row{k & 255, k >> 8}
	}
	return xs
}
func run(xs []row, kind string, collide bool) uint64 {
	n := len(xs)
	slots := 1 << bits.Len(uint(2*n-1))
	shift := uint(32 - bits.TrailingZeros(uint(slots)))
	var index []id
	var table map[row]id
	var words []row
	var packed []uint32
	if kind == "map" {
		table = make(map[row]id, n)
	} else {
		index = make([]id, slots)
	}
	if kind == "pack" {
		packed = make([]uint32, 0, n)
	} else {
		words = make([]row, 0, n)
	}
	parents := make([]parent, 0, n)
	queue := make([]id, 0, n)
	var sum uint64
	for i := 0; i < 2*n; i++ {
		x := xs[i%n]
		var key uint32
		if kind == "pack" {
			if x[0]|x[1] > 65535 {
				panic("width")
			}
			key = uint32(x[0] | x[1]<<16)
		}
		var pos uint32
		var got id
		if kind == "map" {
			got = table[x]
		} else {
			hash := x[0] ^ bits.RotateLeft64(x[1], 33)
			if kind == "pack" {
				hash = uint64(key)
			}
			hash ^= hash >> 30
			hash *= 0xbf58476d1ce4e5b9
			hash ^= hash >> 27
			hash *= 0x94d049bb133111eb
			hash ^= hash >> 31
			pos = uint32(hash) >> shift
			if collide {
				pos = 0
			}
			for index[pos] != 0 {
				j := index[pos] - 1
				if (kind == "pack" && packed[j] == key) || (kind != "pack" && words[j] == x) {
					got = j + 1
					break
				}
				pos = (pos + 1) & uint32(slots-1)
			}
		}
		if got == 0 {
			got = id(len(queue) + 1)
			queue = append(queue, got)
			parents = append(parents, parent{got - 1, 1})
			if kind == "pack" {
				packed = append(packed, key)
			} else {
				words = append(words, x)
			}
			if kind == "map" {
				table[x] = got
			} else {
				index[pos] = got
			}
		}
		sum += uint64(got)
	}
	for _, j := range queue {
		var key uint64
		if kind == "pack" {
			key = uint64(packed[j-1]&65535) + 256*uint64(packed[j-1]>>16)
		} else {
			v := words[j-1]
			key = v[0] + v[1]*256
		}
		sum += key + uint64(parents[j-1].from)
	}
	if len(queue) != n || sum != uint64(2*n*n) {
		panic(sum)
	}
	return sum
}
func TestCheck(t *testing.T) {
	for _, k := range []string{"map", "pack", "word"} {
		run(rows(1024), k, true)
	}
	t.Log(unsafe.Sizeof(parent{}))
}
func BenchmarkBatch(b *testing.B) {
	for _, n := range []int{3, 4096, 65536} {
		xs := rows(n)
		for _, k := range []string{"map", "word", "pack"} {
			b.Run(fmt.Sprint(k, n), func(b *testing.B) {
				for b.Loop() {
					sink = run(xs, k, false)
				}
			})
		}
	}
}

type instruction struct {
	op, src, dst uint8
	k            uint64
}

//go:noinline
func vm(code []instruction, r *[4]uint64) uint64 {
	for _, i := range code {
		switch i.op {
		case 0:
			r[i.dst] = r[i.src] + i.k
		case 1:
			r[i.dst] = r[i.src] % i.k
		case 2:
			if r[i.src] > i.k {
				panic("bad")
			}
		}
	}
	return r[2]
}

//go:noinline
func op(n uint64) uint64 {
	x := (n + 1) % 3
	if x > 2 {
		panic("bad")
	}
	return x
}
func BenchmarkVM(b *testing.B) {
	code := []instruction{{0, 0, 1, 1}, {1, 1, 2, 3}, {2, 2, 0, 2}}
	var r [4]uint64
	for b.Loop() {
		r[0] = vm(code, &r)
	}
	sink = r[0]
}
func BenchmarkDirect(b *testing.B) {
	var n uint64
	for b.Loop() {
		n = op(n)
	}
	sink = n
}
```

</details>

<details>
<summary>Standalone callback and lifetime probe</summary>

```go
package micro

import "testing"

type emit func([]uint64) error
type steps interface{ next(uint64, emit) error }
type generator struct{ scratch [1]uint64 }

func (g *generator) next(i uint64, e emit) error {
	g.scratch[0] = i + 1
	err := e(g.scratch[:])
	g.scratch[0] = 9999999
	return err
}

type worker struct{ sum uint64 }

func (w *worker) accept(v []uint64) error { w.sum += v[0]; return nil }

//go:noinline
func expand(g steps, w *worker, cached emit, cache bool) {
	for i := uint64(0); i < 4096; i++ {
		f := cached
		if !cache {
			f = w.accept
		}
		if err := g.next(i, f); err != nil {
			panic(err)
		}
	}
}
func BenchmarkCallback(b *testing.B) {
	for _, name := range []string{"once", "each"} {
		b.Run(name, func(b *testing.B) {
			g := &generator{}
			w := &worker{}
			cb := w.accept
			for b.Loop() {
				w.sum = 0
				expand(g, w, cb, name == "once")
				if w.sum != 4096*4097/2 {
					panic("bad")
				}
			}
		})
	}
}
func TestCopy(t *testing.T) {
	var kept [][]uint64
	var borrowed [][]uint64
	g := &generator{}
	for i := uint64(0); i < 512; i++ {
		g.next(i, func(v []uint64) error {
			borrowed = append(borrowed, v)
			kept = append(kept, append([]uint64(nil), v...))
			return nil
		})
	}
	for i := range kept {
		if kept[i][0] != uint64(i+1) || borrowed[i][0] != 9999999 {
			t.Fatal(i)
		}
	}
}
```

</details>
