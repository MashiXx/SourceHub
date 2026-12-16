package git

import (
	"context"
	"errors"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var _ vcs.RefManager = (*Repo)(nil)

// validRefName rejects names git would refuse, plus anything that could be
// parsed as an option, before git is invoked. kind is "heads" or "tags".
func (r *Repo) validRefName(ctx context.Context, kind, name string) error {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " \t\r\n") {
		return apperr.New("invalid_ref_name", "name", name)
	}
	if _, err := r.read(ctx, "check-ref-format", "refs/"+kind+"/"+name); err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil {
			return apperr.New("invalid_ref_name", "name", name)
		}
		return err
	}
	return nil
}

// validRev rejects revisions that look like options (leading "-").
func validRev(rev string) error {
	if strings.HasPrefix(rev, "-") {
		return apperr.New("invalid_ref_name", "name", rev)
	}
	return nil
}

// mapRefErr turns well-known git failures into structured codes.
func mapRefErr(err error, name string) error {
	if err == nil {
		return nil
	}
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		return err
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "would be overwritten"):
		return apperr.Wrap("checkout_would_overwrite", err, "name", name)
	case strings.Contains(msg, "not fully merged"):
		return apperr.Wrap("branch_not_merged", err, "name", name)
	case strings.Contains(msg, "already exists"):
		return apperr.Wrap("ref_exists", err, "name", name)
	}
	return err
}

func (r *Repo) CreateBranch(ctx context.Context, name, startPoint string, checkout bool) error {
	if err := r.validRefName(ctx, "heads", name); err != nil {
		return err
	}
	if err := validRev(startPoint); err != nil {
		return err
	}
	var args []string
	if checkout {
		args = []string{"switch", "-c", name}
	} else {
		args = []string{"branch", name}
	}
	if startPoint != "" {
		args = append(args, startPoint)
	}
	_, err := r.write(ctx, args...)
	return mapRefErr(err, name)
}

func (r *Repo) CheckoutBranch(ctx context.Context, name string) error {
	if err := validRev(name); err != nil || name == "" {
		return apperr.New("invalid_ref_name", "name", name)
	}
	// Decide local/remote and switch in one queue job so the decision can't go stale.
	return r.queue.DoCtx(ctx, func() error {
		has := func(ref string) bool {
			_, err := r.runNow(ctx, nil, "show-ref", "--verify", "--quiet", ref)
			return err == nil
		}
		var args []string
		switch {
		case has("refs/heads/" + name):
			args = []string{"switch", name}
		case has("refs/remotes/" + name):
			// A local namesake (common after a fetch) is switched to as is: never reset or re-pointed.
			if local := name[strings.Index(name, "/")+1:]; strings.Contains(name, "/") && has("refs/heads/"+local) {
				args = []string{"switch", local}
			} else {
				args = []string{"switch", "--track", name}
			}
		default:
			args = []string{"switch", "--detach", name}
		}
		_, err := r.runNow(ctx, nil, args...)
		return mapRefErr(err, name)
	})
}

func (r *Repo) RenameBranch(ctx context.Context, oldName, newName string) error {
	if err := validRev(oldName); err != nil {
		return err
	}
	if err := r.validRefName(ctx, "heads", newName); err != nil {
		return err
	}
	_, err := r.write(ctx, "branch", "-m", oldName, newName)
	return mapRefErr(err, newName)
}

func (r *Repo) DeleteBranch(ctx context.Context, name string, force bool) error {
	if err := validRev(name); err != nil {
		return err
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := r.write(ctx, "branch", flag, name)
	return mapRefErr(err, name)
}

func (r *Repo) SetUpstream(ctx context.Context, branch, upstream string) error {
	if err := validRev(branch); err != nil {
		return err
	}
	if upstream == "" {
		_, err := r.write(ctx, "branch", "--unset-upstream", branch)
		return err
	}
	if err := validRev(upstream); err != nil {
		return err
	}
	_, err := r.write(ctx, "branch", "--set-upstream-to="+upstream, branch)
	return err
}

func (r *Repo) CreateTag(ctx context.Context, name, target, message string) error {
	if err := r.validRefName(ctx, "tags", name); err != nil {
		return err
	}
	if err := validRev(target); err != nil {
		return err
	}
	args := []string{"tag"}
	var stdin []byte
	if message != "" {
		args = append(args, "-a", "-F", "-")
		stdin = []byte(message)
	}
	args = append(args, name)
	if target != "" {
		args = append(args, target)
	}
	_, err := r.writeInput(ctx, stdin, args...)
	return mapRefErr(err, name)
}

func (r *Repo) DeleteTag(ctx context.Context, name string) error {
	if err := validRev(name); err != nil {
		return err
	}
	_, err := r.write(ctx, "tag", "-d", name)
	return err
}

func (r *Repo) PushTag(ctx context.Context, remote, name string, del bool) error {
	if err := r.validRefName(ctx, "tags", name); err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		if remote == "" {
			var err error
			if remote, err = r.defaultRemote(ctx); err != nil {
				return err
			}
		} else if err := validRev(remote); err != nil {
			return err
		}
		ref := "refs/tags/" + name
		if del {
			ref = ":" + ref
		}
		return r.streamNow(ctx, nil, "push", remote, ref)
	})
}
