package svn

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"
)

var committedRe = regexp.MustCompile(`Committed revision (\d+)\.`)

// Commit commits exactly the selected (virtually staged) changes.
//
// In one queue job: selected unversioned files are `svn add --parents
// --depth=empty`-ed (a selected unversioned directory — listed as one entry
// only when it is empty or holds a nested working copy — is added with
// --depth=infinity, so its contents are committed too); selected missing
// files are `svn delete`-d; then `svn commit --depth=empty` runs on the
// selected paths plus what svn needs with them: added/replaced parent
// directories, versioned changes under a selected directory, and a rename's
// source. If the commit fails the adds/deletes stay scheduled (the paths stay
// selected). On success the committed paths leave the selection.
func (r *Repo) Commit(ctx context.Context, message string, amend bool) error {
	if amend {
		return ErrAmendUnsupported
	}
	if strings.TrimSpace(message) == "" {
		return ErrEmptyMessage
	}
	message = strings.ReplaceAll(message, "\r\n", "\n")
	return r.write(ctx, func() error {
		entries, err := r.localStatus(ctx)
		if err != nil {
			return err
		}
		r.mu.Lock()
		sel := make(map[string]bool, len(r.selected))
		for k := range r.selected {
			sel[k] = true
		}
		r.mu.Unlock()

		var staged []vcs.FileChange
		for _, c := range changes(entries) {
			if covered(sel, c.Path) {
				staged = append(staged, c)
			}
		}
		if len(staged) == 0 {
			return ErrNothingSelected
		}
		item := itemsByPath(entries)
		var addFiles, addDirs, del []string
		for _, c := range staged {
			switch {
			case c.Kind == vcs.Untracked:
				if fi, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(c.Path))); err == nil && fi.IsDir() {
					addDirs = append(addDirs, c.Path)
				} else {
					addFiles = append(addFiles, c.Path)
				}
			case item[c.Path] == "missing":
				del = append(del, c.Path)
			}
		}
		if err := r.withTargets(ctx, addFiles, "add", "--parents", "--depth", "empty"); err != nil {
			return err
		}
		if err := r.withTargets(ctx, addDirs, "add", "--parents", "--depth", "infinity"); err != nil {
			return err
		}
		if err := r.withTargets(ctx, del, "delete"); err != nil {
			return err
		}
		if len(addFiles)+len(addDirs)+len(del) > 0 {
			if entries, err = r.localStatus(ctx); err != nil {
				return err
			}
			item = itemsByPath(entries)
		}
		targets := commitTargets(staged, item)

		msgFile, cleanMsg, err := writeTemp("sourcehub-svn-msg-*.txt", []byte(message))
		if err != nil {
			return err
		}
		defer cleanMsg()
		tf, cleanTargets, err := targetsFile(targets)
		if err != nil {
			return err
		}
		defer cleanTargets()
		out, err := r.run(ctx, true, "commit", "--depth", "empty", "--encoding", "UTF-8",
			"-F", msgFile, "--targets", tf)
		if err != nil {
			return err
		}
		r.mu.Lock()
		if m := committedRe.FindSubmatch(out); m != nil {
			if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n > r.commitRev {
				r.commitRev = n
			}
		}
		for _, c := range staged {
			delete(r.selected, c.Path)
		}
		for k := range sel {
			delete(r.selected, k)
		}
		r.log = logCache{}
		r.mu.Unlock()
		return nil
	})
}

func itemsByPath(entries []statusEntry) map[string]string {
	m := make(map[string]string, len(entries))
	for _, e := range entries {
		p := e.Path
		if p == "" {
			p = "."
		}
		m[p] = e.Item
		if e.Conflict {
			m[p] = "conflicted"
		}
	}
	return m
}

// commitTargets returns the selected paths plus rename sources, added or
// replaced ancestor directories, and versioned changes under a selected
// path (needed because the commit runs with --depth=empty).
func commitTargets(staged []vcs.FileChange, item map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, c := range staged {
		add(c.Path)
		if c.OldPath != "" {
			add(c.OldPath)
		}
	}
	for _, t := range append([]string{}, out...) {
		for i := strings.LastIndexByte(t, '/'); i > 0; i = strings.LastIndexByte(t[:i], '/') {
			if it := item[t[:i]]; it == "added" || it == "replaced" {
				add(t[:i])
			}
		}
	}
	for p, it := range item {
		if it == "" || it == "unversioned" || it == "normal" || it == "none" || it == "external" || it == "ignored" {
			continue
		}
		for _, c := range staged {
			if strings.HasPrefix(p, c.Path+"/") {
				add(p)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// withTargets runs `svn <args> --targets <file>` for paths (no-op when empty).
func (r *Repo) withTargets(ctx context.Context, paths []string, args ...string) error {
	if len(paths) == 0 {
		return nil
	}
	tf, cleanup, err := targetsFile(paths)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = r.run(ctx, false, append(args, "--targets", tf)...)
	return err
}

// HeadMessage returns "" (SVN commits can't be amended).
func (r *Repo) HeadMessage(context.Context) (string, error) { return "", nil }
