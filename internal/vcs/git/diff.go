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
	"unicode/utf8"

	"sourcehub/internal/vcs"
)

// maxDiffBytes is the largest side (in bytes) FileDiff will load.
const maxDiffBytes = 2 << 20

// binarySniffBytes is how much of each side is scanned for a NUL byte.
const binarySniffBytes = 8000

// diffSide is one side of a diff: a blob in a revision's tree, in the index,
// or a working-tree file.
type diffSide struct {
	rev   string // tree side: revision ("HEAD", "<hash>", "<hash>^")
	index bool   // index side (stage 0)
	path  string // slash-separated repo-relative path (tree / index side)
	disk  string // absolute path of a working-tree file
	oid   string // blob id, once resolved
	none  bool   // verified absent (unborn HEAD, root commit's parent, path not in tree/index, not a blob)
	// special: the path is a symlink or submodule on this side (its "content"
	// is a link target / nothing, not a file).
	special bool
}

// FileDiff returns both full sides of one file so the UI can render the diff.
//
// A side is empty only when it is verified absent (see resolveSide); any
// other git failure — an unknown revision, a corrupt or missing object, a
// filter that fails while the raw blob can't be read either — is returned.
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
		oldSide = diffSide{rev: req.Commit + "^", path: oldPath}
		newSide = diffSide{rev: req.Commit, path: path}
		if stashRefRe.MatchString(req.Commit) && r.stashHasUntracked(ctx, req.Commit, path) {
			// An untracked file lives only in the stash's third parent.
			oldSide = diffSide{none: true}
			newSide = diffSide{rev: req.Commit + "^3", path: path}
		}
	case req.Staged:
		oldSide = diffSide{rev: "HEAD", path: oldPath}
		newSide = diffSide{index: true, path: path}
	default:
		oldSide = diffSide{index: true, path: path}
		newSide = diffSide{disk: filepath.Join(r.root, filepath.FromSlash(path))}
	}
	if req.Commit != "" {
		// The commit itself must exist; only its parent may be absent.
		if err := r.verifyCommit(ctx, req.Commit); err != nil {
			return res, err
		}
	}

	oldSize, err := r.sideSize(ctx, &oldSide)
	if err != nil {
		return res, err
	}
	newSize, err := r.sideSize(ctx, &newSide)
	if err != nil {
		return res, err
	}
	res.NotRegular = oldSide.special || newSide.special
	// Previewable images may be larger (their text is never loaded).
	imgMIME := vcs.ImageMIME(req.Path)
	limit := int64(maxDiffBytes)
	if imgMIME != "" && !res.NotRegular {
		limit = vcs.MaxImageBytes
	} else {
		imgMIME = ""
	}
	if oldSize > limit || newSize > limit {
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
	res.NotRegular = oldSide.special || newSide.special
	if imgMIME != "" {
		res.OldImage = vcs.ImageDataURL(imgMIME, oldData)
		res.NewImage = vcs.ImageDataURL(imgMIME, newData)
		// An SVG is also text: keep the text diff when it is small enough.
		if imgMIME != vcs.MIMESVG || len(oldData) > maxDiffBytes || len(newData) > maxDiffBytes || isBinary(oldData) || isBinary(newData) {
			res.Binary = true
			return res, nil
		}
	}
	if isBinary(oldData) || isBinary(newData) {
		res.Binary = true
		return res, nil
	}
	res.NotUTF8 = !utf8.Valid(oldData) || !utf8.Valid(newData)
	res.Old = string(oldData)
	res.New = string(newData)
	return res, nil
}

// stashHasUntracked reports whether path is stored in stash's untracked-files commit (^3).
func (r *Repo) stashHasUntracked(ctx context.Context, stash, path string) bool {
	out, err := r.read(ctx, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", "--name-only", "--end-of-options", stash+"^3^{tree}", "--", path)
	return err == nil && strings.TrimRight(string(out), "\x00") == path
}

// verifyCommit fails unless rev names an existing commit.
func (r *Repo) verifyCommit(ctx context.Context, rev string) error {
	_, err := r.read(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	return err
}

// revAbsent reports whether a tree side's revision legitimately does not
// exist: HEAD of an unborn branch, or the parent of a root commit. Other
// unresolvable revisions are errors.
func (r *Repo) revAbsent(ctx context.Context, rev string) (bool, error) {
	if r.verifyCommit(ctx, rev) == nil {
		return false, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if rev == "HEAD" {
		ref, err := r.read(ctx, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return false, err // detached HEAD that does not resolve
		}
		if _, err := r.read(ctx, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(ref))); err != nil {
			return true, nil // unborn branch: no commits yet
		}
		return false, r.verifyCommit(ctx, rev) // the ref exists but is broken
	}
	if base, ok := strings.CutSuffix(rev, "^"); ok {
		if err := r.verifyCommit(ctx, base); err != nil {
			return false, err
		}
		// base exists: a root commit has no parent. A parent that is named
		// but missing (corruption) still resolves here and fails later.
		out, err := r.read(ctx, "rev-list", "--parents", "-n", "1", "--end-of-options", base)
		if err != nil {
			return false, err
		}
		if len(strings.Fields(string(out))) == 1 {
			return true, nil
		}
	}
	return false, r.verifyCommit(ctx, rev)
}

// resolveSide sets s.oid to the side's blob, or s.none when the path is
// verified absent: not in the revision's tree / the index (stage 0), or not
// a blob there (a tree, a submodule). Paths are matched literally.
func (r *Repo) resolveSide(ctx context.Context, s *diffSide) error {
	var out []byte
	var err error
	if s.index {
		out, err = r.read(ctx, "--literal-pathspecs", "ls-files", "--stage", "-z", "--", s.path)
	} else {
		absent, aerr := r.revAbsent(ctx, s.rev)
		if aerr != nil {
			return aerr
		}
		if absent {
			s.none = true
			return nil
		}
		out, err = r.read(ctx, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", "--end-of-options", s.rev+"^{tree}", "--", s.path)
	}
	if err != nil {
		return err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok || p != s.path {
			continue
		}
		f := strings.Fields(meta)
		// ls-tree: <mode> <type> <oid>; ls-files --stage: <mode> <oid> <stage>
		if s.index {
			if len(f) == 3 && f[2] == "0" && f[0] == "160000" {
				s.special = true
			}
			if len(f) == 3 && f[2] == "0" && f[0] != "160000" {
				s.oid = f[1]
				s.special = f[0] == "120000"
				return nil
			}
			continue
		}
		if len(f) == 3 && f[1] == "commit" {
			s.special = true
		}
		if len(f) == 3 && f[1] == "blob" {
			s.oid = f[2]
			s.special = f[0] == "120000"
			return nil
		}
	}
	s.none = true
	return nil
}

// sideSize returns the side's size, marking it none when it does not exist.
func (r *Repo) sideSize(ctx context.Context, s *diffSide) (int64, error) {
	if s.disk != "" {
		if li, err := os.Lstat(s.disk); err == nil && li.Mode()&fs.ModeSymlink != 0 {
			s.special = true
		}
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
	if s.none { // pre-marked absent (e.g. old side of a stashed untracked file)
		return 0, nil
	}
	if err := r.resolveSide(ctx, s); err != nil || s.none {
		return 0, err
	}
	out, err := r.read(ctx, "cat-file", "-s", s.oid) // fails for a missing/corrupt object
	if err != nil {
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
	out, err := r.read(ctx, "cat-file", "--filters", "--path="+s.path, s.oid)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		// A filter can fail (e.g. LFS repo without git-lfs installed):
		// fall back to the raw blob rather than failing the whole diff. If
		// the raw blob can't be read either (missing/corrupt object), fail.
		if raw, rawErr := r.read(ctx, "cat-file", "blob", s.oid); rawErr == nil {
			return raw, nil
		}
		return nil, err
	}
	return out, nil
}

func isBinary(b []byte) bool {
	if len(b) > binarySniffBytes {
		b = b[:binarySniffBytes]
	}
	return bytes.IndexByte(b, 0) >= 0
}
