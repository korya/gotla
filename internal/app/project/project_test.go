package project

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func TestSelection(t *testing.T) {
	path := ""
	o := Operations{Load: func(context.Context, string) (*syntax.Graph, *source.Error) { return &syntax.Graph{}, nil },
		Resolve: func(context.Context, *syntax.Graph) (*resolved.Project, *source.Error) {
			return &resolved.Project{}, nil
		},
		Read: func(_ context.Context, p string) (*source.File, *source.Error) {
			path = p
			return nil, &source.Error{Kind: "missing"}
		}}
	if _, e := o.Validate(t.Context(), "project/A.tla"); e != nil || path != "" {
		t.Fatal(path, e)
	}
	for _, tc := range []struct{ explicit, want string }{{"", "project/A.cfg"}, {"other/B.cfg", "other/B.cfg"}} {
		if _, e := o.Check(t.Context(), Request{Root: "project/A.tla", Config: tc.explicit}); e == nil || path != tc.want {
			t.Fatal(path, e)
		}
	}
}
