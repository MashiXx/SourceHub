package vcs

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// BuildExplorerSnapshot turns the entries a backend collected (keyed by
// path) into a snapshot: every missing parent folder is added (Local
// "untracked" when everything below it is untracked or ignored with at least
// one untracked entry, else "unchanged"), entries are sorted by path,
// truncated to ExplorerMaxEntries, and Size is filled from os.Lstat for the
// files that are kept. Sorting by plain string order puts a folder before
// everything inside it, so a truncated snapshot never holds an entry whose
// parent folder was dropped. ctx is checked while sizes are read.
func BuildExplorerSnapshot(ctx context.Context, root string, m map[string]*ExplorerEntry) (ExplorerSnapshot, error) {
	synth := map[string]bool{}
	orig := make([]string, 0, len(m))
	for p := range m {
		orig = append(orig, p)
	}
	for _, p := range orig {
		for d := parentDir(p); d != ""; d = parentDir(d) {
			if e, ok := m[d]; ok {
				e.Dir = true // e.g. a gitlink, or a path svn lists without a kind
				break        // its own parents are (or were) added from it
			}
			m[d] = &ExplorerEntry{Path: d, Dir: true}
			synth[d] = true
		}
	}
	paths := make([]string, 0, len(m))
	for p := range m {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	// Synthesised folder states, deepest first (reverse order visits children
	// before their parent).
	if len(synth) > 0 {
		type agg struct{ untracked, other bool }
		kids := map[string]*agg{}
		for i := len(paths) - 1; i >= 0; i-- {
			e := m[paths[i]]
			if synth[e.Path] {
				a := kids[e.Path]
				if a != nil && a.untracked && !a.other {
					e.Local = LocalUntracked
				} else {
					e.Local = LocalUnchanged
				}
			}
			if d := parentDir(e.Path); d != "" && synth[d] {
				a := kids[d]
				if a == nil {
					a = &agg{}
					kids[d] = a
				}
				switch e.Local {
				case LocalUntracked:
					a.untracked = true
				case LocalIgnored:
				default:
					a.other = true
				}
			}
		}
	}

	snap := ExplorerSnapshot{}
	if len(paths) > ExplorerMaxEntries {
		paths = paths[:max(ExplorerMaxEntries, 0)]
		snap.Truncated = true
	}
	snap.Entries = make([]ExplorerEntry, 0, len(paths))
	for i, p := range paths {
		if i%1024 == 0 && ctx.Err() != nil {
			return ExplorerSnapshot{}, ctx.Err()
		}
		e := m[p]
		e.Size = 0
		if !e.Dir && e.Local != LocalMissing && e.Local != LocalDeleted {
			if fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil && !fi.IsDir() {
				e.Size = fi.Size()
			}
		}
		snap.Entries = append(snap.Entries, *e)
	}
	return snap, nil
}

// parentDir returns the folder holding p ("" at the top level).
func parentDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}
