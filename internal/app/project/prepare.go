package project

import (
	"context"

	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Prepared allows notices to survive a failed load or bind. The check
// operation copies locations out before handing the model to search.
type Prepared struct {
	Model        *model.Model
	Translations []syntax.SavedTranslation
}

func (o Operations) Prepare(ctx context.Context, req Request) (Prepared, *source.Error) {
	var g *syntax.Graph
	var observations []syntax.SavedTranslation
	var e *source.Error
	if o.LoadForCheck != nil {
		g, observations, e = o.LoadForCheck(ctx, req.Root)
	} else {
		g, e = o.Load(ctx, req.Root)
	}
	var out Prepared
	if e != nil {
		// There is no reliable import graph after failed discovery. Never infer
		// a missing required block, or replace the original load diagnostic.
		for _, n := range observations {
			if n.Body != "missing" && (n.Body != "match" || n.Algorithm != "match") {
				out.Translations = append(out.Translations, n)
			}
		}
		return out, e
	}
	if ctx.Err() != nil {
		return out, &source.Error{Kind: "cancelled", Message: "check cancelled"}
	}
	if len(observations) > 0 {
		out.Translations = reachable(g.Root, observations)
		for _, n := range out.Translations {
			if n.Body == "missing" {
				return out, n.At.Error("missing-translation", "missing required PlusCal translation in module %s", moduleName(g, n))
			}
		}
	}
	p, e := o.Resolve(ctx, g)
	if e != nil {
		return out, e
	}
	out.Model, e = o.configure(ctx, req, p)
	return out, e
}

func moduleName(g *syntax.Graph, n syntax.SavedTranslation) string {
	for _, t := range g.Files {
		if t.File == n.At.File {
			return t.Text(n.Module)
		}
	}
	return n.At.File.Path
}

// Follow import edges only. Nested and companion declarations share a file
// with the root without necessarily contributing to the configured model.
func reachable(root *syntax.Unit, found []syntax.SavedTranslation) []syntax.SavedTranslation {
	type key struct {
		file *source.File
		head uint32
	}
	seen := map[key]bool{}
	queue := []*syntax.Unit{root}
	for len(queue) > 0 {
		u := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		k := key{u.Tree.File, u.Tree.Nodes[u.Root].Head}
		if seen[k] {
			continue
		}
		seen[k] = true
		for _, child := range u.Imports {
			queue = append(queue, child)
		}
	}
	var out []syntax.SavedTranslation
	for _, n := range found {
		if seen[key{n.At.File, n.Module}] {
			out = append(out, n)
		}
	}
	return out
}
