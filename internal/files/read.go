// Package files supplies project reads and exclusive result publication.
package files

import (
	"context"
	"errors"
	"os"

	"github.com/korya/gotla/internal/source"
)

func Read(ctx context.Context, path string) (*source.File, *source.Error) {
	if ctx.Err() != nil {
		return nil, &source.Error{Kind: "cancelled", Message: "load cancelled"}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		kind := "execution-error"
		if errors.Is(err, os.ErrNotExist) {
			kind = "missing"
		}
		return nil, &source.Error{Kind: kind, Message: err.Error(), Location: source.Location{File: path}}
	}
	return source.New(path, string(b))
}
