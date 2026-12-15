// Package watch reports debounced file-system changes in a working tree.
package watch

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxWait bounds how long a burst of continuous changes can postpone onChange.
const maxWait = 2 * time.Second

// event is one raw notification from a platform backend.
type event struct {
	path     string // absolute path
	write    bool   // content/mtime modification (not create/remove/rename)
	overflow bool   // events were lost; treat as "something changed"
	err      error  // the backend stopped watching (e.g. the directory vanished)
}

// source is one watched directory plus the rules that filter its events.
type source struct {
	dir    string            // watched directory (recursively)
	gitDir string            // events under gitDir get the .git filter
	ignore func(string) bool // may be nil; only applied outside gitDir
}

// Watch watches root (recursively) and calls onChange once changes have been
// quiet for debounce, or at most maxWait after the first unreported change.
// refs is true when anything in the batch may have moved HEAD or refs (.git/HEAD,
// refs/**, packed-refs, FETCH_HEAD, ORIG_HEAD, MERGE_HEAD, ... or lost events)
// and false for working-tree/index-only changes.
// Directories for which ignore returns true are skipped (ignore may be nil);
// any node_modules directory is always skipped. Inside .git only top-level
// files and refs/** count; *.lock files are ignored. When root/.git is a
// "gitdir:" file (worktree, submodule) the referenced git dir and its common
// dir are watched with the same .git rules. Watch blocks until ctx is done and
// then returns nil; it returns an error if root cannot be watched or if a
// backend stops watching while ctx is still live.
func Watch(ctx context.Context, root string, ignore func(dir string) bool, debounce time.Duration, onChange func(refs bool)) error {
	root = filepath.Clean(root)
	sources := []*source{{dir: root, gitDir: filepath.Join(root, ".git"), ignore: ignore}}
	for _, gd := range linkedGitDirs(root) {
		sources = append(sources, &source{dir: gd, gitDir: gd})
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type tagged struct {
		src *source
		ev  event
	}
	events := make(chan tagged, 256)
	var dones []<-chan struct{}
	defer func() {
		cancel()
		for _, d := range dones {
			<-d
		}
	}()
	for i, s := range sources {
		ch := make(chan event, 64)
		done, err := startDir(ctx, s.dir, s.wantDir, ch)
		if err != nil {
			if i == 0 {
				return err
			}
			continue // a missing linked git dir is not fatal
		}
		dones = append(dones, done)
		go func() {
			for {
				select {
				case ev := <-ch:
					select {
					case events <- tagged{s, ev}:
					case <-ctx.Done():
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	var first time.Time // first unreported change; zero when none pending
	refs := false       // OR of the pending changes' refs flags

	for {
		select {
		case <-ctx.Done():
			return nil
		case t := <-events:
			if t.ev.err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return t.ev.err
			}
			isRefs := true
			if !t.ev.overflow {
				ok, r := t.src.classify(t.ev.path, t.ev.write)
				if !ok {
					continue
				}
				isRefs = r
			}
			refs = refs || isRefs
			now := time.Now()
			if first.IsZero() {
				first = now
			}
			wait := debounce
			if rem := maxWait - now.Sub(first); rem < wait {
				wait = max(rem, 0)
			}
			timer.Reset(wait)
		case <-timer.C:
			first = time.Time{}
			r := refs
			refs = false
			onChange(r)
		}
	}
}

// linkedGitDirs resolves root/.git when it is a "gitdir: <path>" file and
// returns that git dir plus its common dir (from "commondir"), if different.
func linkedGitDirs(root string) []string {
	dotGit := filepath.Join(root, ".git")
	fi, err := os.Lstat(dotGit)
	if err != nil || fi.IsDir() {
		return nil
	}
	f, err := os.Open(dotGit)
	if err != nil {
		return nil
	}
	line, _ := bufio.NewReader(f).ReadString('\n')
	f.Close()
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "gitdir:") {
		return nil
	}
	gd := resolve(root, strings.TrimSpace(strings.TrimPrefix(line, "gitdir:")))
	if fi, err := os.Stat(gd); err != nil || !fi.IsDir() {
		return nil
	}
	dirs := []string{gd}
	if b, err := os.ReadFile(filepath.Join(gd, "commondir")); err == nil {
		if c := strings.TrimSpace(string(b)); c != "" {
			cd := resolve(gd, c)
			if fi, err := os.Stat(cd); err == nil && fi.IsDir() && !strings.EqualFold(cd, gd) {
				dirs = append(dirs, cd)
			}
		}
	}
	return dirs
}

func resolve(base, p string) string {
	p = filepath.FromSlash(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

// gitRel returns p relative to s.gitDir and whether p is inside it.
func (s *source) gitRel(p string) (string, bool) {
	rel, err := filepath.Rel(s.gitDir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func isRefs(rel string) bool {
	return rel == "refs" || strings.HasPrefix(rel, "refs"+string(filepath.Separator))
}

// ignored reports whether p or any directory between s.dir and p is ignored.
func (s *source) ignored(p string) bool {
	for d := p; len(d) > len(s.dir); d = filepath.Dir(d) {
		if strings.EqualFold(filepath.Base(d), "node_modules") {
			return true
		}
		if s.ignore != nil && s.ignore(d) {
			return true
		}
	}
	return false
}

// wantDir reports whether directory dir should be watched (used by backends
// that watch directory by directory).
func (s *source) wantDir(dir string) bool {
	if rel, in := s.gitRel(dir); in {
		return rel == "." || isRefs(rel)
	}
	if rel, in := s.svnRel(dir); in {
		return rel == "."
	}
	return dir == s.dir || !s.ignored(dir)
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// refFiles are top-level git files whose change means HEAD or refs (and so
// history/branches) may have changed.
var refFiles = map[string]bool{
	"HEAD": true, "packed-refs": true, "FETCH_HEAD": true, "ORIG_HEAD": true,
	"MERGE_HEAD": true, "CHERRY_PICK_HEAD": true, "REVERT_HEAD": true, "REBASE_HEAD": true,
}

// classify filters out noise (lock files, the .git dir entry itself, .git
// internals other than top-level files and refs, ignored dirs, and pure
// directory-mtime writes) and reports whether a relevant change touches refs.
func (s *source) classify(p string, write bool) (relevant, refs bool) {
	name := filepath.Clean(p)
	if strings.HasSuffix(filepath.Base(name), ".lock") {
		return false, false
	}
	if write && isDir(name) {
		return false, false // directory mtime change; the child event is reported separately
	}
	if rel, in := s.gitRel(name); in {
		if rel == "." {
			return false, false
		}
		if isRefs(rel) {
			return true, true
		}
		// Top-level git files (HEAD, index, packed-refs, ...) only; skip dirs
		// such as objects/ or logs/.
		if strings.ContainsRune(rel, filepath.Separator) {
			return false, false
		}
		if isDir(name) {
			return false, false
		}
		return true, refFiles[rel]
	}
	if rel, in := s.svnRel(name); in {
		// Subversion working-copy metadata: only wc.db matters (update, commit,
		// switch by any svn client); pristine/, tmp/ and journals are noise.
		return rel == "wc.db", rel == "wc.db"
	}
	return !s.ignored(name), false
}

// svnRel returns p relative to the root's .svn directory and whether p is in it.
func (s *source) svnRel(p string) (string, bool) {
	rel, err := filepath.Rel(filepath.Join(s.dir, ".svn"), p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}
