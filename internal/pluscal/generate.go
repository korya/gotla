package pluscal

import (
	"context"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/translation"
)

func Generate(ctx context.Context, f *source.File) (*translation.Generation, *source.Error) {
	a, e := Parse(ctx, f)
	if e != nil {
		return nil, e
	}
	bound, e := Bind(ctx, a)
	if e != nil {
		return nil, e
	}
	compiled, e := Compile(ctx, bound)
	if e != nil {
		return nil, e
	}
	checksum, e := AlgorithmChecksum(ctx, bound)
	if e != nil {
		return nil, e
	}
	return &translation.Generation{Translation: compiled, Comment: a.Comment, Checksum: checksum}, nil
}
