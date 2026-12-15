// Package fsx holds link-aware file-system helpers shared by the Git and SVN
// backends (discarding untracked files must never reach outside the repo).
//
// None of these checks is atomic with the deletion that follows it: another
// process can still replace a checked directory with a link between the check
// and the delete. Callers re-check immediately before each deletion to keep
// that window as small as possible, and RemoveTree itself never descends into
// a link it meets, but the race cannot be closed completely with path-based
// Win32/POSIX calls.
package fsx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// HasLinkParent reports whether any directory between root (exclusive) and
// root/rel (exclusive) is a symlink, junction or other redirecting reparse
// point. rel is slash- or OS-separated and relative to root. A missing
// component yields false, nil (the target is gone too; deleting it is a no-op).
// rel itself may be a link: RemoveTree deletes it as a link.
func HasLinkParent(root, rel string) (bool, error) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := root
	for _, part := range parts[:len(parts)-1] {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		link, err := IsLink(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		if link {
			return true, nil
		}
	}
	return false, nil
}

// RemoveTree deletes p like os.RemoveAll, except that it never descends into
// a symlink or junction: those are removed as links, so nothing outside p is
// touched. A missing p is not an error.
func RemoveTree(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	link, err := IsLink(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if link || !fi.IsDir() {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	entries, err := os.ReadDir(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if err := RemoveTree(filepath.Join(p, e.Name())); err != nil {
			return err
		}
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
