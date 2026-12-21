package main

import "testing"

func TestFormatGate(t *testing.T) {
	models := map[string]string{"Counter-Bounded": "paired", "Switch-Switch": "paired", "Inner-Layout": "paired", "Outer-Layout": "paired"}
	counts := map[string]int{"paired": 1, "variants": 2, "inconclusive": 1}
	if err := formatGate(models, counts); err != nil {
		t.Fatal(err)
	}
	for k, v := range models {
		delete(models, k)
		if formatGate(models, counts) == nil {
			t.Fatal("missing pair", k)
		}
		models[k] = v
	}
	for _, bad := range []map[string]int{{"paired": 1}, {"variants": 1}, {"paired": 1, "variants": 1, "failed": 1}} {
		if formatGate(models, bad) == nil {
			t.Fatal(bad)
		}
	}
	models["other"] = "timeout"
	if formatGate(models, counts) == nil {
		t.Fatal("failed pair")
	}
}
