package contract

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContract(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, ".sdkit"), 0o755)
	os.WriteFile(filepath.Join(r, ".sdkit", "sdkit.env"), nil, 0o644)
	c, h := New(r), "CONTRACT: 1\nID: t/a\nROLE: verifier\nTASK: x\nSCOPE: writes: none\n"
	ans := func(a string) Result {
		return c.CheckResult("HANDOFF-RESULT/1 | id: t/a | role: verifier | status: done | artifacts: "+a+" | blockers: none | next: x", Options{Record: true})
	}
	if c.Issue("CONTRACT: 1\nID: t/b\n", Options{}).Valid || !c.Issue(h, Options{}).Valid || c.Issue(h, Options{}).Reason != "duplicate" {
		t.Error("handoff")
	}
	if ans("x.go").Reason != "inconsistent" || c.CheckResult("done", Options{}).Valid || !ans("none").Valid || ans("none").Reason != "duplicate" {
		t.Error("answer")
	}
}

// Another task being the open one must not reject an ID whose own task has state; an explicit --task still wins.
func TestTaskMismatch(t *testing.T) {
	t.Setenv("SDKIT_TASK", "")
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, ".sdkit", "work", "mine"), 0o755)
	os.MkdirAll(filepath.Join(r, ".sdkit", "work", "other"), 0o755)
	os.WriteFile(filepath.Join(r, ".sdkit", "sdkit.env"), nil, 0o644)
	os.WriteFile(filepath.Join(r, ".sdkit", "work", "mine", "state.json"), []byte("{}"), 0o644)
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(filepath.Join(r, ".sdkit", "work", "other", "state.json"), []byte("{}"), 0o644)
	h := "CONTRACT: 1\nID: mine/a\nROLE: verifier\nTASK: x\nSCOPE: writes: none\n"
	for _, tc := range []struct{ task, reason string }{{"", ""}, {"other", "task-mismatch"}} {
		if got := New(r).Issue(h, Options{Task: tc.task}).Reason; got != tc.reason {
			t.Errorf("task %q: reason %q, want %q", tc.task, got, tc.reason)
		}
	}
}
