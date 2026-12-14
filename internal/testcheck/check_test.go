package testcheck

import (
	"io"
	"strings"
	"testing"
)

var registry = Registry{"parser": {Tests: []string{"TestParse"}, Benchmarks: map[string]string{"BenchmarkParse": "one module"}}}

const passed = `{"Package":"parser","Test":"TestParse","Action":"pass"}`
const measuredRow = `{"Package":"parser","Test":"BenchmarkParse","Action":"output","Output":"BenchmarkParse-8 1 21 ns/op 0 B/op 0 allocs/op\n"}`

func TestRegistry(t *testing.T) {
	for _, s := range []string{`{}`, `{"parser":{"Critical":true},"extra":{"Critical":true}}`} {
		if registry.Validate(strings.NewReader(s)) == nil {
			t.Fatal(s)
		}
	}
	if err := registry.Validate(strings.NewReader(`{"parser":{"Critical":true}}`)); err != nil {
		t.Fatal(err)
	}
}
func TestEvents(t *testing.T) {
	for _, tt := range []struct {
		events    string
		bench, ok bool
	}{
		{passed, false, true}, {measuredRow, true, true},
		{strings.Replace(measuredRow, " 1 21", ` "}{"Package":"parser","Action":"output","Output":"1 21`, 1), true, true},
		{passed + `{"Package":"wiring","Action":"skip"}`, false, true},
		{`{"Package":"parser","Action":"pass"}`, true, false},
		{strings.Replace(passed, "pass", "skip", 1), false, false},
		{strings.Replace(measuredRow, " 1 ", " 0 ", 1), true, false},
		{strings.Replace(measuredRow, "allocs/op", "items/op", 1), true, false},
		{strings.Replace(measuredRow, "output", "skip", 1), true, false},
		{strings.Replace(measuredRow, "Parse-8", "Other-8", 1), true, false},
		{passed + `{"Package":"other","Action":"fail"}`, false, false},
		{"broken", false, false},
	} {
		err := registry.Check(strings.NewReader(tt.events), tt.bench, io.Discard)
		if (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.events, err)
		}
	}
}

func BenchmarkEvents(b *testing.B) {
	for b.Loop() {
		if registry.Check(strings.NewReader(passed), false, io.Discard) != nil || registry.Check(strings.NewReader(measuredRow), true, io.Discard) != nil {
			b.Fatal("missing event")
		}
	}
}
