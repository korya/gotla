package value

import "testing"

func TestEntryTable(t *testing.T) {
	var table entryTable
	if table.n != 0 || table.blocks != nil {
		t.Fatal("expected empty table")
	}
	fill := func(n int) {
		t.Helper()
		for i := table.n; i < n; i++ {
			table.append(entry{items: []Word{Int(i)}, hash: uint64(i + 1), next: Word(i + 1)})
			if table.n != i+1 || table.at(i).items[0] != Int(i) {
				t.Fatal("wrong ordinal", i)
			}
		}
	}
	for size := 4; size <= entriesPerBlock; size *= 2 {
		fill(size/2 + 1)
		if len(table.blocks) != 1 || len(table.blocks[0]) != size {
			t.Fatal("first block size", size)
		}
		for i := range table.n {
			if table.at(i).items[0] != Int(i) {
				t.Fatal("lost entry during growth", i)
			}
		}
	}
	fill(entriesPerBlock)
	first := table.at(0)
	const high = 8*entriesPerBlock + 1
	fill(high)
	if len(table.blocks) != 9 || table.at(0) != first {
		t.Fatal("full first block moved or unexpected block count")
	}
	starts := make([]*entry, len(table.blocks))
	for i, block := range table.blocks {
		if len(block) != entriesPerBlock {
			t.Fatal("short block", i)
		}
		starts[i] = &block[0]
	}
	for _, mark := range []int{8192, 4097, 4096, 4095, 2049, 2048, 2047, 1025, 1024, 1023, 1, 0} {
		for table.n > mark {
			table.removeLast()
		}
		// Inspect unused slots directly. A logical read must reject them.
		for i := mark; i < high; i++ {
			e := table.blocks[i/entriesPerBlock][i%entriesPerBlock]
			if e.items != nil || e.hash != 0 || e.next != 0 {
				t.Fatal("uncleared entry", mark, i)
			}
		}
		fill(high)
		if len(table.blocks) != len(starts) {
			t.Fatal("allocated another block on refill", mark)
		}
		for i, start := range starts {
			if table.at(i*entriesPerBlock) != start {
				t.Fatal("replaced block on refill", mark, i)
			}
		}
		for i := range high {
			if table.at(i).items[0] != Int(i) {
				t.Fatal("wrong value after refill", mark, i)
			}
		}
	}
}
