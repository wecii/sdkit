package hook

import (
	"os"
	"path/filepath"
	"testing"
)

// A hook or attachment line with a far-off time must not stretch the agent's duration (it once read 16 h).
func TestTranscriptStatsIgnoresNonMessageLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	body := `{"type":"attachment","timestamp":"2026-12-15T15:00:00Z"}
{"type":"user","timestamp":"2026-12-16T07:17:00Z"}
{"type":"assistant","timestamp":"2026-12-16T07:17:58Z","message":{"content":[{"type":"tool_use","id":"t1"}]}}
`
	_ = os.WriteFile(p, []byte(body), 0o644)
	if calls, dur := transcriptStats(p); calls != 1 || dur != 58000 {
		t.Errorf("calls=%d dur=%d, want 1 and 58000", calls, dur)
	}
}

// A second wiring of the same hook finds the span already logged and does not write agent.end again.
func TestSpanLogged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "events.jsonl")
	_ = os.WriteFile(p, []byte(`{"type":"agent.end","span":"a1"}`+"\n"), 0o644)
	for span, want := range map[string]bool{"a1": true, "a2": false} {
		if got := spanLogged(p, span); got != want {
			t.Errorf("%s: %v", span, got)
		}
	}
	if spanLogged(filepath.Join(t.TempDir(), "none.jsonl"), "a1") {
		t.Error("a missing file means not logged")
	}
}

// An id the parent transcript knows is a real launch (keep its role); an unknown id is a host-internal agent; no parent to read keeps the role.
func TestLaunchedByParent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.jsonl")
	_ = os.WriteFile(p, []byte(`{"toolUseResult":{"agentId":"a1"}}`+"\n"), 0o644)
	for _, c := range []struct {
		parent, id string
		want       bool
	}{{p, "a1", true}, {p, "zz", false}, {"", "a1", true}} {
		if got := launchedByParent(c.parent, c.id); got != c.want {
			t.Errorf("%q %s: %v", c.parent, c.id, got)
		}
	}
}
