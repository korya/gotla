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

func BenchmarkCompactAppend(b *testing.B) {
	const size = 8193
	for b.Loop() {
		var table Compact[int]
		for i := range size {
			table.Append(i)
		}
		if table.Len() != size || *table.At(size - 1) != size-1 {
			b.Fatal("missing records")
		}
	}
}

func BenchmarkCompactRead(b *testing.B) {
	const size = 8193
	var table Compact[int]
	for i := range size {
		table.Append(i)
	}
	for b.Loop() {
		sum := 0
		for i := range size {
			sum += *table.At(i)
		}
		if sum != size*(size-1)/2 {
			b.Fatal(sum)
		}
	}
}

func BenchmarkCompactRefill(b *testing.B) {
	const size = 8193
	var table Compact[int]
	for i := range size {
		table.Append(i)
	}
	for b.Loop() {
		for range size {
			table.Pop()
		}
		for i := range size {
			table.Append(i)
		}
		if table.Len() != size || *table.At(size - 1) != size-1 {
			b.Fatal("missing records")
		}
	}
}
