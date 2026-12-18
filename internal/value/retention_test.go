package value

import (
	"slices"
	"testing"
)

func TestRetainedValues(t *testing.T) {
	var p Pool
	empty := p.Keep(p.Set(nil))
	seq := p.Keep(p.Tuple(nil))
	if empty == seq || len(p.Items(empty)) != 0 || len(p.Items(seq)) != 0 {
		t.Fatal("empty values must keep their kinds")
	}
	// Leave one payload borrowed across multiple growth steps.
	a := p.Keep(p.Tuple([]Word{Int(42), empty}))
	borrowed := p.Items(a)
	want := slices.Clone(borrowed)
	mark := p.Retained()
	for round := range 2 {
		for i := range 4100 {
			v := p.Set([]Word{a, Int(i + round)})
			key := p.Keep(v)
			p.Reset(0)
			if p.Keep(p.Set([]Word{Int(i + round), a})) != key {
				t.Fatal("lost canonical value", i)
			}
			p.Reset(0)
		}
		huge, items := p.Alloc(Set, 10000)
		for j := range items {
			items[j] = Int(j)
		}
		stable := p.Keep(huge)
		nested := p.Tuple([]Word{huge, a})
		id := p.Keep(nested)
		if !p.Equal(id, nested) || !slices.Equal(p.Items(stable), items) || !slices.Equal(borrowed, want) {
			t.Fatal("growth invalidated a view")
		}
		p.Rollback(mark)
		if p.Retained() != mark || !slices.Equal(p.Items(a), want) {
			t.Fatal("bad rollback")
		}
		// The two temporary handles are still live. Their old canonical
		// addresses may already belong to other values.
		p.Keep(p.Set([]Word{Int(-1)}))
		rebuilt := p.Keep(nested)
		if !p.Equal(rebuilt, nested) || p.Retained() != mark+3 {
			t.Fatal("stale canonical result")
		}
		p.Rollback(mark)
		p.Reset(0)
	}
	p.Rollback(0)
	if p.Retained() != 0 || p.Keep(p.Set(nil)) != empty {
		t.Fatal("failed to restart")
	}
}

func BenchmarkRetainSets(b *testing.B) {
	// Distinct edge sets of the typical width in the three-round Sailfish run.
	b.ReportAllocs()
	for b.Loop() {
		var p Pool
		var edges [27]Word
		for j := range edges {
			edges[j] = p.Keep(p.Tuple([]Word{Int(j)}))
		}
		p.Reset(0)
		for i := range 4096 {
			edges[0] = Int(i)
			p.Keep(p.Set(edges[:]))
			p.Reset(0)
		}
		if p.Retained() != 4096+len(edges) {
			b.Fatal("state identity")
		}
	}
}

// A rollback can cross an oversized allocation and more than one block.
// Repeatedly rejected candidates must not consume space on every attempt.
func TestRetainedRollback(t *testing.T) {
	var p Pool
	left := p.Keep(p.Tuple([]Word{Int(1), Int(2)}))
	right := p.Keep(p.Tuple([]Word{Int(3), Int(4)}))
	a := p.Items(left)
	if cap(a) != len(a) {
		t.Fatal("view overlaps the next payload")
	}
	if len(append(a, Int(-1))) != len(a)+1 {
		t.Fatal("invalid append")
	}
	if !p.Equal(right, p.Tuple([]Word{Int(3), Int(4)})) {
		t.Fatal("append corrupted the next value")
	}
	p.Reset(0)
	mark, used := p.Retained(), len(p.payload)
	for j := range 32 {
		x := p.Set([]Word{Int(j), right})
		p.Keep(x)
		p.Rollback(mark)
		if len(p.payload) != used || !p.Equal(x, p.Set([]Word{right, Int(j)})) {
			t.Fatal("failed to restore the previous boundary", j)
		}
		p.Reset(0)
	}
	// Exactly fill a block before adding a value that requires its own array.
	v, words := p.Alloc(Set, payloadWords-used)
	for j := range words {
		words[j] = Int(j)
	}
	id := p.Keep(v)
	if len(p.payload) != payloadWords {
		t.Fatal("last record did not fit")
	}
	big, items := p.Alloc(Set, payloadWords+1)
	for j := range items {
		items[j] = Int(j)
	}
	p.Keep(big)
	p.Keep(p.Tuple([]Word{left, big}))
	p.Rollback(mark + 1)
	if !p.Equal(id, v) || !slices.Equal(p.Items(id), words) {
		t.Fatal("rollback damaged previous block")
	}
	p.Reset(0)
}
