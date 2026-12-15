package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
)

// Status returns branch info and the staged/unstaged change lists.
func (r *Repo) Status(ctx context.Context) (vcs.Status, error) {
	out, err := r.read(ctx, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}, err
	}
	return parseStatusV2(out)
}

// Stage adds the given paths (including deletions) to the index.
func (r *Repo) Stage(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil // `add -A` with an empty pathspec would stage everything
	}
	_, err := r.writeInput(ctx, nulJoin(paths), pathspecArgs("add", "-A")...)
	return err
}

// Unstage removes the given paths from the index, keeping working-tree files.
// Unstaging the new side of a staged rename/copy also unstages its old path,
// so the rename is undone as a whole. The status read and the restore run in
// one queue job, so no other write can change the index in between.
func (r *Repo) Unstage(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return r.queue.DoCtx(ctx, func() error {
		if !r.hasHead(ctx) {
			_, err := r.runNow(ctx, nulJoin(paths), pathspecArgs("rm", "--cached", "-r", "-q")...)
			return err
		}
		all, err := r.withRenameSources(ctx, paths)
		if err != nil {
			return err
		}
		_, err = r.runNow(ctx, nulJoin(all), pathspecArgs("restore", "--staged")...)
		return err
	})
}

// withRenameSources appends the OldPath of every staged rename/copy whose new
// path is one of paths (or lies under one of them).
func (r *Repo) withRenameSources(ctx context.Context, paths []string) ([]string, error) {
	st, err := r.Status(ctx)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(paths))
	for _, p := range paths {
		want[p] = true
	}
	out := paths
	for _, c := range st.Staged {
		if (c.Kind != vcs.Renamed && c.Kind != vcs.Copied) || c.OldPath == "" || want[c.OldPath] {
			continue
		}
		if covers(paths, c.Path) {
			want[c.OldPath] = true
			out = append(out, c.OldPath)
		}
	}
	return out, nil
}

// covers reports whether path equals one of paths or lies inside one of them.
func covers(paths []string, path string) bool {
	for _, p := range paths {
		p = strings.TrimSuffix(filepath.ToSlash(p), "/")
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// pathspecArgs builds `git --literal-pathspecs <cmd...> --pathspec-from-file=- --pathspec-file-nul`:
// paths come NUL-separated on stdin (no command-line length limit, one atomic
// git call) and are matched literally (no glob/magic).
func pathspecArgs(cmd ...string) []string {
	args := append([]string{"--literal-pathspecs"}, cmd...)
	return append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
}

func nulJoin(paths []string) []byte {
	return []byte(strings.Join(paths, "\x00"))
}

// untrackedTarget is an untracked path Discard is asked to delete.
type untrackedTarget struct {
	rel  string // as given by the client
	key  string // slash-separated path relative to the root, as status prints it
	abs  string
	root string // absolute working-tree root
}

// Discard throws away unstaged working-tree changes. Untracked files are deleted;
// tracked files are restored from the index (so staged parts are kept).
//
// Before anything is deleted, every "untracked" path is re-checked against a
// fresh status (the client's Kind may be stale, e.g. the file was staged since)
// and refused if it is, or contains, a nested Git repository, or if any
// directory between the root and it is a symlink/junction (deleting through
// one would touch files outside the repo). Deletion never follows links: a
// link inside a deleted directory is removed as a link. This narrows, but
// cannot close, the window in which an outside process could swap a
// directory for a link between the check and the delete.
func (r *Repo) Discard(ctx context.Context, changes []vcs.FileChange) error {
	var restore []string
	var remove []untrackedTarget
	for _, c := range changes {
		if c.Kind != vcs.Untracked {
			restore = append(restore, c.Path)
			continue
		}
		abs, err := r.insideRoot(c.Path)
		if err != nil {
			return err
		}
		root, err := filepath.Abs(r.root)
		if err != nil {
			return err
		}
		sub, err := filepath.Rel(root, abs)
		if err != nil {
			return err
		}
		remove = append(remove, untrackedTarget{rel: c.Path, key: filepath.ToSlash(sub), abs: abs, root: root})
	}
	for _, t := range remove {
		if err := refuseNestedRepo(t); err != nil {
			return err
		}
	}
	// One queue job: verification and deletion can't interleave with other writes.
	return r.queue.DoCtx(ctx, func() error {
		var untracked map[string]bool
		if len(remove) > 0 {
			var err error
			if untracked, err = r.untrackedNow(ctx); err != nil {
				return err
			}
		}
		var doomed []untrackedTarget
		for _, t := range remove {
			if _, err := os.Lstat(t.abs); errors.Is(err, fs.ErrNotExist) {
				continue // already gone
			}
			if err := refuseLinkedAncestor(t); err != nil {
				return err
			}
			if err := refuseNestedRepo(t); err != nil {
				return err
			}
			if !untracked[t.key] {
				return apperr.New("discard_not_untracked", "path", t.rel)
			}
			doomed = append(doomed, t)
		}
		if len(restore) > 0 {
			if _, err := r.runner.RunInput(ctx, r.root, nulJoin(restore),
				withBase(pathspecArgs("restore", "--worktree"))...); err != nil {
				return err
			}
		}
		for _, t := range doomed {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Re-check right before deleting (restore above may have taken a while).
			if err := refuseLinkedAncestor(t); err != nil {
				return err
			}
			if err := removeTree(t.abs); err != nil {
				return err
			}
		}
		return nil
	})
}

// untrackedNow returns the set of currently untracked paths (slash-separated,
// nested-repo directories without their trailing slash).
func (r *Repo) untrackedNow(ctx context.Context) (map[string]bool, error) {
	out, err := r.read(ctx, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	st, err := parseStatusV2(out)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool)
	for _, c := range st.Unstaged {
		if c.Kind == vcs.Untracked {
			set[strings.TrimSuffix(c.Path, "/")] = true
		}
	}
	return set, nil
}

// refuseLinkedAncestor errors if any directory between the root (exclusive)
// and t (exclusive) is a symlink, junction or other redirecting reparse point.
// t itself may be a link: removeTree deletes it as a link.
func refuseLinkedAncestor(t untrackedTarget) error {
	parts := strings.Split(t.key, "/")
	cur := t.root
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		link, err := isLink(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // already gone; removeTree is a no-op
			}
			return err
		}
		if link {
			return apperr.New("discard_link", "path", t.rel)
		}
	}
	return nil
}

// removeTree deletes p like os.RemoveAll, except that it never descends into
// a symlink or junction: those are removed as links, so nothing outside p is
// touched.
func removeTree(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	link, err := isLink(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if link || !fi.IsDir() {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	entries, err := os.ReadDir(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if err := removeTree(filepath.Join(p, e.Name())); err != nil {
			return err
		}
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// refuseNestedRepo errors if t is, or contains, a nested Git repository
// (a ".git" directory or gitfile anywhere inside it).
func refuseNestedRepo(t untrackedTarget) error {
	nested := apperr.New("discard_nested_repo", "path", t.rel)
	fi, err := os.Lstat(t.abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if strings.EqualFold(fi.Name(), ".git") {
		return nested
	}
	if !fi.IsDir() {
		return nil
	}
	found := false
	err = filepath.WalkDir(t.abs, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.EqualFold(d.Name(), ".git") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if found {
		return nested
	}
	return err
}

// insideRoot resolves a repo-relative path and rejects anything that escapes the
// working tree, is the root itself, or points into .git.
func (r *Repo) insideRoot(rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", apperr.New("invalid_path", "path", rel)
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
	sub, err := filepath.Rel(root, abs)
	if err != nil || sub == "." || sub == ".." || strings.HasPrefix(sub, ".."+string(filepath.Separator)) || filepath.IsAbs(sub) {
		return "", apperr.New("path_outside_repo", "path", rel)
	}
	first := strings.SplitN(filepath.ToSlash(sub), "/", 2)[0]
	if strings.EqualFold(first, ".git") {
		return "", apperr.New("path_in_git_dir", "path", rel)
	}
	return abs, nil
}

// hasHead reports whether HEAD resolves to a commit.
func (r *Repo) hasHead(ctx context.Context) bool {
	_, err := r.read(ctx, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

func changeKind(c byte) vcs.ChangeKind {
	switch c {
	case 'A':
		return vcs.Added
	case 'D':
		return vcs.Deleted
	case 'R':
		return vcs.Renamed
	case 'C':
		return vcs.Copied
	case 'T':
		return vcs.TypeChange
	default:
		return vcs.Modified
	}
}

// parseStatusV2 parses `git status --porcelain=v2 --branch -z` output.
func parseStatusV2(out []byte) (vcs.Status, error) {
	st := vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}
	recs := bytes.Split(out, []byte{0})
	var oid string
	for i := 0; i < len(recs); i++ {
		rec := string(recs[i])
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			if err := parseHeader(&st, &oid, rec); err != nil {
				return st, err
			}
		case '1':
			// 1 XY sub mH mI mW hH hI path
			f := strings.SplitN(rec, " ", 9)
			if len(f) != 9 || len(f[1]) != 2 {
				return st, apperr.New("status_parse", "record", rec)
			}
			addXY(&st, f[1], f[8], "")
		case '2':
			// 2 XY sub mH mI mW hH hI Xscore path \0 origPath
			f := strings.SplitN(rec, " ", 10)
			if len(f) != 10 || len(f[1]) != 2 || i+1 >= len(recs) {
				return st, apperr.New("status_parse", "record", rec)
			}
			i++
			addXY(&st, f[1], f[9], string(recs[i]))
		case 'u':
			// u XY sub m1 m2 m3 mW h1 h2 h3 path
			f := strings.SplitN(rec, " ", 11)
			if len(f) != 11 {
				return st, apperr.New("status_parse", "record", rec)
			}
			st.Unstaged = append(st.Unstaged, vcs.FileChange{Path: f[10], Kind: vcs.Conflicted})
		case '?':
			if len(rec) < 3 {
				return st, apperr.New("status_parse", "record", rec)
			}
			st.Unstaged = append(st.Unstaged, vcs.FileChange{Path: rec[2:], Kind: vcs.Untracked})
		case '!':
			// ignored
		default:
			return st, apperr.New("status_parse", "record", rec)
		}
	}
	if !st.NoCommits && len(oid) >= 7 {
		st.HeadShort = oid[:7]
	}
	return st, nil
}

func addXY(st *vcs.Status, xy, path, orig string) {
	x, y := xy[0], xy[1]
	if x != '.' {
		c := vcs.FileChange{Path: path, Kind: changeKind(x), Staged: true}
		if x == 'R' || x == 'C' {
			c.OldPath = orig
		}
		st.Staged = append(st.Staged, c)
	}
	if y != '.' {
		c := vcs.FileChange{Path: path, Kind: changeKind(y)}
		if y == 'R' || y == 'C' {
			c.OldPath = orig
		}
		st.Unstaged = append(st.Unstaged, c)
	}
}

func parseHeader(st *vcs.Status, oid *string, rec string) error {
	key, val, _ := strings.Cut(strings.TrimPrefix(rec, "# "), " ")
	switch key {
	case "branch.oid":
		if val == "(initial)" {
			st.NoCommits = true
		} else {
			*oid = val
		}
	case "branch.head":
		if val == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = val
		}
	case "branch.upstream":
		st.Upstream = val
	case "branch.ab":
		a, b, ok := strings.Cut(val, " ")
		if !ok {
			return apperr.New("status_parse", "record", rec)
		}
		ahead, err1 := strconv.Atoi(strings.TrimPrefix(a, "+"))
		behind, err2 := strconv.Atoi(strings.TrimPrefix(b, "-"))
		if err1 != nil || err2 != nil {
			return apperr.New("status_parse", "record", rec)
		}
		st.Ahead, st.Behind = ahead, behind
	}
	return nil
}
