package replay

import (
	"strconv"

	"github.com/korya/gotla/internal/conformance/record"
)

// DieHard checks the two jug capacities, all six permitted actions and the
// first failure of NotSolved. Neither checker supplies transition labels.
func DieHard(w record.Witness) bool {
	if w.Loop != 0 || len(w.States) == 0 {
		return false
	}
	var big, small int
	for i, s := range w.States {
		b, e := strconv.Atoi(s["big"])
		a, f := strconv.Atoi(s["small"])
		if len(s) != 2 || e != nil || f != nil || b < 0 || b > 5 || a < 0 || a > 3 || strconv.Itoa(b) != s["big"] || strconv.Itoa(a) != s["small"] {
			return false
		}
		if i == 0 {
			if b != 0 || a != 0 {
				return false
			}
		} else {
			toBig, toSmall := min(5-big, small), min(big, 3-small)
			switch {
			case b == big && (a == 0 || a == 3), a == small && (b == 0 || b == 5):
			case b == big+toBig && a == small-toBig, b == big-toSmall && a == small+toSmall:
			default:
				return false
			}
		}
		if (b == 4) != (i == len(w.States)-1) {
			return false
		}
		big, small = b, a
	}
	return true
}
