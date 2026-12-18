package compile

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Inspect only instructions already lowered. Speculation must never spend
// the compiler's expansion budget or force a lazy argument.
type filterProof struct{ *p.Program }

func (c *compiler) describeFilter(id int, b p.Bound, body int) {
	if b.Tuple || len(b.Slots) != 1 || c.out.Code[body].Effect {
		return
	}
	m := filterProof{&c.out}
	space, ok := m.unwrap(b.Domain)
	if !ok {
		return
	}
	f := p.FiniteFilter{Space: space, Slot: b.Slots[0], Body: body}
	switch m.Code[space].Op {
	case p.FunctionSpace:
		if !m.function(&f) {
			return
		}
	case p.RecordSpace:
		if !m.record(&f) {
			return
		}
	default:
		return
	}
	if c.out.FiniteFilters == nil {
		c.out.FiniteFilters = make(map[int]p.FiniteFilter)
	}
	c.out.FiniteFilters[id] = f
}

func (m filterProof) unwrap(id int) (int, bool) {
	for steps := 0; steps < 256; steps++ {
		i := m.Code[id]
		if i.Effect {
			return 0, false
		}
		if i.Op != p.Fixed {
			return id, true
		}
		id = i.A
	}
	return 0, false
}

func (m filterProof) integer(id int) (int64, bool) {
	id, ok := m.unwrap(id)
	if !ok {
		return 0, false
	}
	i := m.Code[id]
	if i.Op == p.Literal {
		return i.Value.Int()
	}
	// Unary minus lowers to a subtraction from literal zero.
	if i.Op == p.Sub && m.Code[i.A] == (p.Instr{}) && m.Code[i.B].Op == p.Literal {
		n, ok := m.Code[i.B].Value.Int()
		return -n, ok && n >= 0
	}
	return 0, false
}

func (m filterProof) interval(id int) (p.Interval, bool) {
	id, ok := m.unwrap(id)
	if !ok || m.Code[id].Op != p.Range {
		return p.Interval{}, false
	}
	i := m.Code[id]
	lo, a := m.integer(i.A)
	hi, b := m.integer(i.B)
	return p.Interval{ID: id, Lo: lo, Hi: hi}, a && b
}

func (m filterProof) local(id, slot int) bool {
	i := m.Code[id]
	return i.Op == p.Local && i.A == slot
}

func (m filterProof) record(f *p.FiniteFilter) bool {
	space, test := m.Code[f.Space], m.Code[f.Body]
	if space.B-space.A != 4 || test.Op != p.Contains || m.Code[test.A].Op != p.Add {
		return false
	}
	sum := m.Code[test.A]
	var ok bool
	f.Sum, ok = m.interval(test.B)
	if !ok {
		return false
	}
	for j := range f.Keys {
		key := m.Code[m.Args[space.A+2*j]]
		if key.Op != p.Literal || value.KindOf(key.Value) != value.Text {
			return false
		}
		f.Keys[j] = key.Value
		f.Ranges[j], ok = m.interval(m.Args[space.A+2*j+1])
		if !ok {
			return false
		}
	}
	if f.Keys[0] == f.Keys[1] {
		return false
	}
	field := func(id int, key value.Word) bool {
		read := m.Code[id]
		return read.Op == p.Apply && m.local(read.A, f.Slot) && m.Code[read.B].Op == p.Literal && m.Code[read.B].Value == key
	}
	if !(field(sum.A, f.Keys[0]) && field(sum.B, f.Keys[1]) || field(sum.B, f.Keys[0]) && field(sum.A, f.Keys[1])) {
		return false
	}
	if m.Strings[f.Keys[0]>>2] > m.Strings[f.Keys[1]>>2] {
		f.Keys[0], f.Keys[1] = f.Keys[1], f.Keys[0]
		f.Ranges[0], f.Ranges[1] = f.Ranges[1], f.Ranges[0]
	}
	// All operands are signed 62-bit values, so bounds arithmetic fits
	// int64. Only the sum evaluated by the model must fit a TLA+ integer.
	a, b := f.Ranges[0], f.Ranges[1]
	return a.Lo+b.Lo >= value.MinInt && a.Hi+b.Hi <= value.MaxInt
}

func (m filterProof) function(f *p.FiniteFilter) bool {
	space := m.Code[f.Space]
	keys, a := m.interval(space.A)
	vals, b := m.interval(space.B)
	if !a || !b || keys.Hi < keys.Lo || keys.Hi-keys.Lo >= 256 {
		return false
	}
	f.Ranges = [2]p.Interval{keys, vals}
	test := m.Code[f.Body]
	if test.Op == p.And {
		f.Ordered = m.ordered(f, test)
		return f.Ordered
	}
	if test.Op != p.Equal {
		return false
	}
	read := m.Code[test.A]
	if read.Op != p.Apply || !m.local(read.A, f.Slot) {
		return false
	}
	index, iok := m.integer(read.B)
	_, vok := m.integer(test.B)
	return iok && vok && index >= keys.Lo && index <= keys.Hi
}

func (m filterProof) number(id int, want int64) bool {
	n, ok := m.integer(id)
	return ok && n == want
}

func (m filterProof) oneTo(id int, n int64) bool {
	r, ok := m.interval(id)
	return ok && r.Lo == 1 && r.Hi == n
}

func (m filterProof) binder(id int, op p.Op) (p.Bound, int, bool) {
	i := m.Code[id]
	if i.Op != op || i.B-i.A != 2 {
		return p.Bound{}, 0, false
	}
	b := m.Bounds[m.Args[i.A]]
	return b, m.Args[i.A+1], !b.Tuple && len(b.Slots) == 1
}

// Prove both conjuncts over exactly the indices 1..width. Merely
// rechecking the survivors could never detect a wrongly pruned branch.
func (m filterProof) ordered(f *p.FiniteFilter, test p.Instr) bool {
	k, v := f.Ranges[0], f.Ranges[1]
	if k.Lo != 1 || v.Lo != 1 || v.Hi < 1 || v.Hi > value.MaxInt/k.Hi || test.B-test.A != 2 {
		return false
	}
	eq := m.Code[m.Args[test.A]]
	if eq.Op != p.Equal || !m.number(eq.B, v.Hi) || !m.reduction(eq.A, f.Slot, k.Hi) {
		return false
	}
	outer, innerID, ok := m.binder(m.Args[test.A+1], p.ForAll)
	if !ok || !m.oneTo(outer.Domain, k.Hi) {
		return false
	}
	inner, cmpID, ok := m.binder(innerID, p.ForAll)
	if !ok {
		return false
	}
	i, j := outer.Slots[0], inner.Slots[0]
	r := m.Code[inner.Domain]
	if r.Op != p.Range || !m.number(r.B, k.Hi) {
		return false
	}
	first := m.Code[r.A]
	if first.Op != p.Add || !m.local(first.A, i) || !m.number(first.B, 1) {
		return false
	}
	read := func(id, slot int) bool {
		a := m.Code[id]
		return a.Op == p.Apply && m.local(a.A, f.Slot) && m.local(a.B, slot)
	}
	cmp := m.Code[cmpID]
	return cmp.Op == p.LessEqual && read(cmp.A, i) && read(cmp.B, j)
}

// Accept only the lowered form of
// IF S={} THEN 0 ELSE LET x == CHOOSE i \in S: TRUE IN f[x]+Sum(f,S\{x}).
// Each use must read the same saved argument, including its initial value.
func (m filterProof) reduction(id, slot int, width int64) bool {
	call := m.Code[id]
	if call.Op != p.Scope || call.B-call.A != 2 {
		return false
	}
	cond := m.Code[call.Value]
	if cond.Op != p.Conditional || cond.B-cond.A != 3 {
		return false
	}
	arms := m.Args[cond.A:cond.B]
	eq, let := m.Code[arms[0]], m.Code[arms[2]]
	if eq.Op != p.Equal || !m.number(arms[1], 0) || let.Op != p.Scope || let.A != call.B || let.B-let.A != 2 {
		return false
	}
	set, empty := m.Code[eq.A], m.Code[eq.B]
	if set.Op != p.Save || set.Value != 0 || set.A != call.A+1 || !m.oneTo(set.B, width) || empty.Op != p.Set || empty.A != empty.B {
		return false
	}
	add := m.Code[let.Value]
	if add.Op != p.Add {
		return false
	}
	apply, recur := m.Code[add.A], m.Code[add.B]
	if apply.Op != p.Apply || recur.Op != p.Recur || recur.B-recur.A != 3 {
		return false
	}
	args := m.Args[recur.A:recur.B]
	frame := m.Frames[args[0]]
	if frame.First != call.A || frame.End != let.B || frame.Body != int(call.Value) {
		return false
	}
	fn, chosen := m.Code[apply.A], m.Code[apply.B]
	if fn.Op != p.Save || fn.Value != 0 || fn.A != call.A || !m.local(fn.B, slot) || m.Code[args[1]] != fn {
		return false
	}
	if chosen.Op != p.Save || chosen.Value != 0 || chosen.A != let.A+1 {
		return false
	}
	b, body, ok := m.binder(chosen.B, p.Choose)
	if !ok || b.Slots[0] != let.A || m.Code[b.Domain] != set || m.Code[body] != (p.Instr{Value: value.True}) {
		return false
	}
	diff := m.Code[args[2]]
	if diff.Op != p.Difference || m.Code[diff.A] != set {
		return false
	}
	single := m.Code[diff.B]
	return single.Op == p.Set && single.B-single.A == 1 && m.Code[m.Args[single.A]] == chosen
}
