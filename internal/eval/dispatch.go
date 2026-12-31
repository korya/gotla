package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) fastApply(id int, i p.Instr, from state.View) (value.Word, error) {
	if i.Path == p.CurrentLocal && !w.post && from != nil {
		if v, ok := w.Pool.Lookup(w.current(from, w.code.Code[i.A].A), w.locals[w.code.Code[i.B].A]); ok {
			return v, nil
		}
		return 0, w.fail(id, "key outside function domain")
	}
	var a, k value.Word
	var err error
	left, right := w.code.Code[i.A], w.code.Code[i.B]
	if (i.Path == p.FixedLocal || i.Path == p.FixedKey) && w.ready[left.B] {
		a = w.fixed[left.B]
	} else if i.Value != 0 && !w.ready[left.B] {
		return w.constantLookup(id, i, from)
	} else if left.Op == p.Save && !w.post && left.Value == 0 && w.saved[left.A] {
		a = w.locals[left.A]
	} else {
		a, err = w.expr(i.A, from)
		if err != nil {
			return 0, err
		}
	}
	switch i.Path {
	case p.LiteralKey:
		k = right.Value
	case p.FixedKey:
		if right.Op == p.Save && !w.post && right.Value == 0 && w.saved[right.A] {
			k = w.locals[right.A]
		} else {
			k, err = w.expr(i.B, from)
			if err != nil {
				return 0, err
			}
		}
	default:
		k = w.locals[right.A]
	}
	if v, ok := w.Pool.Lookup(a, k); ok {
		return v, nil
	}
	return 0, w.fail(id, "key outside function domain")
}

func (w *Worker) fastEqual(id int, i p.Instr, from state.View) (bool, error) {
	l, r := w.code.Code[i.A], w.code.Code[i.B]
	var x, y value.Word
	var err error
	switch i.Path {
	case p.CompareLocals:
		x, y = w.locals[l.A], w.locals[r.A]
	case p.CompareFieldLiteral:
		x, y = w.field(i.A, l), r.Value
	case p.CompareFieldLocal:
		x, y = w.field(i.A, l), w.locals[r.A]
	case p.CompareLookupEmptySet:
		x, err = w.fastApply(i.A, l, from)
		if err != nil {
			return false, err
		}
		// Preserve the generic equality type check without allocating {}.
		if value.KindOf(x) < value.Atom {
			return false, w.fail(id, "incompatible equality operands")
		}
		empty := value.KindOf(x) == value.Set && len(w.Pool.Items(x)) == 0
		return (i.Op == p.Equal) == empty, nil
	case p.CompareLookupLiteral:
		x, err = w.fastApply(i.A, l, from)
		y = r.Value
	default:
		x, err = w.expr(i.A, from)
		y = r.Value
	}
	if err != nil {
		return false, err
	}
	if w.code.Mixed(id) && (value.KindOf(x) == value.Mapping || value.KindOf(y) == value.Mapping) {
		return (i.Op == p.Equal) == w.compare(id, x, y), nil
	}
	if !compatible(x, y) {
		return false, w.fail(id, "incompatible equality operands")
	}
	return (i.Op == p.Equal) == w.equal(x, y), nil
}

// The enclosing Next call owns the source-state cache. Keep other
// evaluations on the ordinary dispatch path, including standalone Pair.
func (w *Worker) test(id int, row state.View) (bool, error) {
	return w.predicateTest(id, row, true)
}

func (w *Worker) predicateTest(id int, row state.View, useCache bool) (bool, error) {
	orig := id
	i := &w.code.Code[id]
	if useCache && i.TestSlot != 0 && w.after.Present() && w.exec != nil {
		return w.projected(id, row, i.TestSlot)
	}
	if i.Op == p.Forward {
		id = i.A
		i = &w.code.Code[id]
	}
	switch i.Test {
	case p.CompareTest:
		return w.fastEqual(id, *i, row)
	case p.LookupMemberTest:
		left := w.code.Code[i.A]
		x := left.Value
		if left.Op == p.Local {
			x = w.locals[left.A]
		}
		y, err := w.fastApply(i.B, w.code.Code[i.B], row)
		if err != nil {
			return false, err
		}
		items := w.items(i.B, y, value.Set)
		if w.code.Mixed(id) && (value.KindOf(x) == value.Mapping || value.KindOf(x) == value.Text) {
			return w.probeSet(id, w.materialized(i.B, items), x, w.origin(i.A)), nil
		}
		return w.has(items, x), nil
	case p.CallMemberTest:
		x := w.call(i.A, w.code.Code[i.A], row)
		if i.Value != 0 && w.exec.plan.DirectSets && (!w.code.Mixed(id) || value.KindOf(x) != value.Mapping) {
			return i.Value&(1<<x) != 0, nil
		}
		if w.code.Mixed(id) {
			return w.testMember(id, x, w.origin(i.A), i.B, row), nil
		}
		return w.member(x, i.B, row), nil
	case p.CallTest:
		v := w.call(id, *i, row)
		if !v.Boolean() {
			return false, w.fail(orig, "expected Boolean predicate")
		}
		return v == value.True, nil
	case p.LogicalTest:
		stop := i.Op == p.Or
		for _, arg := range w.code.Args[i.A:i.B] {
			ok, err := w.test(arg, row)
			if err != nil {
				return false, err
			}
			if ok == stop {
				return stop, nil
			}
		}
		return !stop, nil
	case p.ImplicationTest:
		ok, err := w.test(i.A, row)
		if err != nil {
			return false, err
		}
		if !ok {
			return true, nil
		}
		return w.test(i.B, row)
	}
	v, err := w.expr(orig, row)
	if err != nil {
		return false, err
	}
	if !v.Boolean() {
		return false, w.fail(orig, "expected Boolean predicate")
	}
	return v == value.True, nil
}

func (w *Worker) compareField(id int) bool {
	i := w.code.Code[id]
	x := w.field(i.A, w.code.Code[i.A])
	right := w.code.Code[i.B]
	y := right.Value
	if i.Path == p.CompareFieldLocal {
		y = w.locals[right.A]
	}
	if w.code.Mixed(id) && (value.KindOf(x) == value.Mapping || value.KindOf(y) == value.Mapping) {
		return (i.Op == p.Equal) == w.compare(id, x, y)
	}
	if !compatible(x, y) {
		w.bad(id, "incompatible equality operands")
	}
	return (i.Op == p.Equal) == w.equal(x, y)
}
