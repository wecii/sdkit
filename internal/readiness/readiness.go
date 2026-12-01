// Package readiness judges whether a pre-spec is the right kind of document, and deep enough, for the work it describes. It
// runs before the gap round: gaps ask what is open inside a usable document, this asks whether the document is usable at all.
// The `prespec-readiness` role answers one line per dimension; the verdict is computed here, never taken from the role.
package readiness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Verdicts. READY goes on to the gap round; the other two stop until the analyst completes the pre-spec or overrides.
const (
	Ready        = "READY"
	Thin         = "THIN"
	Insufficient = "INSUFFICIENT"
)

// Dimension is one line of the role's answer.
type Dimension struct {
	Name, Need, State, Where, Note string
}

var (
	reNature = regexp.MustCompile(`^[ \t]*NATURE:[ \t]*(.+)$`)
	reDim    = regexp.MustCompile(`^[ \t]*-[ \t]+([a-z][a-z0-9-]*)[ \t]*\|[ \t]*(core|minor)[ \t]*\|[ \t]*(COVERED|THIN|MISSING)[ \t]*\|(.*)$`)
)

// Parse reads the role's answer: the nature of the work, the dimensions, and the problems that make the answer unusable
// (no nature, no dimension, a duplicate, a THIN or MISSING dimension that does not say what to add). Other lines are ignored.
func Parse(text string) (nature string, dims []Dimension, problems []string) {
	seen := map[string]bool{}
	for n, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if m := reNature.FindStringSubmatch(l); m != nil && nature == "" {
			nature = strings.TrimSpace(m[1])
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(l), "- ") {
			continue
		}
		m := reDim.FindStringSubmatch(l)
		if m == nil {
			continue // a bullet that is not a dimension line (prose)
		}
		p := strings.Split(m[4], "|")
		d := Dimension{Name: m[1], Need: m[2], State: m[3], Where: "-"}
		if len(p) >= 1 {
			d.Where = strings.TrimSpace(p[0])
		}
		if len(p) >= 2 {
			d.Note = strings.TrimSpace(strings.Join(p[1:], "|"))
		}
		if seen[d.Name] {
			problems = append(problems, fmt.Sprintf("line %d: %s: duplicate dimension", n+1, d.Name))
		}
		seen[d.Name] = true
		if d.State != "COVERED" && d.Note == "" {
			problems = append(problems, d.Name+": a "+d.State+" dimension must say what to add")
		}
		dims = append(dims, d)
	}
	if nature == "" {
		problems = append(problems, "no 'NATURE: <kind> | <reason>' line")
	}
	if len(dims) == 0 {
		problems = append(problems, "no dimension lines")
	}
	return nature, dims, problems
}

// Verdict is decided by the dimensions alone: a core dimension that is missing makes the document insufficient; a core one that is
// thin, or a minor one that is missing, makes it thin. A minor dimension that is merely thin is left to the gap round.
func Verdict(dims []Dimension) string {
	v := Ready
	for _, d := range dims {
		switch {
		case d.Need == "core" && d.State == "MISSING":
			return Insufficient
		case d.Need == "core" && d.State == "THIN", d.Need == "minor" && d.State == "MISSING":
			v = Thin
		}
	}
	return v
}

// Report is the text the analyst reads: one line per dimension that is not covered, then the verdict.
func Report(nature string, dims []Dimension, problems []string) string {
	var b strings.Builder
	v := Verdict(dims)
	fmt.Fprintf(&b, "readiness: %s\n", nature)
	cov := 0
	for _, d := range dims {
		if d.State == "COVERED" {
			cov++
			continue
		}
		fmt.Fprintf(&b, "%s %s (%s) %s (%s): %s\n", d.Name, d.State, d.Need, d.Note, d.Where, hint(d))
	}
	fmt.Fprintf(&b, "%d of %d dimensions covered\n", cov, len(dims))
	for _, p := range problems {
		fmt.Fprintln(&b, "problem: "+p)
	}
	if len(problems) == 0 {
		fmt.Fprintf(&b, "VERDICT: %s", v)
	}
	return strings.TrimRight(b.String(), "\n")
}

func hint(d Dimension) string {
	if d.Need == "core" && d.State == "MISSING" {
		return "blocks the gap round"
	}
	if d.Need == "core" || d.State == "MISSING" {
		return "weakens the gap round"
	}
	return "the gap round will ask"
}

// Record is what is kept per spec id so `sdkit spec next` knows where the pre-spec stands. SHA is the pre-spec's content hash: an
// edited pre-spec makes the record stale and the role runs again. Override is the analyst's explicit decision to go on anyway.
type Record struct {
	Verdict    string `json:"verdict"`
	SHA        string `json:"prespec_sha"`
	Override   bool   `json:"override"`
	OverrideBy string `json:"override_by,omitempty"`
	At         string `json:"at"`
}

func path(root, kit, id string) string {
	return filepath.Join(root, kit, "work", "readiness", id+".json")
}

// SHA hashes the pre-spec: the file <id>.md, or every markdown file under the directory <id>/ (names and content, in path order);
// empty when neither exists.
func SHA(root, prespecDir, id string) string {
	base := filepath.Join(root, filepath.FromSlash(prespecDir))
	h := sha256.New()
	if b, err := os.ReadFile(filepath.Join(base, id+".md")); err == nil {
		h.Write(b)
		return hex.EncodeToString(h.Sum(nil))
	}
	dir := filepath.Join(base, id)
	found := false
	// WalkDir visits in lexical order, so the hash does not depend on the file system
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		found = true
		h.Write([]byte(filepath.ToSlash(rel) + "\x00"))
		h.Write(b)
		return nil
	})
	if !found {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Load returns the record for id and whether it is current (it exists and the pre-spec has not changed since).
func Load(root, kit, prespecDir, id string) (Record, bool) {
	var r Record
	b, err := os.ReadFile(path(root, kit, id))
	if err != nil || json.Unmarshal(b, &r) != nil {
		return Record{}, false
	}
	return r, r.SHA == SHA(root, prespecDir, id)
}

func save(root, kit, id string, r Record) error {
	p := path(root, kit, id)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	r.At = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// Store keeps the verdict of a fresh role answer (an earlier override does not survive a new answer).
func Store(root, kit, prespecDir, id, verdict string) error {
	return save(root, kit, id, Record{Verdict: verdict, SHA: SHA(root, prespecDir, id)})
}

// Override records the analyst's decision to go on with a pre-spec the role found thin or insufficient. It refuses when there is
// no current record or nothing to override.
func Override(root, kit, prespecDir, id, by string) error {
	r, cur := Load(root, kit, prespecDir, id)
	switch {
	case r.Verdict == "":
		return fmt.Errorf("no readiness answer recorded for %s (run the prespec-readiness role first)", id)
	case !cur:
		return fmt.Errorf("the pre-spec of %s changed since the last readiness answer; run the role again", id)
	case r.Verdict == Ready:
		return fmt.Errorf("%s is READY; there is nothing to override", id)
	}
	r.Override, r.OverrideBy = true, by
	return save(root, kit, id, r)
}

// Gate says what `sdkit spec next` should do about the pre-spec before the gap round: "" goes on, otherwise the action and
// whether a person must act.
func Gate(root, kit, prespecDir, id string) (action string, human bool) {
	r, cur := Load(root, kit, prespecDir, id)
	switch {
	case !cur:
		return fmt.Sprintf("measure the pre-spec first: run the prespec-readiness role (fresh subagent, light tier) on it, save its answer and run sdkit prespec readiness <file> %s", id), false
	case r.Verdict == Ready || r.Override:
		return "", false
	}
	return fmt.Sprintf("the pre-spec is %s for the work it describes: show the analyst the missing dimensions; they complete the pre-spec (then the role runs again) or go on anyway (sdkit prespec readiness --override %s, only after their explicit yes)", r.Verdict, id), true
}
