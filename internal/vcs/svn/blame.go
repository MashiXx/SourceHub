package svn

import (
	"context"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var (
	_ vcs.Blamer        = (*Repo)(nil)
	_ vcs.FileHistorian = (*Repo)(nil)
)

type xBlame struct {
	Entries []xBlameEntry `xml:"target>entry"`
}

type xBlameEntry struct {
	Line   int `xml:"line-number,attr"`
	Commit *struct {
		Revision int64  `xml:"revision,attr"`
		Author   string `xml:"author"`
		Date     string `xml:"date"`
	} `xml:"commit"`
}

// Blame annotates path (WC-relative) at rev, or the working copy's BASE when rev is "".
func (r *Repo) Blame(ctx context.Context, path, rev string) ([]vcs.BlameLine, error) {
	_, rel, err := r.insideRoot(path)
	if err != nil {
		return nil, err
	}
	// "./" keeps a file named "-x" from being read as an option.
	local := "./" + rel
	target := pegEscape(local)
	var revArgs []string
	if rev != "" {
		n, err := parseRev(rev)
		if err != nil {
			return nil, err
		}
		s := strconv.FormatInt(n, 10)
		target = local + "@" + s
		revArgs = []string{"-r", s}
	}
	// The text first: it also tells binary and non-UTF-8 files (svn would skip them).
	text, err := r.run(ctx, rev != "", append(append([]string{"cat"}, revArgs...), target)...)
	if err != nil {
		if isAbsent(ctx, err) {
			return nil, apperr.New("blame_untracked", "path", rel)
		}
		return nil, err
	}
	if isBinary(text) {
		return nil, apperr.New("blame_binary", "path", rel)
	}
	if !utf8.Valid(text) {
		return nil, apperr.New("blame_not_utf8", "path", rel)
	}
	out, err := r.run(ctx, rev != "", append(append([]string{"blame", "--xml"}, revArgs...), target)...)
	if err != nil {
		if isAbsent(ctx, err) {
			return nil, apperr.New("blame_untracked", "path", rel)
		}
		return nil, err
	}
	var x xBlame
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, xmlErr("blame", err)
	}
	src := splitLines(string(text))
	if len(src) != len(x.Entries) {
		return nil, xmlErr("blame", errors.New("line count differs from file content"))
	}
	msgs, err := r.blameMessages(ctx, target, x.Entries)
	if err != nil {
		return nil, err
	}
	lines := make([]vcs.BlameLine, len(src))
	for i, e := range x.Entries {
		bl := vcs.BlameLine{Line: i + 1, Text: src[i]}
		if e.Commit == nil {
			bl.Uncommitted = true
		} else {
			bl.Hash = strconv.FormatInt(e.Commit.Revision, 10)
			bl.Author = e.Commit.Author
			bl.Time = parseSVNTime(e.Commit.Date)
			bl.Summary = msgs[e.Commit.Revision]
		}
		lines[i] = bl
	}
	return lines, nil
}

// splitLines splits on \n (a trailing newline ends the last line, it does not start another) and drops \r.
func splitLines(s string) []string {
	if s == "" {
		return []string{}
	}
	s = strings.TrimSuffix(s, "\n")
	parts := strings.Split(s, "\n")
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "\r")
	}
	return parts
}

// blameMessages maps each blamed revision to its message's first line, with
// one `svn log` over the revision range of target.
func (r *Repo) blameMessages(ctx context.Context, target string, entries []xBlameEntry) (map[int64]string, error) {
	msgs := map[int64]string{}
	var lo, hi int64
	for _, e := range entries {
		if e.Commit == nil {
			continue
		}
		n := e.Commit.Revision
		if lo == 0 || n < lo {
			lo = n
		}
		hi = max(hi, n)
	}
	if hi == 0 {
		return msgs, nil
	}
	out, err := r.run(ctx, true, "log", "--xml", "-r", strconv.FormatInt(hi, 10)+":"+strconv.FormatInt(lo, 10), target)
	if err != nil {
		return nil, err
	}
	es, err := parseLog(out)
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		subject, _ := splitMessage(e.Msg)
		msgs[e.Revision] = subject
	}
	return msgs, nil
}

// FileLog lists the revisions that changed path, newest first, following the
// file across copies and renames (also from before the working copy's branch
// was created). Hash is the revision number as in Log. A commit's Path is the
// WC-relative path at that revision, or "^/…" (repository path) outside the
// working copy's URL.
func (r *Repo) FileLog(ctx context.Context, path string, q vcs.LogQuery) ([]vcs.Commit, error) {
	_, rel, err := r.insideRoot(path)
	if err != nil {
		return nil, err
	}
	wi, err := r.info(ctx)
	if err != nil {
		return nil, err
	}
	wcRev := r.effectiveRev(wi)
	if wcRev == 0 {
		return []vcs.Commit{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultLogLimit
	}
	skip := max(q.Skip, 0)
	u := repoURL(wi, rel)
	logAt := func(peg string) ([]xLogEntry, error) {
		out, err := r.run(ctx, true, "log", "--xml", "-v", "-l", strconv.Itoa(skip+limit), "-r", peg+":1", u+"@"+peg)
		if err != nil {
			return nil, err
		}
		return parseLog(out)
	}
	entries, err := logAt("HEAD")
	if fallback(ctx, err) {
		entries, err = logAt(strconv.FormatInt(wcRev, 10))
	}
	if err != nil {
		if isAbsent(ctx, err) {
			return []vcs.Commit{}, nil
		}
		return nil, err
	}
	prefix := wcPrefix(wi.RelativeURL)
	cur := prefix + "/" + rel // repository path of the file at the newest entry
	if prefix == "" {
		cur = "/" + rel
	}
	commits := make([]vcs.Commit, 0, len(entries))
	for _, e := range entries {
		c := toCommit(e)
		c.Path = mapRepoPath(cur, prefix)
		if old, ok := copiedFrom(e.Paths, cur); ok {
			c.OldPath = mapRepoPath(old, prefix)
			cur = old
		}
		commits = append(commits, c)
	}
	for i := range commits {
		if i+1 < len(commits) {
			commits[i].Parents = []string{commits[i+1].Hash}
		}
	}
	if skip >= len(commits) {
		return []vcs.Commit{}, nil
	}
	return commits[skip:], nil
}

// copiedFrom returns the repository path cur was copied or renamed from in
// this revision: its own entry, else the nearest copied ancestor directory.
func copiedFrom(paths []xLogPath, cur string) (string, bool) {
	best, bestLen := "", -1
	for _, p := range paths {
		if p.CopyFromPath == "" || (p.Action != "A" && p.Action != "R") {
			continue
		}
		switch {
		case p.Path == cur:
			return p.CopyFromPath, true
		case strings.HasPrefix(cur, p.Path+"/") && len(p.Path) > bestLen:
			best, bestLen = p.CopyFromPath+cur[len(p.Path):], len(p.Path)
		}
	}
	return best, bestLen >= 0
}
