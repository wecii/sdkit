package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/wecii/sdkit/internal/cli"
	"github.com/wecii/sdkit/internal/envfile"
	"github.com/wecii/sdkit/internal/gitx"
	"github.com/wecii/sdkit/internal/pr"
	"github.com/wecii/sdkit/internal/project"
)

func init() { cli.Register("pr", runPR) }

const prUsage = `usage: sdkit pr open [--repo-dir D] [--check|--reuse|--update|--close BRANCH] "<title>" <description-file> [destination-branch]
       sdkit pr check [--base REF]
       sdkit pr comments [--repo-dir D] [BRANCH]   (all comments of the branch's PR; default: current branch)
       sdkit pr show [--repo-dir D] [--diff|--comments] <id>   (a PR by number: metadata + description, its diff, or its comments)
       sdkit pr comment [--repo-dir D] <id> <file>             (post the file as one comment on the PR)
       sdkit pr notes [--repo-dir D] <id>                      (review notes dir, next version and previous note of the PR)`

func runPR(args []string) int {
	if len(args) == 0 || (args[0] != "open" && args[0] != "check" && args[0] != "comments" && args[0] != "show" && args[0] != "comment" && args[0] != "notes") {
		fmt.Fprintln(os.Stderr, prUsage)
		return cli.ExitUsage
	}
	sub, args := args[0], args[1:]
	dir, _ := os.Getwd()
	end := func(err error) int {
		var e *pr.Error
		switch {
		case err == nil:
			return cli.ExitOK
		case errors.As(err, &e):
			if e.Msg != "" {
				fmt.Fprintln(os.Stderr, e.Msg)
			}
			return e.Code
		}
		fmt.Fprintln(os.Stderr, err)
		return cli.ExitFail
	}
	if sub == "check" {
		o := pr.CheckOptions{Dir: dir, Out: os.Stdout, Tool: prTool(dir)}
		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "--base":
				if i++; i >= len(args) {
					fmt.Fprintln(os.Stderr, prUsage)
					return cli.ExitUsage
				}
				o.Base = args[i]
			default:
				fmt.Fprintln(os.Stderr, prUsage)
				return cli.ExitUsage
			}
		}
		n, err := pr.Check(context.Background(), o)
		if err != nil {
			return end(err)
		}
		if n > 0 {
			return cli.ExitFail
		}
		return cli.ExitOK
	}
	r := &pr.Request{Mode: "create", Out: os.Stdout, Err: os.Stderr}
	check, what := false, ""
	var pos []string
	for i := 0; i < len(args); i++ {
		val := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--repo-dir":
			if dir = val(); dir == "" {
				fmt.Fprintln(os.Stderr, "--repo-dir needs a directory")
				return cli.ExitUsage
			}
		case "--reuse":
			r.Reuse = true
		case "--check":
			check = true
		case "--diff":
			what = "diff"
		case "--comments":
			what = "comments"
		case "--update":
			r.Mode = "update"
		case "--close":
			if r.CloseBranch = val(); r.CloseBranch == "" {
				fmt.Fprintln(os.Stderr, "--close needs a branch")
				return cli.ExitUsage
			}
			r.Mode = "close"
		default:
			pos = append(pos, args[i])
		}
	}
	top, err := gitx.Top(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot enter %s\n", dir)
		return cli.ExitUsage
	}
	s, p, _ := project.Load(top)
	r.Dir, r.Getenv = top, prGetenv(s, filepath.Join(p.Dir(), "sdkit.local.env"))
	r.Host = r.Getenv("PR_HOST")
	if v, ok := s.Raw("PR_HOST"); r.Host == "" && ok {
		r.Host = v
	}
	switch sub {
	case "show", "notes":
		if len(pos) != 1 {
			fmt.Fprintln(os.Stderr, prUsage)
			return cli.ExitUsage
		}
		if sub == "notes" {
			return end(pr.Notes(func(f string, a ...any) { fmt.Printf(f, a...) }, p.Dir(), pos[0]))
		}
		return end(r.Show(context.Background(), pos[0], what))
	case "comment":
		if len(pos) != 2 {
			fmt.Fprintln(os.Stderr, prUsage)
			return cli.ExitUsage
		}
		return end(r.PostComment(context.Background(), pos[0], pos[1]))
	}
	if sub == "comments" {
		branch := ""
		if len(pos) > 0 {
			branch = pos[0]
		}
		return end(r.Comments(context.Background(), branch))
	}
	if check {
		n, err := r.Check(context.Background())
		if err != nil {
			return end(err)
		}
		if n > 0 {
			fmt.Fprintln(os.Stderr, "Fill in the items above, then run the same command again. Nothing was committed or pushed.")
			return cli.ExitUsage
		}
		fmt.Fprintln(os.Stderr, "PR host ready.")
		return cli.ExitOK
	}
	if len(pos) < 2 {
		fmt.Fprintln(os.Stderr, prUsage)
		return cli.ExitUsage
	}
	r.Title, r.DescFile, r.Dest = pos[0], pos[1], r.Getenv("BASE_BRANCH")
	if len(pos) > 2 {
		r.Dest = pos[2]
	}
	if r.Dest == "" {
		r.Dest = "develop"
	}
	return end(r.Run(context.Background()))
}

// secret keys are read from the environment only, never from sdkit.env.
// prGetenv resolves a setting: the environment first, then (for the Bitbucket secrets) only the personal local file,
// never the committed sdkit.env; every other key comes from the merged settings.
func prGetenv(s *envfile.Settings, localFile string) func(string) string {
	personal := envfile.New()
	personal.Quiet = true // project.Load already reported bad lines
	_ = personal.LoadFile(localFile)
	return func(k string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		if secret(k) {
			return personal.String(k)
		}
		return s.String(k)
	}
}

func secret(k string) bool { return k == "BITBUCKET_TOKEN" || k == "BITBUCKET_EMAIL" }

// prTool finds the sdkit command of that name, so `pr check` can run it.
func prTool(dir string) func(string) []string {
	return func(name string) []string {
		for _, n := range cli.Names() {
			if n == name {
				if self, err := exec.LookPath(os.Args[0]); err == nil {
					return []string{self, name}
				}
			}
		}
		return nil
	}
}
