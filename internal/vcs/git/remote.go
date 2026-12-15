package git

import (
	"context"
	"errors"
	"strings"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// Errors returned before git is invoked, so the UI can show a clear message.
var (
	ErrNoUpstream = errors.New("Nhánh hiện tại chưa theo dõi nhánh remote nào")
	ErrNoRemote   = errors.New("Repo chưa có remote")
	ErrDetached   = errors.New("Đang ở trạng thái detached HEAD")
)

// Fetch downloads from all remotes and prunes deleted remote branches.
func (r *Repo) Fetch(ctx context.Context, progress func(string)) error {
	return r.stream(ctx, progress, "fetch", "--all", "--prune", "--progress")
}

// Pull integrates the upstream of the current branch (merge or rebase).
func (r *Repo) Pull(ctx context.Context, o vcs.PullOptions, progress func(string)) error {
	if _, err := r.currentBranch(ctx); err != nil {
		return err
	}
	up, err := r.upstream(ctx)
	if err != nil {
		return err
	}
	if up == "" {
		return ErrNoUpstream
	}
	mode := "--no-rebase"
	if o.Rebase {
		mode = "--rebase"
	}
	return r.stream(ctx, progress, "pull", "--progress", mode)
}

// Push pushes the current branch. Without an upstream it pushes to "origin"
// (or the only remote; with several remotes and no "origin", the first one
// listed by `git remote`, i.e. alphabetical) and sets the upstream.
func (r *Repo) Push(ctx context.Context, o vcs.PushOptions, progress func(string)) error {
	branch, err := r.currentBranch(ctx)
	if err != nil {
		return err
	}
	up, err := r.upstream(ctx)
	if err != nil {
		return err
	}
	if up != "" {
		args := []string{"push", "--progress"}
		if o.ForceWithLease {
			args = append(args, "--force-with-lease")
		}
		return r.stream(ctx, progress, args...)
	}
	remote, err := r.defaultRemote(ctx)
	if err != nil {
		return err
	}
	args := []string{"push", "--progress"}
	if o.ForceWithLease {
		args = append(args, "--force-with-lease")
	}
	args = append(args, "-u", remote, "HEAD:refs/heads/"+branch)
	return r.stream(ctx, progress, args...)
}

// currentBranch returns the checked-out branch name, or ErrDetached.
func (r *Repo) currentBranch(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) {
			return "", ErrDetached
		}
		return "", err
	}
	b := strings.TrimSpace(string(out))
	if b == "" {
		return "", ErrDetached
	}
	return b, nil
}

// upstream returns the upstream short name of the current branch, or "" if none.
func (r *Repo) upstream(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// defaultRemote picks "origin" if present, else the first configured remote.
func (r *Repo) defaultRemote(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "remote")
	if err != nil {
		return "", err
	}
	var remotes []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if l == "origin" {
				return l, nil
			}
			remotes = append(remotes, l)
		}
	}
	if len(remotes) == 0 {
		return "", ErrNoRemote
	}
	return remotes[0], nil
}
