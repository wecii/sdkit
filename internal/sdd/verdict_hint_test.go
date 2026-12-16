package sdd

import (
	"strings"
	"testing"
)

// "current: none" must say whether a verdict ever reached sdkit and, if it did, why it was refused.
func TestVerdictHint(t *testing.T) {
	for _, c := range []struct {
		name string
		log  []LogEntry
		want string
	}{
		{"no attempt", nil, "No verifier verdict reached sdkit"},
		{"refused", []LogEntry{{Role: "verifier", Reason: "duplicate"}}, "refused (duplicate)"},
		{"other role only", []LogEntry{{Role: "reviewer", Reason: "duplicate"}}, "No verifier verdict reached sdkit"},
		{"accepted last", []LogEntry{{Role: "verifier", Accepted: true, Reason: "recorded"}}, ""},
	} {
		if got := verdictHint(&Task{EvidenceLog: c.log}); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
