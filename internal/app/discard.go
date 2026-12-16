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

// fingerprintDirMax bounds the entries a directory fingerprint walks; beyond
// it the fingerprint fails closed (fingerprint_limit) instead of being
// truncated. A variable so tests can lower it.
var fingerprintDirMax = 200000

// Fingerprints returns a cheap identity per repo-relative path (slash or
// backslash separated) for the discard confirmation: "absent", "dir:…"
// (names, types and content hashes of the tree), "link:<target>", or
// "file:<size>:<sha256>". Everything is a streamed full-content hash (no
// size/mtime shortcuts); unreadable entries or a directory with more than
// fingerprintDirMax entries fail with fingerprint_failed / fingerprint_limit
// rather than weakening the check. DiscardChecked compares them again right before discarding.
func (a *App) Fingerprints(id string, paths []string) (map[string]string, error) {
	r, err := a.repo(id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		fp, err := fingerprint(a.root, r.Root(), p)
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
		verify := func(ctx context.Context) error { return verifyUnchanged(ctx, r, changes, fingerprints) }
		if cd, ok := r.(vcs.CheckedDiscarder); ok {
			// Verification and discard share one write-queue job, so a queued
			// mutation cannot change the target in between.
			return cd.DiscardChecked(ctx, changes, verify)
		}
		if err := verify(ctx); err != nil {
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
			got, err := fingerprint(ctx, r.Root(), p)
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
func fingerprint(ctx context.Context, root, rel string) (string, error) {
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
		target, err := os.Readlink(abs)
		if err != nil {
			return "", apperr.Wrap("fingerprint_failed", err, "path", rel)
		}
		return "link:" + target, nil
	case fi.IsDir():
		return dirFingerprint(ctx, abs, rel)
	case !fi.Mode().IsRegular():
		return fmt.Sprintf("other:%v", fi.Mode().Type()), nil
	}
	h := sha256.New()
	n, err := hashFile(ctx, h, abs)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", apperr.Wrap("fingerprint_failed", err, "path", rel)
	}
	return fmt.Sprintf("file:%d:%s", n, hex.EncodeToString(h.Sum(nil))), nil
}

// ctxReader aborts reads once ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// hashFile streams the whole file into h and returns its size.
func hashFile(ctx context.Context, h io.Writer, abs string) (int64, error) {
	f, err := os.Open(abs)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return io.Copy(h, ctxReader{ctx, f})
}

// dirFingerprint hashes the names, types and full contents of a directory
// tree (not following links). More than fingerprintDirMax entries, or any
// unreadable entry, fails closed.
func dirFingerprint(ctx context.Context, abs, rel string) (string, error) {
	h := sha256.New()
	n := 0
	err := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return apperr.Wrap("fingerprint_failed", err, "path", rel)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if n++; n > fingerprintDirMax {
			return apperr.New("fingerprint_limit", "path", rel, "limit", fingerprintDirMax)
		}
		sub, _ := filepath.Rel(abs, p)
		sub = filepath.ToSlash(sub)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return apperr.Wrap("fingerprint_failed", err, "path", rel+"/"+sub)
			}
			fmt.Fprintf(h, "%s\x00link\x00%s\n", sub, target)
		case d.IsDir():
			fmt.Fprintf(h, "%s\x00dir\n", sub)
		case d.Type().IsRegular():
			fh := sha256.New()
			size, err := hashFile(ctx, fh, p)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return apperr.Wrap("fingerprint_failed", err, "path", rel+"/"+sub)
			}
			fmt.Fprintf(h, "%s\x00file\x00%d\x00%x\n", sub, size, fh.Sum(nil))
		default:
			fmt.Fprintf(h, "%s\x00other\x00%v\n", sub, d.Type())
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return "dir:" + hex.EncodeToString(h.Sum(nil)), nil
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
