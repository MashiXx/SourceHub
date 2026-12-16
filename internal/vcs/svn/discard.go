package svn

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

// Discard throws away local changes.
//
// Versioned changes are reverted (`svn revert`): modified/conflicted paths
// with --depth=empty; added, deleted, missing, replaced and renamed paths (and
// a rename's OldPath) with --depth=infinity, since a directory's add/delete
// covers its children (reverting a plain add leaves the file on disk,
// unversioned; svn 1.14 removes an unmodified copied/moved-here file).
//
// Untracked paths are deleted from disk with the same safety as Git: the path
// must be inside the root, outside any .svn/.git, have no symlink/junction
// ancestor, must not be or contain a nested working copy or repository, and
// must still be unversioned in a fresh status taken inside the same queue job.
// Links are recognised with the shared Windows reparse-tag check
// (fsx.IsLink), deletion never descends into a link (fsx.RemoveTree), and
// the ancestor/nested checks are repeated immediately before each deletion,
// after the (possibly slow) revert commands. This is not atomic: another
// process could still swap a directory for a link between that last check
// and the delete; the window is only kept as small as path-based calls allow.
func (r *Repo) Discard(ctx context.Context, cs []vcs.FileChange) error {
	return r.DiscardChecked(ctx, cs, nil)
}

var _ vcs.CheckedDiscarder = (*Repo)(nil)

// DiscardChecked is Discard with verify run first inside the queue job (see
// vcs.CheckedDiscarder).
func (r *Repo) DiscardChecked(ctx context.Context, cs []vcs.FileChange, verify func(context.Context) error) error {
	type target struct{ rel, key, abs string }
	var remove []target
	var tracked []vcs.FileChange
	for _, c := range cs {
		if c.Kind != vcs.Untracked {
			tracked = append(tracked, c)
			continue
		}
		abs, key, err := r.insideRoot(c.Path)
		if err != nil {
			return err
		}
		remove = append(remove, target{rel: c.Path, key: key, abs: abs})
	}
	for _, t := range remove {
		if err := r.checkDeletable(t.rel, t.abs); err != nil {
			return err
		}
	}
	return r.write(ctx, func() error {
		if verify != nil {
			if err := verify(ctx); err != nil {
				return err
			}
		}
		entries, err := r.localStatus(ctx)
		if err != nil {
			return err
		}
		item := map[string]string{}
		for _, e := range entries {
			item[e.Path] = e.Item
			if e.Path == "" {
				item["."] = e.Item
			}
		}
		var doomed []target
		for _, t := range remove {
			if _, err := os.Lstat(t.abs); errors.Is(err, fs.ErrNotExist) {
				continue // already gone
			}
			if err := r.checkDeletable(t.rel, t.abs); err != nil {
				return err
			}
			if item[t.key] != "unversioned" {
				return pathErr(ErrDiscardNotUnvers, t.rel)
			}
			doomed = append(doomed, t)
		}
		var shallow, deep []string
		seen := map[string]bool{}
		add := func(list *[]string, p string) {
			if p != "" && !seen[p] {
				seen[p] = true
				*list = append(*list, p)
			}
		}
		for _, c := range tracked {
			p := cleanRel(c.Path)
			if p == "" {
				p = "."
			}
			it, ok := item[p]
			if !ok || it == "unversioned" {
				continue // no longer changed, or not versioned: nothing to revert
			}
			switch it {
			case "added", "deleted", "missing", "replaced":
				add(&deep, p)
			default:
				add(&shallow, p)
			}
			if c.OldPath != "" {
				add(&deep, cleanRel(c.OldPath))
			}
		}
		if err := r.revert(ctx, "empty", shallow); err != nil {
			return err
		}
		if err := r.revert(ctx, "infinity", deep); err != nil {
			return err
		}
		for _, t := range doomed {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Re-check right before deleting (the reverts above may have taken a while).
			if err := r.checkDeletable(t.rel, t.abs); err != nil {
				return err
			}
			if err := fsx.RemoveTree(t.abs); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repo) revert(ctx context.Context, depth string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	tf, cleanup, err := targetsFile(paths)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = r.run(ctx, false, "revert", "--depth", depth, "--targets", tf)
	return err
}

// insideRoot resolves a root-relative path and rejects anything that escapes
// the working copy, is the root itself, or has a .svn/.git component. It
// returns the absolute path and the slash-separated key status uses.
func (r *Repo) insideRoot(rel string) (abs, key string, err error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", "", pathErr(ErrInvalidPath, rel)
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return "", "", err
	}
	abs = filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
	sub, err := filepath.Rel(root, abs)
	if err != nil || sub == "." || sub == ".." || strings.HasPrefix(sub, ".."+string(filepath.Separator)) || filepath.IsAbs(sub) {
		return "", "", pathErr(ErrPathOutsideRepo, rel)
	}
	key = filepath.ToSlash(sub)
	for _, part := range strings.Split(key, "/") {
		if isAdminName(part) {
			return "", "", pathErr(ErrPathInAdminDir, rel)
		}
	}
	return abs, key, nil
}

// checkDeletable refuses symlink/junction ancestors (between the root and the
// target) and targets that are, or contain, a nested .svn/.git. The target
// itself may be a link: fsx.RemoveTree deletes only the link, and the nested
// walk does not follow links either.
func (r *Repo) checkDeletable(rel, abs string) error {
	root, err := filepath.Abs(r.root)
	if err != nil {
		return err
	}
	sub, err := filepath.Rel(root, abs)
	if err != nil {
		return err
	}
	link, err := fsx.HasLinkParent(root, sub)
	if err != nil {
		return err
	}
	if link {
		return pathErr(ErrDiscardLink, rel)
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if !fi.IsDir() {
		return nil
	}
	found := false
	err = filepath.WalkDir(abs, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if isAdminName(d.Name()) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if found {
		return pathErr(ErrDiscardNested, rel)
	}
	return err
}
