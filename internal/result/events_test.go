package result

import (
	"errors"
	"strings"
	"testing"
)

func TestBudget(t *testing.T) {
	var log Events
	if !log.Empty() || log.Append("bad", MaxOutput-1) != ErrOutput || !log.Empty() {
		t.Fatal("accepted oversized first event")
	}
	v := strings.Repeat("x", MaxOutput-8)
	if log.Append(v, len(v)+2) != nil || log.Append("y", 3) != nil || log.size != MaxOutput || log.Append("z", 3) != ErrOutput {
		t.Fatal(log.size)
	}
	stop := errors.New("stop")
	n := 0
	if log.Each(func([]byte) error { n++; return stop }) != stop || n != 1 {
		t.Fatal("ignored stopped visit")
	}
	if log.Each(func(v []byte) error { n += len(v); return nil }) != nil || n != MaxOutput-6 {
		t.Fatal(n)
	}
}
func BenchmarkCapture(b *testing.B) {
	for b.Loop() {
		var e Events
		for range 4096 {
			if e.Append("0", 3) != nil {
				b.Fatal("append")
			}
		}
	}
	b.ReportMetric(4096, "events/op")
}
