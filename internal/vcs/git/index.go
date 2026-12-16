package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.LineStager = (*Repo)(nil)

// indexEntry is path's stage-0 index entry (oid == "" when absent).
type indexEntry struct {
	mode       string
	oid        string
	conflicted bool // the path has stage 1–3 entries (unmerged)
}

// lineTarget resolves a client path for line staging: the absolute path and
// the canonical slash-separated repo-relative path git uses.
func (r *Repo) lineTarget(path string) (abs, rel string, err error) {
	abs, err = r.insideRoot(path)
	if err != nil {
		return "", "", err
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return "", "", err
	}
	sub, err := filepath.Rel(root, abs)
	if err != nil {
		return "", "", err
	}
	return abs, filepath.ToSlash(sub), nil
}

func errLineUnsupported(rel, reason string) error {
	return apperr.New("line_staging_unsupported", "path", rel, "reason", reason)
}

func errContentChanged(rel string) error {
	return apperr.New("content_changed", "path", rel)
}

// readIndexEntry lists rel's index entries (paths matched literally and exactly).
func (r *Repo) readIndexEntry(ctx context.Context, rel string) (indexEntry, error) {
	var e indexEntry
	out, err := r.read(ctx, "--literal-pathspecs", "ls-files", "--stage", "-z", "--", rel)
	if err != nil {
		return e, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok || p != rel {
			continue
		}
		f := strings.Fields(meta) // <mode> <oid> <stage>
		if len(f) != 3 {
			continue
		}
		if f[2] != "0" {
			e.conflicted = true
			continue
		}
		e.mode, e.oid = f[0], f[1]
	}
	return e, nil
}

// SetIndexContent replaces rel's index content with content (working-file
// form; hash-object --path applies the clean filters, e.g. CRLF → LF under
// core.autocrlf). It fails with content_changed unless the current index
// content — read the way FileDiff shows it (smudged, working-file form) —
// equals expectedIndex ("" for a path not in the index). The mode of an
// existing entry is kept; otherwise HEAD's mode (a staged deletion), else the
// working file's executable bit.
// When content is "" and HEAD does not have the path, the entry is removed
// instead (unstaging every line of a new file leaves it untracked rather than
// staged as an empty file). Check and update run in one queue job.
func (r *Repo) SetIndexContent(ctx context.Context, path, expectedIndex, content string) error {
	abs, rel, err := r.lineTarget(path)
	if err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		ent, err := r.readIndexEntry(ctx, rel)
		if err != nil {
			return err
		}
		if ent.conflicted {
			return errLineUnsupported(rel, "conflict")
		}
		if ent.mode == "120000" || ent.mode == "160000" {
			return errLineUnsupported(rel, "not_file")
		}
		cur := ""
		if ent.oid != "" {
			data, err := r.sideRead(ctx, diffSide{index: true, path: rel, oid: ent.oid})
			if err != nil {
				return err
			}
			if !utf8.Valid(data) {
				return errLineUnsupported(rel, "encoding")
			}
			cur = string(data)
		}
		if cur != expectedIndex {
			return errContentChanged(rel)
		}
		headMode, err := r.headMode(ctx, rel)
		if err != nil {
			return err
		}
		if content == "" && headMode == "" {
			if ent.oid == "" {
				return nil
			}
			_, err := r.runNow(ctx, nil, "update-index", "--force-remove", "--", rel)
			return err
		}
		mode := ent.mode
		if mode == "" {
			mode = headMode // a staged deletion being partly unstaged
		}
		if mode == "120000" || mode == "160000" {
			return errLineUnsupported(rel, "not_file")
		}
		if mode == "" {
			mode = "100644"
			fi, err := os.Lstat(abs)
			switch {
			case err == nil && fi.Mode()&fs.ModeSymlink != 0:
				return errLineUnsupported(rel, "not_file")
			case err == nil && runtime.GOOS != "windows" && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0:
				mode = "100755"
			case err != nil && !errors.Is(err, fs.ErrNotExist):
				return err
			}
		}
		out, err := r.runNow(ctx, []byte(content), "hash-object", "-w", "--path="+rel, "--stdin")
		if err != nil {
			return err
		}
		oid := strings.TrimSpace(string(out))
		if oid == "" {
			return errors.New("git hash-object returned no object id")
		}
		_, err = r.runNow(ctx, nil, "update-index", "--add", "--cacheinfo", mode, oid, rel)
		return err
	})
}

// headMode returns the mode of rel in HEAD's tree ("" when HEAD is unborn or
// does not have rel as a blob).
func (r *Repo) headMode(ctx context.Context, rel string) (string, error) {
	absent, err := r.revAbsent(ctx, "HEAD")
	if err != nil || absent {
		return "", err
	}
	out, err := r.read(ctx, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", "HEAD", "--", rel)
	if err != nil {
		return "", err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok || p != rel {
			continue
		}
		if f := strings.Fields(meta); len(f) == 3 && f[1] == "blob" {
			return f[0], nil
		}
	}
	return "", nil
}

// SetWorkingContent replaces the working file with content, failing with
// content_changed unless the file's current bytes equal expectedWorking (""
// for a missing file, which is then created with the index entry's mode).
// The file is written to a temporary file in the same directory, given the
// original permissions and renamed over the original, so a failure never
// leaves a half-written file; the content is checked again right before the
// rename. Links and other non-regular files are refused.
func (r *Repo) SetWorkingContent(ctx context.Context, path, expectedWorking, content string) error {
	abs, rel, err := r.lineTarget(path)
	if err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		perm, exists, err := r.checkWorking(abs, rel, expectedWorking)
		if err != nil {
			return err
		}
		if !exists {
			perm = 0o644
			ent, err := r.readIndexEntry(ctx, rel)
			if err != nil {
				return err
			}
			if ent.mode == "100755" {
				perm = 0o755
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := filepath.Dir(abs)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, "."+filepath.Base(abs)+".sourcehub-*")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		done := false
		defer func() {
			if !done {
				_ = os.Remove(tmpName)
			}
		}()
		if _, err := tmp.WriteString(content); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		if err := os.Chmod(tmpName, perm); err != nil {
			return err
		}
		// Re-check right before replacing (narrows the window for an
		// external editor writing the file meanwhile).
		if _, _, err := r.checkWorking(abs, rel, expectedWorking); err != nil {
			return err
		}
		if err := os.Rename(tmpName, abs); err != nil {
			return err
		}
		done = true
		return nil
	})
}

// checkWorking compares the working file with expected. It returns the
// file's permissions and whether it exists.
func (r *Repo) checkWorking(abs, rel, expected string) (fs.FileMode, bool, error) {
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		if expected != "" {
			return 0, false, errContentChanged(rel)
		}
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !fi.Mode().IsRegular() {
		return 0, false, errLineUnsupported(rel, "not_file")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return 0, false, err
	}
	if !utf8.Valid(data) {
		return 0, false, errLineUnsupported(rel, "encoding")
	}
	if !bytes.Equal(data, []byte(expected)) {
		return 0, false, errContentChanged(rel)
	}
	return fi.Mode().Perm(), true, nil
}
