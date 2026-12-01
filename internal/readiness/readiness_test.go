package readiness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerdict(t *testing.T) {
	d := func(need, state string) Dimension { return Dimension{Name: "x", Need: need, State: state, Note: "n"} }
	for _, c := range []struct {
		name string
		dims []Dimension
		want string
	}{
		{"all covered", []Dimension{d("core", "COVERED"), d("minor", "COVERED")}, Ready},
		{"minor thin is left to the gap round", []Dimension{d("core", "COVERED"), d("minor", "THIN")}, Ready},
		{"minor missing", []Dimension{d("core", "COVERED"), d("minor", "MISSING")}, Thin},
		{"core thin", []Dimension{d("core", "THIN"), d("minor", "COVERED")}, Thin},
		{"core missing wins over thin", []Dimension{d("core", "THIN"), d("core", "MISSING")}, Insufficient},
	} {
		if got := Verdict(c.dims); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestParse(t *testing.T) {
	text := "NATURE: new-capability | a login flow\n" +
		"- goal | core | COVERED | 1 | \n" +
		"- errors | core | MISSING | - | say what happens on a wrong password\n" +
		"- nfr | minor | THIN | 4 |\n" +
		"- goal | core | COVERED | 1 |\n" +
		"- a prose bullet that is not a dimension\n" +
		"VERDICT: READY\n"
	nature, dims, problems := Parse(text)
	if nature != "new-capability | a login flow" || len(dims) != 4 || len(problems) != 2 {
		t.Fatalf("%q %d %v", nature, len(dims), problems)
	}
	if _, _, p := Parse("- goal | core | COVERED | 1 |\n"); len(p) != 1 || !strings.Contains(p[0], "NATURE") {
		t.Fatalf("a nature is required: %v", p)
	}
	if rep := Report(nature, dims[:2], nil); !strings.Contains(rep, "VERDICT: INSUFFICIENT") || !strings.Contains(rep, "blocks the gap round") {
		t.Fatalf("%s", rep)
	}
}

func TestRecordAndGate(t *testing.T) {
	root := t.TempDir()
	pre := filepath.Join(root, "prespec")
	_ = os.MkdirAll(pre, 0o755)
	write := func(c string) { _ = os.WriteFile(filepath.Join(pre, "x.md"), []byte(c), 0o644) }
	gate := func() (string, bool) { return Gate(root, ".sdkit", "prespec", "x") }
	// a pre-spec directory is hashed over its markdown files: editing one of them makes the record stale
	_ = os.MkdirAll(filepath.Join(pre, "d", "sub"), 0o755)
	dw := func(c string) { _ = os.WriteFile(filepath.Join(pre, "d", "sub", "a.md"), []byte(c), 0o644) }
	if SHA(root, "prespec", "d") != "" {
		t.Fatal("a directory without markdown is no pre-spec")
	}
	dw("1")
	h1 := SHA(root, "prespec", "d")
	dw("2")
	if h1 == "" || h1 == SHA(root, "prespec", "d") {
		t.Fatal("an edit inside the pre-spec directory must change the hash")
	}
	write("one")
	if a, h := gate(); a == "" || h {
		t.Fatalf("no record: the role runs first, no person needed: %q %v", a, h)
	}
	if Override(root, ".sdkit", "prespec", "x", "me") == nil {
		t.Fatal("nothing to override before an answer")
	}
	_ = Store(root, ".sdkit", "prespec", "x", Insufficient)
	if a, h := gate(); a == "" || !h {
		t.Fatalf("insufficient waits for the analyst: %q %v", a, h)
	}
	if err := Override(root, ".sdkit", "prespec", "x", "me"); err != nil {
		t.Fatal(err)
	}
	if a, _ := gate(); a != "" {
		t.Fatalf("an override lets the gap round start: %q", a)
	}
	write("two") // the pre-spec changed: the record is stale and the role runs again
	if a, h := gate(); a == "" || h {
		t.Fatalf("stale: %q %v", a, h)
	}
	_ = Store(root, ".sdkit", "prespec", "x", Ready)
	if a, _ := gate(); a != "" {
		t.Fatalf("ready goes on: %q", a)
	}
	if Override(root, ".sdkit", "prespec", "x", "me") == nil {
		t.Fatal("a READY pre-spec has nothing to override")
	}
}
