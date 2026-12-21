// Package project orchestrates validation and configured loading.
package project

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type Request struct {
	Root, Config    string
	DisableDeadlock bool
}

type Operations struct {
	LoadForCheck func(context.Context, string) (*syntax.Graph, []syntax.SavedTranslation, *source.Error)
	Load         func(context.Context, string) (*syntax.Graph, *source.Error)
	Resolve      func(context.Context, *syntax.Graph) (*resolved.Project, *source.Error)
	Read         func(context.Context, string) (*source.File, *source.Error)
	ParseConfig  func(context.Context, *source.File) (*settings.Config, *source.Error)
	Bind         func(context.Context, *resolved.Project, *settings.Config, bool) (*model.Model, *source.Error)
}

func (o Operations) Validate(ctx context.Context, path string) (*resolved.Project, *source.Error) {
	g, e := o.Load(ctx, path)
	if e != nil {
		return nil, e
	}
	return o.Resolve(ctx, g)
}

func (o Operations) Check(ctx context.Context, req Request) (*model.Model, *source.Error) {
	out, e := o.Prepare(ctx, req)
	return out.Model, e
}

func (o Operations) configure(ctx context.Context, req Request, p *resolved.Project) (*model.Model, *source.Error) {
	path := req.Config
	if path == "" {
		path = strings.TrimSuffix(req.Root, filepath.Ext(req.Root)) + ".cfg"
	}
	f, e := o.Read(ctx, path)
	if e != nil {
		return nil, e
	}
	cfg, e := o.ParseConfig(ctx, f)
	if e != nil {
		return nil, e
	}
	return o.Bind(ctx, p, cfg, req.DisableDeadlock)
}
