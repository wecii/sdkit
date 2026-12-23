package sdd

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wecii/sdkit/internal/project"
	"github.com/wecii/sdkit/internal/testutil"
)

func TestReuseDecision(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ok := func(f func(*reuseRun)) *reuseRun {
		r := &reuseRun{Key: "k", Cmd: "c", RC: 0, Attempt: 1, StartedAt: now.Add(-5 * time.Minute).Format(time.RFC3339), LogSha256: "l"}
		f(r)
		return r
	}
	age := 30 * time.Minute
	for _, c := range []struct {
		name  string
		r     *reuseRun
		key   string
		fresh bool
		want  string // "" = hit
	}{
		{"same key", ok(func(*reuseRun) {}), "k", false, ""},
		{"no record", nil, "k", false, "no-record"},
		{"fresh", ok(func(*reuseRun) {}), "k", true, "fresh-requested"},
		{"key changed", ok(func(*reuseRun) {}), "other", false, "key-changed"},
		{"key not computable", ok(func(*reuseRun) {}), "", false, "not-reusable"},
		{"record without key", ok(func(r *reuseRun) { r.Key = "" }), "k", false, "not-reusable"},
		{"non-zero rc", ok(func(r *reuseRun) { r.RC = 1 }), "k", false, "not-pass"},
		{"flaky green", ok(func(r *reuseRun) { r.Attempt = 2 }), "k", false, "flaky"},
		{"older than max age", ok(func(r *reuseRun) { r.StartedAt = now.Add(-31 * time.Minute).Format(time.RFC3339) }), "k", false, "expired"},
		{"bad timestamp", ok(func(r *reuseRun) { r.StartedAt = "x" }), "k", false, "expired"},
		{"log rewritten", ok(func(r *reuseRun) { r.LogSha256 = "x" }), "k", false, "log-changed"},
	} {
		hit, why := reuseDecision(c.r, c.key, now, age, c.fresh, "l")
		if hit != (c.want == "") || why != c.want {
			t.Errorf("%s: got %v %q, want %q", c.name, hit, why, c.want)
		}
	}
}

func TestKeyParts(t *testing.T) {
	base := keyParts{Kit: "3.3.3", Platform: "linux/amd64", Tree: "t", Cmd: "go test ./...", Settings: "s", Env: []string{"A=1"}}
	k := testKey(base)
	for name, m := range map[string]func(*keyParts){
		"tree": func(p *keyParts) { p.Tree = "t2" }, "command": func(p *keyParts) { p.Cmd += " -run X" }, "settings": func(p *keyParts) { p.Settings = "s2" },
		"env": func(p *keyParts) { p.Env = []string{"A=2"} }, "kit version": func(p *keyParts) { p.Kit = "3.3.4" }, "platform": func(p *keyParts) { p.Platform = "darwin/arm64" },
	} {
		p := base
		m(&p)
		if testKey(p) == k {
			t.Errorf("%s must change the key", name)
		}
	}
	if testKey(base) != k {
		t.Error("the key must be deterministic")
	}
}

func TestCleanPass(t *testing.T) {
	for _, c := range []struct {
		rc   int
		log  string
		want bool
	}{{0, "ok  pkg 0.3s\n", true}, {1, "ok\n", false}, {0, "", false}, {0, "--- SKIP: TestDB (0.00s)\nok pkg\n", false},
		{0, "Tests: 1 skipped, 5 passed\n", false}, {0, "ok pkg [no tests to run]\n", false}, {0, "collected 0 items\n", false}} {
		if got := cleanPass(c.rc, c.log); got != c.want {
			t.Errorf("%d %q: got %v", c.rc, c.log, got)
		}
	}
}

// The work-tree key follows content, not commits, and ignores what the kit writes itself.
func TestWorkTreeKey(t *testing.T) {
	r := testutil.TempRepo(t)
	g := func(args ...string) {
		c := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		c.Dir = r
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	w := func(rel, body string) {
		p := filepath.Join(r, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	w(".sdkit/sdkit.env", "STACK=generic\n")
	w("a.txt", "1")
	g("add", "-A")
	g("commit", "-qm", "base")
	e := &Env{Root: r, P: project.Resolve(r), Get: func(string) string { return "" }}
	k0 := e.reuseKey("cmd")
	if k0 == "" {
		t.Fatal("no key")
	}
	w(".sdkit/.sdd/state.json", "{}")
	w(".sdkit/attestations/x.json", "{}")
	if e.reuseKey("cmd") != k0 {
		t.Error("kit state and attestations must not change the key")
	}
	if e.reuseKey("cmd2") == k0 {
		t.Error("the command is part of the key")
	}
	w("a.txt", "2")
	k1 := e.reuseKey("cmd")
	if k1 == k0 {
		t.Error("a dirty edit must change the key")
	}
	g("add", "-A", ":!.sdkit/.sdd", ":!.sdkit/attestations")
	g("commit", "-qm", "same content")
	if e.reuseKey("cmd") != k1 {
		t.Error("committing the same content must not change the key")
	}
	w("new.txt", "x")
	if e.reuseKey("cmd") == k1 {
		t.Error("an untracked file must change the key")
	}
}

// A green recorded by advance green is reused by `sdd tests` for the same tree, never after an edit, never after a retry.
func TestReuseRoundTrip(t *testing.T) {
	r := testutil.TempRepo(t)
	os.MkdirAll(r+"/.sdkit/.sdd", 0o755)
	os.WriteFile(r+"/.sdkit/sdkit.env", []byte("STACK=generic\n"), 0o644)
	os.WriteFile(r+"/a.txt", []byte("1"), 0o644)
	os.WriteFile(r+"/.sdkit/.sdd/last-test.log", []byte("ok pkg\n"), 0o644)
	var out strings.Builder
	e := &Env{Root: r, P: project.Resolve(r), Out: &out, Err: io.Discard, Tel: nop{}, Get: func(k string) string { return map[string]string{"TEST_REUSE": "on"}[k] }}
	cmd := "echo ok"
	e.recordGreen(cmd, e.reuseKey(cmd), 0, time.Now())
	if e.Tests(false, []string{cmd}); !strings.Contains(out.String(), "reused PASS") {
		t.Fatalf("want a reuse: %q", out.String())
	}
	out.Reset()
	os.WriteFile(r+"/a.txt", []byte("2"), 0o644)
	if e.Tests(false, []string{cmd}); !strings.Contains(out.String(), "key-changed") {
		t.Errorf("an edit must miss: %q", out.String())
	}
	os.WriteFile(r+"/a.txt", []byte("1"), 0o644)
	e.recordGreen(cmd, e.reuseKey(cmd), 0, time.Now()) // a second green of the same command since RED
	out.Reset()
	if e.Tests(false, []string{cmd}); !strings.Contains(out.String(), "flaky") {
		t.Errorf("a retried green must miss: %q", out.String())
	}
}
