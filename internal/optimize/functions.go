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

// Within Pair, both rows are fixed even when the successor is temporary.
// Only group choices whose complete tree has no free locals. A source
// location can denote different expressions after INSTANCE substitution.
func (a *analysis) choices() {
	if len(a.plan.Objects) == 0 {
		return
	}
	first := make(map[string]int)
	budget := 16 * len(a.original.Code)
	for id, i := range a.plan.Program.Code {
		if budget <= 0 || id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Choose || i.ObjectSlot == 0 {
			continue
		}
		k := key{code: a.original, remaining: min(256, budget)}
		start := k.remaining
		ok := k.visit(id)
		budget -= start - k.remaining
		if !ok {
			continue
		}
		name := string(k.data)
		prev, found := first[name]
		if !found {
			first[name] = int(i.ObjectSlot) - 1
			continue
		}
		group := &a.plan.Objects[prev]
		if group.PairSlot == 0 {
			a.plan.PairSlots++
			group.PairSlot = a.plan.PairSlots
		}
		a.plan.Objects[i.ObjectSlot-1].PairSlot = group.PairSlot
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
	case p.Length:
		return k.visit(i.A)
	case p.Equal, p.Apply, p.Range, p.Add, p.Less:
		return k.visit(i.A) && k.visit(i.B)
	case p.Function, p.Filter, p.Image, p.Choose, p.Exists, p.ForAll:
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

// Identity calls must still evaluate the domain and check membership.
// No local frame or recursive application may need the bound value.
func (a *analysis) identities() {
	c := a.plan.Program
	for j, f := range c.Indexed {
		if j%128 == 0 && a.ctx.Err() != nil {
			return
		}
		if f.Recursive || f.Local != 0 || f.Table != 0 || f.Width != 1 || len(f.Groups) != 1 {
			continue
		}
		b := c.Bounds[f.Groups[0]]
		body := c.Code[f.Body]
		if b.Tuple || len(b.Slots) != 1 || body.Op != p.Local || body.A != b.Slots[0] || body.Effect {
			continue
		}
		if a.plan.Identity == nil {
			a.plan.Identity = make([]bool, len(c.Indexed))
		}
		a.plan.Identity[j] = true
	}
}
