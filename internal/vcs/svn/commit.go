package svn

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var committedRe = regexp.MustCompile(`Committed revision (\d+)\.`)

// Commit commits exactly the selected (virtually staged) changes.
//
// In one queue job, holding the selection lock (Stage/Unstage wait until it
// ends): selected unversioned paths are `svn add --parents --depth=empty`-ed
// (an unversioned directory is listed as its files, so only an empty one is
// added as a directory — and then only the directory itself); selected
// missing files are `svn delete`-d; then `svn commit --depth=empty` runs on
// exactly the selected rows plus what svn strictly needs with them (see
// commitTargets): added/replaced parent directories and rename partners. A
// selected directory row commits only the directory itself (its properties,
// its addition or deletion), never the changed rows under it. When a
// selected directory deletion/replacement would also delete unselected rows
// in the repository, or svn refuses the exact scope, the commit fails with
// svn_commit_needs_children {path, children} before anything is committed.
//
// A selected unversioned directory whose contents were not listed — one that
// is or holds a symlink/junction or a nested .svn/.git, or one over the
// expansion budget — is refused (svn_commit_unsafe_dir /
// svn_commit_dir_too_large) before any command that changes the working copy
// runs. If the commit fails the adds/deletes stay scheduled (the paths stay
// selected). On success exactly the selection entries the commit used leave
// the selection (entries re-marked since keep their new version).
func (r *Repo) Commit(ctx context.Context, message string, amend bool) error {
	if amend {
		return ErrAmendUnsupported
	}
	if strings.TrimSpace(message) == "" {
		return ErrEmptyMessage
	}
	message = strings.ReplaceAll(message, "\r\n", "\n")
	return r.write(ctx, func() error {
		if err := r.lockSelection(ctx); err != nil {
			return err
		}
		defer r.unlockSelection()
		entries, err := r.localStatus(ctx)
		if err != nil {
			return err
		}
		r.mu.Lock()
		sel := maps.Clone(r.selected)
		r.mu.Unlock()

		var staged []vcs.FileChange
		for _, c := range changes(entries) {
			if _, ok := sel[c.Path]; ok {
				staged = append(staged, c)
			}
		}
		if len(staged) == 0 {
			return ErrNothingSelected
		}
		item := itemsByPath(entries)
		collapsed := map[string]collapseReason{}
		for _, e := range entries {
			if e.Collapsed != collapseNone {
				collapsed[e.Path] = e.Collapsed
			}
		}
		// Scope check before any WC change (adds/deletes below don't change it:
		// they only schedule selected rows).
		if _, err := commitTargets(staged, entries); err != nil {
			return err
		}
		var add, del []string
		for _, c := range staged {
			switch {
			case c.Kind == vcs.Untracked:
				switch collapsed[c.Path] {
				case collapseUnsafe:
					return apperr.New(ErrCommitUnsafeDir.Code, "path", c.Path)
				case collapseLarge:
					return apperr.New(ErrCommitDirTooLarge.Code, "path", c.Path, "limit", r.expandBudget)
				}
				add = append(add, c.Path)
			case item[c.Path] == "missing":
				del = append(del, c.Path)
			}
		}
		if err := r.withTargets(ctx, add, "add", "--parents", "--depth", "empty"); err != nil {
			return err
		}
		if err := r.withTargets(ctx, del, "delete"); err != nil {
			return err
		}
		if len(add)+len(del) > 0 {
			if entries, err = r.localStatus(ctx); err != nil {
				return err
			}
		}
		targets, err := commitTargets(staged, entries)
		if err != nil {
			return err
		}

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
			return scopeError(err, r.root, targets, entries)
		}
		r.mu.Lock()
		if m := committedRe.FindSubmatch(out); m != nil {
			if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n > r.commitRev {
				r.commitRev = n
			}
		}
		r.selGen++
		for k, v := range sel {
			if cur, ok := r.selected[k]; ok && cur == v {
				delete(r.selected, k)
			}
		}
		r.resetLogLocked()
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

// commitTargets returns the paths `svn commit --depth=empty` must get for
// exactly the staged rows:
//
//   - each staged row;
//   - the other half of a move (a rename's source; the source of a moved
//     parent directory), because svn commits both halves of a move together;
//   - added or replaced ancestor directories (a path can't be added to the
//     repository without its parent), and those parents' move sources.
//
// Nothing else: changed rows under a selected directory stay local. When a
// target is a deleted or replaced directory (selected or as a move source),
// its repository deletion would also delete the versioned items under it;
// if any of those has its own unselected deletion row the commit is refused
// with svn_commit_needs_children {path, children} listing those rows, so
// the user can select them explicitly.
func commitTargets(staged []vcs.FileChange, entries []statusEntry) ([]string, error) {
	byPath := make(map[string]statusEntry, len(entries))
	for _, e := range entries {
		p := e.Path
		if p == "" {
			p = "."
		}
		byPath[p] = e
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	// addWithPartner adds p and the source of a move into p.
	addWithPartner := func(p string) {
		add(p)
		if e, ok := byPath[p]; ok && e.MovedFrom != "" {
			add(e.MovedFrom)
		}
	}
	for _, c := range staged {
		addWithPartner(c.Path)
		if c.OldPath != "" {
			add(c.OldPath)
		}
	}
	for n := 0; n < len(out); n++ { // out grows: parents of partners count too
		t := out[n]
		for i := strings.LastIndexByte(t, '/'); i > 0; i = strings.LastIndexByte(t[:i], '/') {
			if it := byPath[t[:i]].Item; it == "added" || it == "replaced" {
				addWithPartner(t[:i])
			}
		}
	}
	// Deletion rows under a deleted/replaced target directory.
	rows := map[string]vcs.FileChange{}
	for _, c := range changes(entries) {
		rows[c.Path] = c
	}
	for _, t := range out {
		if it := byPath[t].Item; it != "deleted" && it != "replaced" {
			continue
		}
		var children []string
		for p, c := range rows {
			if c.Kind == vcs.Deleted && !seen[p] && (t == "." || strings.HasPrefix(p, t+"/")) {
				children = append(children, p)
			}
		}
		if len(children) > 0 {
			sort.Strings(children)
			return nil, needsChildren(nil, t, children)
		}
	}
	sort.Strings(out)
	return out, nil
}

// needsChildren builds svn_commit_needs_children: params path, children
// (all extra paths), count, and list (the first 10, comma-separated, for
// the message text).
func needsChildren(cause error, path string, children []string) error {
	list := children
	if len(list) > 10 {
		list = append(append([]string{}, list[:10]...), "…")
	}
	return apperr.Wrap(ErrCommitNeedsChildren.Code, cause,
		"path", path, "children", children, "count", len(children), "list", strings.Join(list, ", "))
}

// svnScopeRes match svn's refusals of a commit's exact scope; the first
// group is the path svn would need in addition (rel to the WC).
var svnScopeRes = []*regexp.Regexp{
	// both halves of a move
	regexp.MustCompile(`because it was moved from '([^']+)' which is not part of the commit`),
	regexp.MustCompile(`Cannot commit '[^']+' because it was moved to '([^']+)' which is not part of the commit`),
	// a parent that must be committed with its child
	regexp.MustCompile(`'([^']+)' is not known to exist in the repository and is not part of the commit`),
	// deleting a directory non-recursively
	regexp.MustCompile(`Cannot delete the directory '([^']+)' in a non-recursive commit because it has children`),
}

// scopeError maps svn's refusal of the exact commit scope to
// svn_commit_needs_children {path, children}: path is the target svn
// complained about (or the extra path), children the paths svn would need
// committed too. Other errors pass through.
func scopeError(err error, root string, targets []string, entries []statusEntry) error {
	var ce *execx.CmdError
	if !errors.As(err, &ce) || isCoded(err) {
		return err
	}
	text := ce.Stderr + "\n" + ce.Stdout
	for _, re := range svnScopeRes {
		m := re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		extra := relToRoot(root, m[1])
		children := []string{extra}
		for _, e := range entries {
			if e.Path != "" && strings.HasPrefix(e.Path, extra+"/") && e.Item != "normal" && e.Item != "unversioned" && e.Item != "none" {
				children = append(children, e.Path)
			}
		}
		path := extra
		if i := strings.LastIndexByte(extra, '/'); i > 0 && slices.Contains(targets, extra[:i]) {
			path = extra[:i]
		}
		return needsChildren(err, path, children)
	}
	return err
}

// relToRoot turns a path svn printed (absolute, OS separators) into a
// slash-separated path relative to root; already-relative paths are cleaned.
func relToRoot(root, p string) string {
	if filepath.IsAbs(p) {
		if rel, err := filepath.Rel(root, p); err == nil {
			p = rel
		}
	}
	if p = cleanRel(filepath.ToSlash(p)); p == "" {
		return "."
	}
	return p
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
