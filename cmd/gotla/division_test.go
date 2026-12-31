package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

func TestSignedDivision(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const prefix = auditHeader + "VARIABLE x\nInit == x=0\nNext == x'=x\nCheck == "
	t.Run("floor for both signs", func(t *testing.T) {
		// TLC 2.19 passes all 980 pairs. Characterize the quotient by
		// inequalities so the test never needs a second division algorithm.
		const src = prefix + `\A a \in (-24)..24, b \in ((-10)..10) \ {0}:
    LET q == a \div b
    IN IF b > 0 THEN q*b <= a /\ a < (q+1)*b
                ELSE q*b >= a /\ a > (q+1)*b
====`
		if got := comparisonRun(t, binary, src, auditConfig, 0); got.Outcome != "pass" || got.Count != 1 {
			t.Fatal(got)
		}
	})
	t.Run("divisor changes sign", func(t *testing.T) {
		const src = auditHeader + `VARIABLE x
Q(v) == 3 \div v
Init == x=-2
Next == x'=0-x
Check == Q(x) = (IF x<0 THEN -2 ELSE 1)
====`
		got := comparisonRun(t, binary, src, auditConfig, 0)
		if got.Outcome != "pass" || got.Count != 2 || !slices.Contains(got.Completed, "Check") {
			t.Fatal(got)
		}
	})
	t.Run("operands print once in order", func(t *testing.T) {
		const src = prefix + `(IF PrintT(11) THEN 3 ELSE 1) \div (IF PrintT(22) THEN -2 ELSE 0) = -2
====`
		got := comparisonRun(t, binary, src, auditConfig, 0)
		if got.Outcome != "pass" || got.Count != 1 || !slices.Equal(got.Values, []string{"11", "22"}) {
			t.Fatal(got)
		}
	})
	t.Run("guard and assignment", func(t *testing.T) {
		const src = auditHeader + `VARIABLE x
Init == x=3
Next == x \div (-2) = -2 /\ x'=x \div (-2)
Check == x >= -1
====`
		got := comparisonRun(t, binary, src, auditConfig, 1)
		if got.Outcome != "violation" || len(got.Trace.States) != 2 ||
			got.Trace.States[0]["x"] != "3" || got.Trace.States[1]["x"] != "-2" ||
			len(got.Trace.Steps) != 2 || got.Trace.Steps[0].Action != "Init" || got.Trace.Steps[1].Action != "Next" {
			t.Fatal(got)
		}
	})
	for _, tc := range []struct {
		name, expr, message string
		column              int
	}{
		{"zero divisor", `(-3) \div x`, "division by zero", 15},
		{"TLC overflow", `(-2147483647-1) \div (-1)`, "division overflow", 26},
		{"noninteger dividend", `TRUE \div (-2)`, "expected integer", 15},
		{"noninteger divisor", `x \div FALSE`, "expected integer", 12},
		{"negative modulus", `x % (-2)`, "positive modulus", 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := comparisonRun(t, binary, prefix+tc.expr+" = 0\n====", auditConfig, 3)
			if got.Outcome != "input-error" || got.Kind != "evaluation" || !strings.Contains(got.Message, tc.message) ||
				got.File != "Audit.tla" || got.Line != 6 || got.Column != tc.column ||
				!slices.Contains(got.Pending, "Check") || got.Trace != nil {
				t.Fatal(got)
			}
		})
	}
	t.Run("outside gotla range", func(t *testing.T) {
		const src = prefix + `(-2305843009213693951-1) \div (-1) > 0
====`
		got := comparisonRun(t, binary, src, auditConfig, 2)
		if got.Outcome != "incomplete" || got.Cause != "unsupported:integer range" ||
			got.File != "Audit.tla" || got.Line != 6 || got.Column != 35 || !slices.Contains(got.Pending, "Check") {
			t.Fatal(got)
		}
	})
}
