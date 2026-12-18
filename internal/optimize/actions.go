package optimize

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// A translated process often chooses between actions whose first guards
// all compare pc[self] with distinct strings. After operand forwarding,
// the key must be the local bound by this existential, with no lazy work.
func (a *analysis) actions() {
	c := a.plan.Program
	for pc, i := range c.Flow {
		if pc%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Each || pc+2 >= len(c.Flow) || c.Flow[pc+1].Op != p.Reset || c.Flow[pc+2].Op != p.Split {
			continue
		}
		bound := c.Bounds[i.A]
		if bound.Tuple || len(bound.Slots) != 1 {
			continue
		}
		if table, ok := a.actionTable(pc+2, bound.Slots[0]); ok {
			if a.plan.Actions == nil {
				a.plan.Actions = make(map[int]p.ActionTable)
			}
			a.plan.Actions[pc+2] = table
		}
	}
}

// Each consecutive Split queues one alternative. The fallthrough after
// the last Split is the first arm. Every arm must begin with a reset and
// the same pure lookup. A partial table could skip a valid successor.
func (a *analysis) actionTable(start, slot int) (p.ActionTable, bool) {
	c := a.plan.Program
	t := p.ActionTable{Slot: slot, Variable: -1}
	for pc := start; pc < len(c.Flow); pc++ {
		if pc%256 == 0 && a.ctx.Err() != nil {
			return t, false
		}
		arm := pc
		split := c.Flow[pc].Op == p.Split
		if split {
			arm = c.Flow[pc].A
		}
		if arm < pc || arm >= len(c.Flow)-1 || c.Flow[arm].Op != p.Reset || c.Flow[arm+1].Op != p.Guard {
			return t, false
		}
		eq := c.Code[c.Flow[arm+1].B]
		if eq.Op != p.Equal || eq.Effect {
			return t, false
		}
		read, label := c.Code[eq.A], c.Code[eq.B]
		if read.Op != p.Apply || read.Path != p.CurrentLocal || c.Code[read.B].A != slot ||
			label.Op != p.Literal || label.Effect || value.KindOf(label.Value) != value.Text {
			return t, false
		}
		variable := c.Code[read.A].A
		if t.Variable < 0 {
			t.Variable = variable
			t.Targets = make(map[value.Word]int)
		}
		if variable != t.Variable || t.Targets[label.Value] != 0 {
			return t, false
		}
		t.Targets[label.Value] = arm
		if !split {
			return t, true
		}
	}
	return t, false
}
