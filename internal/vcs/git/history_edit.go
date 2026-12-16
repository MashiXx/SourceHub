package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var _ vcs.HistoryEditor = (*Repo)(nil)

// Operation names reported in vcs.Status.Operation.
const (
	opMerge      = "merge"
	opRebase     = "rebase"
	opCherryPick = "cherry-pick"
	opRevert     = "revert"
)

// opFiles are the git-dir paths whose presence marks an operation in progress,
// in the order opState asks `git rev-parse --git-path` for them.
var opFiles = []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer"}

// opPaths returns the absolute paths of opFiles, resolved once per Repo with a
// single `git rev-parse --git-path ...` (worktrees keep them in their own git dir).
func (r *Repo) opPaths(ctx context.Context) (map[string]string, error) {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	if r.opPathCache != nil {
		return r.opPathCache, nil
	}
	args := []string{"rev-parse"}
	for _, f := range opFiles {
		args = append(args, "--git-path", f)
	}
	out, err := r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != len(opFiles) {
		return nil, apperr.New("status_parse", "record", string(out))
	}
	m := make(map[string]string, len(opFiles))
	for i, f := range opFiles {
		p := filepath.FromSlash(lines[i])
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.root, p)
		}
		m[f] = p
	}
	r.opPathCache = m
	return m, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// step formats "cur/total" from two files holding numbers ("" when unreadable).
func step(curFile, totalFile string) string {
	cur, err1 := strconv.Atoi(readTrim(curFile))
	total, err2 := strconv.Atoi(readTrim(totalFile))
	if err1 != nil || err2 != nil || total <= 0 {
		return ""
	}
	return strconv.Itoa(cur) + "/" + strconv.Itoa(total)
}

// opState reports the operation in progress (see vcs.Status.Operation). It
// only stats a few files in the git dir, so it is cheap enough for every Status.
func (r *Repo) opState(ctx context.Context) (op, stepStr string, err error) {
	p, err := r.opPaths(ctx)
	if err != nil {
		return "", "", err
	}
	if d := p["rebase-merge"]; exists(d) {
		return opRebase, step(filepath.Join(d, "msgnum"), filepath.Join(d, "end")), nil
	}
	// rebase-apply is also used by `git am` (marked by an "applying" file): not ours.
	if d := p["rebase-apply"]; exists(d) && !exists(filepath.Join(d, "applying")) {
		return opRebase, step(filepath.Join(d, "next"), filepath.Join(d, "last")), nil
	}
	switch {
	case exists(p["MERGE_HEAD"]):
		return opMerge, "", nil
	case exists(p["CHERRY_PICK_HEAD"]):
		return opCherryPick, "", nil
	case exists(p["REVERT_HEAD"]):
		return opRevert, "", nil
	}
	// A multi-commit cherry-pick/revert whose stopped commit was committed by
	// hand: the sequencer still has commits to apply (`git status` says so too).
	if todo := readTrim(filepath.Join(p["sequencer"], "todo")); todo != "" {
		for _, line := range strings.Split(todo, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			switch strings.Fields(line)[0] {
			case "revert":
				return opRevert, "", nil
			case "pick", "p":
				return opCherryPick, "", nil
			}
			break
		}
	}
	return "", "", nil
}

// runEdit runs a git command (caller inside a queue job) that may want to
// edit a commit message or todo list: ":" is git's documented no-op editor,
// so the default message is kept and nothing interactive ever opens.
func (r *Repo) runEdit(ctx context.Context, args ...string) ([]byte, error) {
	return r.runEditEnv(ctx, nil, args...)
}

// runEditEnv is runEdit with extra environment entries (later entries win).
func (r *Repo) runEditEnv(ctx context.Context, extra []string, args ...string) ([]byte, error) {
	rr := r.runner
	rr.Env = append(append([]string{}, rr.Env...), "GIT_EDITOR=:", "GIT_SEQUENCE_EDITOR=:", "GIT_MERGE_AUTOEDIT=no")
	rr.Env = append(rr.Env, extra...)
	return rr.RunInput(ctx, r.root, nil, withBase(args)...)
}

// idle fails with operation_in_progress while an operation is stopped.
func (r *Repo) idle(ctx context.Context) error {
	op, _, err := r.opState(ctx)
	if err != nil {
		return err
	}
	if op != "" {
		return apperr.New("operation_in_progress", "op", op)
	}
	// Nothing in progress: files of an interactive rebase that ended elsewhere are stale.
	if d, err := r.rebaseTmpDir(ctx); err == nil {
		_ = os.RemoveAll(d)
	}
	return nil
}

// resolveCommit returns the full hash of rev, or code (with param name=rev)
// when it does not name a commit. Names starting with "-" are refused (they
// would be read as options).
func (r *Repo) resolveCommit(ctx context.Context, rev, code, name string) (string, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return "", apperr.New(code, name, rev)
	}
	out, err := r.runNow(ctx, nil, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var ce *execx.CmdError
		if errors.As(err, &ce) {
			return "", apperr.New(code, name, rev)
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func errText(err error) string { return strings.ToLower(err.Error()) }

// stopped decides what a failed merge/rebase/pick/revert means: refused
// because local changes would be overwritten (overwriteCode), stopped on
// conflicts (nil: Status reports the operation), or a real failure.
func (r *Repo) stopped(ctx context.Context, err error, overwriteCode string) error {
	var ce *execx.CmdError
	if !errors.As(err, &ce) || ctx.Err() != nil {
		return err
	}
	msg := errText(err)
	op, _, serr := r.opState(ctx)
	if serr != nil {
		return err
	}
	if op == "" && (strings.Contains(msg, "would be overwritten") ||
		strings.Contains(msg, "cannot rebase: you have unstaged changes") ||
		strings.Contains(msg, "cannot rebase: your index contains uncommitted changes") ||
		strings.Contains(msg, "please commit or stash them")) {
		return apperr.Wrap(overwriteCode, err)
	}
	if op != "" || strings.Contains(msg, "conflict") {
		return nil // stopped: the user resolves, then continues or aborts
	}
	return err
}

func (r *Repo) Merge(ctx context.Context, ref string, o vcs.MergeOptions) error {
	return r.queue.DoCtx(ctx, func() error {
		if err := r.idle(ctx); err != nil {
			return err
		}
		if _, err := r.resolveCommit(ctx, ref, "ref_not_found", "ref"); err != nil {
			return err
		}
		args := []string{"merge", "--no-edit"}
		if o.NoFF {
			args = append(args, "--no-ff")
		}
		if o.Squash {
			args = append(args, "--squash")
		}
		// The name (not the hash) so the message reads "Merge branch 'x'".
		args = append(args, ref)
		if _, err := r.runEdit(ctx, args...); err != nil {
			if err := r.stopped(ctx, err, "merge_would_overwrite"); err != nil || !o.Squash {
				return err
			}
			// A squash merge leaves no MERGE_HEAD (no operation for the
			// banner): stopping on conflicts must not read as success.
			n, cerr := r.countConflicts(ctx)
			if cerr != nil {
				return cerr
			}
			if n > 0 {
				return apperr.New("squash_conflicts", "count", n)
			}
		}
		return nil
	})
}

func (r *Repo) Rebase(ctx context.Context, onto string) error {
	return r.queue.DoCtx(ctx, func() error {
		if err := r.idle(ctx); err != nil {
			return err
		}
		if _, err := r.resolveCommit(ctx, onto, "ref_not_found", "ref"); err != nil {
			return err
		}
		if _, err := r.runEdit(ctx, "rebase", onto); err != nil {
			return r.stopped(ctx, err, "rebase_dirty")
		}
		return nil
	})
}

// pickArgs resolves hashes and refuses merge commits (they need -m <parent>).
func (r *Repo) pickArgs(ctx context.Context, hashes []string) ([]string, error) {
	if len(hashes) == 0 {
		return nil, apperr.New("commit_not_found", "hash", "")
	}
	var full []string
	for _, h := range hashes {
		c, err := r.resolveCommit(ctx, h, "commit_not_found", "hash")
		if err != nil {
			return nil, err
		}
		out, err := r.runNow(ctx, nil, "rev-list", "--parents", "-n", "1", c)
		if err != nil {
			return nil, err
		}
		if len(strings.Fields(string(out))) > 2 {
			return nil, apperr.New("merge_commit_needs_parent", "hash", h)
		}
		full = append(full, c)
	}
	return full, nil
}

func (r *Repo) CherryPick(ctx context.Context, hashes []string) error {
	return r.applyCommits(ctx, "cherry-pick", hashes)
}

func (r *Repo) Revert(ctx context.Context, hashes []string) error {
	return r.applyCommits(ctx, "revert", hashes)
}

func (r *Repo) applyCommits(ctx context.Context, verb string, hashes []string) error {
	return r.queue.DoCtx(ctx, func() error {
		full, err := r.pickArgs(ctx, hashes)
		if err != nil {
			return err
		}
		if err := r.idle(ctx); err != nil {
			return err
		}
		args := append([]string{verb}, full...)
		if verb == "revert" {
			args = append([]string{verb, "--no-edit"}, full...)
		}
		if _, err := r.runEdit(ctx, args...); err != nil {
			return r.stopped(ctx, err, "merge_would_overwrite")
		}
		return nil
	})
}

func (r *Repo) Reset(ctx context.Context, target, mode string) error {
	if mode != "soft" && mode != "mixed" && mode != "hard" {
		return apperr.New("invalid_reset_mode", "mode", mode)
	}
	return r.queue.DoCtx(ctx, func() error {
		c, err := r.resolveCommit(ctx, target, "commit_not_found", "hash")
		if err != nil {
			return err
		}
		if err := r.idle(ctx); err != nil {
			return err
		}
		_, err = r.runNow(ctx, nil, "reset", "-q", "--"+mode, c)
		return err
	})
}

// countConflicts runs status (inside a queue job) and counts conflicted paths.
func (r *Repo) countConflicts(ctx context.Context) (int, error) {
	st, err := r.Status(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range st.Unstaged {
		if f.Kind == vcs.Conflicted {
			n++
		}
	}
	return n, nil
}

// opCommand runs `git <op> --<action>` for the operation in progress.
func (r *Repo) opCommand(ctx context.Context, action, noneCode string) error {
	return r.queue.DoCtx(ctx, func() error {
		op, _, err := r.opState(ctx)
		if err != nil {
			return err
		}
		if op == "" {
			return apperr.New(noneCode)
		}
		if action == "skip" && op == opMerge {
			return apperr.New("cannot_skip_merge")
		}
		if action == "continue" {
			n, err := r.countConflicts(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				return apperr.New("conflicts_remaining", "count", n)
			}
		}
		var extra []string
		if op == opRebase {
			defer r.cleanRebaseTmp(ctx) // an interactive rebase's temp files (no-op while still stopped)
			// Same message editor as the start, so a reword that stopped on conflicts
			// still gets its message on Continue (and a Skip simply never uses it);
			// only while that rebase is the one in progress (see boundRebaseEnv).
			extra = r.boundRebaseEnv(ctx)
			if action == "continue" {
				if err := r.applyPendingMessage(ctx); err != nil {
					return err
				}
			}
		}
		_, err = r.runEditEnv(ctx, extra, op, "--"+action)
		if err == nil || action == "abort" {
			return err
		}
		var ce *execx.CmdError
		if !errors.As(err, &ce) || ctx.Err() != nil {
			return err
		}
		if now, _, serr := r.opState(ctx); serr == nil && now == opRebase && r.hookStop(ctx) {
			return apperr.Wrap("rebase_hook_failed", err)
		}
		// Stopped again at a later commit with new conflicts: not an error.
		if now, _, serr := r.opState(ctx); serr == nil && now != "" {
			if n, cerr := r.countConflicts(ctx); cerr == nil && n > 0 {
				return nil
			}
		}
		msg := errText(err)
		// A cherry-pick/revert whose stopped commit was committed by hand:
		// only the sequencer is left and git has nothing to skip.
		if action == "skip" && strings.Contains(msg, "nothing to skip") {
			return apperr.Wrap("nothing_to_skip", err)
		}
		if strings.Contains(msg, "nothing to commit") || strings.Contains(msg, "nothing added to commit") ||
			strings.Contains(msg, "is now empty") || strings.Contains(msg, "no changes") {
			return apperr.Wrap("op_empty_commit", err)
		}
		return err
	})
}

func (r *Repo) ContinueOp(ctx context.Context) error {
	return r.opCommand(ctx, "continue", "nothing_to_continue")
}

func (r *Repo) SkipOp(ctx context.Context) error { return r.opCommand(ctx, "skip", "nothing_to_skip") }

func (r *Repo) AbortOp(ctx context.Context) error { return r.opCommand(ctx, "abort", "nothing_to_abort") }
