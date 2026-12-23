package report

import (
	"reflect"
	"testing"

	"github.com/wecii/sdkit/internal/usage"
)

func TestMissingOrchestrator(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []usage.Line
		want  []string
	}{
		{"agent rows only", []usage.Line{{Session: "s1", ID: "a1", Role: "builder"}}, []string{"s1"}},
		{"orchestrator present", []usage.Line{{Session: "s1", ID: "a1", Role: "builder"}, {Session: "s1", Role: "orchestrator"}}, nil},
		{"no session id", []usage.Line{{ID: "rr-1", Role: "verifier"}}, nil},
		{"orchestrator of another session", []usage.Line{{Session: "s1", ID: "a1", Role: "x"}, {Session: "s2", Role: "orchestrator"}}, []string{"s1"}},
	} {
		if got := missingOrchestrator(c.lines); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestNoRoutingWhy(t *testing.T) {
	if got := noRoutingWhy("subagent"); got != "spawned via Agent tool (not routed)" {
		t.Errorf("subagent: %q", got)
	}
	if got := noRoutingWhy("host-agent"); got != "invoked directly (no routing record)" {
		t.Errorf("host-agent: %q", got)
	}
}
