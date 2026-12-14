package report

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/result"
)

func example() result.Result {
	return result.Result{Version: 1, Outcome: "incomplete", Cause: "exploration unavailable", Pending: []string{"P", "deadlock"}}
}

func TestRender(t *testing.T) {
	for _, r := range []result.Result{example(), {Version: 1, Outcome: "validated", File: "M.tla"}, {Version: 1, Outcome: "input-error", Message: "M.tla:2:9: unknown \"x\""}} {
		for _, machine := range []bool{true, false} {
			var b bytes.Buffer
			if e := Write(&b, r, machine); e != nil {
				t.Fatal(e)
			}
			if machine {
				var got result.Result
				if json.Unmarshal(b.Bytes(), &got) != nil || got.Outcome != r.Outcome || got.Message != r.Message {
					t.Fatal(b.String())
				}
			} else if !strings.Contains(strings.ToLower(b.String()), r.Outcome) {
				t.Fatal(b.String())
			}
		}
	}
}

func BenchmarkRender(b *testing.B) {
	r := example()
	for b.Loop() {
		if err := Write(io.Discard, r, true); err != nil {
			b.Fatal(err)
		}
	}
}

func TestJSONContract(t *testing.T) {
	r := result.Result{Version: 1, Outcome: "input-error", Kind: "config-error", File: "a😀.cfg", Line: 5, Column: 1, Message: "\"escape\" \n\u0001", Property: "Missing", Cause: "cause", Pending: []string{"A", "B"}, Completed: []string{"x"}}
	var got result.Result
	if err := json.Unmarshal(encode(r), &got); err != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(err, got)
	}
}
