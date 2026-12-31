package eval

import (
	"context"
	"errors"
	"strings"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func counter() *Worker {
	return New(&p.Program{Variables: []string{"n"}, Steps: []p.Step{{}, {}}, Next: 2,
		Code: []p.Instr{{Op: p.Literal}, {Op: p.Current}, {Op: p.Literal, Value: 4}, {Op: p.Add, A: 1, B: 2}, {Op: p.Literal, Value: 12}, {Op: p.Mod, A: 3, B: 4}},
		Flow: []p.Instr{{Op: p.Bind}, {Op: p.Emit}, {Op: p.Bind, B: 5}, {Op: p.Emit}}, Locations: make([]source.Location, 6)})
}

func TestEnumeration(t *testing.T) {
	w := counter()
	ctx := t.Context()
	got := []value.Word{}
	emit := func(id state.ActionID, v state.View) error { got = append(got, v[0]); return nil }
	if err := w.Initial(ctx, emit); err != nil || got[0] != 0 {
		t.Fatal(err)
	}
	for i, want := range []value.Word{4, 8, 0} {
		if err := w.Next(ctx, state.View{got[i]}, emit); err != nil || got[i+1] != want {
			t.Fatal(err, got)
		}
	}
	stop := errors.New("stop")
	w.code.Flow = []p.Instr{{Op: p.Split, A: 3}, {Op: p.Bind}, {Op: p.Jump, A: 4}, {Op: p.Bind, B: 2}, {Op: p.Emit}}
	if err := w.Initial(ctx, func(state.ActionID, state.View) error { return stop }); err != stop || w.set[0] {
		t.Fatal(err)
	}
	got = nil
	if err := w.Initial(ctx, emit); err != nil || len(got) != 2 || got[0] != 0 || got[1] != 4 {
		t.Fatal(err, got)
	}
	w.code.Flow[3] = p.Instr{Op: p.Guard, B: 2}
	w.code.Code[2].Value = value.True
	if err := w.Initial(ctx, emit); err == nil {
		t.Fatal("missing assignment was hidden")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := w.Initial(cancelled, emit); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestOperands(t *testing.T) {
	w := counter()
	for _, tc := range []struct {
		op   p.Op
		x, y value.Word
		want value.Word
	}{
		{p.Less, 0, 4, value.True}, {p.Greater, 4, 0, value.True}, {p.LessEqual, 4, 4, value.True}, {p.GreaterEqual, 4, 4, value.True}, {p.Equal, value.True, value.False, value.False},
	} {
		w.code.Code[0].Value = tc.x
		w.code.Code[2].Value = tc.y
		w.code.Code[3] = p.Instr{Op: tc.op, A: 0, B: 2}
		if v, e := w.expr(3, nil); e != nil || v != tc.want {
			t.Fatal(tc, v, e)
		}
	}
	w.code.Code[3] = p.Instr{Op: p.And, B: 2}
	w.code.Args = []int{0, 1}
	w.code.Code[0].Value = value.False
	w.code.Code[1] = p.Instr{Op: p.Candidate}
	if ok, e := w.Predicate(3, nil); e != nil || ok {
		t.Fatal("expected short circuit")
	}
	w.code.Code[0].Value = value.True
	if _, e := w.Predicate(3, nil); e == nil {
		t.Fatal("unbound read")
	}
	for _, x := range []value.Word{value.True, value.Word(value.MaxInt << 2)} {
		if _, err := counter().expr(3, state.View{x}); err == nil {
			t.Fatal(x)
		}
	}
}

func divisionWorker() *Worker {
	return New(&p.Program{Code: []p.Instr{
		{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.Div, A: 0, B: 1},
	}})
}

func TestDivisionBoundaries(t *testing.T) {
	w := divisionWorker()
	for _, tc := range []struct{ a, b, want int64 }{
		{3, 2, 1},
		{-3, 2, -2},
		{1, -2, -1},
		{-1, -2, 0},
		{-2147483648, -2, 1073741824},
		{-2147483647, -1, 2147483647},
		{2147483647, -2147483648, -1},
		{value.MinInt, 1, value.MinInt},
		{value.MinInt, value.MinInt, 1},
		{value.MaxInt, value.MinInt, -1},
		{value.MaxInt, -2, -(1 << 60)},
		{value.MinInt + 1, -2, (1 << 60) - 1},
	} {
		a, _ := value.Integer(tc.a)
		b, _ := value.Integer(tc.b)
		got, ok := w.get(2, state.View{a, b}).Int()
		if !ok || got != tc.want {
			t.Errorf("%d div %d = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func BenchmarkSignedDivision(b *testing.B) {
	w := divisionWorker()
	row := state.View{value.Int(3), value.Int(-2)}
	b.ReportAllocs()
	for b.Loop() {
		if got := w.get(2, row); got != value.Int(-2) {
			b.Fatal(got)
		}
	}
}

func TestAssert(t *testing.T) {
	code := &p.Program{Composite: true, Strings: []string{"detail"}, Locations: make([]source.Location, 3),
		Code: []p.Instr{{Value: value.True}, {Value: value.String(0)}, {Op: p.Assert, A: 0, B: 1}}}
	w := New(code)
	if ok, err := w.Predicate(2, nil); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, condition := range []value.Word{value.False, 0} {
		code.Code[0].Value = condition
		if _, err := w.Predicate(2, nil); err == nil || !strings.Contains(err.Error(), `Assert failed: "detail"`) {
			t.Fatal(err)
		}
	}
	code.Strings[0] = strings.Repeat("a", 4097)
	if _, err := w.Predicate(2, nil); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatal(err)
	}
}

func BenchmarkNext(b *testing.B) {
	w := counter()
	ctx := b.Context()
	row := state.View{8}
	count := 0
	emit := func(_ state.ActionID, v state.View) error {
		count++
		if v[0] != 0 {
			b.Fatal(v)
		}
		return nil
	}
	for b.Loop() {
		if err := w.Next(ctx, row, emit); err != nil {
			b.Fatal(err)
		}
	}
	if count != b.N {
		b.Fatal(count)
	}
}

func pairWorker() *Worker {
	// An argument shared by two references must still distinguish state phases.
	return New(&p.Program{Variables: []string{"x"}, PostArgs: true, Locals: 1, Locations: make([]source.Location, 5),
		Code: []p.Instr{{Op: p.Current}, {Op: p.Save, B: 0}, {Op: p.Save, B: 0, Value: 1}, {Op: p.Less, A: 1, B: 2}, {Op: p.Scope, B: 1, Value: 3}}})
}
func TestPair(t *testing.T) {
	w := pairWorker()
	from, to := state.View{0}, state.View{4}
	for _, want := range []bool{true, false, true} {
		ok, err := w.Pair(4, from, to)
		if err != nil || ok != want || w.after.Present() || w.post {
			t.Fatal(ok, err)
		}
		from, to = to, from
	}
	if from[0] != 4 || to[0] != 0 || w.set[0] {
		t.Fatal(from, to)
	}
}
func TestFiniteExpressions(t *testing.T) {
	w := New(&p.Program{Composite: true, Locations: make([]source.Location, 10), Args: []int{1, 0, 1},
		Code: []p.Instr{{Value: 0}, {Value: 4}, {Op: p.Set, B: 3}, {Op: p.Power, A: 2}, {Op: p.Product, A: 2, B: 2}, {Op: p.FunctionSpace, A: 2, B: 2}, {Op: p.Tuple, B: 3}, {Op: p.Domain, A: 6}, {Op: p.Print, A: 6}, {Op: p.Range, A: 0, B: 1}}})
	for id, want := range map[int]int{2: 2, 3: 4, 4: 4, 5: 4, 7: 3} {
		v, err := w.expr(id, nil)
		if err != nil || len(w.Pool.Items(v)) != want {
			t.Fatal(id, err)
		}
		w.Pool.Reset(0)
	}
	testErr := errors.New("sink failed")
	w.Print = func(v value.Word) error {
		if w.Pool.Text(v) != "<<1, 0, 1>>" {
			t.Fatal(v)
		}
		return testErr
	}
	if _, err := w.Predicate(8, nil); err != testErr || w.Pool.Mark() != 0 {
		t.Fatal(err)
	}
	w.code.Code[8] = p.Instr{Op: p.PrintValue, A: 6, B: 1}
	w.PrintPair = func(a, b value.Word) error {
		if w.Pool.Text(a) != "<<1, 0, 1>>" || b != 4 {
			t.Fatal(a, b)
		}
		return testErr
	}
	if _, err := w.Predicate(8, nil); err != testErr || w.Pool.Mark() != 0 {
		t.Fatal(err)
	}
	for _, tc := range []struct{ base, power, want int64 }{{-2, 31, -2147483648}, {0, 1, 0}, {3, 12, 531441}, {1, 2147483647, 1}} {
		result, ok := w.exponent(0, tc.base, tc.power).Int()
		if !ok || result != tc.want {
			t.Fatal(tc, result)
		}
	}
	w.Context = t.Context()
	ctx, cancel := context.WithCancel(w.Context)
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(9, nil); !errors.Is(err, context.Canceled) || w.Pool.Mark() != 0 {
		t.Fatal(err)
	}
}
func BenchmarkPair(b *testing.B) {
	w := pairWorker()
	from, to := state.View{0}, state.View{4}
	for b.Loop() {
		if ok, e := w.Pair(4, from, to); !ok || e != nil {
			b.Fatal(e)
		}
	}
}

func TestInterruptedEvent(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := New(&p.Program{Effects: true, Args: []int{1, 1}, Code: []p.Instr{{Value: value.True}, {Op: p.Print}, {Op: p.And, B: 2}}})
	w.Context = ctx
	calls := 0
	w.Print = func(x value.Word) error { calls++; cancel(); return nil }
	if _, err := w.Predicate(2, nil); err != context.Canceled || calls != 1 {
		t.Fatal(err, calls)
	}
}

func enabledWorker() *Worker {
	w := counter()
	w.code.Flow = []p.Instr{{Op: p.Split, A: 3}, {Op: p.Bind}, {Op: p.TestEnabled}, {Op: p.Bind, B: 2}, {Op: p.TestEnabled}}
	return w
}
func TestEnabled(t *testing.T) {
	w := enabledWorker()
	a := p.FairAction{Changed: []int{0}}
	for _, row := range []state.View{{0}, {4}, {0}} {
		ok, err := w.Enabled(a, row)
		if err != nil || !ok || len(w.undo) != 0 || w.enabling || w.set[0] {
			t.Fatal(ok, err)
		}
	}
	a.Entry = 3
	if ok, err := w.Enabled(a, state.View{4}); err != nil || ok {
		t.Fatal(ok, err)
	}
	a.Entry = 0
	a.Changed = nil
	if ok, err := w.Enabled(a, state.View{4}); err != nil || ok || w.fair.from != nil {
		t.Fatal("retained previous change test", ok, err)
	}
	a.Entry = 3
	a.Projection = []int{0, 1}
	a.Changed = []int{1}
	if _, err := w.Enabled(a, state.View{4}); err == nil || len(w.row) != 1 || w.enabling || w.fair.from != nil || w.fair.changed != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Enabled(a, state.View{4}); err != context.Canceled {
		t.Fatal(err)
	}
}
func BenchmarkEnabled(b *testing.B) {
	w := enabledWorker()
	a := p.FairAction{Changed: []int{0}}
	row := state.View{0}
	for b.Loop() {
		if ok, err := w.Enabled(a, row); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}

// Store a temporary composite in one assumption and read it in another.
func registerProgram() *p.Program {
	return &p.Program{Composite: true, Args: []int{0}, Code: []p.Instr{
		{Value: value.Int(1)}, {Op: p.Tuple, B: 1},
		{Op: p.SetRegister, A: 0, B: 1, Effect: true},
		{Op: p.GetRegister, A: 0, Effect: true},
		{Op: p.Equal, A: 3, B: 1, Effect: true},
	}, Locations: make([]source.Location, 5)}
}

func TestSetupRegisters(t *testing.T) {
	code := registerProgram()
	w := New(code)
	if ok, err := w.Predicate(2, nil); err != nil || !ok || w.Pool.Mark() != 0 {
		t.Fatal(ok, err)
	}
	w.Pool.Set([]value.Word{value.True})
	if ok, err := w.Predicate(4, nil); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := New(code).Predicate(4, nil); err == nil || !strings.Contains(err.Error(), "undefined TLCGet") {
		t.Fatal(err)
	}
}

func BenchmarkSetupRegisters(b *testing.B) {
	code := registerProgram()
	for b.Loop() {
		w := New(code)
		if ok, err := w.Predicate(2, nil); err != nil || !ok {
			b.Fatal(ok, err)
		}
		if ok, err := w.Predicate(4, nil); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}
