package hook

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wecii/sdkit/internal/plan"
	"github.com/wecii/sdkit/internal/sdd"
	"github.com/wecii/sdkit/internal/verdict"
)

func init() { Register(SubagentStop, nil, "record-verdict", recordVerdict) }

// roleOf drops a plugin prefix ("kit:verifier") and a "-deep" suffix.
func roleOf(agent string) string {
	if i := strings.LastIndex(agent, ":"); i >= 0 {
		agent = agent[i+1:]
	}
	return strings.TrimSuffix(agent, "-deep")
}

// metaAgentType is the agent type the host writes beside a subagent transcript (agent-<id>.meta.json), "" when absent.
func metaAgentType(transcript string) string {
	b, err := os.ReadFile(strings.TrimSuffix(transcript, ".jsonl") + ".meta.json")
	if err != nil {
		return ""
	}
	var m struct {
		AgentType string `json:"agentType"`
	}
	_ = json.Unmarshal(b, &m)
	return m.AgentType
}

// agentType is the stopping agent's type: the hook input, else the host's meta file (some hosts leave agent_type empty).
func agentType(in *Input) string {
	if t := first(in.Str("agent_type"), in.Str("subagent_type")); t != "" {
		return t
	}
	return metaAgentType(in.Str("agent_transcript_path"))
}

// handback is the tool a background subagent ends its turn with: the answer is its "message" input, not a text part.
const handback = "SubagentHandback"

// transcriptText is the last answer the agent wrote in its transcript: a text part, or the message of a SubagentHandback call.
func transcriptText(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var last string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var l struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Type != "assistant" {
			continue
		}
		var parts []struct {
			Type, Text, Name string
			Input            struct{ Message string }
		}
		if json.Unmarshal(l.Message.Content, &parts) != nil {
			continue
		}
		for _, p := range parts {
			switch {
			case p.Type == "text" && p.Text != "":
				last = p.Text
			case p.Type == "tool_use" && p.Name == handback && p.Input.Message != "":
				last = p.Input.Message
			}
		}
	}
	return last
}

func hasVerdict(s string) bool { return strings.Contains(strings.ToUpper(s), "VERDICT") }

// lastText is the answer of the stopping agent: last_assistant_message when it carries a verdict, else the last answer in
// the agent's transcript (a background agent ends with a handback call and the host may leave last_assistant_message empty
// or short), else whatever last_assistant_message holds.
func lastText(in *Input) string {
	m := in.Str("last_assistant_message")
	if hasVerdict(m) {
		return m
	}
	if t := transcriptText(first(in.Str("agent_transcript_path"), in.Str("transcript_path"))); t != "" {
		return t
	}
	return m
}

// recordVerdict records the verdict of a verifier, reviewer or security-auditor against the diff as
// it is now, with the host's agent_id as the run id (only a registered run counts). It never blocks.
func recordVerdict(in *Input) Decision {
	role := roleOf(agentType(in))
	switch role {
	case "verifier", "reviewer", "security-auditor":
	case "":
		// No agent type from the host: an answer that looks like a verdict must not vanish without a trace.
		if hasVerdict(in.Str("last_assistant_message")) || hasVerdict(transcriptText(in.Str("agent_transcript_path"))) {
			return Decision{Message: "a verdict-like answer from an agent of unknown type was NOT recorded (the host gave no agent_type). Run the verifier again."}
		}
		return Decision{}
	default:
		return Decision{}
	}
	id := in.Str("agent_id")
	e := sdd.New(in.Root)
	statePath := filepath.Join(e.P.Dir(), ".sdd", "state.json")
	msg := lastText(in)
	if msg == "" { // a stop with no answer: its registration must not wait for a later run
		if _, err := os.Stat(statePath); id != "" && err == nil {
			e.SpawnClose([]string{"--role", role, "--source", "hook"})
		}
		if setting(in, "TELEMETRY") == "1" {
			sdd.Tel.Emit("failure", "category", "verdict-malformed", "reason", "no-result", "role", role, "source", "verifier")
		}
		return Decision{Message: fmt.Sprintf("%s verdict NOT recorded: no answer text was found (no text and no handback message). Run the %s again.", role, role)}
	}
	o := verdict.Options{Role: role, NoNormalize: os.Getenv("PARSE_NORMALIZE") == "0"}
	var st struct {
		Proposal string `json:"proposal"`
	}
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if prop := filepath.Join(in.Root, st.Proposal); role == "verifier" && st.Proposal != "" && fileOK(prop) {
		o.ProposalPath = prop
		o.Accepted = func(proposal, id string) bool {
			b, err := os.ReadFile(proposal)
			if err != nil {
				return false
			}
			line := plan.Item(string(b), id)
			return line != "" && plan.Accepted(filepath.Join(filepath.Dir(proposal), "acceptances.jsonl"), id, line)
		}
	}
	// The verdict checks resolve evidence files from the project. Go back afterwards: a process
	// left inside the project blocks removing that directory on Windows.
	if wd, err := os.Getwd(); err == nil {
		defer func() { _ = os.Chdir(wd) }()
	}
	_ = os.Chdir(in.Root)
	r := verdict.ParseWith(msg, o)
	if r.Kind != "" {
		if setting(in, "TELEMETRY") == "1" {
			reason := "malformed"
			if r.Kind == verdict.KindSemantic {
				reason = "inconsistent"
			}
			sdd.Tel.Emit("verify.result", "outcome", "malformed", "source", "verifier")
			sdd.Tel.Emit("failure", "category", "verdict-malformed", "reason", reason, "role", role, "source", "verifier")
		}
		format := "findings, SUMMARY, NO FINDINGS (when empty) and VERDICT"
		switch role {
		case "verifier":
			format = "DOD / FINDINGS / VERIFY / VERDICT"
		case "reviewer":
			format = "findings, SUMMARY and VERDICT"
		}
		return Decision{Message: fmt.Sprintf("%s verdict NOT recorded: %s. Ask the %s once for the exact %s format.", role, r.Line(), role, format)}
	}
	rec := sdd.Recorder{Env: func() *sdd.Env { return e }}
	if m, refused := rec.Record(first(r.Role, role), r.Verdict, "hook", id, ""); refused {
		return Decision{Message: fmt.Sprintf("%s verdict NOT recorded as evidence: %s\n%s well-formed, NOT recorded: %s. It does not count: run the %s again on the current diff.", role, r.Line(), r.Verdict, m, role)}
	}
	return Decision{}
}

func fileOK(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
