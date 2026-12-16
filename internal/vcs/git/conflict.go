package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

var _ vcs.ConflictResolver = (*Repo)(nil)

// stageEntry is one unmerged index entry of a path (stage 1 base, 2 ours, 3 theirs).
type stageEntry struct {
	mode, oid string
}

// unmerged returns rel's unmerged index entries keyed by stage (1–3); empty
// when the path has no conflict.
func (r *Repo) unmerged(ctx context.Context, rel string) (map[int]stageEntry, error) {
	out, err := r.read(ctx, "--literal-pathspecs", "ls-files", "--stage", "-z", "--", rel)
	if err != nil {
		return nil, err
	}
	m := map[int]stageEntry{}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok || p != rel {
			continue
		}
		f := strings.Fields(meta) // <mode> <oid> <stage>
		if len(f) != 3 {
			continue
		}
		if n, err := strconv.Atoi(f[2]); err == nil && n >= 1 && n <= 3 {
			m[n] = stageEntry{mode: f[0], oid: f[1]}
		}
	}
	return m, nil
}

func errNotConflicted(rel string) error { return apperr.New("not_conflicted", "path", rel) }

func errNotText(rel string) error { return apperr.New("conflict_not_text", "path", rel) }

// errConflictChanged: the file on disk is not what the merge editor loaded.
func errConflictChanged(rel string) error { return apperr.New("conflict_file_changed", "path", rel) }

// errConflictLink: a directory above the file is a link (writing would leave the repo).
func errConflictLink(rel string) error { return apperr.New("conflict_link", "path", rel) }

// specialMode: a symlink or submodule entry (no file content to merge).
func specialMode(mode string) bool { return mode == "120000" || mode == "160000" }

// ConflictSides reads the three index stages and the working file of a
// conflicted path (see vcs.ConflictSides). Read-only.
func (r *Repo) ConflictSides(ctx context.Context, path string) (vcs.ConflictSides, error) {
	abs, rel, err := r.lineTarget(path)
	if err != nil {
		return vcs.ConflictSides{}, err
	}
	stages, err := r.unmerged(ctx, rel)
	if err != nil {
		return vcs.ConflictSides{}, err
	}
	if len(stages) == 0 {
		return vcs.ConflictSides{}, errNotConflicted(rel)
	}
	s := vcs.ConflictSides{Path: rel}
	binary := false
	texts := [4]string{}
	for n := 1; n <= 3; n++ {
		e, ok := stages[n]
		if !ok {
			continue
		}
		switch n {
		case 1:
			s.HasBase = true
		case 2:
			s.HasOurs = true
		case 3:
			s.HasTheirs = true
		}
		if binary {
			continue
		}
		text, ok, err := r.stageText(ctx, rel, e)
		if err != nil {
			return s, err
		}
		if !ok {
			binary = true
			continue
		}
		texts[n] = text
	}
	// The working file is read once: its text and WorkingHash describe the
	// same bytes (ResolveSide compares the hash with the file then).
	if fi, err := os.Lstat(abs); err == nil {
		s.HasWorking = true
		if fi.Mode().IsRegular() {
			data, err := os.ReadFile(abs)
			if err != nil {
				return s, err
			}
			s.WorkingHash = fsx.HashBytes(data)
			if len(data) > maxDiffBytes || isBinary(data) || !utf8.Valid(data) {
				binary = true
			} else {
				s.Working = string(data)
			}
		} else {
			binary = true
			if s.WorkingHash, err = fsx.FileHash(abs); err != nil {
				return s, err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	if binary {
		s.Binary = true
		s.Working = ""
	} else {
		s.Base, s.Ours, s.Theirs = texts[1], texts[2], texts[3]
	}
	s.Operation, s.OursLabel, s.TheirsLabel = r.conflictLabels(ctx)
	return s, nil
}

// stageText reads a stage's blob in working-file form; ok is false when it
// cannot be merged as text (link/submodule, too large, binary, not UTF-8).
func (r *Repo) stageText(ctx context.Context, rel string, e stageEntry) (string, bool, error) {
	if specialMode(e.mode) {
		return "", false, nil
	}
	size, err := r.read(ctx, "cat-file", "-s", e.oid)
	if err != nil {
		return "", false, err
	}
	if sz, err := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || sz > maxDiffBytes {
		return "", false, nil
	}
	data, err := r.sideRead(ctx, diffSide{path: rel, oid: e.oid})
	if err != nil {
		return "", false, err
	}
	if isBinary(data) || !utf8.Valid(data) {
		return "", false, nil
	}
	return string(data), true, nil
}

// mergeMsgRe extracts the merged name from git's default merge message.
var mergeMsgRe = regexp.MustCompile(`^Merge (?:remote-tracking branch|branch|tag|commit) '([^']+)'`)

// conflictLabels names the operation in progress and its two sides. During
// a rebase stage 2 ("ours") is the upstream being rebased onto and stage 3
// ("theirs") the user's commit being replayed.
func (r *Repo) conflictLabels(ctx context.Context) (op, ours, theirs string) {
	op, _, err := r.opState(ctx)
	if err != nil {
		return "", "", ""
	}
	head := "HEAD"
	if out, err := r.read(ctx, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		if b := strings.TrimSpace(string(out)); b != "" {
			head = "HEAD (" + b + ")"
		}
	}
	switch op {
	case opMerge:
		if p, err := r.gitPath(ctx, "MERGE_MSG"); err == nil {
			first, _, _ := strings.Cut(readTrim(p), "\n")
			if m := mergeMsgRe.FindStringSubmatch(first); m != nil {
				return op, head, m[1]
			}
		}
		return op, head, r.describe(ctx, "MERGE_HEAD")
	case opRebase:
		return op, r.ontoName(ctx), r.describe(ctx, "REBASE_HEAD")
	case opCherryPick:
		return op, head, r.describe(ctx, "CHERRY_PICK_HEAD")
	case opRevert:
		return op, head, r.describe(ctx, "REVERT_HEAD")
	}
	return op, head, ""
}

func (r *Repo) gitPath(ctx context.Context, name string) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--git-path", name)
	if err != nil {
		return "", err
	}
	p := filepath.FromSlash(strings.TrimSpace(string(out)))
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.root, p)
	}
	return p, nil
}

// describe is "<short hash> <subject>" of rev ("" when it does not resolve).
func (r *Repo) describe(ctx context.Context, rev string) string {
	out, err := r.read(ctx, "log", "-1", "--format=%h %s", "--end-of-options", rev, "--")
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	if utf8.RuneCountInString(s) > 72 {
		s = string([]rune(s)[:71]) + "…"
	}
	return s
}

// ontoName names the commit a rebase replays onto: a branch name when one
// points at it, else its short hash.
func (r *Repo) ontoName(ctx context.Context) string {
	p, err := r.opPaths(ctx)
	if err != nil {
		return ""
	}
	onto := readTrim(filepath.Join(p["rebase-merge"], "onto"))
	if onto == "" {
		onto = readTrim(filepath.Join(p["rebase-apply"], "onto"))
	}
	if onto == "" {
		return ""
	}
	out, err := r.read(ctx, "name-rev", "--name-only", "--no-undefined", "--refs=refs/heads/*", "--refs=refs/remotes/*", onto)
	if name := strings.TrimSpace(string(out)); err == nil && name != "" && !strings.ContainsAny(name, "~^") {
		return name
	}
	if out, err := r.read(ctx, "rev-parse", "--short", onto); err == nil {
		return strings.TrimSpace(string(out))
	}
	return onto
}

// ResolveContent writes the merged content and stages it (git add), which
// marks the conflict resolved. See vcs.ConflictResolver.
func (r *Repo) ResolveContent(ctx context.Context, path, expectedWorking, content string) error {
	_, rel, err := r.lineTarget(path)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		stages, err := r.unmerged(ctx, rel)
		if err != nil {
			return err
		}
		if len(stages) == 0 {
			return errNotConflicted(rel)
		}
		// Only conflicts the editor could show as text are resolved with
		// edited content (binary ones go through ResolveSide).
		perm := fs.FileMode(0o644)
		for n := 1; n <= 3; n++ {
			e, ok := stages[n]
			if !ok {
				continue
			}
			if _, text, err := r.stageText(ctx, rel, e); err != nil {
				return err
			} else if !text {
				return errNotText(rel)
			}
			if n > 1 && e.mode == "100755" {
				perm = 0o755
			}
		}
		if isBinary([]byte(expectedWorking)) || isBinary([]byte(content)) {
			return errNotText(rel)
		}
		if err := conflictWriteErr(rel, fsx.ReplaceText(ctx, root, rel, expectedWorking, content, perm)); err != nil {
			return err
		}
		_, err = r.runNow(ctx, nil, "--literal-pathspecs", "add", "--", rel)
		return err
	})
}

// conflictWriteErr maps fsx.ReplaceText's errors for conflict resolution.
func conflictWriteErr(rel string, err error) error {
	switch {
	case errors.Is(err, fsx.ErrLinkParent):
		return errConflictLink(rel)
	case errors.Is(err, fsx.ErrChanged):
		return errConflictChanged(rel)
	case errors.Is(err, fsx.ErrNotRegular), errors.Is(err, fsx.ErrNotUTF8):
		return errNotText(rel)
	}
	return err
}

// ResolveSide takes one side's whole file (git checkout --ours/--theirs, then
// git add), or deletes the file when that side deleted it (git rm). It works
// for binary files, links and files that are not UTF-8.
func (r *Repo) ResolveSide(ctx context.Context, path, side, expectedHash string) error {
	stage := 0
	switch side {
	case "ours":
		stage = 2
	case "theirs":
		stage = 3
	default:
		return apperr.New("invalid_side", "side", side)
	}
	abs, rel, err := r.lineTarget(path)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		stages, err := r.unmerged(ctx, rel)
		if err != nil {
			return err
		}
		if len(stages) == 0 {
			return errNotConflicted(rel)
		}
		if link, err := fsx.HasLinkParent(root, rel); err != nil {
			return err
		} else if link {
			return errConflictLink(rel)
		}
		h, err := fsx.FileHash(abs)
		if err != nil {
			return err
		}
		if h != expectedHash {
			return errConflictChanged(rel)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := stages[stage]; !ok {
			// That side deleted the file. -f: the working file was just
			// checked against what the user saw.
			_, err := r.runNow(ctx, nil, "--literal-pathspecs", "rm", "-q", "-f", "--", rel)
			return err
		}
		if _, err := r.runNow(ctx, nil, "--literal-pathspecs", "checkout", "--"+side, "--", rel); err != nil {
			return err
		}
		_, err = r.runNow(ctx, nil, "--literal-pathspecs", "add", "--", rel)
		return err
	})
}
