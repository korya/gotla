package compatibility

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

// Exercise the same CLI captures as the standalone Python scorer.
func TestScoreContract(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/compatibility/score-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples []struct {
		Name, Stdout, Stderr string
		Exit                 int
		Valid                bool
	}
	if err := json.Unmarshal(data, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 {
		t.Fatal("missing score contract examples")
	}
	for _, sample := range samples {
		t.Run(sample.Name, func(t *testing.T) {
			v, _ := Candidate(record.Capture{Exit: sample.Exit, Stdout: sample.Stdout, Stderr: sample.Stderr}, []string{"Check", "deadlock"})
			if (v.Gap != malformed) != sample.Valid {
				t.Fatalf("expected valid=%t, got %+v", sample.Valid, v)
			}
		})
	}
}
