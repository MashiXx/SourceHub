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
	"sourcehub/internal/fsx"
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
		head, err := r.headEntry(ctx, rel)
		if err != nil {
			return err
		}
		// Lines may be copied from the working file (stage) or HEAD (unstage):
		// those sides must survive the trip through the UI unchanged too.
		if err := r.refuseNonUTF8Source(ctx, rel, abs, head); err != nil {
			return err
		}
		fi, ferr := os.Lstat(abs)
		workingAbsent := errors.Is(ferr, fs.ErrNotExist)
		if ferr != nil && !workingAbsent {
			return ferr
		}
		// Nothing left: unstaging every line of a file HEAD lacks makes it
		// untracked again; staging every deleted line of a deleted file stages
		// the deletion (like add -p's "Stage deletion?").
		if content == "" && (head.mode == "" || workingAbsent) {
			if ent.oid == "" {
				return nil
			}
			_, err := r.runNow(ctx, nil, "update-index", "--force-remove", "--", rel)
			return err
		}
		mode := ent.mode
		if mode == "" {
			mode = head.mode // a staged deletion being partly unstaged
		}
		if mode == "120000" || mode == "160000" {
			return errLineUnsupported(rel, "not_file")
		}
		if mode == "" {
			mode = "100644"
			switch {
			case workingAbsent:
			case !fi.Mode().IsRegular():
				return errLineUnsupported(rel, "not_file")
			case runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 != 0:
				mode = "100755"
			}
		}
		hashArgs := []string{"hash-object", "-w", "--path=" + rel, "--stdin"}
		keep, err := r.keepIndexCRLF(ctx, rel, ent.oid)
		if err != nil {
			return err
		}
		if keep {
			// git add keeps CRLF in a blob that already has CRLF when the EOL
			// conversion is "auto" (core.autocrlf / text=auto); hash-object
			// --path does not apply that rule, so store the content as shown.
			hashArgs = []string{"hash-object", "-w", "--no-filters", "--stdin"}
		}
		out, err := r.runNow(ctx, []byte(content), hashArgs...)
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

// headEntry returns rel's entry in HEAD's tree (zero when HEAD is unborn or
// does not have rel as a blob or submodule).
func (r *Repo) headEntry(ctx context.Context, rel string) (indexEntry, error) {
	var e indexEntry
	absent, err := r.revAbsent(ctx, "HEAD")
	if err != nil || absent {
		return e, err
	}
	out, err := r.read(ctx, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", "HEAD", "--", rel)
	if err != nil {
		return e, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok || p != rel {
			continue
		}
		if f := strings.Fields(meta); len(f) == 3 && (f[1] == "blob" || f[1] == "commit") {
			e.mode, e.oid = f[0], f[2]
			return e, nil
		}
	}
	return e, nil
}

// refuseNonUTF8Source fails with line_staging_unsupported when HEAD's blob
// (as FileDiff shows it) or the working file of rel is not valid UTF-8.
func (r *Repo) refuseNonUTF8Source(ctx context.Context, rel, abs string, head indexEntry) error {
	if head.oid != "" && head.mode != "160000" {
		data, err := r.sideRead(ctx, diffSide{rev: "HEAD", path: rel, oid: head.oid})
		if err != nil {
			return err
		}
		if !utf8.Valid(data) {
			return errLineUnsupported(rel, "encoding")
		}
	}
	return refuseNonUTF8File(abs, rel)
}

// refuseNonUTF8File checks a working file (a missing or non-regular one passes).
func refuseNonUTF8File(abs, rel string) error {
	fi, err := os.Lstat(abs)
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return errLineUnsupported(rel, "encoding")
	}
	return nil
}

// keepIndexCRLF mirrors git's safeguard for "auto" EOL conversion (core.autocrlf
// true/input or text=auto, no explicit text/eol): a blob that already contains
// CRLF is not normalized to LF. With a filter, ident or working-tree-encoding
// attribute the regular filtered path is used.
func (r *Repo) keepIndexCRLF(ctx context.Context, rel, oid string) (bool, error) {
	if oid == "" {
		return false, nil
	}
	raw, err := r.read(ctx, "cat-file", "blob", oid)
	if err != nil {
		return false, err
	}
	if !bytes.Contains(raw, []byte("\r\n")) {
		return false, nil
	}
	out, err := r.read(ctx, "check-attr", "-z", "text", "eol", "filter", "ident", "working-tree-encoding", "--", rel)
	if err != nil {
		return false, err
	}
	attrs := map[string]string{}
	f := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(f); i += 3 {
		attrs[f[i+1]] = f[i+2]
	}
	for _, a := range []string{"filter", "ident", "working-tree-encoding"} {
		if v := attrs[a]; v != "" && v != "unspecified" && v != "unset" {
			return false, nil
		}
	}
	switch attrs["text"] {
	case "auto":
		return true, nil
	case "unspecified", "":
		if v := attrs["eol"]; v != "" && v != "unspecified" {
			return false, nil
		}
		ac, _ := r.read(ctx, "config", "--get", "core.autocrlf")
		switch strings.ToLower(strings.TrimSpace(string(ac))) {
		case "true", "input", "yes", "on", "1":
			return true, nil
		}
	}
	return false, nil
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
	root, err := filepath.Abs(r.root)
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
		// Restored lines come from the index: it must be valid UTF-8 as well.
		if ent.oid != "" {
			data, err := r.sideRead(ctx, diffSide{index: true, path: rel, oid: ent.oid})
			if err != nil {
				return err
			}
			if !utf8.Valid(data) {
				return errLineUnsupported(rel, "encoding")
			}
		}
		if err := refuseLinkParent(root, rel); err != nil {
			return err
		}
		perm, exists, err := r.checkWorking(abs, rel, expectedWorking)
		if err != nil {
			return err
		}
		if !exists {
			perm = 0o644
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
		// external editor writing the file, or a directory being swapped for
		// a link, meanwhile).
		if err := refuseLinkParent(root, rel); err != nil {
			return err
		}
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

// refuseLinkParent fails with discard_link when a directory between the root
// and rel is a symlink or junction: writing there would land outside the repo.
func refuseLinkParent(root, rel string) error {
	link, err := fsx.HasLinkParent(root, rel)
	if err != nil {
		return err
	}
	if link {
		return apperr.New("discard_link", "path", rel)
	}
	return nil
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
