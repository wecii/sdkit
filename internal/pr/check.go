package pr

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wecii/sdkit/internal/gitx"
	"github.com/wecii/sdkit/internal/proc"
)

// CheckOptions is `sdkit pr check`: cheap checks of the files a branch changed.
type CheckOptions struct {
	Dir, Base string
	// Tool resolves a helper (audit) to an argv, or nil when absent.
	Tool func(name string) []string
	Out  io.Writer
}

// Check runs two steps: every changed *.json is valid, and the shipped enforcement passes (audit policy).
// It returns the number of failed steps.
func Check(ctx context.Context, o CheckOptions) (int, error) {
	top, err := gitx.Top(o.Dir)
	if err != nil {
		return 0, fail(2, "pr-check needs a git repository")
	}
	base := o.Base
	if base == "" {
		for _, c := range []string{"origin/main", "origin/master", "main", "master", "HEAD"} {
			if gitx.RevParse(top, c) != "" {
				base = c
				break
			}
		}
	}
	mb, err := gitx.MergeBase(top, base, "HEAD")
	if err != nil {
		mb = "HEAD"
	}
	files, _ := gitx.ChangedFiles(top, mb, true)
	seen := map[string]bool{}
	var js []string
	for _, f := range files {
		if seen[f] {
			continue
		}
		seen[f] = true
		if _, err := os.Stat(filepath.Join(top, f)); err != nil {
			continue
		}
		if filepath.Ext(f) == ".json" {
			js = append(js, f)
		}
	}
	fails, start := 0, time.Now()
	step := func(label string, f func() (string, bool)) {
		s := time.Now()
		log, ok := f()
		el := int(time.Since(s).Seconds())
		if ok {
			fmt.Fprintf(o.Out, "ok    %s (%ds)\n", label, el)
			return
		}
		fails++
		fmt.Fprintf(o.Out, "FAIL  %s (%ds)\n", label, el)
		lines := gitx.Lines(log)
		if len(lines) > 15 {
			lines = lines[len(lines)-15:]
		}
		for _, l := range lines {
			fmt.Fprintln(o.Out, "      "+l)
		}
	}
	step(fmt.Sprintf("json (%d files)", len(js)), func() (string, bool) {
		var bad []string
		for _, f := range js {
			if b, err := os.ReadFile(filepath.Join(top, f)); err != nil || !json.Valid(b) {
				bad = append(bad, f)
			}
		}
		return strings.Join(bad, "\n"), len(bad) == 0
	})
	if argv := o.Tool("audit"); argv != nil {
		step("shipped enforcement (audit policy)", func() (string, bool) {
			res, err := proc.Run(ctx, top, nil, argv[0], append(argv[1:], "policy")...)
			return res.Stdout + res.Stderr, err == nil && res.Code == 0
		})
	}
	res := "green"
	if fails > 0 {
		res = fmt.Sprintf("%d step(s) FAILED", fails)
	}
	fmt.Fprintf(o.Out, "pr-check: %s, %ds total\n", res, int(time.Since(start).Seconds()))
	return fails, nil
}
