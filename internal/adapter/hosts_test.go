package adapter

import "testing"

// A claude run is judged on its last message; when that is a status line the earlier messages must still be reachable.
func TestParseClaude(t *testing.T) {
	stream := `{"type":"system","subtype":"init","session_id":"s1"}
{"type":"assistant","message":{"content":[{"type":"text","text":"DOD\n- D1 | PASS | t.go:1\nVERDICT: PASS"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"The background run has finished."}]}}
{"type":"result","result":"The background run has finished.","session_id":"s1","usage":{"input_tokens":6,"output_tokens":9,"cache_read_input_tokens":100},"total_cost_usd":0.5}
`
	for _, c := range []struct {
		name, raw, text, session string
		earlier                  int
	}{
		{"stream", stream, "The background run has finished.", "s1", 1},
		{"plain json (older output, ext adapters)", `{"result":"hello","session_id":"s2","usage":{"input_tokens":1,"output_tokens":2}}`, "hello", "s2", 0},
		{"not json", "plain words\n", "plain words", "", 0},
	} {
		a := Parse("claude", []byte(c.raw), nil)
		if a.Text != c.text || a.Session != c.session || len(a.Earlier) != c.earlier {
			t.Errorf("%s: text=%q session=%q earlier=%d", c.name, a.Text, a.Session, len(a.Earlier))
		}
	}
	if a := Parse("claude", []byte(stream), nil); !a.Tokens || a.In != 6 || a.CacheRead != 100 || a.Cost != "0.5" {
		t.Errorf("usage from the result line: %+v", a)
	}
}
