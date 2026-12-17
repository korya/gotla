package replay

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

// Compact paths from the pinned examples. The helpers only spell out states.
// No fixture calls the transition predicate under test.
func crossings() record.Witness {
	var w record.Witness
	for i, east := range []string{"123456", "2356", "23456", "456", "1456", "16", "1246", "12", "123", "3", "34", ""} {
		var e, wst []string
		for j, name := range []string{"c1", "c2", "c3", "m1", "m2", "m3"} {
			if strings.Contains(east, strconv.Itoa(j+1)) {
				e = append(e, name)
			} else {
				wst = append(wst, name)
			}
		}
		w.States = append(w.States, record.State{"bank_of_boat": []string{`"E"`, `"W"`}[i%2], "who_is_on_bank": fmt.Sprintf("[E |-> {%s}, W |-> {%s}]", strings.Join(e, ","), strings.Join(wst, ","))})
	}
	return w
}

func queensPath(plus bool) record.Witness {
	var w record.Witness
	for i, work := range []string{"<<>>", "<<1>>,<<2>>,<<3>>,<<4>>", "<<1>>,<<3>>,<<4>>,<<2,4>>", "<<1>>,<<3>>,<<4>>,<<2,4,1>>", "<<1>>,<<3>>,<<4>>"} {
		s := record.State{"todo": "{" + work + "}", "sols": "{}"}
		if i == 4 {
			s["sols"] = "{<<2,4,1,3>>}"
		}
		if plus {
			s["pc"] = `"nxtQ"`
		}
		w.States = append(w.States, s)
	}
	return w
}

func puzzlePath() record.Witness {
	// Each move gives the upper left corner and direction of a piece.
	const moves = `04R 02D 12L 23U 34L 32D 22R 02R 03U 14L 24L 33L 32D 12R 13U 14U 04R 02D 12L 22L 30D 33D 31D 10R 00R 02U 01U 03U 02U
13L 14L 23L 34L 24U 32D 12R 13U 04R 14R 12D 10D 00R 01U 03U 13L 11D 12D 02R 12U 22L 12L 33U 24R 23D 32L 34U 24R 22D
02R 00D 10L 11U 12R 13U 12U 23L 33L 23D 22D 20D 10R 00R 01U 03U 20R 10R 11U 13U 24L 14L 34L 24L 23D 21D 20D 21R 10R
12U 11U 22L 31D 30D 32D 31D 20R 10R 00R 02U 01U 12L 32L 33U 24U 14R 04R 24R 14R 02D 22L 12L 32L 22L 23U 24U 23R 03R`
	pieces := [][]int{{0, 1}, {10, 11, 20, 21}, {30, 31}, {2, 3}, {12, 22}, {32, 33}, {13}, {23}, {4}, {34}}
	var w record.Witness
	for _, move := range append([]string{"--"}, strings.Fields(moves)...) {
		var board []string
		for _, piece := range pieces {
			if move != "--" && piece[0] == int(move[0]-'0')*10+int(move[1]-'0') {
				for j := range piece {
					piece[j] += map[byte]int{'L': -10, 'R': 10, 'D': 1, 'U': -1}[move[2]]
				}
			}
			var cells []string
			for _, p := range piece {
				cells = append(cells, fmt.Sprintf("<<%d,%d>>", p/10, p%10))
			}
			board = append(board, "{"+strings.Join(cells, ",")+"}")
		}
		w.States = append(w.States, record.State{"board": "{" + strings.Join(board, ",") + "}"})
	}
	return w
}

func spanningPath() record.Witness {
	var w record.Witness
	for i := range 3 {
		s := record.State{"prnt": "<<NoPrnt,NoPrnt,NoPrnt>>", "rpt": "<<FALSE,FALSE,FALSE>>", "msg": "{}"}
		if i > 0 {
			s["msg"] = "{<<1,3>>}"
		}
		if i == 2 {
			s["prnt"] = "<<NoPrnt,NoPrnt,1>>"
		}
		w.States = append(w.States, s)
	}
	return w
}

func shrinkPath(patient bool) record.Witness {
	// A positive digit announces, '-' ticks, a letter releases the corresponding node.
	ops, delay := "4-3-2-1-d-c-b-a", 4
	if patient {
		ops, delay = "1234-abcd", 1
	}
	var w record.Witness
	var intent [4]int
	now := 0
	holds, announced, active := "1234", "", ""
	var history []string
	set := func(s string) string { return "{" + strings.Join(strings.Split(s, ""), ",") + "}" }
	for _, c := range "_" + ops {
		switch {
		case c == '-':
			now++
			history = append(history, "<<"+set(holds)+","+set(active)+">>")
			if len(history) > 2 {
				history = history[1:]
			}
		case c >= 'a':
			digit := strconv.Itoa(int(c-'a') + 1)
			holds = strings.ReplaceAll(holds, digit, "")
			active = strings.ReplaceAll(active, digit, "")
			intent[c-'a'] = 0
		case c >= '1' && c <= '4':
			announced += string(c)
			active += string(c)
			intent[c-'1'] = now + delay
		}
		w.States = append(w.States, record.State{"holds": set(holds), "announced": set(announced), "now": strconv.Itoa(now), "snapshots": "<<" + strings.Join(history, ",") + ">>", "intent": fmt.Sprintf("<<%d,%d,%d,%d>>", intent[0], intent[1], intent[2], intent[3])})
	}
	return w
}

func commitPath() record.Witness {
	var w record.Witness
	for i := range 13 {
		after := func(n int, yes, no string) string {
			if i >= n {
				return yes
			}
			return no
		}
		flag := func(n int) string { return after(n, "TRUE", "FALSE") }
		faults := func(n int) string { return "alive |-> " + after(n, "FALSE", "TRUE") + ",faulty |-> " + flag(n) }
		participant := func(sent, die int, decision string) string {
			return fmt.Sprintf("[vote |-> yes, %s, voteSent |-> %s, decision |-> %s, forward |-> (p0 :> notsent @@ p1 :> notsent)]", faults(die), flag(sent), decision)
		}
		p0 := participant(2, 10, after(9, "commit", "undecided"))
		p1 := participant(4, 99, after(12, "abort", "undecided"))
		c := fmt.Sprintf("[%s, decision |-> %s, broadcast |-> (p0 :> %s @@ p1 :> notsent), request |-> (p0 :> %s @@ p1 :> %s), vote |-> (p0 :> %s @@ p1 :> %s)]", faults(11), after(7, "commit", "undecided"), after(8, "commit", "notsent"), flag(1), flag(3), after(5, "yes", "waiting"), after(6, "yes", "waiting"))
		w.States = append(w.States, record.State{"participant": "(p0 :> " + p0 + " @@ p1 :> " + p1 + ")", "coordinator": c})
	}
	return w
}

func TestInvariantPaths(t *testing.T) {
	for rule, w := range map[string]record.Witness{
		"crossing-v1": crossings(), "queens-v1": queensPath(false), "queens-pluscal-v1": queensPath(true),
		"klotski-v1": puzzlePath(), "spanning-v1": spanningPath(), "cascade-v1": shrinkPath(false),
		"patient-v1": shrinkPath(true), "commit-v1": commitPath(),
	} {
		t.Run(rule, func(t *testing.T) {
			if err := Review(rule, w); err != nil {
				t.Fatal(err)
			}
			for i := range w.States {
				shortened := record.Witness{States: slices.Delete(slices.Clone(w.States), i, i+1)}
				if Review(rule, shortened) == nil {
					t.Fatalf("skipped state %d", i+1)
				}
			}
			s := w.States[1]
			switch rule {
			case "crossing-v1":
				s["who_is_on_bank"] = "[E |-> {m1,m2,m3}, W |-> {c1,c2,c3}]"
			case "queens-v1":
				s["todo"] = "{<<1>>,<<2>>,<<3>>}"
			case "queens-pluscal-v1":
				s["pc"] = `"Done"`
			case "klotski-v1":
				s["board"] = strings.Replace(s["board"], "<<1,4>>", "<<1,2>>", 1)
			case "spanning-v1":
				s["msg"] = "{<<3,1>>}"
			case "patient-v1":
				w.States[5]["snapshots"] = "<<<<{1,2,3,4},{}>>>>"
			case "cascade-v1":
				s["intent"] = "<<0,0,0,3>>"
			case "commit-v1":
				s["coordinator"] = strings.Replace(s["coordinator"], "waiting", "yes", 1)
			}
			if Review(rule, w) == nil {
				t.Fatal("accepted corruption")
			}
		})
	}
}
func TestShrinkWait(t *testing.T) {
	a := shrinkState{now: 2, holds: 3, announced: 3, intent: [4]int{2, 3}, history: [2]view{{3, 3}, {3, 3}}, length: 2}
	b := a
	b.intent[0] = 3
	if !(shrinkRule{1, 6, 37, true}).step(a, b) || (shrinkRule{4, 9, 15, false}).step(a, b) {
		t.Fatal("wrong wait policy")
	}
}

func BenchmarkKlotskiReplay(b *testing.B) {
	w := puzzlePath()
	b.ReportAllocs()
	for b.Loop() {
		if err := Review("klotski-v1", w); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCommitReplay(b *testing.B) {
	w := commitPath()
	b.ReportAllocs()
	for b.Loop() {
		if err := Review("commit-v1", w); err != nil {
			b.Fatal(err)
		}
	}
}
