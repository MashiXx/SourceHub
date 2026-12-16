package git

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var _ vcs.Stasher = (*Repo)(nil)

var stashRefRe = regexp.MustCompile(`^stash@\{(\d+)\}$`)

// stashSubjectRe splits a stash reflog subject "WIP on <branch>: <sha> <subject>" / "On <branch>: <message>".
var stashSubjectRe = regexp.MustCompile(`^(?:WIP on|On) ([^:]*): (.*)$`)

func validStashRef(ref string) error {
	if !stashRefRe.MatchString(ref) {
		return apperr.New("invalid_ref_name", "name", ref)
	}
	return nil
}

func (r *Repo) StashList(ctx context.Context) ([]vcs.Stash, error) {
	out, err := r.read(ctx, "stash", "list", "--format=%H%x1f%gs%x1f%ct%x1e")
	if err != nil {
		return nil, err
	}
	list := []vcs.Stash{}
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) < 3 {
			continue
		}
		s := vcs.Stash{Index: len(list), Hash: f[0], Message: f[1]}
		s.Ref = "stash@{" + strconv.Itoa(s.Index) + "}"
		if m := stashSubjectRe.FindStringSubmatch(f[1]); m != nil {
			s.Branch, s.Message = m[1], m[2]
		}
		s.Time, _ = strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		list = append(list, s)
	}
	return list, nil
}

func (r *Repo) StashSave(ctx context.Context, message string, includeUntracked, keepIndex bool) error {
	return r.queue.DoCtx(ctx, func() error {
		if _, err := r.runNow(ctx, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return apperr.New("stash_no_commits")
		}
		args := []string{"stash", "push"}
		if includeUntracked {
			args = append(args, "--include-untracked")
		}
		if keepIndex {
			args = append(args, "--keep-index")
		}
		if message != "" {
			args = append(args, "-m", message)
		}
		out, err := r.runNow(ctx, nil, args...)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(string(out)), "no local changes to save") {
			return apperr.New("stash_nothing")
		}
		return nil
	})
}

// checkStash verifies, inside a queue job, that ref still points at hash.
func (r *Repo) checkStash(ctx context.Context, ref, hash string) error {
	if err := validStashRef(ref); err != nil {
		return err
	}
	out, err := r.runNow(ctx, nil, "rev-parse", "--verify", "--quiet", ref)
	if err != nil || strings.TrimSpace(string(out)) != hash {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return apperr.New("stash_changed")
	}
	return nil
}

func (r *Repo) StashApply(ctx context.Context, ref, hash string, pop bool) error {
	return r.queue.DoCtx(ctx, func() error {
		if err := r.checkStash(ctx, ref, hash); err != nil {
			return err
		}
		verb := "apply"
		if pop {
			verb = "pop"
		}
		_, err := r.runNow(ctx, nil, "stash", verb, ref)
		if err == nil {
			return nil
		}
		var ce *execx.CmdError
		if !errors.As(err, &ce) || ctx.Err() != nil {
			return err
		}
		msg := strings.ToLower(err.Error())
		switch {
		case strings.Contains(msg, "conflict"), strings.Contains(msg, "already exists, no checkout"),
			strings.Contains(msg, "could not restore untracked files"):
			return apperr.Wrap("stash_conflict", err)
		case strings.Contains(msg, "would be overwritten"):
			return apperr.Wrap("stash_dirty", err)
		}
		return err
	})
}

func (r *Repo) StashDrop(ctx context.Context, ref, hash string) error {
	return r.queue.DoCtx(ctx, func() error {
		if err := r.checkStash(ctx, ref, hash); err != nil {
			return err
		}
		_, err := r.runNow(ctx, nil, "stash", "drop", ref)
		return err
	})
}

func (r *Repo) StashFiles(ctx context.Context, ref string) ([]vcs.FileChange, error) {
	if err := validStashRef(ref); err != nil {
		return nil, err
	}
	if _, err := r.read(ctx, "rev-parse", "--verify", "--quiet", ref); err != nil {
		return nil, apperr.New("commit_not_found", "hash", ref)
	}
	out, err := r.read(ctx, "diff-tree", "-r", "-z", "--name-status", "-M", "--no-commit-id", ref+"^", ref, "--")
	if err != nil {
		return nil, err
	}
	files := parseDiffTreeZ(out)
	if r.hasUntrackedPart(ctx, ref) {
		out, err := r.read(ctx, "ls-tree", "-r", "-z", "--name-only", "--full-tree", ref+"^3", "--")
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" {
				files = append(files, vcs.FileChange{Path: p, Kind: vcs.Added})
			}
		}
	}
	return files, nil
}

// hasUntrackedPart reports whether the stash commit has a third parent (untracked files).
func (r *Repo) hasUntrackedPart(ctx context.Context, ref string) bool {
	_, err := r.read(ctx, "rev-parse", "--verify", "--quiet", ref+"^3^{tree}")
	return err == nil
}
