// Package watch reports debounced file-system changes in a working tree.
package watch

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watch watches root (recursively) and calls onChange once changes have been
// quiet for debounce. Directories for which ignore returns true are skipped
// (ignore may be nil). Inside .git only the .git directory itself and .git/refs
// (recursively) are watched; *.lock files are ignored. Watch blocks until ctx
// is done and then returns nil.
func Watch(ctx context.Context, root string, ignore func(dir string) bool, debounce time.Duration, onChange func()) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	root = filepath.Clean(root)
	wt := &tree{root: root, gitDir: filepath.Join(root, ".git"), ignore: ignore, w: w}
	wt.addTree(root)

	timer := time.NewTimer(debounce)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if !wt.relevant(ev) {
				continue
			}
			if ev.Has(fsnotify.Create) {
				if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
					wt.addTree(ev.Name)
				}
			}
			timer.Reset(debounce)
		case <-w.Errors:
			// Overflow or transient errors: treat as a change so the UI refreshes.
			timer.Reset(debounce)
		case <-timer.C:
			onChange()
		}
	}
}

type tree struct {
	root, gitDir string
	ignore       func(string) bool
	w            *fsnotify.Watcher
}

// gitRel returns the path relative to .git and whether p is inside .git.
func (t *tree) gitRel(p string) (string, bool) {
	rel, err := filepath.Rel(t.gitDir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// ignored reports whether p or any directory between root and p is ignored.
func (t *tree) ignored(p string) bool {
	if t.ignore == nil {
		return false
	}
	for d := p; len(d) > len(t.root); d = filepath.Dir(d) {
		if t.ignore(d) {
			return true
		}
	}
	return false
}

// wantDir reports whether directory dir should be watched.
func (t *tree) wantDir(dir string) bool {
	if rel, in := t.gitRel(dir); in {
		return rel == "." || rel == "refs" || strings.HasPrefix(rel, "refs"+string(filepath.Separator))
	}
	return dir == t.root || !t.ignored(dir)
}

// addTree adds dir and its watchable subdirectories. Errors are skipped.
func (t *tree) addTree(dir string) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != dir {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if !t.wantDir(p) {
			// .git itself is wanted, so this only prunes ignored dirs and .git internals.
			return fs.SkipDir
		}
		_ = t.w.Add(p)
		return nil
	})
}

// relevant filters out noise: lock files, the .git dir entry itself, .git
// internals other than top-level files and refs, ignored dirs, and pure
// directory-mtime writes.
func (t *tree) relevant(ev fsnotify.Event) bool {
	if ev.Op == fsnotify.Chmod {
		return false
	}
	name := filepath.Clean(ev.Name)
	if strings.HasSuffix(filepath.Base(name), ".lock") {
		return false
	}
	if ev.Op == fsnotify.Write {
		if fi, err := os.Stat(name); err == nil && fi.IsDir() {
			return false // directory mtime change; children are watched directly
		}
	}
	if rel, in := t.gitRel(name); in {
		if rel == "." {
			return false
		}
		if rel == "refs" || strings.HasPrefix(rel, "refs"+string(filepath.Separator)) {
			return true
		}
		// Top-level .git files (HEAD, index, packed-refs, ...) only; skip dirs
		// such as objects/ or logs/.
		if strings.ContainsRune(rel, filepath.Separator) {
			return false
		}
		if fi, err := os.Stat(name); err == nil && fi.IsDir() {
			return false
		}
		return true
	}
	return !t.ignored(name)
}
