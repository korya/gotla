package eval

import (
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Compile frequent literal domains to guarded scalar-key offsets. Table
// collisions and unexpected client domains drop to the canonical lookup.
func (w *Worker) planDomains() {
	if w.Pool == nil {
		return
	}
	c := w.code
	var order [64]value.Word
	var winners [value.LookupBuckets]uint16
	for id, i := range c.Code {
		if i.Effect || (i.Op != p.Record && i.Op != p.Set) {
			continue
		}
		step := 1
		if i.Op == p.Record {
			step = 2
		}
		n := (i.B - i.A) / step
		if n == 0 || n > len(order) {
			continue
		}
		ok := true
		for j := 0; j < n; j++ {
			x := c.Code[c.Args[i.A+j*step]]
			if x.Op != p.Literal || value.KindOf(x.Value) >= value.Set {
				ok = false
				break
			}
			order[j] = x.Value
		}
		if !ok {
			continue
		}
		keys := order[:n]
		slices.SortFunc(keys, w.Pool.Compare)
		keys = slices.Compact(keys)
		if i.Op == p.Record && len(keys) != n {
			continue
		}
		// Record construction uses original source order and canonical output offsets.
		if i.Op == p.Record {
			if w.exec.positions == nil {
				w.exec.positions = map[int][]uint8{}
			}
			pos := make([]uint8, n)
			for j := range pos {
				pos[j] = uint8(2 * slices.Index(keys, c.Code[c.Args[i.A+2*j]].Value))
			}
			w.exec.positions[id] = pos
		}
		for j, x := range keys {
			h := value.RankBucket(len(keys), x)
			if uint16(n) >= winners[h] {
				winners[h] = uint16(n)
				w.Pool.Hint(len(keys), x, j)
			}
		}
	}
}

func (w *Worker) recordAt(pos []uint8, args []int, from state.View) value.Word {
	x, a := w.Pool.Alloc(value.Mapping, len(args))
	for j, k := range pos {
		a[k] = w.code.Code[args[2*j]].Value
		a[k+1] = w.get(args[2*j+1], from)
	}
	return x
}

// Fold only literal sets and products of closed inputs. A product stays
// lazy until first demand. A set uses canonical order, including duplicates.
func (w *Worker) planStatic() {
	if w.Pool == nil {
		return
	}
	c := w.code
	const maxStaticWords = 16384
	left := maxStaticWords
	for id, i := range c.Code {
		if i.Effect {
			continue
		}
		var v value.Word
		switch i.Op {
		case p.Set:
			if i.B-i.A > 64 || i.B-i.A+1 > left {
				continue
			}
			var words [64]value.Word
			ok := true
			for n, a := range c.Args[i.A:i.B] {
				q := c.Code[a]
				if q.Op == p.Literal && value.KindOf(q.Value) < value.Set {
					words[n] = q.Value
				} else if q.Op == p.Set && w.exec.constants != nil && w.exec.constants[a] != 0 {
					words[n] = w.exec.constants[a]
				} else {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			mark := w.Pool.Mark()
			v = w.Pool.Keep(w.Pool.Set(words[:i.B-i.A]))
			w.Pool.Reset(mark)
			left -= i.B - i.A + 1
		case p.Product:
			if c.Code[i.A].Op != p.Fixed || c.Code[i.B].Op != p.Fixed || left < 256 {
				continue
			}
			v = value.True
			left -= 256
		default:
			continue
		}
		if w.exec.constants == nil {
			w.exec.constants = make([]value.Word, len(c.Code))
		}
		w.exec.constants[id] = v
	}
}
