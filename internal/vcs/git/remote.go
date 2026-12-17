package git

import (
	"context"
	"errors"
	"strings"
	"time"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
)

// Errors returned before git is invoked, so the UI can show a clear message.
var (
	ErrNoUpstream      = apperr.New("no_upstream")
	ErrNoRemote        = apperr.New("no_remote")
	ErrDetached        = apperr.New("detached_head")
	ErrAmbiguousRemote = apperr.New("ambiguous_remote")
)

// Fetch downloads from all remotes and prunes deleted remote branches.
func (r *Repo) Fetch(ctx context.Context, progress func(string)) error {
	return r.stream(ctx, progress, "fetch", "--all", "--prune", "--progress")
}

// Pull integrates the upstream of the current branch (merge or rebase). The
// checks and the pull run in one queue job, so they can't go stale.
func (r *Repo) Pull(ctx context.Context, o vcs.PullOptions, progress func(string)) error {
	return r.queue.DoCtx(ctx, func() error { return r.pullNow(ctx, o, progress) })
}

func (r *Repo) pullNow(ctx context.Context, o vcs.PullOptions, progress func(string)) error {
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
	return mapPullErr(r.streamNow(ctx, progress, "pull", "--progress", mode))
}

// mapPullErr turns "local changes would be overwritten" into a structured code
// so the UI can offer to stash, pull and restore.
func mapPullErr(err error) error {
	if err == nil {
		return nil
	}
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		return err
	}
	msg := err.Error()
	// merge: "...would be overwritten by merge" / "Please commit your changes or stash them";
	// rebase: "cannot pull with rebase: You have unstaged changes." / "Please commit or stash them."
	if strings.Contains(msg, "would be overwritten") || strings.Contains(msg, "Please commit your changes or stash them") ||
		strings.Contains(msg, "cannot pull with rebase") || strings.Contains(msg, "Please commit or stash them") {
		return apperr.Wrap("pull_would_overwrite", err)
	}
	return err
}

// Push pushes the current branch, always with an explicit
// `<remote> HEAD:<dest-ref>` refspec so push.default can never widen it to
// other branches. With an upstream (branch.<b>.remote / branch.<b>.merge) it
// pushes there, even when the upstream branch has a different name. Without
// one it pushes to "origin" (or the only remote) and sets the upstream.
// Force uses an explicit lease on the destination ref only, plus
// --force-if-includes. Every read that decides the refspec/lease runs in the
// same queue job as the push itself.
func (r *Repo) Push(ctx context.Context, o vcs.PushOptions, progress func(string)) error {
	return r.queue.DoCtx(ctx, func() error { return r.pushNow(ctx, o, progress) })
}

func (r *Repo) pushNow(ctx context.Context, o vcs.PushOptions, progress func(string)) error {
	branch, err := r.currentBranch(ctx)
	if err != nil {
		return err
	}
	remote, dest, err := r.upstreamConfig(ctx, branch)
	if err != nil {
		return err
	}
	setUpstream := false
	var trackRef string
	if remote != "" && dest != "" {
		// Remote-tracking ref of the upstream (e.g. refs/remotes/origin/main);
		// "" when it can't be resolved (never fetched / pruned).
		trackRef, err = r.upstreamTrackingRef(ctx)
		if err != nil {
			return err
		}
	} else {
		if remote, err = r.defaultRemote(ctx); err != nil {
			return err
		}
		dest = "refs/heads/" + branch
		trackRef = "refs/remotes/" + remote + "/" + branch
		setUpstream = true
	}

	args := []string{"push", "--progress"}
	if o.ForceWithLease {
		expect := ""
		if trackRef != "" {
			if expect, err = r.resolveRef(ctx, trackRef); err != nil {
				return err
			}
		}
		// An empty expectation means "the remote ref must not exist yet".
		args = append(args, "--force-with-lease="+dest+":"+expect, "--force-if-includes")
	}
	if setUpstream {
		args = append(args, "-u")
	}
	args = append(args, remote, "HEAD:"+dest)
	return r.streamNow(ctx, progress, args...)
}

// upstreamConfig returns branch.<b>.remote and branch.<b>.merge (a full ref such
// as refs/heads/main), or "", "" when the branch has no upstream configured.
func (r *Repo) upstreamConfig(ctx context.Context, branch string) (remote, merge string, err error) {
	if remote, err = r.configValue(ctx, "branch."+branch+".remote"); err != nil {
		return "", "", err
	}
	if merge, err = r.configValue(ctx, "branch."+branch+".merge"); err != nil {
		return "", "", err
	}
	if remote == "" || merge == "" {
		return "", "", nil
	}
	if !strings.HasPrefix(merge, "refs/") {
		merge = "refs/heads/" + merge
	}
	return remote, merge, nil
}

// configValue returns a git config value, or "" if it is unset.
func (r *Repo) configValue(ctx context.Context, key string) (string, error) {
	out, err := r.read(ctx, "config", "--get", key)
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ce.ExitCode == 1 && ctx.Err() == nil {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// upstreamTrackingRef returns the full name of the current branch's
// remote-tracking ref, or "" if it doesn't resolve.
func (r *Repo) upstreamTrackingRef(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--symbolic-full-name", "@{u}")
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// resolveRef returns the object id of ref, or "" if it doesn't exist.
func (r *Repo) resolveRef(ctx context.Context, ref string) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--verify", "-q", ref)
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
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

// defaultRemote picks "origin" if present, else the only remote. Several
// remotes without "origin" → ErrAmbiguousRemote; none → ErrNoRemote.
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
	switch len(remotes) {
	case 0:
		return "", ErrNoRemote
	case 1:
		return remotes[0], nil
	default:
		return "", ErrAmbiguousRemote
	}
}

// remoteHeadsTimeout bounds the background ls-remote so an unreachable host never hangs.
const remoteHeadsTimeout = 20 * time.Second

// RemoteHeads asks the current branch's upstream remote for that branch's head (git ls-remote,
// no fetch) and pairs it with the local tracking ref: {"remote": h, "tracking": h}. A detached
// HEAD, a branch without an upstream, a local-path upstream (".") or an upstream branch the
// remote no longer has gives an empty map. It is for background polling: git never prompts
// (GIT_TERMINAL_PROMPT=0, credential managers told to stay non-interactive) and it times out.
func (r *Repo) RemoteHeads(ctx context.Context) (map[string]string, error) {
	empty := map[string]string{}
	b, err := r.currentBranch(ctx)
	if err != nil {
		if errors.Is(err, ErrDetached) {
			return empty, nil
		}
		return nil, err
	}
	cfg := func(key string) string {
		out, err := r.read(ctx, "config", "--get", "branch."+b+"."+key)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	remote, ref := cfg("remote"), cfg("merge")
	if remote == "" || remote == "." || !strings.HasPrefix(ref, "refs/heads/") {
		return empty, nil
	}
	tr, err := r.read(ctx, "rev-parse", "--verify", "-q", "@{upstream}")
	if err != nil {
		return empty, nil // no tracking ref yet (never fetched)
	}
	ctx, cancel := context.WithTimeout(ctx, remoteHeadsTimeout)
	defer cancel()
	rr, args := r.lsRemoteCmd(remote, ref)
	out, err := rr.Run(ctx, r.root, args...)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == ref {
			return map[string]string{"remote": f[0], "tracking": strings.TrimSpace(string(tr))}, nil
		}
	}
	return empty, nil
}

// lsRemoteCmd is the runner and arguments of the background ls-remote: never prompts (see
// execx.NoPrompt; GIT_TERMINAL_PROMPT=0 is already in the runner's environment).
func (r *Repo) lsRemoteCmd(remote, ref string) (execx.Runner, []string) {
	rr, pre := execx.NoPrompt(r.runner, true)
	rr.Env = append(rr.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	return rr, withBase(append(pre, "ls-remote", "--heads", remote, ref))
}
