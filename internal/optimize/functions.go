package optimize

import (
	"encoding/binary"
	"slices"

	p "github.com/korya/gotla/internal/program"
)

func (a *analysis) functions() {
	c := a.original
	var groups map[string]int
	for id, i := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Function {
			continue
		}
		if a.budget <= 0 {
			return
		}
		k := key{code: c, remaining: min(256, a.budget)}
		start := k.remaining
		ok := k.visit(id)
		a.budget -= start - k.remaining
		if !ok {
			continue
		}
		if groups == nil {
			groups = make(map[string]int)
			a.plan.Functions = make([]int, len(c.Code))
		}
		name := string(k.data)
		slot := groups[name]
		if slot == 0 {
			a.plan.Slots++
			slot = a.plan.Slots
			groups[name] = slot
		}
		a.plan.Functions[id] = slot
	}
}

// Encode the complete ordered tree. Each operation has fixed arity or a
// length prefix. Bound variables use introduction order, not source names.
type key struct {
	code      *p.Program
	data      []byte
	locals    []int
	remaining int
}

func (k *key) number(n int) { k.data = binary.AppendUvarint(k.data, uint64(n)) }

func (k *key) visit(id int) bool {
	if k.remaining == 0 {
		return false
	}
	k.remaining--
	i := k.code.Code[id]
	if i.Effect {
		return false
	}
	k.data = append(k.data, byte(i.Op))
	switch i.Op {
	case p.Current, p.After:
		k.number(i.A)
	case p.Fixed:
		k.number(i.B)
	case p.Literal:
		k.data = binary.AppendUvarint(k.data, uint64(i.Value))
	case p.Local:
		n := slices.Index(k.locals, i.A)
		if n < 0 {
			return false
		}
		k.number(n)
	case p.And, p.Or, p.Tuple, p.Set:
		k.number(i.B - i.A)
		for _, x := range k.code.Args[i.A:i.B] {
			if !k.visit(x) {
				return false
			}
		}
	case p.Equal, p.Apply, p.Range, p.Add, p.Less:
		return k.visit(i.A) && k.visit(i.B)
	case p.Function, p.Filter, p.Image:
		n := len(k.locals)
		k.number(i.B - i.A - 1)
		for _, g := range k.code.Args[i.A : i.B-1] {
			b := k.code.Bounds[g]
			if !k.visit(b.Domain) || len(b.Slots) > k.remaining {
				return false
			}
			k.remaining -= len(b.Slots)
			k.number(len(b.Slots))
			if b.Tuple {
				k.number(1)
			} else {
				k.number(0)
			}
			k.locals = append(k.locals, b.Slots...)
		}
		if !k.visit(k.code.Args[i.B-1]) {
			return false
		}
		k.locals = k.locals[:n]
	default:
		return false
	}
	return true
}
