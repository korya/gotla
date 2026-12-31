package eval

import (
	"math"
	"math/rand/v2"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) complex(id int, i p.Instr, from state.View) value.Word {
	pool := w.Pool
	switch i.Op {
	case p.DirectedPath, p.UndirectedPath:
		return value.Bool(w.path(id, i, from))
	case p.Diameter:
		if w.stats == nil {
			w.unsupported(id, "TLCGet stats before completion")
		}
		return value.Int(w.stats.diameter)
	case p.ToString:
		return w.toString(id, i.A, from)
	case p.GetRegister, p.SetRegister:
		return w.register(id, i, from)
	case p.Assert:
		// TLC evaluates both arguments, even on success. A failed assertion
		// stops the run instead of disabling this branch of the action.
		ok, message := w.get(i.A, from), w.get(i.B, from)
		if ok != value.True {
			text, fits := pool.BoundedText(message, 4096)
			if !fits {
				w.bad(id, "Assert failed (message exceeds 4096 bytes)")
			}
			w.bad(id, "Assert failed: "+text)
		}
		return value.True
	case p.RandomElement:
		// A sampled successor or invariant cannot establish an exhaustive
		// result. Only variable-free models evaluate random expressions.
		if !w.code.ConstantsOnly {
			w.unsupported(id, "RandomElement in stateful model")
		}
		xs := w.items(id, w.get(i.A, from), value.Set)
		if len(xs) == 0 {
			w.bad(id, "RandomElement requires a nonempty set")
		}
		w.Sampled = true
		return xs[rand.IntN(len(xs))]
	case p.Override:
		return w.override(id, w.get(i.A, from), w.get(i.B, from))
	case p.Probe:
		return value.Bool(w.enabledPredicate(id, i, from))
	case p.IndexCall:
		return w.indexed(id, i, from)
	case p.Recur:
		return w.recursive(id, w.code.Args[i.A:i.B], from)
	case p.CachedCall:
		if w.exec.plan.ScopeInputs != nil && !w.post {
			if q, ok := w.exec.plan.ScopeInputs[id]; ok {
				return w.trackedScalar(id, i, from, q)
			}
		}
		return w.call(id, i, from)
	case p.Field:
		return w.field(id, i)
	case p.PrintValue:
		x, y := w.get(i.A, from), w.get(i.B, from)
		if w.PrintPair == nil {
			w.unsupported(id, "Print output")
		}
		w.checkNow()
		w.untilPoll = 0
		if err := w.PrintPair(x, y); err != nil {
			panic(fault{err})
		}
		return y
	case p.Print:
		x := w.get(i.A, from)
		if w.Print == nil {
			w.unsupported(id, "PrintT output")
		}
		w.checkNow()
		w.untilPoll = 0
		if err := w.Print(x); err != nil {
			panic(fault{err})
		}
		return value.True
	case p.Implies:
		return value.Bool(!w.yes(i.A, from) || w.yes(i.B, from))
	case p.Equivalent:
		return value.Bool(w.yes(i.A, from) == w.yes(i.B, from))
	case p.NotEqual:
		a, b := w.get(i.A, from), w.get(i.B, from)
		if w.code.Mixed(id) {
			return value.Bool(!w.compare(id, a, b))
		}
		w.normalizeComparison(a, b)
		if !compatible(a, b) {
			w.bad(id, "incompatible equality operands")
		}
		return value.Bool(!w.equal(a, b))
	case p.Exp:
		return w.exponent(id, w.integer(id, w.get(i.A, from)), w.integer(id, w.get(i.B, from)))
	case p.Sub, p.Mul, p.Div:
		a, b := w.integer(id, w.get(i.A, from)), w.integer(id, w.get(i.B, from))
		switch i.Op {
		case p.Sub:
			return w.number(id, a-b)
		case p.Div:
			if b == 0 {
				w.bad(id, "division by zero")
			}
			// TLC's signed 32-bit division overflows on this pair.
			if a == math.MinInt32 && b == -1 {
				w.bad(id, "integer division overflow")
			}
			// Go truncates toward zero. TLC rounds down, so only a
			// negative, nonintegral quotient needs adjustment.
			q := a / b
			if (a < 0) != (b < 0) && a%b != 0 {
				q--
			}
			return w.number(id, q)
		default:
			prod := a * b
			if a != 0 && prod/a != b {
				w.unsupported(id, "integer range")
			}
			return w.number(id, prod)
		}
	case p.InInt, p.InNat:
		return value.Bool(w.integerMember(id, w.get(i.A, from), i.Op))
	case p.InDomain:
		return value.Bool(w.inDomain(id, w.get(i.A, from), &w.code.DomainTests[i.B], from))
	case p.InSequence:
		return value.Bool(w.inSequence(id, w.get(i.A, from), w.code.SequenceTests[i.B], from))
	case p.Contains:
		if w.code.Mixed(id) {
			return value.Bool(w.mixedMember(id, i, from))
		}
		return value.Bool(w.member(w.get(i.A, from), i.B, from))
	case p.Subset:
		left := w.items(id, w.get(i.A, from), value.Set)
		if w.code.Mixed(id) {
			return value.Bool(w.mixedSubset(id, left, w.origin(i.A).Member(), i.B, from))
		}
		return value.Bool(w.subset(left, i.B, from))
	case p.Function:
		return w.function(id, i, from)
	case p.ForAll, p.Exists, p.Choose, p.Image, p.Filter:
		if i.Op == p.Filter && !i.Effect && i.B-i.A == 2 {
			if set, ok := w.filterSpaces(id, i, from); ok {
				return set
			}
		}
		if w.exec != nil {
			groups := w.code.Args[i.A : i.B-1]
			body := w.code.Args[i.B-1]
			if w.simpleBounds(groups) {
				if i.Op == p.ForAll || i.Op == p.Exists {
					return value.Bool(w.quantifiedTest(id, groups, body, i.Op == p.Exists, from))
				}
				if len(groups) == 1 {
					return w.collect(id, i.Op, w.code.Bounds[groups[0]], body, from)
				}
			}
		}
		return w.quantify(id, i, from)
	case p.Set, p.Record, p.Tuple:
		if w.exec != nil && w.exec.constants != nil && w.exec.constants[id] != 0 {
			return w.exec.constants[id]
		}
		args := w.code.Args[i.A:i.B]
		if i.Op == p.Record && w.exec != nil {
			if layout := w.exec.positions[id]; layout != nil {
				return w.recordAt(layout, args, from)
			}
		}
		if i.Op == p.Tuple {
			x, a := pool.Alloc(value.Mapping, len(args)*2)
			for j, arg := range args {
				a[j*2] = value.Int(j + 1)
				a[j*2+1] = w.get(arg, from)
			}
			return pool.MarkForm(x, value.Sequence, nil)
		}
		if i.Op == p.Set {
			v, a := pool.Alloc(value.Set, len(args))
			for j, arg := range args {
				a[j] = w.get(arg, from)
			}
			if w.code.Mixed(id) && len(w.normalizedItems(id, lookup{items: a, elem: w.origin(id).Member()})) < len(a) {
				return pool.Set(a[:1])
			}
			return pool.FinishSet(v)
		}
		a := make([]value.Word, len(args))
		for j, arg := range args {
			a[j] = w.get(arg, from)
		}

		x := w.mapping(id, a)
		if i.Value != 0 {
			return pool.MarkForm(x, value.Function, nil)
		}
		return pool.MarkForm(x, value.Record, a)
	case p.Update:
		return w.update(id, w.code.Args[i.A:i.B], from)
	case p.Apply:
		if i.Value != 0 && !w.ready[w.code.Code[i.A].B] {
			v, err := w.constantLookup(id, i, from)
			if err != nil {
				panic(fault{err})
			}
			return v
		}
		return w.lookup(id, w.get(i.A, from), w.get(i.B, from))
	case p.LocalDomain:
		if !w.post && w.saved[i.Value] {
			return w.get(i.B, from)
		}
		fallthrough
	case p.Domain:
		x := w.get(i.A, from)
		if pool.Unknown(x) {
			w.unsupported(id, "rendering evidence")
		}
		pairs := w.items(id, x, value.Mapping)
		keys := make([]value.Word, len(pairs)/2)
		for j := range keys {
			keys[j] = pairs[2*j]
		}
		v := pool.Set(keys)
		if pool.Form(x) == value.Sequence {
			return pool.MarkForm(v, value.Interval, nil)
		}
		return v
	case p.IsFiniteSet:
		w.checkFinite(id, i.A, from)
		return value.True
	case p.IsFiniteSeq:
		// TLC reports false even for Seq({}). Preserve argument errors and output.
		w.get(i.A, from)
		return value.False
	case p.Size:
		return value.Int(len(w.items(id, w.get(i.A, from), value.Set)))
	case p.SubSeq:
		return w.subSeq(id, w.code.Args[i.A:i.B], from)
	case p.SortSeq:
		return w.sortSeq(id, i, from)
	case p.SelectSeq:
		return w.selectSeq(id, i, from)
	case p.Head, p.Tail, p.Length, p.Append, p.Concat:
		if i.Op == p.Concat {
			// A tuple literal cannot start a text chain. Skip collecting
			// operands for the common three-tuple expression.
			if left := w.code.Code[i.A]; left.Op == p.Concat && w.code.Code[left.A].Op != p.Tuple {
				return w.concatChain(id, from)
			}
		}
		first := w.get(i.A, from)
		if value.KindOf(first) == value.Text {
			return w.textSequence(id, i, first, from)
		}
		a := w.seq(id, first)
		switch i.Op {
		case p.Length:
			return value.Int(len(a) / 2)
		case p.Head, p.Tail:
			if len(a) == 0 {
				w.bad(id, "empty sequence")
			}
			if i.Op == p.Head {
				return a[1]
			}
			return w.copySequence(a[2:])
		case p.Append:
			right := w.get(i.B, from)
			if len(a) >= 2*maxElements {
				w.unsupported(id, "sequence size")
			}
			v, out := pool.Alloc(value.Mapping, len(a)+2)
			copy(out, a)
			out[len(a)], out[len(a)+1] = value.Int(len(a)/2+1), right
			return pool.MarkForm(v, value.Sequence, nil)
		}
		return w.concatTuple(id, a, from)
	}
	if i.Op == p.Product && w.exec != nil && w.exec.constants != nil && w.exec.constants[id] != 0 {
		x := w.exec.constants[id]
		if x != value.True {
			w.poll()
			return x
		}
		x = w.setExpr(id, i, from)
		if len(pool.Items(x)) <= 256 {
			w.exec.constants[id] = pool.Keep(x)
		} else {
			w.exec.constants[id] = 0
		}
		return x
	}
	return w.setExpr(id, i, from)
}

// TLC's integer exponentiation rejects 0^0 and overflow beyond signed
// 32-bit results. Squaring keeps even very large exponents bounded.
func (w *Worker) exponent(id int, a, b int64) value.Word {
	if b < 0 {
		w.bad(id, "expected nonnegative exponent")
	}
	if a == 0 && b == 0 {
		w.bad(id, "0^0 is undefined")
	}
	check := func(n int64) int64 {
		if n != int64(int32(n)) {
			w.bad(id, "integer exponentiation overflow")
		}
		return n
	}
	if b > 0 {
		check(a)
	}
	result := int64(1)
	for b > 0 {
		if b&1 != 0 {
			result = check(result * a)
		}
		b >>= 1
		if b != 0 {
			a = check(a * a)
		}
	}
	return w.number(id, result)
}

// Setup registers belong to one run. A later assumption can read a value
// after the previous predicate has released all its temporary storage.
func (w *Worker) register(id int, i p.Instr, from state.View) value.Word {
	index := w.get(i.A, from)
	if value.KindOf(index) == value.Text {
		if i.Op == p.GetRegister && w.stats != nil && w.Pool.Strings[index>>2] == "distinct" {
			return value.Int(w.stats.count)
		}
		if i.Op == p.GetRegister {
			w.unsupported(id, "TLCGet")
		}
		w.unsupported(id, "TLCSet")
	}
	k, ok := index.Int()
	if !ok || k < 0 {
		w.bad(id, "expected a nonnegative register index")
	}
	if i.Op == p.SetRegister {
		v := w.get(i.B, from)
		if w.registers == nil {
			w.registers = make(map[int64]value.Word)
		}
		w.registers[k] = w.retain(id, v)
		return value.True
	}
	v, ok := w.registers[k]
	if !ok {
		w.bad(id, "undefined TLCGet register")
	}
	return v
}
