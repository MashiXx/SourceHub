package svn

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

var _ vcs.ConflictResolver = (*Repo)(nil)

// maxConflictBytes is the largest side the merge editor loads as text.
const maxConflictBytes = 2 << 20

// `svn info --xml` conflict details (svn ≥ 1.8):
//
//	<conflict operation="update" type="text">
//	  <version side="source-left" revision="2" path-in-repos="trunk/f.txt" …/>
//	  <version side="source-right" revision="3" …/>
//	  <prev-base-file>…/f.txt.r2</prev-base-file>    base
//	  <prev-wc-file>…/f.txt.mine</prev-wc-file>      mine (ours)
//	  <cur-base-file>…/f.txt.r3</cur-base-file>      incoming (theirs)
//	</conflict>
//	<tree-conflict operation="update" action="delete" reason="edit" …>
//
// (svn merge writes .merge-left.rN / .working / .merge-right.rN files into
// the same three elements.)
type xConflictInfo struct {
	Entries []struct {
		Path      string      `xml:"path,attr"`
		Conflicts []xConflict `xml:"conflict"`
		Tree      *struct {
			Operation string `xml:"operation,attr"`
		} `xml:"tree-conflict"`
	} `xml:"entry"`
}

type xConflict struct {
	Operation string `xml:"operation,attr"`
	Type      string `xml:"type,attr"`
	Versions  []struct {
		Side     string `xml:"side,attr"`
		Revision string `xml:"revision,attr"`
		Path     string `xml:"path-in-repos,attr"`
	} `xml:"version"`
	PrevBase string `xml:"prev-base-file"`
	PrevWC   string `xml:"prev-wc-file"`
	CurBase  string `xml:"cur-base-file"`
}

// conflictState is what svn reports about one path.
type conflictState struct {
	text *xConflict // text conflict, if any
	tree bool
	prop bool
}

func (c conflictState) any() bool { return c.text != nil || c.tree || c.prop }

// conflictInfo runs `svn info --xml` for key (inside a job or read-only).
func (r *Repo) conflictInfo(ctx context.Context, key string) (conflictState, error) {
	var st conflictState
	tf, cleanup, err := targetsFile([]string{key})
	if err != nil {
		return st, err
	}
	defer cleanup()
	out, err := r.run(ctx, false, "info", "--xml", "--targets", tf)
	if err != nil {
		if strings.Contains(err.Error(), "W155010") { // not versioned: no conflict
			return st, nil
		}
		return st, err
	}
	var x xConflictInfo
	if err := xml.Unmarshal(out, &x); err != nil {
		return st, xmlErr("info", err)
	}
	for _, e := range x.Entries {
		if e.Tree != nil {
			st.tree = true
		}
		for i := range e.Conflicts {
			c := e.Conflicts[i]
			switch c.Type {
			case "text":
				st.text = &c
			case "property":
				st.prop = true
			}
		}
	}
	return st, nil
}

// conflictFile resolves a conflict file path svn reported; it must lie inside
// the working copy ("" when svn named none).
func (r *Repo) conflictFile(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.FromSlash(p))
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, abs)
	}
	if within(root, abs) {
		return abs, nil
	}
	// svn reports real paths: a working copy opened through a symlink (on
	// macOS /var and /tmp are links to /private/...) names its files under
	// the resolved root.
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root && within(real, abs) {
		return abs, nil
	}
	return "", apperr.New(ErrPathOutsideRepo.Code, "path", p)
}

// within reports whether abs is root or lies below it (lexically).
func within(root, abs string) bool {
	sub, err := filepath.Rel(root, abs)
	return err == nil && sub != ".." && !strings.HasPrefix(sub, ".."+string(filepath.Separator)) && !filepath.IsAbs(sub)
}

// readConflictFile reads a side: present is false when the file is missing;
// text is false when it cannot be merged as text (not a regular file, too
// large, binary, not UTF-8). hash is fsx.FileHash of the bytes read (so it
// always describes the text returned).
func readConflictFile(abs string) (data string, present, text bool, hash string, err error) {
	if abs == "" {
		return "", false, false, "", nil
	}
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, false, "", nil
	}
	if err != nil {
		return "", false, false, "", err
	}
	if !fi.Mode().IsRegular() {
		h, err := fsx.FileHash(abs)
		return "", true, false, h, err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "", true, false, "", err
	}
	hash = fsx.HashBytes(b)
	if len(b) > maxConflictBytes || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return "", true, false, hash, nil
	}
	return string(b), true, true, hash, nil
}

// errMixed fails for a text conflict that comes with a tree or property
// conflict on the same path: `svn resolve` cannot resolve only the text part
// (--accept working/mine-full/theirs-full mark every conflict of the path
// resolved, dropping e.g. the incoming property change and its .prej file).
func errMixed(key string, st conflictState) error {
	if st.text == nil || (!st.tree && !st.prop) {
		return nil
	}
	code := "property_conflict"
	if st.tree {
		code = "tree_conflict"
	}
	return apperr.New(code, "path", key, "mixed", true)
}

// errConflictKind fails for a path without a text conflict.
func errConflictKind(key string, st conflictState) error {
	switch {
	case st.tree:
		return apperr.New("tree_conflict", "path", key)
	case st.prop:
		return apperr.New("property_conflict", "path", key)
	}
	return apperr.New("not_conflicted", "path", key)
}

// ConflictSides reads the base, mine and incoming files svn left next to a
// text-conflicted file. Tree and property conflicts fail with
// tree_conflict / property_conflict.
func (r *Repo) ConflictSides(ctx context.Context, path string) (vcs.ConflictSides, error) {
	abs, key, err := r.insideRoot(path)
	if err != nil {
		return vcs.ConflictSides{}, err
	}
	st, err := r.conflictInfo(ctx, key)
	if err != nil {
		return vcs.ConflictSides{}, err
	}
	if st.text == nil {
		return vcs.ConflictSides{}, errConflictKind(key, st)
	}
	if err := errMixed(key, st); err != nil {
		return vcs.ConflictSides{}, err
	}
	c := st.text
	s := vcs.ConflictSides{Path: key, Operation: c.Operation}
	binary := false
	lastHash := ""
	read := func(p string, has *bool, dst *string) error {
		f, err := r.conflictFile(p)
		if err != nil {
			return err
		}
		data, present, text, hash, err := readConflictFile(f)
		if err != nil {
			return err
		}
		lastHash = hash
		*has = present
		if present && !text {
			binary = true
		}
		*dst = data
		return nil
	}
	if err := read(c.PrevBase, &s.HasBase, &s.Base); err != nil {
		return s, err
	}
	if err := read(c.CurBase, &s.HasTheirs, &s.Theirs); err != nil {
		return s, err
	}
	if err := read(abs, &s.HasWorking, &s.Working); err != nil {
		return s, err
	}
	s.WorkingHash = lastHash // the bytes just read (one read for text and hash)
	if c.PrevWC != "" {
		if err := read(c.PrevWC, &s.HasOurs, &s.Ours); err != nil {
			return s, err
		}
	} else {
		// No separate "mine" file (e.g. a binary conflict): the working
		// file is the local version.
		s.HasOurs, s.Ours = s.HasWorking, s.Working
	}
	if binary {
		s.Binary = true
		s.Base, s.Ours, s.Theirs, s.Working = "", "", "", ""
	}
	for _, v := range c.Versions {
		rev := "r" + v.Revision
		switch {
		case v.Side == "source-left" && c.Operation != "merge":
			s.OursLabel = rev
		case v.Side == "source-right" && c.Operation == "update":
			s.TheirsLabel = rev
		case v.Side == "source-right":
			s.TheirsLabel = "^/" + v.Path + "@" + v.Revision
		}
	}
	return s, nil
}

// ResolveContent writes the merged content and runs
// `svn resolve --accept working`. See vcs.ConflictResolver.
func (r *Repo) ResolveContent(ctx context.Context, path, expectedWorking, content string) error {
	_, key, err := r.insideRoot(path)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return err
	}
	return r.write(ctx, func() error {
		st, err := r.conflictInfo(ctx, key)
		if err != nil {
			return err
		}
		if st.text == nil {
			return errConflictKind(key, st)
		}
		if err := errMixed(key, st); err != nil {
			return err
		}
		if strings.IndexByte(expectedWorking, 0) >= 0 || strings.IndexByte(content, 0) >= 0 {
			return apperr.New("conflict_not_text", "path", key)
		}
		err = fsx.ReplaceText(ctx, root, key, expectedWorking, content, 0o644)
		switch {
		case errors.Is(err, fsx.ErrLinkParent):
			return apperr.New("conflict_link", "path", key)
		case errors.Is(err, fsx.ErrChanged):
			return apperr.New("conflict_file_changed", "path", key)
		case errors.Is(err, fsx.ErrNotRegular), errors.Is(err, fsx.ErrNotUTF8):
			return apperr.New("conflict_not_text", "path", key)
		case err != nil:
			return err
		}
		return r.withTargets(ctx, []string{key}, "resolve", "--accept", "working")
	})
}

// ResolveSide resolves path with svn's whole-file choices: ours = mine-full,
// theirs = theirs-full. A tree conflict skips the hash check; there ours
// keeps the local state (--accept working, the only choice svn 1.10+ applies
// to most tree conflicts) and an inapplicable theirs-full fails with
// resolve_option_inapplicable.
func (r *Repo) ResolveSide(ctx context.Context, path, side, expectedHash string) error {
	var accept string
	switch side {
	case "ours":
		accept = "mine-full"
	case "theirs":
		accept = "theirs-full"
	default:
		return apperr.New("invalid_side", "side", side)
	}
	abs, key, err := r.insideRoot(path)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return err
	}
	return r.write(ctx, func() error {
		st, err := r.conflictInfo(ctx, key)
		if err != nil {
			return err
		}
		if !st.any() {
			return apperr.New("not_conflicted", "path", key)
		}
		// Property conflicts (alone or with others) and text+tree conflicts are
		// left to the terminal: a whole-path --accept would decide them too.
		if st.prop {
			return apperr.New("property_conflict", "path", key, "mixed", st.text != nil || st.tree)
		}
		if err := errMixed(key, st); err != nil {
			return err
		}
		if st.text != nil {
			if link, err := fsx.HasLinkParent(root, key); err != nil {
				return err
			} else if link {
				return apperr.New("conflict_link", "path", key)
			}
			h, err := fsx.FileHash(abs)
			if err != nil {
				return err
			}
			if h != expectedHash {
				return apperr.New("conflict_file_changed", "path", key)
			}
		} else if side == "ours" {
			accept = "working"
		}
		err = r.withTargets(ctx, []string{key}, "resolve", "--accept", accept)
		if err != nil && (strings.Contains(err.Error(), "W195024") || strings.Contains(strings.ToLower(err.Error()), "inapplicable conflict resolution")) {
			return apperr.Wrap("resolve_option_inapplicable", err, "path", key)
		}
		return err
	})
}
