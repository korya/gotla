package replay

import (
	"fmt"
	"maps"
	"math/bits"

	"github.com/korya/gotla/internal/conformance/record"
)

// invariant checks the whole state, including unchanged fields, and requires
// the first failure to coincide with the end of the witness.
func invariant[T any](states []record.State, decode func(record.State) (T, bool), initial func(T) bool, step func(T, T) bool, failed func(T) bool) error {
	var prev T
	for i, s := range states {
		next, ok := decode(s)
		if !ok {
			return fmt.Errorf("state %d: invalid variables or values", i+1)
		}
		if i == 0 && !initial(next) {
			return fmt.Errorf("state 1: invalid initialization")
		}
		if i > 0 && !step(prev, next) {
			return fmt.Errorf("state %d: illegal transition", i+1)
		}
		if failed(next) != (i == len(states)-1) {
			return fmt.Errorf("state %d: wrong first failure", i+1)
		}
		prev = next
	}
	return nil
}

func (v value) shape(kind byte, n int) bool {
	if len(v.key) == 0 || v.key[0] != kind {
		return false
	}
	if v.fields != nil {
		return len(v.fields) == n
	}
	return len(v.items) == n
}
func (v value) set() bool { return len(v.key) > 0 && v.key[0] == '{' }

// The low three bits identify missionaries, the high three cannibals.
type crossing struct {
	east uint
	boat string
}

func passengers(v value) (uint, bool) {
	var mask uint
	if !v.set() {
		return 0, false
	}
	for _, p := range v.items {
		if len(p.key) != 2 || p.key[1] < '1' || p.key[1] > '3' {
			return 0, false
		}
		bit := uint(1) << (p.key[1] - '1')
		switch p.key[0] {
		case 'm':
			mask |= bit
		case 'c':
			mask |= bit << 3
		default:
			return 0, false
		}
	}
	m, c := bits.OnesCount(mask&7), bits.OnesCount(mask>>3)
	return mask, m == 0 || m >= c
}
func readCrossing(s record.State) (crossing, bool) {
	banks, err := parse(s["who_is_on_bank"])
	east, a := passengers(banks.fields["E"])
	west, b := passengers(banks.fields["W"])
	boat := s["bank_of_boat"]
	return crossing{east, boat}, len(s) == 2 && err == nil && banks.shape('[', 2) && a && b && east^west == 63 && (boat == `"E"` || boat == `"W"`)
}
func cross(a, b crossing) bool {
	moved := bits.OnesCount(a.east ^ b.east)
	if a.boat == b.boat || moved < 1 || moved > 2 {
		return false
	}
	if a.boat == `"E"` {
		return b.east&^a.east == 0
	}
	return a.east&^b.east == 0
}

// A partial placement contains one column digit per occupied row.
type placements map[string]bool
type queens struct{ todo, sols placements }

func positions(v value) (placements, bool) {
	if !v.set() {
		return nil, false
	}
	out := placements{}
	for _, t := range v.items {
		if t.key[0] != '<' || len(t.items) > 4 {
			return nil, false
		}
		p := ""
		for _, n := range t.items {
			if _, ok := number(n.key, 1, 4); !ok {
				return nil, false
			}
			p += n.key
		}
		out[p] = true
	}
	return out, true
}
func placed(a, b queens) bool {
	// Exactly one partial placement is removed. Recompute every extension.
	var chosen string
	count := 0
	for p := range a.todo {
		if !b.todo[p] {
			chosen = p
			count++
		}
	}
	if count != 1 {
		return false
	}
	todo, sols := maps.Clone(a.todo), maps.Clone(a.sols)
	delete(todo, chosen)
	for c := '1'; c <= '4'; c++ {
		safe := true
		for i, x := range chosen {
			delta, rows := int(x-c), len(chosen)-i
			if delta == 0 || delta == rows || delta == -rows {
				safe = false
				break
			}
		}
		if safe {
			next := chosen + string(c)
			if len(next) == 4 {
				sols[next] = true
			} else {
				todo[next] = true
			}
		}
	}
	return maps.Equal(todo, b.todo) && maps.Equal(sols, b.sols)
}
func fourQueens(states []record.State, pluscal bool) error {
	read := func(s record.State) (queens, bool) {
		// A trace reaching NoSolutions cannot pass through the terminal branch.
		if pluscal && (len(s) != 3 || s["pc"] != `"nxtQ"`) || !pluscal && len(s) != 2 {
			return queens{}, false
		}
		todo, _ := parse(s["todo"])
		sols, _ := parse(s["sols"])
		x, a := positions(todo)
		y, b := positions(sols)
		return queens{x, y}, a && b
	}
	return invariant(states, read, func(q queens) bool { return len(q.todo) == 1 && q.todo[""] && len(q.sols) == 0 }, placed, func(q queens) bool { return len(q.sols) > 0 })
}

// A piece is a bit mask on a four-column, five-row board.
type board map[uint]bool

func readBoard(s record.State) (board, bool) {
	pieces, err := parse(s["board"])
	if err != nil || len(s) != 1 || !pieces.shape('{', 10) {
		return nil, false
	}
	b := board{}
	occupied := uint(0)
	for _, piece := range pieces.items {
		if !piece.set() {
			return nil, false
		}
		mask := uint(0)
		for _, pos := range piece.items {
			if !pos.shape('<', 2) {
				return nil, false
			}
			x, a := number(pos.items[0].key, 0, 3)
			y, c := number(pos.items[1].key, 0, 4)
			if !a || !c {
				return nil, false
			}
			mask |= 1 << (4*y + x)
		}
		if mask == 0 || occupied&mask != 0 {
			return nil, false
		}
		occupied |= mask
		b[mask] = true
	}
	return b, true
}
func initialBoard(b board) bool {
	return maps.Equal(b, board{0x11: true, 0x66: true, 0x88: true, 0x1100: true, 0x600: true, 0x8800: true, 1 << 13: true, 1 << 14: true, 1 << 16: true, 1 << 19: true})
}
func slide(a, b board) bool {
	var from, to uint
	for p := range a {
		if !b[p] {
			if from != 0 {
				return false
			}
			from = p
		}
	}
	for p := range b {
		if !a[p] {
			to = p
		}
	}
	// readBoard has already ruled out overlaps and off-board destinations.
	return from != 0 && to != 0 && (from<<4 == to || from&15 == 0 && from>>4 == to || from&0x88888 == 0 && from<<1 == to || from&0x11111 == 0 && from>>1 == to)
}

// Neighbors is directed. Only root 1 can send, and the first adoption
// immediately violates TypeOK because the reverse arc does not exist.
type tree struct{ sent, adopted uint }

func readTree(s record.State) (tree, bool) {
	msg, _ := parse(s["msg"])
	parent, _ := parse(s["prnt"])
	report, _ := parse(s["rpt"])
	var t tree
	if len(s) != 3 || !msg.set() || !parent.shape('<', 3) || report.key != "<<FALSE,FALSE,FALSE>>" {
		return t, false
	}
	for _, m := range msg.items {
		if !m.shape('<', 2) || m.items[0].key != "1" {
			return t, false
		}
		n, ok := number(m.items[1].key, 2, 3)
		if !ok {
			return t, false
		}
		t.sent |= 1 << n
	}
	for i, p := range parent.items {
		if p.key == "NoPrnt" {
			continue
		}
		if i == 0 || p.key != "1" {
			return t, false
		}
		t.adopted |= 1 << (i + 1)
	}
	return t, true
}
func treeStep(a, b tree) bool {
	if b.adopted != 0 {
		return a.sent == b.sent && bits.OnesCount(b.adopted) == 1 && b.adopted&a.sent != 0
	}
	return a.sent&^b.sent == 0 && bits.OnesCount(a.sent^b.sent) <= 1
}
