package sdd

// Test-result reuse (TEST_REUSE=on). `advance green` is the only writer of <project-dir>/.sdd/test-pass.json: it saw the
// command run and its exit code. `sdkit sdd tests -- <cmd>` recomputes the key from the tree it is looking at and either
// prints "reused PASS" or runs the command. Every doubt is a miss (the tests simply run); reuse can make a run cheaper,
// never turn a red into a green. The file is personal and generated (git-ignored, removed with the task).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wecii/sdkit/internal/capped"
	"github.com/wecii/sdkit/internal/gitx"
	"github.com/wecii/sdkit/internal/store"
)

const (
	reuseSchema     = "tk1"
	reuseMaxRuns    = 5
	reuseDefaultAge = 30 * time.Minute
)

type reuseRun struct {
	Key       string `json:"key"` // empty: the run is on record (attempt count) but must not be reused
	Cmd       string `json:"cmd"`
	Phase     string `json:"phase"`
	RC        int    `json:"rc"`
	Attempt   int    `json:"attempt"` // green runs of this command since RED, this one included; above 1 is a flaky green
	StartedAt string `json:"startedAt"`
	DurMs     int64  `json:"durMs"`
	Kit       string `json:"kit"`
	OS        string `json:"os"`
	LogSha256 string `json:"logSha256"`
}

type reuseFile struct {
	Version int        `json:"version"`
	Runs    []reuseRun `json:"runs"`
}

func (e *Env) reuseOn() bool { return e.Get("TEST_REUSE") == "on" }

func (e *Env) reusePath() string { return filepath.Join(e.stateDir(), "test-pass.json") }

func (e *Env) reuseMaxAge() time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(e.Get("TEST_REUSE_MAX_AGE"))); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return reuseDefaultAge
}

// keyParts is everything a test result depends on that the kit can see.
type keyParts struct {
	Kit, Platform string
	Tree          string   // the work tree as one git tree id, independent of what is committed
	Cmd           string   // exactly as run
	Settings      string   // sha of sdkit.env and sdkit.local.env
	Env           []string // "NAME=sha" of the variables TEST_REUSE_ENV lists, in the listed order
}

// testKey is the SHA-256 of an ordered, versioned text record (no maps, no OS line endings).
func testKey(p keyParts) string {
	h := sha256.New()
	for _, f := range [][2]string{{"schema", reuseSchema}, {"kit", p.Kit}, {"platform", p.Platform}, {"tree", p.Tree}, {"cmd", p.Cmd}, {"settings", p.Settings}, {"env", strings.Join(p.Env, ",")}} {
		fmt.Fprintf(h, "%s\x00%s\n", f[0], f[1])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

var reSkipped = regexp.MustCompile(`(?i)\b(skip|skips|skipped|skipping|pending|todo|xfail|xskip)\b|no tests? (to run|found|ran|files)|collected 0|\b0 tests\b`)

// cleanPass: only a clean exit 0 with visible output and no sign of skipped or missing tests is a PASS worth reusing.
// A test that skips itself (an integration test without its DSN) exits 0 too; any doubt is a miss.
func cleanPass(rc int, log string) bool {
	return rc == 0 && strings.TrimSpace(log) != "" && !reSkipped.MatchString(log)
}

// reuseDecision says whether a record stands in for a run now; the reason of a miss is one word.
func reuseDecision(r *reuseRun, key string, now time.Time, maxAge time.Duration, fresh bool, logSha string) (bool, string) {
	switch {
	case fresh:
		return false, "fresh-requested"
	case r == nil:
		return false, "no-record"
	case r.Key == "" || key == "":
		return false, "not-reusable"
	case r.RC != 0:
		return false, "not-pass"
	case r.Attempt != 1:
		return false, "flaky"
	case r.Key != key:
		return false, "key-changed" // tree, command, settings, environment or kit version
	case r.LogSha256 == "" || r.LogSha256 != logSha:
		return false, "log-changed"
	}
	at, err := time.Parse(time.RFC3339, r.StartedAt)
	if err != nil || now.Before(at) || now.Sub(at) > maxAge {
		return false, "expired"
	}
	return true, ""
}

// workTree is the content of the work tree as a git tree id: HEAD's tree with the dirty and untracked files laid over it
// (a temporary index, the real one is not touched), minus what the kit writes itself. Committing the same content later
// does not change it; any edit, chmod or new file does. "" when git cannot say.
func (e *Env) workTree() string {
	tmp, err := os.MkdirTemp("", "sdkit-tk-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmp)
	run := func(args ...string) (string, bool) {
		c := exec.Command("git", args...)
		c.Dir, c.Env = e.Root, append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
		var out bytes.Buffer
		c.Stdout = &out
		err := c.Run()
		return strings.TrimSpace(out.String()), err == nil
	}
	kd := e.kitPath()
	skip := []string{kd + "/.sdd", kd + "/attestations", kd + "/audit.jsonl", kd + "/.verify-cache"}
	rd := []string{"read-tree", "--empty"}
	if gitx.RevParse(e.Root, "HEAD") != "" {
		rd = []string{"read-tree", "HEAD"}
	}
	if _, ok := run(rd...); !ok {
		return ""
	}
	if _, ok := run("add", "-A", "--", "."); !ok {
		return ""
	}
	// dropped after the add: naming a git-ignored path in an add makes git fail
	if _, ok := run(append([]string{"rm", "--cached", "-r", "-q", "--ignore-unmatch", "--"}, skip...)...); !ok {
		return ""
	}
	id, ok := run("write-tree")
	if !ok {
		return ""
	}
	return id
}

// reuseKey is the key of cmd for the tree as it is now; "" when any part cannot be read.
func (e *Env) reuseKey(cmd string) string {
	tree := e.workTree()
	if tree == "" || strings.TrimSpace(cmd) == "" {
		return ""
	}
	var cfg []byte
	for _, f := range []string{"sdkit.env", "sdkit.local.env"} {
		b, err := os.ReadFile(filepath.Join(e.P.Dir(), f))
		if err != nil && !os.IsNotExist(err) {
			return ""
		}
		cfg = append(cfg, []byte(f+"\x00")...)
		cfg = append(cfg, b...)
	}
	p := keyParts{Kit: e.kitVersion(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Tree: tree, Cmd: cmd, Settings: sha(cfg)}
	for _, n := range strings.Split(e.Get("TEST_REUSE_ENV"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			p.Env = append(p.Env, n+"="+sha([]byte(e.Get(n))))
		}
	}
	return testKey(p)
}

func parseReuse(b []byte) reuseFile {
	var f reuseFile
	if json.Unmarshal(b, &f) != nil || f.Version != 1 {
		return reuseFile{Version: 1} // missing, corrupt or foreign: a miss, never an error
	}
	return f
}

func readReuse(path string) reuseFile {
	b, _ := os.ReadFile(path)
	return parseReuse(b)
}

func (f reuseFile) find(cmd string) *reuseRun {
	for i := range f.Runs {
		if f.Runs[i].Cmd == cmd {
			return &f.Runs[i]
		}
	}
	return nil
}

// resetReuse forgets the runs of a task that goes back to RED.
func (e *Env) resetReuse() {
	if e.reuseOn() {
		os.Remove(e.reusePath())
	}
}

// recordGreen writes what the GREEN run of cmd showed. pre is the key before the run: a run that changed the tree
// (generated files, snapshots) is not reusable. Failures here never change a decision.
func (e *Env) recordGreen(cmd, pre string, rc int, t0 time.Time) {
	if !e.reuseOn() {
		return
	}
	defer func() { _ = recover() }()
	logb, _ := os.ReadFile(filepath.Join(e.stateDir(), "last-test.log"))
	reusable := cleanPass(rc, string(logb)) && pre != "" && e.reuseKey(cmd) == pre
	_ = store.Update(e.reusePath(), func(old []byte) ([]byte, error) {
		f := parseReuse(old)
		attempt := 1
		if r := f.find(cmd); r != nil {
			attempt = r.Attempt + 1
		}
		run := reuseRun{Cmd: cmd, Phase: "green", RC: rc, Attempt: attempt, StartedAt: t0.UTC().Format(time.RFC3339),
			DurMs: time.Since(t0).Milliseconds(), Kit: e.kitVersion(), OS: runtime.GOOS + "/" + runtime.GOARCH, LogSha256: sha(logb)}
		if reusable {
			run.Key = pre
		}
		runs := f.Runs[:0:0]
		for _, r := range f.Runs {
			if r.Cmd != cmd {
				runs = append(runs, r)
			}
		}
		runs = append(runs, run)
		if len(runs) > reuseMaxRuns {
			runs = runs[len(runs)-reuseMaxRuns:]
		}
		return json.MarshalIndent(reuseFile{Version: 1, Runs: runs}, "", "  ")
	})
}

// Tests is `sdd tests [--fresh] -- <cmd>`: reuse the engine's green run of cmd when the key still matches, else run it
// (capped, as `sdkit capped` would). With TEST_REUSE off it only runs the command.
func (e *Env) Tests(fresh bool, args []string) int {
	if len(args) == 0 {
		return e.die("usage: tests [--fresh] -- <command>")
	}
	cmd := strings.Join(args, " ")
	if e.reuseOn() {
		var run *reuseRun
		if r := readReuse(e.reusePath()).find(cmd); r != nil {
			run = r
		}
		key := ""
		if !fresh && run != nil {
			key = e.reuseKey(cmd)
		}
		logb, _ := os.ReadFile(filepath.Join(e.stateDir(), "last-test.log"))
		hit, why := reuseDecision(run, key, time.Now(), e.reuseMaxAge(), fresh, sha(logb))
		if hit {
			e.printf("tests: reused PASS (key %.8s, run %s, %dms, cmd %s, source advance green)\n", run.Key, run.StartedAt, run.DurMs, run.Cmd)
			return 0
		}
		e.printf("tests: not reused (%s), running\n", why)
	}
	lines, _ := strconv.Atoi(e.Get("CAPPED_LINES"))
	out, rc, err := capped.Run(context.Background(), capped.Options{Root: e.Root, KitDir: e.P.KitDir, Lines: lines, Args: args})
	e.printf("%s", out)
	if err != nil {
		e.warnf("sdkit: %s\n", err)
	}
	return rc
}
