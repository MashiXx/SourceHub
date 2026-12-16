package svn

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// Fetch is "check for updates": `svn status -u` asks the repository which
// items are out of date (nothing is downloaded). Behind in later Status calls
// is the number of out-of-date items, until the next Fetch or Pull.
func (r *Repo) Fetch(ctx context.Context, progress func(string)) error {
	return r.write(ctx, func() error {
		out, err := r.run(ctx, true, "status", "-u", "--xml", "--ignore-externals")
		if err != nil {
			return err
		}
		entries, err := parseStatus(out)
		if err != nil {
			return err
		}
		n := 0
		locks := map[string]string{}
		for _, e := range entries {
			if e.ReposChanged {
				n++
			}
			if e.ReposLockOwner != "" && e.LockOwner == "" {
				p := e.Path
				if p == "" {
					p = "."
				}
				locks[p] = e.ReposLockOwner
			}
		}
		r.mu.Lock()
		r.remoteLocks = locks
		r.behind = n
		r.mu.Unlock()
		return nil
	})
}

// Pull runs `svn update` (o.Rebase is ignored). Conflicts are postponed and
// show up as conflicted in Status.
func (r *Repo) Pull(ctx context.Context, _ vcs.PullOptions, progress func(string)) error {
	return r.write(ctx, func() error {
		if err := r.runProgress(ctx, progress, "update", "--accept", "postpone"); err != nil {
			return err
		}
		r.mu.Lock()
		r.behind = 0
		r.resetLogLocked()
		r.mu.Unlock()
		return nil
	})
}

// Push is not an SVN operation (commits go straight to the server).
func (r *Repo) Push(context.Context, vcs.PushOptions, func(string)) error {
	return ErrPushUnsupported
}

// runProgress runs a network command in the WC root, reporting output lines.
func (r *Repo) runProgress(ctx context.Context, progress func(string), args ...string) error {
	c := r.creds()
	full, stdin := cmdArgs(true, c, args)
	err := runProgress(ctx, r.exec, r.root, stdin, progress, full)
	if err != nil {
		err = classify(ctx, scrubber{c.pass}.err(err), r.urlForErrors())
	}
	return err
}

// Resolve marks conflicted paths resolved, keeping the working files
// (`svn resolve --accept working`).
func (r *Repo) Resolve(ctx context.Context, paths []string) error {
	var clean []string
	for _, p := range paths {
		_, key, err := r.insideRoot(p)
		if err != nil {
			return err
		}
		clean = append(clean, key)
	}
	if len(clean) == 0 {
		return nil
	}
	return r.write(ctx, func() error {
		return r.withTargets(ctx, clean, "resolve", "--accept", "working")
	})
}

// Cleanup runs `svn cleanup` (releases stale WC locks after an interrupted operation).
func (r *Repo) Cleanup(ctx context.Context) error {
	return r.write(ctx, func() error {
		_, err := r.run(ctx, false, "cleanup")
		return err
	})
}

// Checkout checks out url into dir, which must not exist or be an empty
// directory. user/pass may be empty (svn's own auth cache is used).
func Checkout(ctx context.Context, ex execx.Runner, url, dir, user, pass string, progress func(string)) error {
	c := credentials{user: user, pass: pass}
	if user != "" {
		c.stdin = stdinPasswordOK(ex.Bin)
	}
	return checkout(ctx, ex, url, dir, c, progress)
}

func checkout(ctx context.Context, ex cmdRunner, url, dir string, c credentials, progress func(string)) error {
	if url == "" || strings.HasPrefix(url, "-") {
		return apperr.New(ErrInvalidURL.Code, "url", url)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(abs); err == nil {
		if !fi.IsDir() || !dirEmpty(abs) {
			return apperr.New(ErrCheckoutNotEmpty.Code, "dir", abs)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	args, stdin := cmdArgs(true, c, []string{"checkout", url, abs})
	err = runProgress(ctx, ex, "", stdin, progress, args)
	if err != nil {
		err = classify(ctx, scrubber{c.pass}.err(err), url)
	}
	return err
}

func dirEmpty(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	return errors.Is(err, io.EOF)
}
