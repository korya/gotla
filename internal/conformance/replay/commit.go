package replay

import "github.com/korya/gotla/internal/conformance/record"

// ACP_NB_WRONG_TLC has exactly two participants. Equality of complete
// successors enforces every UNCHANGED clause and immutable vote.
type pair [2]string
type participant struct {
	vote, decision string
	alive, sent    bool
	forward        pair
}
type coordinator struct {
	alive                    bool
	decision                 string
	request, vote, broadcast pair
}
type commitState struct {
	c coordinator
	p [2]participant
}

func (v value) pair() (pair, bool) {
	a, b := v.fields["p0"], v.fields["p1"]
	return pair{a.key, b.key}, v.shape('(', 2) && a.key != "" && b.key != ""
}
func alive(v value) (bool, bool) {
	a, f := v.fields["alive"].key, v.fields["faulty"].key
	return a == "TRUE", a == "TRUE" && f == "FALSE" || a == "FALSE" && f == "TRUE"
}
func readCommit(s record.State) (commitState, bool) {
	var x commitState
	a, _ := parse(s["coordinator"])
	b, _ := parse(s["participant"])
	if len(s) != 2 || !a.shape('[', 6) || !b.shape('(', 2) {
		return x, false
	}
	var ok bool
	if x.c.alive, ok = alive(a); !ok {
		return x, false
	}
	x.c.decision = a.fields["decision"].key
	if x.c.vote, ok = a.fields["vote"].pair(); !ok {
		return x, false
	}
	if x.c.request, ok = a.fields["request"].pair(); !ok {
		return x, false
	}
	if x.c.broadcast, ok = a.fields["broadcast"].pair(); !ok {
		return x, false
	}
	for i, k := range []string{"p0", "p1"} {
		v := b.fields[k]
		p := &x.p[i]
		if p.alive, ok = alive(v); !ok || !v.shape('[', 6) {
			return x, false
		}
		p.vote = v.fields["vote"].key
		p.decision = v.fields["decision"].key
		if p.forward, ok = v.fields["forward"].pair(); !ok {
			return x, false
		}
		sent := v.fields["voteSent"].key
		if sent != "TRUE" && sent != "FALSE" {
			return x, false
		}
		p.sent = sent == "TRUE"
	}
	return x, true
}

func initialCommit(x commitState) bool {
	empty := pair{"notsent", "notsent"}
	if x.c != (coordinator{true, "undecided", pair{"FALSE", "FALSE"}, pair{"waiting", "waiting"}, empty}) {
		return false
	}
	for _, p := range x.p {
		if p.vote != "yes" && p.vote != "no" || p != (participant{vote: p.vote, alive: true, decision: "undecided", forward: empty}) {
			return false
		}
	}
	return true
}

func conflict(x commitState) bool {
	a, b := x.p[0].decision, x.p[1].decision
	return a == "commit" && b == "abort" || a == "abort" && b == "commit"
}

func (a commitState) coordinatorStep(b commitState) bool {
	c := a.c
	if !c.alive || a.p != b.p {
		return false
	}
	want := c
	want.alive = false
	if want == b.c {
		return true
	}
	for i, p := range a.p {
		want = c
		if c.request[i] == "FALSE" {
			want.request[i] = "TRUE"
		} else if c.decision != "undecided" && c.broadcast[i] == "notsent" {
			want.broadcast[i] = c.decision
		} else if c.decision == "undecided" && c.request[1-i] == "TRUE" && c.vote[i] == "waiting" {
			if p.sent {
				want.vote[i] = p.vote
			} else if !p.alive {
				want.decision = "abort"
			} else {
				continue
			}
		} else {
			continue
		}
		if want == b.c {
			return true
		}
	}
	if c.decision != "undecided" || c.vote[0] == "waiting" || c.vote[1] == "waiting" {
		return false
	}
	want = c
	want.decision = "abort"
	if c.vote == (pair{"yes", "yes"}) {
		want.decision = "commit"
	}
	return want == b.c
}

func (a commitState) timeout() bool {
	if a.c.alive {
		return false
	}
	for i, p := range a.p {
		if !p.alive {
			continue
		}
		if a.c.broadcast[i] != "notsent" || !a.p[1-i].alive && a.p[1-i].forward[i] != "notsent" {
			return false
		}
	}
	return true
}

func commitStep(a, b commitState) bool {
	if a.c != b.c {
		return a.coordinatorStep(b)
	}
	for i, p := range a.p {
		j := 1 - i
		if !p.alive || a.p[j] != b.p[j] {
			continue
		}
		next := b.p[i]
		want := p
		want.alive = false
		if next == want {
			return true
		}
		if a.c.request[i] == "TRUE" {
			want = p
			want.sent = true
			if next == want {
				return true
			}
		}
		// The model's forward guard compares against notsent, even while undecided.
		if p.decision != "notsent" && p.forward[j] == "notsent" {
			want = p
			want.forward[j] = p.decision
			if next == want {
				return true
			}
		}
		if p.decision != "undecided" {
			continue
		}
		if p.sent && p.vote == "no" || !a.c.alive && a.c.request[i] == "FALSE" || a.timeout() {
			want = p
			want.decision = "abort"
			if next == want {
				return true
			}
		}
		for _, msg := range []string{a.c.broadcast[i], a.p[j].forward[i]} {
			if msg != "notsent" {
				want = p
				want.decision = msg
				if next == want {
					return true
				}
			}
		}
	}
	return false
}
