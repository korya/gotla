package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/source"
)

type shortPreview struct{}

func (shortPreview) Write([]byte) (int, error) { return 0, nil }

func TestFormat(t *testing.T) {
	c := CLI{Format: func(_ context.Context, r authoring.Request) (authoring.Result, *source.Error) {
		if r.Path != "M" || r.Mode != authoring.Preview {
			t.Fatal(r)
		}
		return authoring.Result{Preview: []byte("formatted")}, nil
	}}
	var stderr bytes.Buffer
	if code := c.Run(t.Context(), []string{"fmt", "M"}, shortPreview{}, &stderr); code != 4 || stderr.Len() == 0 {
		t.Fatal(code, stderr.String())
	}
}

func TestFormatStatus(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		mode   authoring.Mode
		kind   string
		status int
		want   string
	}{
		{nil, 0, "", 3, "usage"},
		{[]string{"--write", "--check", "M"}, 0, "", 3, "usage"},
		{[]string{"M", "--check"}, authoring.Check, "", 1, "needs formatting"},
		{[]string{"--write", "M"}, authoring.Write, "", 0, ""},
		{[]string{"M"}, authoring.Preview, "cancelled", 2, "M"},
		{[]string{"M"}, authoring.Preview, "unsupported", 2, "M"},
		{[]string{"M"}, authoring.Preview, "syntax-error", 3, "M"},
		{[]string{"M"}, authoring.Preview, "missing", 3, "M"},
		{[]string{"M"}, authoring.Preview, "execution-error", 4, "M"},
	} {
		t.Run(strings.Join(tc.args, " ")+" "+tc.kind, func(t *testing.T) {
			c := CLI{Format: func(_ context.Context, r authoring.Request) (authoring.Result, *source.Error) {
				if r.Mode != tc.mode || r.Path != "M" || tc.want == "usage" {
					t.Fatal(r)
				}
				if tc.kind != "" {
					e := &source.Error{Kind: tc.kind, Message: "failure"}
					if tc.kind == "syntax-error" {
						f, _ := source.New("M", "?")
						e.At = f.At(0, 1)
					}
					return authoring.Result{}, e
				}
				return authoring.Result{Changed: true}, nil
			}}
			var out, diag bytes.Buffer
			code := c.Run(t.Context(), append([]string{"fmt"}, tc.args...), &out, &diag)
			if code != tc.status || out.Len() != 0 || !strings.Contains(diag.String(), tc.want) || tc.status == 0 && diag.Len() != 0 {
				t.Fatal(code, out.String(), diag.String())
			}
		})
	}
}
