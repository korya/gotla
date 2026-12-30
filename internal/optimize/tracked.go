package optimize

import p "github.com/korya/gotla/internal/program"

// Recursive calls overwrite the original lazy formal with the current
// argument. Operator placeholders follow all value slots.
func (a *analysis) recursiveSlots() []bool {
	c := a.original
	slots := make([]bool, c.Locals)
	for id, i := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return nil
		}
		if i.Op == p.Recur {
			f := c.Frames[c.Args[i.A]]
			for k := range i.B - i.A - 1 {
				slots[f.First+k] = true
			}
		}
	}
	return slots
}
