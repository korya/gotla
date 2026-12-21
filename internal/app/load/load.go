// Package load discovers dependencies from syntax through injected operations.
package load

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

type Reader func(context.Context, string) (*source.File, *source.Error)
type Parser func(context.Context, *source.File) (*s.Tree, *source.Error)
type Loader struct {
	Inspect  func(context.Context, *source.File) ([]s.SavedTranslation, *source.Error)
	Read     Reader
	Parse    Parser
	Standard func(string) bool
}

type discovery struct {
	Loader
	ctx        context.Context
	dir        string
	graph      *s.Graph
	units      map[string]*s.Unit
	companions map[string]*s.Unit
}

func (l Loader) Load(ctx context.Context, path string) (*s.Graph, *source.Error) {
	d := discovery{l, ctx, filepath.Dir(path), &s.Graph{Files: map[string]*s.Tree{}, Standard: map[string]bool{}}, map[string]*s.Unit{}, map[string]*s.Unit{}}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	root, e := d.file(path, name, source.Span{})
	if e != nil {
		return nil, e
	}
	d.graph.Root = root
	return d.graph, nil
}

func (d *discovery) file(path, name string, at source.Span) (*s.Unit, *source.Error) {
	if old := d.units[name]; old != nil {
		return old, nil
	}
	if d.ctx.Err() != nil {
		return nil, at.Error("cancelled", "load cancelled")
	}
	if len(d.units) >= 1024 {
		return nil, at.Error("unsupported", "too many modules")
	}
	// Discover companion dependencies on demand. Register before
	// walking the imports so the resolver can diagnose cycles.
	if u := d.companions[name]; u != nil {
		d.units[name] = u
		return u, d.discover(u)
	}
	f, e := d.Read(d.ctx, path)
	if e != nil {
		if at.File != nil && e.Kind == "missing" {
			return nil, at.Error("semantic-error", "cannot find module %s", name)
		}
		return nil, e
	}
	t, e := d.Parse(d.ctx, f)
	if e != nil {
		return nil, e
	}
	if t.Name(t.Root) != name {
		return nil, t.At(t.Root).Error("semantic-error", "module name differs from file %s", path)
	}
	d.graph.Files[name] = t
	u := unit(t, t.Root, nil)
	d.units[name] = u
	for _, id := range t.Companions {
		n := t.Name(id)
		if d.units[n] != nil || d.companions[n] != nil {
			return nil, t.At(id).Error("semantic-error", "duplicate module %s", n)
		}
		d.companions[n] = unit(t, id, nil)
	}
	if e = d.discover(u); e != nil {
		return nil, e
	}
	return u, nil
}

func unit(t *s.Tree, root s.ID, parent *s.Unit) *s.Unit {
	return &s.Unit{Tree: t, Root: root, Parent: parent, Imports: map[s.ID]*s.Unit{}, Nested: map[string]*s.Unit{}}
}

func (d *discovery) discover(u *s.Unit) *source.Error {
	t := u.Tree
	// Iterate the module's token interval in node order. Nested modules own
	// their own dependencies, even when they share a source snapshot.
	for i := t.First(u.Root); i != 0; i = t.Next(i) {
		if t.Nodes[i].Kind == s.Module {
			n := t.Name(i)
			if u.Nested[n] != nil {
				return t.At(i).Error("semantic-error", "duplicate nested module %s", n)
			}
			child := unit(t, i, u)
			u.Nested[n] = child
			if e := d.discover(child); e != nil {
				return e
			}
			continue
		}
		stack := []s.ID{i}
		for len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if t.Nodes[j].Kind != s.Extends && t.Nodes[j].Kind != s.Instance {
				for k := t.First(j); k != 0; k = t.Next(k) {
					stack = append(stack, k)
				}
				continue
			}
			n := t.Name(j)
			for scope := u; scope != nil; scope = scope.Parent {
				if child := scope.Nested[n]; child != nil {
					u.Imports[j] = child
					break
				}
			}
			if u.Imports[j] != nil {
				continue
			}
			if d.Standard != nil && d.Standard(n) {
				d.graph.Standard[n] = true
				continue
			}
			target, e := d.file(filepath.Join(d.dir, n+".tla"), n, t.At(j))
			if e != nil {
				return e
			}
			u.Imports[j] = target
		}
	}
	return nil
}

// ForCheck observes each exact snapshot before the parser can reject it.
// The copied loader and evidence slice belong to this invocation only.
func (l Loader) ForCheck(ctx context.Context, path string) (*s.Graph, []s.SavedTranslation, *source.Error) {
	var evidence []s.SavedTranslation
	if l.Inspect != nil {
		read := l.Read
		l.Read = func(ctx context.Context, path string) (*source.File, *source.Error) {
			f, e := read(ctx, path)
			if e != nil {
				return nil, e
			}
			found, e := l.Inspect(ctx, f)
			if e != nil {
				return nil, e
			}
			evidence = append(evidence, found...)
			return f, nil
		}
	}
	g, e := l.Load(ctx, path)
	return g, evidence, e
}
