package replay

import (
	"fmt"

	"github.com/korya/gotla/internal/conformance/record"
)

// DieHard checks the two jug capacities, all six permitted actions and the
// first failure of NotSolved. Neither checker supplies transition labels.
func DieHard(w record.Witness) bool {
	return jugPath(w) == nil
}

func jugPath(w record.Witness) error {
	if w.Loop != 0 || len(w.States) == 0 {
		return fmt.Errorf("invalid jug witness")
	}
	var big, small int
	for i, s := range w.States {
		b, ok := number(s["big"], 0, 5)
		a, valid := number(s["small"], 0, 3)
		if len(s) != 2 || !ok || !valid {
			return fmt.Errorf("state %d: jug capacity", i+1)
		}
		if i == 0 {
			if b != 0 || a != 0 {
				return fmt.Errorf("state %d: nonempty jugs", i+1)
			}
		} else {
			toBig, toSmall := min(5-big, small), min(big, 3-small)
			switch {
			case b == big && (a == 0 || a == 3), a == small && (b == 0 || b == 5):
			case b == big+toBig && a == small-toBig, b == big-toSmall && a == small+toSmall:
			default:
				return fmt.Errorf("state %d: illegal jug transition", i+1)
			}
		}
		if (b == 4) != (i == len(w.States)-1) {
			return fmt.Errorf("state %d: wrong NotSolved failure", i+1)
		}
		big, small = b, a
	}
	return nil
}
