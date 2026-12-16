package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var _ vcs.WorktreeManager = (*Repo)(nil)

func (r *Repo) Worktrees(ctx context.Context) ([]vcs.Worktree, error) {
	out, err := r.read(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(string(out)), nil
}

// parseWorktrees parses `git worktree list --porcelain` (blocks separated by
// a blank line; the first block is the main worktree).
func parseWorktrees(out string) []vcs.Worktree {
	list := []vcs.Worktree{}
	var cur *vcs.Worktree
	flush := func() {
		if cur != nil {
			cur.Main = len(list) == 0
			list = append(list, *cur)
			cur = nil
		}
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			flush()
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if key == "worktree" {
			flush()
			cur = &vcs.Worktree{Path: val}
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.Head = val
		case "branch":
			cur.Branch = strings.TrimPrefix(val, "refs/heads/")
		case "detached":
			cur.Detached = true
		case "bare":
			cur.Bare = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Prunable = true
		}
	}
	flush()
	return list
}

// samePath reports whether a and b are the same file-system object (falls
// back to a cleaned, case-insensitive comparison when one cannot be stat'ed).
func samePath(a, b string) bool {
	fa, ea := os.Stat(a)
	fb, eb := os.Stat(b)
	if ea == nil && eb == nil {
		return os.SameFile(fa, fb)
	}
	return strings.EqualFold(filepath.ToSlash(filepath.Clean(a)), filepath.ToSlash(filepath.Clean(b)))
}

func (r *Repo) absPath(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(r.root, p)
}

// WorktreeAdd: path must not exist or be an empty directory; branch is
// validated like any branch name and, with newBranch, created at HEAD.
func (r *Repo) WorktreeAdd(ctx context.Context, path, branch string, newBranch bool) error {
	if err := r.validRefName(ctx, "heads", branch); err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return apperr.New("dir_not_empty", "dir", path)
	}
	abs := r.absPath(path)
	switch fi, err := os.Stat(abs); {
	case err == nil:
		if !fi.IsDir() || !dirEmpty(abs) {
			return apperr.New("dir_not_empty", "dir", abs)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	args := []string{"worktree", "add"}
	if newBranch {
		args = append(args, "-b", branch, "--", abs)
	} else {
		args = append(args, "--", abs, branch)
	}
	_, err := r.write(ctx, args...)
	return mapWorktreeErr(err, branch, abs)
}

func mapWorktreeErr(err error, branch, path string) error {
	var ce *execx.CmdError
	if err == nil || !errors.As(err, &ce) {
		return err
	}
	err = redactErr(err)
	msg := err.Error()
	switch {
	case strings.Contains(msg, "already checked out") || strings.Contains(msg, "already used by worktree"):
		return apperr.Wrap("worktree_branch_in_use", err, "name", branch)
	case strings.Contains(msg, "already exists") && strings.Contains(msg, "branch"):
		return apperr.Wrap("ref_exists", err, "name", branch)
	case strings.Contains(msg, "contains modified or untracked files"):
		return apperr.Wrap("worktree_dirty", err, "path", path)
	case strings.Contains(msg, "locked"):
		return apperr.Wrap("worktree_locked", err, "path", path)
	}
	return err
}

// WorktreeRemove removes a linked worktree after checking, inside one queue
// job, that it is listed, is not the main one and is not the worktree this
// repository is itself open in.
func (r *Repo) WorktreeRemove(ctx context.Context, path string, force bool) error {
	abs := r.absPath(path)
	return r.queue.DoCtx(ctx, func() error {
		out, err := r.runNow(ctx, nil, "worktree", "list", "--porcelain")
		if err != nil {
			return err
		}
		var target *vcs.Worktree
		list := parseWorktrees(string(out))
		for i := range list {
			if samePath(list[i].Path, abs) {
				target = &list[i]
				break
			}
		}
		switch {
		case target == nil:
			return apperr.New("worktree_unknown", "path", abs)
		case target.Main:
			return apperr.New("worktree_main", "path", abs)
		case samePath(target.Path, r.root):
			return apperr.New("worktree_current", "path", abs)
		}
		args := []string{"worktree", "remove"}
		if force {
			args = append(args, "--force")
		}
		args = append(args, "--", target.Path)
		_, err = r.runNow(ctx, nil, args...)
		return mapWorktreeErr(err, "", abs)
	})
}
