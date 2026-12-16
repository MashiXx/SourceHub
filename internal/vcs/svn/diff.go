package svn

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// maxDiffBytes is the largest side (in bytes) FileDiff will load.
const maxDiffBytes = 2 << 20

// binarySniffBytes is how much of each side is scanned for a NUL byte.
const binarySniffBytes = 8000

// diffSide is one side of a diff: local BASE, a disk file, or a URL@rev.
type diffSide struct {
	base string // WC-relative path whose BASE (pristine) text is wanted
	disk string // absolute path of a working file
	url  string // repository URL (with peg revision)
	none bool
	size int64 // -1 = unknown until read
}

// FileDiff returns both full sides of one file.
//
// Working tree (Commit == ""; Staged is the same since SVN has no index): old
// = BASE (`svn cat -r BASE`, empty for unversioned/added files), new = the
// file on disk. Commit "N": old = path (or OldPath) at N-1, new = path at N,
// read from the repository. Paths starting with "^/" are repository paths.
// Binary: NUL in the first 8000 bytes or a non-text svn:mime-type. TooLarge:
// a side over 2 MB (sizes are checked before reading).
func (r *Repo) FileDiff(ctx context.Context, req vcs.DiffRequest) (vcs.FileDiff, error) {
	res := vcs.FileDiff{Path: req.Path}
	p := filepath.ToSlash(req.Path)
	oldPath := p
	if req.OldPath != "" {
		oldPath = filepath.ToSlash(req.OldPath)
	}
	var oldSide, newSide diffSide
	var mimeTarget string
	if req.Commit == "" {
		if strings.HasPrefix(p, "^/") {
			return res, pathErr(ErrInvalidPath, req.Path)
		}
		if _, _, err := r.insideRoot(p); err != nil {
			return res, err
		}
		oldSide = diffSide{base: oldPath}
		newSide = diffSide{disk: filepath.Join(r.root, filepath.FromSlash(p))}
		mimeTarget = localArg(p)
	} else {
		rev, err := parseRev(req.Commit)
		if err != nil {
			return res, err
		}
		wi, err := r.info(ctx)
		if err != nil {
			return res, err
		}
		newSide = diffSide{url: repoURL(wi, p) + "@" + strconv.FormatInt(rev, 10)}
		if rev > 1 {
			oldSide = diffSide{url: repoURL(wi, oldPath) + "@" + strconv.FormatInt(rev-1, 10)}
		} else {
			oldSide = diffSide{none: true}
		}
		mimeTarget = newSide.url
	}

	imgMIME := vcs.ImageMIME(req.Path)
	limit := int64(maxDiffBytes)
	if imgMIME != "" {
		limit = vcs.MaxImageBytes
	}
	for _, s := range []*diffSide{&oldSide, &newSide} {
		if err := r.sideSize(ctx, s); err != nil {
			return res, err
		}
		if s.size > limit {
			res.TooLarge = true
			return res, nil
		}
	}
	if newSide.none && req.Commit != "" {
		mimeTarget = oldSide.url
	}
	oldData, err := r.sideRead(ctx, oldSide)
	if err != nil {
		return res, err
	}
	newData, err := r.sideRead(ctx, newSide)
	if err != nil {
		return res, err
	}
	return r.finishDiff(ctx, res, imgMIME, limit, oldData, newData, mimeTarget, req.Commit != "", req.KnownImageKey)
}

// finishDiff turns the two sides' bytes into a FileDiff: size cap, image data URLs (an SVG
// stays text when small), binary detection (NUL bytes or a binary svn:mime-type of
// mimeTarget, looked up over the network when network is set) and the text. Shared by FileDiff
// and the repository browser's Cat.
func (r *Repo) finishDiff(ctx context.Context, res vcs.FileDiff, imgMIME string, limit int64, oldData, newData []byte, mimeTarget string, network bool, knownKey string) (vcs.FileDiff, error) {
	if int64(len(oldData)) > limit || int64(len(newData)) > limit {
		res.TooLarge = true
		return res, nil
	}
	if imgMIME != "" {
		res.FillImages(imgMIME, oldData, newData, knownKey)
		// An SVG is also text: keep the text diff when it is small enough.
		if imgMIME != vcs.MIMESVG || len(oldData) > maxDiffBytes || len(newData) > maxDiffBytes || isBinary(oldData) || isBinary(newData) {
			res.Binary = true
			return res, nil
		}
		mimeTarget = "" // svn:mime-type image/svg+xml would otherwise hide the text
	}
	if isBinary(oldData) || isBinary(newData) || (mimeTarget != "" && r.binaryMime(ctx, mimeTarget, network)) {
		res.Binary = true
		return res, nil
	}
	res.Old = string(oldData)
	res.New = string(newData)
	return res, nil
}

// repoURL returns the URL of a WC-relative path ("a/b.txt") or a repository
// path ("^/branches/x/b.txt").
func repoURL(wi wcInfo, p string) string {
	if strings.HasPrefix(p, "^/") {
		return strings.TrimSuffix(wi.RepoRoot, "/") + escapePath(p[1:])
	}
	if p == "." || p == "" {
		return wi.URL
	}
	return strings.TrimSuffix(wi.URL, "/") + escapePath("/"+p)
}

// escapePath URI-escapes each segment (and "@", so only our peg is parsed).
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(s), "@", "%40")
	}
	return strings.Join(parts, "/")
}

func (r *Repo) sideSize(ctx context.Context, s *diffSide) error {
	s.size = -1
	switch {
	case s.none:
		s.size = 0
	case s.disk != "":
		fi, err := os.Stat(s.disk)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				s.none = true
				s.size = 0
				return nil
			}
			return err
		}
		if !fi.Mode().IsRegular() {
			s.none = true
			s.size = 0
			return nil
		}
		s.size = fi.Size()
	case s.base != "":
		out, err := r.run(ctx, false, "info", "--xml", localArg(s.base))
		if err != nil {
			if !isAbsent(ctx, err) {
				return err
			}
			s.none = true // unversioned
			s.size = 0
			return nil
		}
		entries, err := parseInfo(out)
		if err != nil {
			return err
		}
		if len(entries) == 0 || entries[0].Kind != "file" || entries[0].Checksum == "" {
			s.none = true // directory, or added without history (no BASE)
			s.size = 0
			return nil
		}
		if sum := entries[0].Checksum; len(sum) > 2 {
			pristine := filepath.Join(r.root, ".svn", "pristine", sum[:2], sum+".svn-base")
			if fi, err := os.Stat(pristine); err == nil {
				s.size = fi.Size()
			}
		}
	case s.url != "":
		out, err := r.run(ctx, true, "list", "--xml", s.url)
		if err != nil {
			if !isAbsent(ctx, err) {
				return err
			}
			s.none = true // path absent at that revision
			s.size = 0
			return nil
		}
		entries, err := parseList(out)
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].Kind != "file" {
			s.none = true
			s.size = 0
			return nil
		}
		s.size = entries[0].size()
	}
	return nil
}

func (r *Repo) sideRead(ctx context.Context, s diffSide) ([]byte, error) {
	switch {
	case s.none:
		return nil, nil
	case s.disk != "":
		return os.ReadFile(s.disk)
	case s.base != "":
		out, err := r.run(ctx, false, "cat", "-r", "BASE", localArg(s.base))
		if err != nil {
			if !isAbsent(ctx, err) {
				return nil, err
			}
			return nil, nil // no BASE text
		}
		return out, nil
	default:
		return r.run(ctx, true, "cat", s.url)
	}
}

// absentCodes are the svn error/warning codes meaning "this side does not
// exist" (an addition or deletion), not a failure:
//
//	W155010 / E155010  node not found in the working copy (unversioned)
//	W160013 / E160013  path not found in the repository at that revision
//	W200005 / E200005  not under version control
//	E200009            "some targets don't exist" / "no pristine version"
//	                   (the summary svn adds after the warnings above)
//	E195002            no repository location for BASE (added without history)
//
// An error carrying any other code (authorization, network, a locked or
// corrupt WC such as E155037) is not absent.
var absentCodes = []string{"W170000", "E170000", "W155010", "E155010", "W160013", "E160013", "W200005", "E200005", "E200009", "E195002"}

// isAbsent reports whether a diff-side lookup failed only because the side
// doesn't exist. Cancellation, coded errors (authentication, certificate) and
// every other failure — network, permission, working-copy corruption or lock
// — are real errors and must reach the user instead of showing an empty side.
func isAbsent(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || isCoded(err) {
		return false
	}
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		return false
	}
	text := ce.Stderr + "\n" + ce.Stdout
	var other bool
	for _, line := range strings.Split(text, "\n") {
		code := svnCode(line)
		if code == "" {
			continue
		}
		if !slices.Contains(absentCodes, code) {
			other = true
		}
	}
	if other {
		return false
	}
	for _, c := range absentCodes {
		if strings.Contains(text, c) {
			return true
		}
	}
	return false
}

// svnCode returns the error/warning code of an "svn: E160013: ..." or
// "svn: warning: W155010: ..." line, or "".
func svnCode(line string) string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "svn:") {
		return ""
	}
	for _, f := range strings.Fields(line) {
		f = strings.TrimSuffix(f, ":")
		if len(f) == 7 && (f[0] == 'E' || f[0] == 'W') && isDigits(f[1:]) {
			return f
		}
	}
	return ""
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// binaryMime reports whether target's svn:mime-type marks it binary (svn's
// own rule: set, not text/*, and not image/x-xbitmap|x-xpixmap). Errors → false.
func (r *Repo) binaryMime(ctx context.Context, target string, network bool) bool {
	out, err := r.run(ctx, network, "propget", "svn:mime-type", target)
	if err != nil {
		return false
	}
	return mimeIsBinary(string(out))
}

func mimeIsBinary(m string) bool {
	m = strings.ToLower(strings.TrimSpace(m))
	if m == "" || strings.HasPrefix(m, "text/") {
		return false
	}
	return m != "image/x-xbitmap" && m != "image/x-xpixmap"
}

func isBinary(b []byte) bool {
	if len(b) > binarySniffBytes {
		b = b[:binarySniffBytes]
	}
	return bytes.IndexByte(b, 0) >= 0
}
