package pr

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestHostAndAuth(t *testing.T) {
	for o, w := range map[string]string{"git@github.com:a/b.git": "github", "https://u:p@bitbucket.org/a/b": "bitbucket", "https://gitlab.x.io/a/b": "gitlab", "ssh://h.corp:22/a": "", "git@ssh.bitbucket.org:ws/r.git": "bitbucket", "ssh://git@ssh.bitbucket.org/ws/r": "bitbucket", "git@bitbucket.org:ws/r": "bitbucket", "https://x@bitbucket.org/ws/r.git": "bitbucket", "git@notbitbucket.org:ws/r.git": "", "https://evil.example/bitbucket.org/ws/r": ""} {
		if g, _ := Detect(o, "", ""); g != w {
			t.Errorf("%s: %q", o, g)
		}
	}
	var got string
	s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header.Get("Authorization") }))
	defer s.Close()
	for tok, w := range map[string]string{"ATCTT1": "Bearer ATCTT1", "pw": "Basic YUBiLmM6cHc="} {
		(&Request{Getenv: func(string) string { return s.URL }}).checkCredentials(context.Background(), "a/b", tok, "a@b.c")
		b, _ := json.Marshal(CreateBody("T", "feat", "main", "D"))
		if got != w || string(b) != `{"close_source_branch":true,"description":"D","destination":{"branch":{"name":"main"}},"source":{"branch":{"name":"feat"}},"title":"T"}` {
			t.Errorf("%s %s", got, b)
		}
	}
}

func TestRepoSlug(t *testing.T) {
	for o, w := range map[string]string{
		"https://bitbucket.org/ws/repo.git":      "ws/repo",
		"https://u@bitbucket.org/ws/repo":        "ws/repo",
		"git@bitbucket.org:ws/repo.git":          "ws/repo",
		"git@ssh.bitbucket.org:ws/repo.git":      "ws/repo",
		"git@ssh.bitbucket.org:ws/repo":          "ws/repo",
		"ssh://git@ssh.bitbucket.org/ws/repo":    "ws/repo",
		"https://bitbucket.org/ws/repo":          "ws/repo",
		"git@notbitbucket.org:ws/repo.git":       "",
		"ssh://git@bitbucket.org/ws/repo.git":    "ws/repo",
		"ssh://git@bitbucket.org:22/ws/repo.git": "ws/repo",
		"https://github.com/ws/repo.git":         "",
	} {
		g := ""
		if m := reRepo.FindStringSubmatch(o); m != nil {
			g = m[1]
		}
		if g != w {
			t.Errorf("%s: %q", o, g)
		}
	}
}

// Comments span several pages, replies and inline notes are labelled, deleted ones are dropped.
func TestBitbucketComments(t *testing.T) {
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repositories/a/b/pullrequests":
			_, _ = w.Write([]byte(`{"values":[{"id":7}]}`))
		case r.URL.Query().Get("page") == "2":
			_, _ = w.Write([]byte(`{"values":[{"id":3,"content":{"raw":"second page"},"user":{"display_name":"Lead"},"parent":{"id":1}}]}`))
		default:
			_, _ = w.Write([]byte(`{"values":[{"id":1,"content":{"raw":"fix this"},"user":{"display_name":"Lead"},"inline":{"path":"spec.md","to":12}},{"id":2,"deleted":true,"content":{"raw":"gone"}}],"next":"` + s.URL + `/repositories/a/b/pullrequests/7/comments?page=2"}`))
		}
	}))
	defer s.Close()
	dir := t.TempDir()
	for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://bitbucket.org/a/b.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, a...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", a, out)
		}
	}
	var out bytes.Buffer
	env := map[string]string{"PR_API_BASE": s.URL, "BITBUCKET_TOKEN": "ATCTT1"}
	r := &Request{Dir: dir, Host: "bitbucket", Out: &out, Getenv: func(k string) string { return env[k] }}
	if err := r.Comments(context.Background(), "feat"); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, w := range []string{"#1 Lead", "[spec.md:12]", "fix this", "#3 Lead", "(reply to #1)", "second page"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
	if strings.Contains(got, "gone") {
		t.Errorf("deleted comment shown: %s", got)
	}
}

// A review note is vN.md; the next version follows the highest one, whatever gaps or stray files exist, and the PR id is a path component.
func TestReviewNotes(t *testing.T) {
	for _, c := range []struct {
		names []string
		next  int
		last  string
	}{
		{nil, 1, ""},
		{[]string{"v1.md", "v2.md"}, 3, "v2.md"},
		{[]string{"v1.md", "v10.md", "v9.md", "notes.txt", "v3.md.bak"}, 11, "v10.md"},
	} {
		if n, l := NextVersion(c.names); n != c.next || l != c.last {
			t.Errorf("%v: got v%d %q", c.names, n, l)
		}
	}
	for id, ok := range map[string]bool{"42": true, "": false, "../x": false, "4 2": false, "1234567890": false} {
		if ValidID(id) != ok {
			t.Errorf("ValidID(%q) should be %v", id, ok)
		}
	}
}
