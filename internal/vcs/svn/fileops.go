package svn

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"
)

var (
	_ vcs.FileOps = (*Repo)(nil)
	_ vcs.Updater = (*Repo)(nil)
)

// Update updates the working copy to rev ("" or "HEAD" = newest; "1234" or
// "r1234" = that revision, older ones included). Text conflicts are
// postponed (they show up as conflicted in Status). Credentials and network
// settings are those of Pull; svn+ssh uses the user's SVN_SSH / system ssh,
// since the runner keeps the process environment.
func (r *Repo) Update(ctx context.Context, rev string, progress func(string)) error {
	args := []string{"update", "--accept", "postpone"}
	if rev = strings.TrimSpace(rev); rev != "" && !strings.EqualFold(rev, "HEAD") {
		n, err := parseRev(rev)
		if err != nil {
			return err
		}
		args = append(args, "-r", strconv.FormatInt(n, 10))
	}
	return r.write(ctx, func() error {
		if err := r.runProgress(ctx, progress, args...); err != nil {
			return err
		}
		r.mu.Lock()
		r.behind = 0
		// The root now sits at the requested revision: a newer revision this
		// Repo committed earlier must not override it.
		r.commitRev = 0
		r.resetLogLocked()
		r.mu.Unlock()
		return nil
	})
}

// Add schedules paths for addition (`svn add --parents --force`: unversioned
// parents are added too; already versioned paths are not an error).
func (r *Repo) Add(ctx context.Context, paths []string) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.write(ctx, func() error {
		return r.withTargets(ctx, keys, "add", "--parents", "--force")
	})
}

// Remove schedules paths for deletion (`svn delete --force`, with
// --keep-local the files stay on disk).
func (r *Repo) Remove(ctx context.Context, paths []string, keepLocal bool) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	args := []string{"delete", "--force"}
	if keepLocal {
		args = append(args, "--keep-local")
	}
	return r.write(ctx, func() error {
		return r.withTargets(ctx, keys, args...)
	})
}

// Move renames from to to (`svn move --parents`). A path svn does not know
// (unversioned) is plainly renamed on disk.
func (r *Repo) Move(ctx context.Context, from, to string) error {
	fromRel, toRel, err := vcs.CheckMove(r.root, from, to, isAdminName)
	if err != nil {
		return err
	}
	return r.write(ctx, func() error {
		// "./" keeps names such as "-r" from being read as options (a "--" would
		// not do: run appends --non-interactive after the arguments); the
		// source's trailing "@" stops an "@" in the name from being read as a peg.
		_, err := r.run(ctx, false, "move", "--parents", localArg(fromRel), "./"+toRel)
		if err == nil || !isAbsent(ctx, err) {
			return err
		}
		return renameOnDisk(r.root, fromRel, toRel)
	})
}

// keys validates paths and returns their clean root-relative keys.
func (r *Repo) keys(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		_, key, err := r.insideRoot(p)
		if err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, nil
}

// renameOnDisk moves an unversioned path, creating the target's folder.
func renameOnDisk(root, from, to string) error {
	dst := filepath.Join(root, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(filepath.Join(root, filepath.FromSlash(from)), dst)
}
