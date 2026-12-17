package replay

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/korya/gotla/internal/conformance/record"
)

// Review checks either tool's path against the pinned example, independently
// of labels, source coordinates and the production parser and evaluator.
func Review(rule string, w record.Witness) error {
	if len(w.States) == 0 || len(w.States) > 1<<16 {
		return errors.New("invalid state count")
	}
	if rule != "clock-v1" && w.Loop != 0 {
		return errors.New("unexpected loop")
	}
	switch rule {
	case "jugs-v1":
		return jugPath(w)
	case "jug-map-v1":
		// j1 and j2 implement small and big from the original jug protocol.
		rows := make([]record.State, len(w.States))
		for i, s := range w.States {
			v, err := parse(s["contents"])
			if len(s) != 1 || err != nil || len(v.fields) != 2 || v.key[0] != '[' {
				return fmt.Errorf("state %d: contents", i+1)
			}
			rows[i] = record.State{"small": v.fields["j1"].key, "big": v.fields["j2"].key}
		}
		return jugPath(record.Witness{States: rows})
	case "refinement-v1":
		return refinement(w.States)
	case "crossing-v1":
		return invariant(w.States, readCrossing, func(c crossing) bool { return c.east == 63 && c.boat == `"E"` }, cross, func(c crossing) bool { return c.east == 0 })
	case "queens-v1", "queens-pluscal-v1":
		return fourQueens(w.States, rule == "queens-pluscal-v1")
	case "klotski-v1":
		return invariant(w.States, readBoard, initialBoard, slide, func(b board) bool { return b[0x66000] })
	case "spanning-v1":
		return invariant(w.States, readTree, func(t tree) bool { return t == tree{} }, treeStep, func(t tree) bool { return t.adopted != 0 })
	case "cascade-v1", "patient-v1":
		return shrink(w.States, rule == "patient-v1")
	case "commit-v1":
		return invariant(w.States, readCommit, initialCommit, commitStep, conflict)
	case "clock-v1":
		return hourClock(w)
	default:
		return errors.New("unknown replay rule")
	}
}

func number(s string, min, max int) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= min && n <= max && strconv.Itoa(n) == s
}

type threads struct {
	pc      [2]string
	tmp     [2]int
	counter int
}

func readThreads(s record.State) (threads, bool) {
	var t threads
	pc, e := parse(s["pc"])
	tmp, f := parse(s["tmp"])
	n, ok := number(s["counter"], 0, 2)
	if len(s) != 3 || !ok || e != nil || f != nil || len(pc.items) != 2 || len(tmp.items) != 2 || pc.key[0] != '<' || tmp.key[0] != '<' {
		return t, false
	}
	t.counter = n
	for i := range t.pc {
		t.pc[i] = pc.items[i].key
		t.tmp[i], ok = number(tmp.items[i].key, 0, 2)
		if !ok {
			return t, false
		}
	}
	return t, true
}

func refinement(states []record.State) error {
	if len(states) < 2 {
		return errors.New("missing failing transition")
	}
	prev := threads{pc: [2]string{`"start"`, `"start"`}}
	for i, s := range states {
		next, ok := readThreads(s)
		if !ok || i == 0 && next != prev {
			return fmt.Errorf("state %d: invalid thread state", i+1)
		}
		if i == 0 {
			continue
		}
		legal := false
		for j, pc := range prev.pc {
			want := prev
			switch pc {
			case `"start"`:
				want.pc[j], want.tmp[j] = `"inc"`, prev.counter
			case `"inc"`:
				want.pc[j], want.counter = `"done"`, prev.tmp[j]+1
			default:
				continue
			}
			if want == next {
				legal = true
			}
		}
		if !legal {
			return fmt.Errorf("state %d: illegal concrete transition", i+1)
		}
		// Mapping hides reads. A write must complete a thread AND increment
		// the shared counter. A lost update changes the abstract pc only.
		doneChanged := false
		for j := range prev.pc {
			if (prev.pc[j] == `"done"`) != (next.pc[j] == `"done"`) {
				doneChanged = true
			}
		}
		bad := doneChanged && next.counter != prev.counter+1
		if bad != (i == len(states)-1) {
			return fmt.Errorf("state %d: wrong refinement failure", i+1)
		}
		prev = next
	}
	return nil
}

type clockState struct{ hr, now, t int }

func clockEdge(a, b clockState) bool {
	// Rho = 1, SecondsPerHour = 2. A tick resets the timer.
	if a.hr != b.hr {
		return a.now == b.now && b.hr == a.hr%12+1 && a.t >= 1 && b.t == 0
	}
	return b.now >= a.now && b.t == a.t+b.now-a.now
}

func hourClock(w record.Witness) error {
	if w.Loop < 1 || w.Loop > len(w.States) {
		return errors.New("invalid loop target")
	}
	var prev, entry clockState
	triggered, recurs := false, false
	for i, s := range w.States {
		h, a := number(s["hr"], 1, 12)
		now, b := number(s["now"], 0, 5)
		timer, c := number(s["t"], 0, 3)
		next := clockState{h, now, timer}
		if len(s) != 3 || !a || !b || !c || i == 0 && timer != 0 || i > 0 && !clockEdge(prev, next) {
			return fmt.Errorf("state %d: invalid clock step", i+1)
		}
		if i+1 == w.Loop {
			entry = next
		}
		triggered = triggered || now != 4
		recurs = recurs || i+1 >= w.Loop && now == 4
		prev = next
	}
	if !clockEdge(prev, entry) {
		return errors.New("illegal closing clock edge")
	}
	// The configuration has no active fairness assumption.
	if !triggered || !recurs {
		return errors.New("loop satisfies ErrorTemporal")
	}
	return nil
}
