package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

const (
	// fingerprintHashMax: files up to this size are identified by a SHA-256 of
	// their content; larger ones by size and modification time only.
	fingerprintHashMax = 8 << 20
	// fingerprintDirMax bounds the entries a directory fingerprint walks.
	fingerprintDirMax = 20000
)

// Fingerprints returns a cheap identity per repo-relative path (slash or
// backslash separated) for the discard confirmation: "absent", "dir:…"
// (entry names/sizes/mtimes of the tree, bounded), "link:<target>", or
// "file:<size>:<mtime>:<sha256>" (content hash only for files ≤ 8 MB).
// DiscardChecked compares them again right before discarding.
func (a *App) Fingerprints(id string, paths []string) (map[string]string, error) {
	r, err := a.repo(id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		fp, err := fingerprint(r.Root(), p)
		if err != nil {
			return nil, apperr.Public(err)
		}
		out[p] = fp
	}
	return out, nil
}

// DiscardChecked discards changes like Discard, but only if the repo instance
// is still the one the user looked at (generation, else "stale_repo") and none
// of the files changed since the confirmation dialog was prepared: right
// before calling the VCS it re-reads the status (each change must still be
// listed with the same kind) and recomputes every fingerprint; any difference
// fails with "changed_since_confirm" {paths} and nothing is discarded.
//
// This is a path-based check, not an atomic one: an external process can
// still modify a file in the short window between the final check and the
// VCS discard itself. It closes the much larger window of an open dialog.
func (a *App) DiscardChecked(id string, generation int, changes []vcs.FileChange, fingerprints map[string]string) error {
	return a.withRepoGen(id, generation, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		if err := verifyUnchanged(ctx, r, changes, fingerprints); err != nil {
			return err
		}
		return r.Discard(ctx, changes)
	})
}

// verifyUnchanged fails with changed_since_confirm when a change is no longer
// listed as such or a path's fingerprint differs from the confirmed one.
func verifyUnchanged(ctx context.Context, r vcs.Repository, changes []vcs.FileChange, fps map[string]string) error {
	st, err := r.Status(ctx)
	if err != nil {
		return err
	}
	listed := map[string]vcs.FileChange{}
	for _, c := range st.Unstaged {
		listed[c.Path] = c
	}
	var changed []string
	seen := map[string]bool{}
	mark := func(p string) {
		if !seen[p] {
			seen[p] = true
			changed = append(changed, p)
		}
	}
	for _, c := range changes {
		now, ok := listed[c.Path]
		if !ok || now.Kind != c.Kind || now.OldPath != c.OldPath {
			mark(c.Path)
			continue
		}
		for _, p := range []string{c.Path, c.OldPath} {
			if p == "" {
				continue
			}
			want, ok := fps[p]
			if !ok {
				mark(c.Path)
				break
			}
			got, err := fingerprint(r.Root(), p)
			if err != nil {
				return err
			}
			if got != want {
				mark(c.Path)
				break
			}
		}
	}
	if len(changed) > 0 {
		sort.Strings(changed)
		return apperr.New("changed_since_confirm", "paths", changed)
	}
	return nil
}

// fingerprint computes the identity of one repo-relative path (see Fingerprints).
func fingerprint(root, rel string) (string, error) {
	abs, err := insideRoot(root, rel)
	if err != nil {
		return "", err
	}
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "absent", nil
	}
	if err != nil {
		return "", apperr.Wrap("fingerprint_failed", err, "path", rel)
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, _ := os.Readlink(abs)
		return "link:" + target, nil
	case fi.IsDir():
		return dirFingerprint(abs)
	case !fi.Mode().IsRegular():
		return fmt.Sprintf("other:%v:%d", fi.Mode().Type(), fi.ModTime().UnixNano()), nil
	}
	head := fmt.Sprintf("file:%d:%d", fi.Size(), fi.ModTime().UnixNano())
	if fi.Size() > fingerprintHashMax {
		return head + ":large", nil
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", apperr.Wrap("fingerprint_failed", err, "path", rel)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, fingerprintHashMax+1)); err != nil {
		return "", apperr.Wrap("fingerprint_failed", err, "path", rel)
	}
	return head + ":" + hex.EncodeToString(h.Sum(nil)), nil
}

// dirFingerprint hashes the names, types, sizes and mtimes of a directory
// tree (not following links), bounded by fingerprintDirMax entries.
func dirFingerprint(abs string) (string, error) {
	h := sha256.New()
	n := 0
	errStop := errors.New("stop")
	err := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Fprintf(h, "%s\x00err\n", p)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if n++; n > fingerprintDirMax {
			return errStop
		}
		var size, mtime int64
		if fi, e := d.Info(); e == nil {
			size, mtime = fi.Size(), fi.ModTime().UnixNano()
			if d.IsDir() {
				size = 0
			}
		}
		rel, _ := filepath.Rel(abs, p)
		fmt.Fprintf(h, "%s\x00%v\x00%d\x00%d\n", filepath.ToSlash(rel), d.Type(), size, mtime)
		return nil
	})
	if err != nil && err != errStop {
		return "", err
	}
	suffix := ""
	if n > fingerprintDirMax {
		suffix = ":truncated"
	}
	return "dir:" + hex.EncodeToString(h.Sum(nil)) + suffix, nil
}

// insideRoot resolves a repo-relative path and refuses absolute paths and
// paths that leave the root.
func insideRoot(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", apperr.New("invalid_path", "path", rel)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(filepath.Clean(root), abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", apperr.New("invalid_path", "path", rel)
	}
	return abs, nil
}
