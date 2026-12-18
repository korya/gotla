package blocks

import "testing"

func TestTableGrowth(t *testing.T) {
	type record struct {
		id   int
		next *int
	}
	var table Table[record]
	if table.Len() != 0 || table.pages != nil {
		t.Fatal("nonempty zero value")
	}
	var want []record
	var first *record
	wantPages := 0
	for i := range 100_000 {
		v := record{id: i, next: &i}
		want = append(want, v)
		table.Append(v)
		if i == 0 {
			first = table.At(0)
		}
		if table.Len() != i+1 || table.At(0) != first || *table.At(i) != v {
			t.Fatalf("record %d: length, address or value changed", i)
		}
		pages := len(table.pages)
		if spare := pages*256 - table.Len(); spare < 0 || spare >= 4096 {
			t.Fatalf("after %d records: %d spare slots", i+1, spare)
		}
		switch i {
		case 0:
			wantPages = 1
		case 256:
			wantPages = 3
		case 768:
			wantPages = 7
		case 1792:
			wantPages = 15
		default:
			if i >= 3840 && (i-3840)%4096 == 0 {
				wantPages += 16
			}
		}
		if pages != wantPages {
			t.Fatalf("after %d records: got %d pages, want %d", i+1, pages, wantPages)
		}
	}
	for i, v := range want {
		if *table.At(i) != v || *table.At(i).next != i {
			t.Fatalf("lost record %d", i)
		}
	}
	if n := testing.AllocsPerRun(5, func() {
		for i := range table.Len() {
			if table.At(i).id != i {
				panic("wrong record")
			}
		}
	}); n != 0 {
		t.Fatalf("reads allocated %v times", n)
	}
}

func TestTableBounds(t *testing.T) {
	var table Table[int]
	reject := func(i int) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("accepted index %d at length %d", i, table.Len())
			}
		}()
		table.At(i)
	}
	reject(0)
	for _, n := range []int{1, 256, 257, 768, 769, 1792, 1793, 3840, 3841, 7936, 7937} {
		for table.Len() < n {
			table.Append(table.Len())
		}
		reject(-1)
		reject(n)
		reject(len(table.pages) * 256)
		if last := len(table.pages)*256 - 1; last >= n {
			reject(last)
		}
	}
}
