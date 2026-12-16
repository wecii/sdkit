package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const verdictBlock = "DOD\n- D1 | PASS | a_test.go:1\nFINDINGS\nNO FINDINGS\nVERIFY\n- command: sdkit verify | result: green | ok\nVERDICT: PASS"

// A background agent ends with a SubagentHandback call: its answer is the call's message, not a text part.
func TestRecordVerdictAnswerSources(t *testing.T) {
	dir := t.TempDir()
	line := func(parts ...map[string]any) string {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": parts}})
		return string(b) + "\n"
	}
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }
	hand := func(s string) map[string]any {
		return map[string]any{"type": "tool_use", "name": "SubagentHandback", "input": map[string]any{"message": s}}
	}
	other := map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{"command": "ls"}}
	write := func(name, body string) string {
		p := filepath.Join(dir, name+".jsonl")
		_ = os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	for _, c := range []struct {
		name, transcript, last, agentType, meta, want, msg string
	}{
		{"handback only", line(other) + line(hand(verdictBlock)), "", "spec-driven-kit:verifier", "", verdictBlock, ""},
		{"text then handback", line(text("working")) + line(hand(verdictBlock)), "", "verifier", "", verdictBlock, ""},
		{"short last message, verdict in handback", line(hand(verdictBlock)), "done", "verifier", "", verdictBlock, ""},
		{"last message carries the verdict", line(hand("other")), verdictBlock, "verifier", "", verdictBlock, ""},
		{"nothing to read", line(other), "", "verifier", "", "", "verifier verdict NOT recorded: no answer text"},
		{"no type, verdict-like", line(hand(verdictBlock)), "", "", "", verdictBlock, "unknown type was NOT recorded"},
		{"no type, type from meta file", line(hand(verdictBlock)), "", "", `{"agentType":"spec-driven-kit:verifier"}`, verdictBlock, ""},
		{"no type, nothing verdict-like", line(text("hello")), "hi", "", "", "hello", ""},
	} {
		p := write(strings.ReplaceAll(c.name, " ", "-"), c.transcript)
		if c.meta != "" {
			_ = os.WriteFile(strings.TrimSuffix(p, ".jsonl")+".meta.json", []byte(c.meta), 0o644)
		}
		in := &Input{Root: dir, Raw: map[string]any{"agent_id": "a1", "agent_type": c.agentType, "last_assistant_message": c.last, "agent_transcript_path": p}}
		if got := lastText(in); got != c.want {
			t.Errorf("%s: lastText = %q, want %q", c.name, got, c.want)
		}
		got := recordVerdict(in).Message
		if c.msg == "" && strings.Contains(got, "NOT recorded") && !strings.Contains(got, "no active task") {
			// With no open task a well-formed verdict has nowhere to go and stays silent; only an unreadable answer speaks.
			t.Errorf("%s: unexpected message %q", c.name, got)
		}
		if c.msg != "" && !strings.Contains(got, c.msg) {
			t.Errorf("%s: message %q lacks %q", c.name, got, c.msg)
		}
	}
}
