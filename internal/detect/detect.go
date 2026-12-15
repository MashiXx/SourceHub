// Package detect finds the working-copy root and VCS kind for a folder.
package detect

import (
	"os"
	"path/filepath"

	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
)

// ErrNotRepo is returned when no .git or .svn is found in path or any parent.
var ErrNotRepo = apperr.New("not_repo")

// Result describes the nearest working copy containing a path.
type Result struct {
	Root      string
	Kind      vcs.Kind
	Ambiguous bool // .git and .svn both present in Root; Kind is git
}

// Detect walks up from path looking for .git (dir or file) or .svn (dir).
// The nearest match wins.
func Detect(path string) (Result, error) {
	dir, err := filepath.Abs(path)
	if err != nil {
		return Result{}, err
	}
	dir = filepath.Clean(dir)
	for {
		hasGit := exists(filepath.Join(dir, ".git"), false)
		hasSVN := exists(filepath.Join(dir, ".svn"), true)
		switch {
		case hasGit:
			return Result{Root: dir, Kind: vcs.KindGit, Ambiguous: hasSVN}, nil
		case hasSVN:
			return Result{Root: dir, Kind: vcs.KindSVN}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Result{}, apperr.New("not_repo", "path", path)
		}
		dir = parent
	}
}

func exists(p string, mustBeDir bool) bool {
	fi, err := os.Stat(p)
	if err != nil {
		return false
	}
	return !mustBeDir || fi.IsDir()
}
