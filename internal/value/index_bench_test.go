package value

import "testing"

func BenchmarkRetainedLookup(b *testing.B) {
	var p Pool
	var keys [16384]Word
	for i := range keys {
		keys[i] = p.Keep(p.Set([]Word{Int(i)}))
		p.Reset(0)
	}
	b.ReportAllocs()
	for b.Loop() {
		for i, key := range keys {
			if p.Keep(p.Set([]Word{Int(i)})) != key {
				b.Fatal(i)
			}
			p.Reset(0)
		}
	}
}
