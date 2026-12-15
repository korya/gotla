package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/result"
)

func TestEvents(t *testing.T) {
	var events result.Events
	want := []string{strings.Repeat("x", 127) + "✅", `"\t\\\""`, strings.Repeat("🎵", 9000), "<&>"}
	size := 1
	for _, v := range want {
		size += 1 + QuotedSize(v)
		if err := events.Append(v, QuotedSize(v)); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	r := result.Result{Outcome: "incomplete", Events: &events}
	if err := Write(&buf, r, true); err != nil {
		t.Fatal(err)
	}
	var out struct{ Values json.RawMessage }
	var got []string
	if json.Unmarshal(buf.Bytes(), &out) != nil || len(out.Values) != size || json.Unmarshal(out.Values, &got) != nil || !slices.Equal(got, want) {
		t.Fatal(len(out.Values), size)
	}
	for _, jsonMode := range []bool{true, false} {
		if err := Write(shortWriter{}, r, jsonMode); !errors.Is(err, io.ErrShortWrite) {
			t.Fatal(err)
		}
	}
	buf.Reset()
	if err := WriteEvents(&buf, &events); err != nil || buf.String() != "Model output:\n"+strings.Join(want, "\n")+"\n" {
		t.Fatal(err)
	}
}

func BenchmarkModelEvents(b *testing.B) {
	const text = `[a |-> "one", b |-> <<2, 3>>]`
	for b.Loop() {
		var events result.Events
		for range 1024 {
			if err := events.Append(text, QuotedSize(text)); err != nil {
				b.Fatal(err)
			}
		}
		if err := Write(io.Discard, result.Result{Outcome: "pass", Events: &events}, true); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(1024, "events/op")
}
