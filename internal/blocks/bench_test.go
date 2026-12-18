package blocks

import "testing"

type link struct {
	from, action uint32
}

func BenchmarkAppend(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{{"tiny", 32}, {"million", 1_000_000}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				var table Table[link]
				for i := range tc.size {
					table.Append(link{uint32(i), 1})
				}
				if table.Len() != tc.size || table.At(tc.size-1).from != uint32(tc.size-1) {
					b.Fatal("missing last link")
				}
			}
		})
	}
}

func BenchmarkWalk(b *testing.B) {
	const size = 1_000_000
	var table Table[link]
	for i := range size {
		table.Append(link{uint32(i), 1})
	}
	for b.Loop() {
		count := 0
		for id := table.Len(); id != 0; id = int(table.At(id - 1).from) {
			count++
		}
		if count != size {
			b.Fatal(count)
		}
	}
}
