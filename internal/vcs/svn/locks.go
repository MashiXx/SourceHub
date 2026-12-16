package svn

import (
	"context"
	"strings"

	"sourcehub/internal/apperr"
)

// Lock locks paths (`svn lock -m message`; steal takes the lock from another
// user). Locking needs the repository: credentials are those of Pull.
func (r *Repo) Lock(ctx context.Context, paths []string, message string, steal bool) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	args := []string{"lock", "--encoding", "UTF-8"}
	var cleanMsg func()
	if m := strings.ReplaceAll(message, "\r\n", "\n"); strings.TrimSpace(m) != "" {
		var mf string
		if mf, cleanMsg, err = writeTemp("sourcehub-svn-msg-*.txt", []byte(m)); err != nil {
			return err
		}
		defer cleanMsg()
		args = append(args, "-F", mf)
	}
	if steal {
		args = append(args, "--force")
	}
	return r.write(ctx, func() error {
		err := r.withTargetsNet(ctx, keys, args...)
		if err != nil && strings.Contains(err.Error(), "160035") {
			return apperr.Wrap(ErrAlreadyLocked.Code, err)
		}
		r.forgetRemoteLocks(keys)
		return err
	})
}

// Unlock releases the locks (`svn unlock`; force breaks one held by someone else).
func (r *Repo) Unlock(ctx context.Context, paths []string, force bool) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	args := []string{"unlock"}
	if force {
		args = append(args, "--force")
	}
	return r.write(ctx, func() error {
		err := r.withTargetsNet(ctx, keys, args...)
		r.forgetRemoteLocks(keys)
		return err
	})
}

// forgetRemoteLocks drops the remembered repository locks of paths (their
// state just changed; the next "check for updates" learns the new one).
func (r *Repo) forgetRemoteLocks(keys []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range keys {
		delete(r.remoteLocks, k)
	}
}

// withTargetsNet is withTargets for commands that talk to the repository.
func (r *Repo) withTargetsNet(ctx context.Context, paths []string, args ...string) error {
	tf, cleanup, err := targetsFile(paths)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = r.run(ctx, true, append(args, "--targets", tf)...)
	return err
}
