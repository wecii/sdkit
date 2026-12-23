package pr

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/wecii/sdkit/internal/proc"
)

// Show, PostComment and the notes helpers serve the pr-review skill: they address a PR by id (not by branch),
// so a reviewer can start from the number a colleague gives.

var reID = regexp.MustCompile(`^[0-9]{1,9}$`)

// ValidID rejects anything but a PR number; it is also a path component of the notes directory.
func ValidID(id string) bool { return reID.MatchString(id) }

// Meta is what the review needs to know about a PR; the head sha is what makes a re-review incremental.
type Meta struct {
	ID                       string
	Title, Author, State     string
	Source, Destination, URL string
	Head, Body               string
}

func (m Meta) print(r *Request) {
	fmt.Fprintf(r.Out, "id: %s\ntitle: %s\nauthor: %s\nstate: %s\nsource: %s\ndestination: %s\nhead: %s\nurl: %s\n\n--- description ---\n%s\n",
		m.ID, oneLine(m.Title), oneLine(m.Author), m.State, m.Source, m.Destination, m.Head, m.URL, strings.TrimSpace(m.Body))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cliSpec names the CLI calls of a host; %s is the PR id.
type cliSpec struct {
	bin             string
	meta, diff, com []string
	post            func(id, text string) []string
}

func (r *Request) cliFor(host string) cliSpec {
	if host == "gitlab" {
		return cliSpec{"glab", []string{"mr", "view", "%s", "--output", "json"}, []string{"mr", "diff", "%s"}, []string{"mr", "view", "%s", "--comments"},
			func(id, text string) []string { return []string{"mr", "note", id, "-m", text} }}
	}
	return cliSpec{"gh", []string{"pr", "view", "%s", "--json", "number,title,author,state,headRefName,baseRefName,headRefOid,url,body"},
		[]string{"pr", "diff", "%s"}, []string{"pr", "view", "%s", "--comments"}, nil}
}

func fill(args []string, id string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.ReplaceAll(a, "%s", id)
	}
	return out
}

// runCLI runs gh/glab and returns stdout; a failure carries the CLI's exit code.
func (r *Request) runCLI(ctx context.Context, bin string, args ...string) (string, error) {
	if _, err := proc.LookPath(bin); err != nil {
		return "", fail(2, "PR_HOST needs the %s CLI", bin)
	}
	res, err := r.run(ctx, bin, args...)
	if err != nil {
		return "", fail(1, "%s: %v", bin, err)
	}
	if res.Code != 0 {
		fmt.Fprint(r.Err, res.Stderr)
		return "", &Error{res.Code, ""}
	}
	return res.Stdout, nil
}

// Show prints a PR by id: what = "" is the metadata and description, "diff" the unified diff, "comments" every comment.
func (r *Request) Show(ctx context.Context, id, what string) error {
	if !ValidID(id) {
		return fail(2, "%q is not a PR number", id)
	}
	host, err := r.ResolveHost()
	if err != nil {
		return err
	}
	if host == "bitbucket" {
		return r.bitbucketShow(ctx, id, what)
	}
	c := r.cliFor(host)
	switch what {
	case "diff", "comments":
		a := c.diff
		if what == "comments" {
			a = c.com
		}
		out, err := r.runCLI(ctx, c.bin, fill(a, id)...)
		fmt.Fprint(r.Out, out)
		return err
	}
	out, err := r.runCLI(ctx, c.bin, fill(c.meta, id)...)
	if err != nil {
		return err
	}
	m, err := parseCLIMeta(host, id, out)
	if err != nil {
		return fail(1, "unreadable %s output: %v", c.bin, err)
	}
	m.print(r)
	return nil
}

// parseCLIMeta maps gh and glab JSON onto Meta.
func parseCLIMeta(host, id, out string) (Meta, error) {
	if host == "gitlab" {
		var v struct {
			Title, State, Description, SHA string
			SourceBranch                   string `json:"source_branch"`
			TargetBranch                   string `json:"target_branch"`
			WebURL                         string `json:"web_url"`
			Author                         struct{ Username string }
		}
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			return Meta{}, err
		}
		return Meta{id, v.Title, v.Author.Username, v.State, v.SourceBranch, v.TargetBranch, v.WebURL, v.SHA, v.Description}, nil
	}
	var v struct {
		Title, State, Body, URL string
		HeadRefName             string
		BaseRefName             string
		HeadRefOid              string
		Author                  struct{ Login string }
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return Meta{}, err
	}
	return Meta{id, v.Title, v.Author.Login, v.State, v.HeadRefName, v.BaseRefName, v.URL, v.HeadRefOid, v.Body}, nil
}

// PostComment adds one comment (the file's content) to the PR and prints where it landed.
func (r *Request) PostComment(ctx context.Context, id, file string) error {
	if !ValidID(id) {
		return fail(2, "%q is not a PR number", id)
	}
	text, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(text)) == "" {
		return fail(2, "comment file missing or empty: %s", file)
	}
	host, err := r.ResolveHost()
	if err != nil {
		return err
	}
	if host == "bitbucket" {
		return r.bitbucketPost(ctx, id, string(text))
	}
	var args []string
	bin := "gh"
	if host == "gitlab" {
		bin, args = "glab", r.cliFor(host).post(id, string(text))
	} else {
		args = []string{"pr", "comment", id, "--body-file", file}
	}
	out, err := r.runCLI(ctx, bin, args...)
	fmt.Fprint(r.Out, out)
	return err
}

func (r *Request) bbGet(ctx context.Context) (func(string) ([]byte, error), string, credentials, error) {
	c, base, err := r.auth()
	if err != nil {
		return nil, "", c, err
	}
	return func(url string) ([]byte, error) {
		code, b, err := r.call(ctx, c, "GET", url, nil)
		if err != nil {
			return nil, fail(1, "%v", err)
		}
		if code >= 400 || code == 0 {
			return nil, fail(1, "HTTP %d: %s", code, trunc(b))
		}
		return b, nil
	}, base, c, nil
}

func (r *Request) bitbucketShow(ctx context.Context, id, what string) error {
	get, base, _, err := r.bbGet(ctx)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(id)
	switch what {
	case "comments":
		return r.bitbucketPrintComments(get, base, n)
	case "diff":
		b, err := get(fmt.Sprintf("%s/%s/diff", base, id))
		fmt.Fprint(r.Out, string(b))
		return err
	}
	b, err := get(fmt.Sprintf("%s/%s", base, id))
	if err != nil {
		return err
	}
	var v struct {
		Title, State, Description string
		Author                    struct {
			Display string `json:"display_name"`
		}
		Source struct {
			Branch struct{ Name string }
			Commit struct{ Hash string }
		}
		Destination struct{ Branch struct{ Name string } }
		Links       struct{ HTML struct{ Href string } }
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return fail(1, "unreadable PR: %v", err)
	}
	Meta{id, v.Title, v.Author.Display, v.State, v.Source.Branch.Name, v.Destination.Branch.Name, v.Links.HTML.Href, v.Source.Commit.Hash, v.Description}.print(r)
	return nil
}

func (r *Request) bitbucketPost(ctx context.Context, id, text string) error {
	_, base, c, err := r.bbGet(ctx)
	if err != nil {
		return err
	}
	code, b, err := r.call(ctx, c, "POST", fmt.Sprintf("%s/%s/comments", base, id), map[string]any{"content": map[string]string{"raw": text}})
	if err != nil {
		return fail(1, "%v", err)
	}
	if code >= 400 || code == 0 {
		return fail(1, "HTTP %d: %s", code, trunc(b))
	}
	var v struct {
		Links struct{ HTML struct{ Href string } }
	}
	_ = json.Unmarshal(b, &v)
	fmt.Fprintln(r.Out, "commented: "+v.Links.HTML.Href)
	return nil
}

var reNote = regexp.MustCompile(`^v([0-9]+)\.md$`)

// NextVersion is one more than the highest vN.md among names (gaps and foreign files do not matter), and
// the name of that highest note ("" when there is none).
func NextVersion(names []string) (int, string) {
	max, last := 0, ""
	for _, n := range names {
		if m := reNote.FindStringSubmatch(n); m != nil {
			if v, _ := strconv.Atoi(m[1]); v > max {
				max, last = v, n
			}
		}
	}
	return max + 1, last
}

// Notes reports where the review notes of PR id live and which version comes next.
func Notes(w func(string, ...any), projectDir, id string) error {
	if !ValidID(id) {
		return fail(2, "%q is not a PR number", id)
	}
	dir := filepath.Join(projectDir, "work", "pr-review", id)
	var names []string
	if es, err := os.ReadDir(dir); err == nil {
		for _, e := range es {
			names = append(names, e.Name())
		}
	}
	next, last := NextVersion(names)
	prev := "none"
	if last != "" {
		prev = filepath.Join(dir, last)
	}
	w("dir: %s\nnext: v%d\nprevious: %s\n", dir, next, prev)
	return nil
}
