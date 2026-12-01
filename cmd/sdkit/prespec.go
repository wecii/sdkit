package main

import (
	"fmt"
	"os"

	"github.com/wecii/sdkit/internal/cli"
	"github.com/wecii/sdkit/internal/project"
	"github.com/wecii/sdkit/internal/readiness"
	"github.com/wecii/sdkit/internal/setup"
)

func init() { cli.Register("prespec", runPrespec) }

// Usage: sdkit prespec check <name> | gaps <role-answer-file> | readiness <role-answer-file> [<id>] | readiness --override <id>
func runPrespec(args []string) int {
	if len(args) == 2 && args[0] == "gaps" && args[1] != "" {
		if !setup.PrespecGaps(args[1], func(s string) { fmt.Println(s) }) {
			return cli.ExitFail
		}
		return cli.ExitOK
	}
	if len(args) >= 2 && len(args) <= 3 && args[0] == "readiness" && args[1] != "" {
		return runReadiness(args[1:])
	}
	if len(args) != 2 || args[0] != "check" || args[1] == "" {
		fmt.Fprintln(os.Stderr, "usage: sdkit prespec check <name> | gaps <role-answer-file> | readiness <role-answer-file> [<id>] | readiness --override <id>")
		return cli.ExitUsage
	}
	wd, _ := os.Getwd()
	return setup.PrespecCheck(wd, args[1],
		func(s string) { fmt.Println(s) },
		func(s string) { fmt.Fprintln(os.Stderr, s) })
}

// runReadiness prints the verdict of the prespec-readiness answer (exit 0 only for READY); with an id it also records the verdict,
// and --override records the analyst's decision to go on with a THIN or INSUFFICIENT pre-spec.
func runReadiness(args []string) int {
	wd, _ := os.Getwd()
	root, err := project.Root(wd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "prespec: not in a git repository")
		return cli.ExitFail
	}
	s, p, _ := project.Load(root)
	pdir := s.String("PRESPEC_DIR")
	if pdir == "" {
		pdir = "prespec"
	}
	if args[0] == "--override" {
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: sdkit prespec readiness --override <id>")
			return cli.ExitUsage
		}
		by := s.String("JIRA_USER")
		if by == "" {
			by = "analyst"
		}
		if err := readiness.Override(root, p.KitDir, pdir, args[1], by); err != nil {
			fmt.Fprintln(os.Stderr, "prespec: "+err.Error())
			return cli.ExitFail
		}
		fmt.Println("readiness: override recorded for " + args[1])
		return cli.ExitOK
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "prespec: cannot read "+args[0])
		return cli.ExitFail
	}
	nature, dims, problems := readiness.Parse(string(b))
	fmt.Println(readiness.Report(nature, dims, problems))
	if len(problems) > 0 {
		return cli.ExitFail
	}
	v := readiness.Verdict(dims)
	if len(args) == 2 {
		if err := readiness.Store(root, p.KitDir, pdir, args[1], v); err != nil {
			fmt.Fprintln(os.Stderr, "prespec: "+err.Error())
			return cli.ExitFail
		}
	}
	if v != readiness.Ready {
		return cli.ExitFail
	}
	return cli.ExitOK
}
