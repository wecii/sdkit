package sdd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/wecii/sdkit/internal/gitx"
)

// SyncSpecs is `sdkit sdd specs-sync`, run by the spec-driven-dev skill before it reads anything: when SPECS_DIR exists and is a
// git submodule, it is moved to the newest commit of its remote branch. A directory that is not a submodule, or is missing, is
// left alone. It never fails the workflow (offline, local changes in the submodule): it says what happened and returns 0.
func (e *Env) SyncSpecs() int {
	sp := e.specsDir()
	if fi, err := os.Stat(filepath.Join(e.Root, sp)); err != nil || !fi.IsDir() {
		return 0
	}
	stage, err := gitx.Run(e.Root, "ls-files", "-s", "--", sp)
	if err != nil || !strings.HasPrefix(stage, "160000") { // 160000 is the mode of a submodule entry
		return 0
	}
	before := gitx.RevParse(filepath.Join(e.Root, sp), "HEAD")
	if _, err := gitx.Run(e.Root, "submodule", "update", "--init", "--remote", "--", sp); err != nil {
		e.warnf("specs-sync: %s/ was not updated (%s); continuing with the checked-out revision.\n", sp, strings.ReplaceAll(err.Error(), "\n", " "))
		return 0
	}
	after := gitx.RevParse(filepath.Join(e.Root, sp), "HEAD")
	if before == after {
		e.printf("%s/ is up to date (%s)\n", sp, short(after))
		return 0
	}
	e.printf("%s/ updated %s -> %s (the submodule pointer shows as modified; commit it only if the task needs the new specs pinned)\n", sp, short(before), short(after))
	return 0
}
