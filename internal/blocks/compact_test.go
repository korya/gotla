package blocks

import "testing"

type compactRecord struct {
	id  int
	ref *int
}

func TestCompactGrowth(t *testing.T) {
	var table Compact[compactRecord]
	if table.Len() != 0 || table.pages != nil {
		t.Fatal("nonempty zero value")
	}
	const high = 8193
	var want [high]int
	var full *compactRecord
	for i := range want {
		want[i] = i
		table.Append(compactRecord{i, &want[i]})
		if table.Len() != i+1 || table.At(i).id != i {
			t.Fatal("wrong ordinal", i)
		}
		if i == 1023 {
			full = &table.pages[0][0]
		}
		if i < 1024 {
			size := 4
			for size <= i {
				size *= 2
			}
			if len(table.pages) != 1 || len(table.pages[0]) != size {
				t.Fatalf("after %d appends expected one block of %d", i+1, size)
			}
		} else if &table.pages[0][0] != full {
			t.Fatal("full first block moved", i)
		}
	}
	if len(table.pages) != 9 {
		t.Fatal("wrong number of blocks", len(table.pages))
	}
	for i, page := range table.pages {
		if len(page) != 1024 {
			t.Fatal("short block", i)
		}
	}
	if n := testing.AllocsPerRun(5, func() {
		for i := range want {
			if v := table.At(i); v.id != i || v.ref != &want[i] {
				t.Fatal("lost record", i)
			}
		}
	}); n != 0 {
		t.Fatalf("reads allocated %v times", n)
	}
}

func TestCompactReuse(t *testing.T) {
	for _, tc := range []struct {
		high  int
		marks []int
	}{
		{5, []int{2, 0}},
		{8193, []int{8192, 4097, 4096, 4095, 2049, 2048, 2047, 1025, 1024, 1023, 1, 0}},
	} {
		var table Compact[compactRecord]
		ids := make([]int, tc.high)
		fill := func() {
			for i := table.Len(); i < tc.high; i++ {
				table.Append(compactRecord{i + 1, &ids[i]})
			}
		}
		fill()
		starts := make([]*compactRecord, len(table.pages))
		for i, page := range table.pages {
			starts[i] = &page[0]
		}
		for _, mark := range tc.marks {
			pop := func() {
				for table.Len() > mark {
					table.Pop()
				}
			}
			pop()
			for i := mark; i < tc.high; i++ {
				if table.pages[i/compactSize][i%compactSize] != (compactRecord{}) {
					t.Fatal("uncleared record", mark, i)
				}
			}
			if n := testing.AllocsPerRun(5, func() {
				fill()
				pop()
			}); n != 0 {
				t.Fatalf("refill from %d allocated %v times", mark, n)
			}
			fill()
			if len(table.pages) != len(starts) {
				t.Fatal("added a block on refill", mark)
			}
			for i, start := range starts {
				if &table.pages[i][0] != start {
					t.Fatal("replaced block on refill", mark, i)
				}
			}
			for i := range ids {
				if v := table.At(i); v.id != i+1 || v.ref != &ids[i] {
					t.Fatal("wrong record on refill", mark, i)
				}
			}
		}
	}
}

func TestCompactBounds(t *testing.T) {
	var table Compact[int]
	reject := func(f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("operation succeeded at length %d", table.Len())
			}
		}()
		f()
	}
	reject(table.Pop)
	reject(func() { table.At(0) })
	for i := range 1025 {
		table.Append(i)
	}
	reject(func() { table.At(-1) })
	reject(func() { table.At(1025) })
	table.Pop()
	reject(func() { table.At(1024) })
	for table.Len() > 0 {
		table.Pop()
	}
	reject(func() { table.At(0) })
	reject(table.Pop)
	if table.Len() != 0 {
		t.Fatal("empty pop changed length")
	}
}
