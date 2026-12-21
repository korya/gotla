package parser

import (
	"context"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Expression consumes one expression from the front of an already bounded
// token slice. The caller owns the following delimiter and must check it.
func Expression(ctx context.Context, t syntax.Tokens) (*syntax.Tree, *source.Error) {
	return fragment(ctx, t, func(p *parser) syntax.ID { return p.expr(0, 0) })
}

// Definition consumes a single operator or function in a PlusCal define block.
func Definition(ctx context.Context, t syntax.Tokens) (*syntax.Tree, *source.Error) {
	return fragment(ctx, t, (*parser).definition)
}

func fragment(ctx context.Context, t syntax.Tokens, parse func(*parser) syntax.ID) (tree *syntax.Tree, err *source.Error) {
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			if err, ok = v.(*source.Error); !ok {
				panic(v)
			}
			tree = nil
		}
	}()
	tree = &syntax.Tree{Tokens: syntax.Tokens{File: t.File, Items: t.Items}, Nodes: make([]syntax.Node, 1, 8)}
	p := parser{Tree: tree, ctx: ctx}
	tree.Root = parse(&p)
	tree.Items = tree.Items[:p.pos:p.pos]
	return tree, nil
}
