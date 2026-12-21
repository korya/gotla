package cli

import (
	"bytes"
	"context"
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
