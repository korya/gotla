package replay

import "github.com/korya/gotla/internal/conformance/record"

// The four nodes are represented by bits in increasing node order.
// History is newest first, with zero to two snapshots (L = 2).
type view struct{ holds, announcers uint }
type shrinkState struct {
	now              int
	holds, announced uint
	intent           [4]int
	history          [2]view
	length           int
}

func nodes(v value) (uint, bool) {
	if !v.set() {
		return 0, false
	}
	var mask uint
	for _, item := range v.items {
		n, ok := number(item.key, 1, 4)
		if !ok {
			return 0, false
		}
		mask |= 1 << (n - 1)
	}
	return mask, true
}

func readShrink(s record.State) (shrinkState, bool) {
	var x shrinkState
	var ok bool
	if x.now, ok = number(s["now"], 0, 37); !ok || len(s) != 5 {
		return x, false
	}
	holds, _ := parse(s["holds"])
	announced, _ := parse(s["announced"])
	if x.holds, ok = nodes(holds); !ok {
		return x, false
	}
	if x.announced, ok = nodes(announced); !ok {
		return x, false
	}
	intent, _ := parse(s["intent"])
	history, _ := parse(s["snapshots"])
	x.length = min(2, x.now)
	if !intent.shape('<', 4) || !history.shape('<', x.length) {
		return x, false
	}
	for i, v := range intent.items {
		if x.intent[i], ok = number(v.key, 0, 41); !ok {
			return x, false
		}
	}
	for i, v := range history.items {
		if !v.shape('<', 2) {
			return x, false
		}
		h := &x.history[x.length-i-1]
		if h.holds, ok = nodes(v.items[0]); !ok {
			return x, false
		}
		if h.announcers, ok = nodes(v.items[1]); !ok {
			return x, false
		}
	}
	return x, true
}

type shrinkRule struct {
	delay, span, horizon int
	patient              bool
}

func (r shrinkRule) step(a, b shrinkState) bool {
	var active uint
	due := false
	for i, t := range a.intent {
		bit := uint(1) << i
		if t != 0 {
			active |= bit
		}
		if a.holds&bit == 0 {
			continue
		}
		if a.now < r.span && a.announced&bit == 0 {
			next := a
			next.announced |= bit
			next.intent[i] = a.now + r.delay
			if next == b {
				return true
			}
		}
		if t == 0 || t != a.now {
			continue
		}
		due = true
		for age := range 2 {
			snapshot := view{holds: 15}
			if age < a.length {
				snapshot = a.history[age]
			}
			lower := snapshot.announcers & (bit - 1)
			discount := lower
			if r.patient {
				discount = snapshot.announcers
			}
			next := a
			next.intent[i] = 0
			// R = 1. The patient rule can wait for a higher-numbered peer.
			if snapshot.holds&^(bit|discount) != 0 {
				next.holds &^= bit
			} else if r.patient && lower == 0 && snapshot.announcers&^(bit|(bit-1)) != 0 {
				next.intent[i] = a.now + 1
			}
			if next == b {
				return true
			}
		}
	}
	if due {
		return false
	}
	if a.now == r.horizon {
		return a == b
	}
	next := a
	next.now++
	next.length = min(2, next.now)
	next.history = [2]view{{a.holds, active}, a.history[0]}
	return next == b
}

func shrink(states []record.State, patient bool) error {
	// Span = D + 2*L + 1. The patient horizon includes four extra waits.
	r := shrinkRule{delay: 4, span: 9, horizon: 15}
	if patient {
		r = shrinkRule{delay: 1, span: 6, horizon: 37, patient: true}
	}
	return invariant(states, readShrink, func(s shrinkState) bool { return s == shrinkState{holds: 15} }, r.step, func(s shrinkState) bool { return s.holds == 0 })
}
