package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// maxDiffBytes is the largest side (in bytes) FileDiff will load.
const maxDiffBytes = 2 << 20

// binarySniffBytes is how much of each side is scanned for a NUL byte.
const binarySniffBytes = 8000

// diffSide is one side of a diff: a git object spec or a working-tree file.
type diffSide struct {
	spec string // git object spec, e.g. "HEAD:a.txt", ":a.txt"; "" → use disk or empty
	disk string // absolute path of a working-tree file
	none bool   // side does not exist (e.g. root commit parent)
}

// FileDiff returns both full sides of one file so the UI can render the diff.
func (r *Repo) FileDiff(ctx context.Context, req vcs.DiffRequest) (vcs.FileDiff, error) {
	res := vcs.FileDiff{Path: req.Path}
	path := filepath.ToSlash(req.Path)
	oldPath := path
	if req.OldPath != "" {
		oldPath = filepath.ToSlash(req.OldPath)
	}

	var oldSide, newSide diffSide
	switch {
	case req.Commit != "":
		oldSide = diffSide{spec: req.Commit + "^:" + oldPath}
		newSide = diffSide{spec: req.Commit + ":" + path}
	case req.Staged:
		oldSide = diffSide{spec: "HEAD:" + oldPath}
		newSide = diffSide{spec: ":" + path}
	default:
		oldSide = diffSide{spec: ":" + path}
		newSide = diffSide{disk: filepath.Join(r.root, filepath.FromSlash(path))}
	}

	oldSize, err := r.sideSize(ctx, &oldSide)
	if err != nil {
		return res, err
	}
	newSize, err := r.sideSize(ctx, &newSide)
	if err != nil {
		return res, err
	}
	if oldSize > maxDiffBytes || newSize > maxDiffBytes {
		res.TooLarge = true
		return res, nil
	}

	oldData, err := r.sideRead(ctx, oldSide)
	if err != nil {
		return res, err
	}
	newData, err := r.sideRead(ctx, newSide)
	if err != nil {
		return res, err
	}
	if isBinary(oldData) || isBinary(newData) {
		res.Binary = true
		return res, nil
	}
	res.Old = string(oldData)
	res.New = string(newData)
	return res, nil
}

// sideSize returns the side's size, marking it none when it does not exist.
func (r *Repo) sideSize(ctx context.Context, s *diffSide) (int64, error) {
	if s.disk != "" {
		fi, err := os.Stat(s.disk)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				s.none = true
				return 0, nil
			}
			return 0, err
		}
		if !fi.Mode().IsRegular() {
			s.none = true
			return 0, nil
		}
		return fi.Size(), nil
	}
	out, err := r.read(ctx, "cat-file", "-s", s.spec)
	if err != nil {
		if missingObject(ctx, err) {
			s.none = true
			return 0, nil
		}
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) sideRead(ctx context.Context, s diffSide) ([]byte, error) {
	if s.none {
		return nil, nil
	}
	if s.disk != "" {
		return os.ReadFile(s.disk)
	}
	// --filters applies smudge/EOL/working-tree-encoding conversion so every
	// side is compared in its working-file form (no spurious CRLF diffs).
	out, err := r.read(ctx, "cat-file", "--filters", s.spec)
	if err != nil {
		if missingObject(ctx, err) { // e.g. spec names a tree or submodule
			return nil, nil
		}
		// A filter can fail (e.g. LFS repo without git-lfs installed):
		// fall back to the raw blob rather than failing the whole diff.
		if raw, rawErr := r.read(ctx, "cat-file", "blob", s.spec); rawErr == nil {
			return raw, nil
		}
		return nil, err
	}
	return out, nil
}

// missingObject reports whether err is git failing to resolve an object spec
// (no HEAD, root commit parent, path absent at that revision, not a blob).
func missingObject(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var ce *execx.CmdError
	return errors.As(err, &ce) && ce.ExitCode == 128
}

func isBinary(b []byte) bool {
	if len(b) > binarySniffBytes {
		b = b[:binarySniffBytes]
	}
	return bytes.IndexByte(b, 0) >= 0
}
