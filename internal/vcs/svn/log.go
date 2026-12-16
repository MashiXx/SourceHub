package svn

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

const defaultLogLimit = 500

// logCache remembers page boundaries so Skip-based paging maps to revision
// ranges without re-reading history. Reset by Log(Skip=0), Commit and Pull.
//
// Concurrency: r.log is only read or replaced under r.mu. Each Log call works
// on a private deep copy (clone) and publishes it back with storeLog, which
// drops the result when the cache was reset (logGen changed) meanwhile, so a
// page computed against pre-commit history can't overwrite the reset.
// Overlapping Log calls on the same history compute the same boundaries; the
// last one to finish wins.
type logCache struct {
	url   string
	peg   int64         // newest revision of the history being paged
	start map[int]int64 // skip → revision of the entry at that position
	prev  map[int]int64 // skip → revision of the entry just before it
}

// Log returns one page of the history of the working copy's URL, newest
// first. Paging starts at the newest revision that touched the URL in the
// repository (HEAD side), so commits not yet updated into the working copy
// are listed too; the entry the WC is at gets Refs ["HEAD"]. If the URL no
// longer exists at HEAD it falls back to the WC revision.
//
// Hash is the revision number ("1234"), ShortHash "r1234", Parents the next
// older revision of this history.
func (r *Repo) Log(ctx context.Context, q vcs.LogQuery) ([]vcs.Commit, error) {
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
	if strings.TrimSpace(q.Search) != "" {
		return r.searchLog(ctx, wi.URL, wcRev, strings.TrimSpace(q.Search), q.SearchKind, skip, limit)
	}

	r.mu.Lock()
	lc := r.log.clone()
	gen := r.logGen
	r.mu.Unlock()
	if skip == 0 || lc.url != wi.URL || lc.peg == 0 {
		lc = logCache{url: wi.URL, start: map[int]int64{}, prev: map[int]int64{}}
	}

	var entries []xLogEntry
	switch {
	case lc.peg == 0 && skip == 0:
		entries, err = r.logPage(ctx, wi.URL, "HEAD", limit+1, false)
		if fallback(ctx, err) {
			entries, err = r.logPage(ctx, wi.URL, strconv.FormatInt(wcRev, 10), limit+1, false)
		}
		if err != nil {
			return nil, err
		}
		if len(entries) > 0 {
			lc.peg = entries[0].Revision
			lc.start[0] = lc.peg
		}
	default:
		if lc.peg == 0 {
			if err := r.resolvePeg(ctx, &lc, wcRev); err != nil {
				return nil, err
			}
			if lc.peg == 0 {
				return []vcs.Commit{}, nil
			}
		}
		start, ok := lc.start[skip]
		if !ok {
			// Unknown boundary: find the revision at position skip with one quiet log.
			q, err := r.logRange(ctx, wi.URL, lc.peg, lc.peg, skip+1, true)
			if err != nil {
				return nil, err
			}
			if len(q) <= skip {
				r.storeLog(lc, gen)
				return []vcs.Commit{}, nil
			}
			start = q[skip].Revision
			lc.start[skip] = start
			lc.prev[skip] = q[skip-1].Revision
		}
		entries, err = r.logRange(ctx, wi.URL, lc.peg, start, limit+1, false)
		if err != nil {
			return nil, err
		}
	}

	commits := []vcs.Commit{}
	prev := lc.prev[skip]
	for i, e := range entries {
		if i == limit {
			lc.start[skip+limit] = e.Revision
			lc.prev[skip+limit] = entries[i-1].Revision
			break
		}
		c := toCommit(e)
		if i+1 < len(entries) {
			c.Parents = []string{strconv.FormatInt(entries[i+1].Revision, 10)}
		}
		if e.Revision <= wcRev && (prev == 0 || prev > wcRev) {
			c.Refs = []string{"HEAD"}
		}
		prev = e.Revision
		commits = append(commits, c)
	}
	r.storeLog(lc, gen)
	return commits, nil
}

// searchLog serves a filtered page. The server does the filtering (`svn log --search`, a
// case-insensitive match over author, message and date; the kind is not distinguishable, so
// the server cannot narrow it to one field, so "message" and "author" post-filter the parsed entries by that field), so it works across the whole history and paging
// needs no client-side scan. A "hash" search looks up that revision ("12" or "r12") directly.
// Results are independent of the unfiltered paging cache (which is left untouched) and carry
// no Parents: the next older match is not the next older revision.
func (r *Repo) searchLog(ctx context.Context, u string, wcRev int64, term, kind string, skip, limit int) ([]vcs.Commit, error) {
	if kind == "hash" {
		if skip > 0 {
			return []vcs.Commit{}, nil // a revision lookup has exactly one result: no later pages
		}
		rev, err := parseRev(term)
		if err != nil {
			return nil, err
		}
		return r.exactRevision(ctx, u, wcRev, rev)
	}
	// `svn log -l` counts the revisions it scans, not the matches, so it can't limit a search.
	// Scan the history newest-first in revision windows until skip+limit matches are in hand.
	peg := "HEAD"
	top, err := r.logPage(ctx, u, peg, 1, true)
	if fallback(ctx, err) {
		peg = strconv.FormatInt(wcRev, 10)
		top, err = r.logPage(ctx, u, peg, 1, true)
	}
	if err != nil {
		return nil, err
	}
	if len(top) == 0 {
		return []vcs.Commit{}, nil
	}
	newest := top[0].Revision
	var es []xLogEntry
	done := false
	for hi := newest; hi >= 1 && len(es) < skip+limit; hi -= searchWindow {
		lo := max(hi-searchWindow+1, 1)
		part, err := r.searchWindowLog(ctx, u, newest, hi, lo, term, kind)
		if err != nil && hi < newest && pathMissingAtRev(ctx, err) {
			// An older window reaches back before the path's first revision (a folder
			// created, not copied, at some revision N): svn fails the whole range with
			// E195012 even when part of it is valid. `-r hi:1` pegged at newest works
			// (observed with svn 1.14): svn walks the history and stops where the path
			// was created, so the straddling window's valid part is still searched.
			// A failure on the FIRST window (hi == newest) is a real error (path gone
			// at the peg, stale WC) and is returned below.
			part, err = r.searchWindowLog(ctx, u, newest, hi, 1, term, kind)
			if err != nil && pathMissingAtRev(ctx, err) {
				break // the whole window is older than the path: end of history
			}
			done = true
		}
		if err != nil {
			return nil, err
		}
		es = append(es, part...)
		if done {
			break
		}
	}
	if skip >= len(es) {
		return []vcs.Commit{}, nil
	}
	return entriesToCommits(es[skip:min(len(es), skip+limit)]), nil
}

// exactRevision looks up revision rev in the history of u (`-r N:N`, so nothing older is read).
// A revision that did not touch the path, or lies outside its history, fails with
// svn_rev_not_in_history (distinct from a real error).
func (r *Repo) exactRevision(ctx context.Context, u string, wcRev, rev int64) ([]vcs.Commit, error) {
	n := strconv.FormatInt(rev, 10)
	one := func(peg string) ([]xLogEntry, error) {
		out, err := r.run(ctx, true, "log", "--xml", "-r", n+":"+n, u+"@"+peg)
		if err != nil {
			return nil, err
		}
		return parseLog(out)
	}
	es, err := one("HEAD")
	if err != nil && fallback(ctx, err) && !revMissing(ctx, err) {
		es, err = one(strconv.FormatInt(wcRev, 10))
	}
	if err != nil {
		if revMissing(ctx, err) || pathMissingAtRev(ctx, err) {
			return nil, apperr.New("svn_rev_not_in_history", "rev", n)
		}
		return nil, err
	}
	if len(es) != 1 || es[0].Revision != rev {
		return nil, apperr.New("svn_rev_not_in_history", "rev", n)
	}
	return entriesToCommits(es), nil
}

// revMissing reports E160006 "No such revision".
func revMissing(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || apperr.Code(err) != "" {
		return false
	}
	var ce *execx.CmdError
	return errors.As(err, &ce) && strings.Contains(ce.Stderr+"\n"+ce.Stdout, "E160006")
}

// matchField reports whether e matches term (case-insensitive) in the field named by kind;
// "all" keeps whatever the server matched.
func matchField(e xLogEntry, kind, term string) bool {
	t := strings.ToLower(term)
	switch kind {
	case "message":
		return strings.Contains(strings.ToLower(e.Msg), t)
	case "author":
		return strings.Contains(strings.ToLower(e.Author), t)
	}
	return true
}

// searchWindowLog runs one search over revisions hi..lo of u pegged at newest.
func (r *Repo) searchWindowLog(ctx context.Context, u string, newest, hi, lo int64, term, kind string) ([]xLogEntry, error) {
	out, err := r.run(ctx, true, "log", "--xml", "--search="+term, "-r", strconv.FormatInt(hi, 10)+":"+strconv.FormatInt(lo, 10),
		u+"@"+strconv.FormatInt(newest, 10))
	if err != nil {
		return nil, err
	}
	es, err := parseLog(out)
	if err != nil {
		return nil, err
	}
	if kind == "message" || kind == "author" {
		kept := es[:0]
		for _, e := range es {
			if matchField(e, kind, term) {
				kept = append(kept, e)
			}
		}
		es = kept
	}
	return es, nil
}

// pathMissingAtRev reports an svn failure meaning the path has no location at
// the requested revision (E195012 "Unable to find repository location",
// E160013 "path not found"), not a network or auth problem.
func pathMissingAtRev(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || apperr.Code(err) != "" {
		return false
	}
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		return false
	}
	text := ce.Stderr + "\n" + ce.Stdout
	return strings.Contains(text, "E195012") || strings.Contains(text, "E160013")
}

// searchWindow is how many revisions one search request scans.
var searchWindow int64 = 2000

func entriesToCommits(es []xLogEntry) []vcs.Commit {
	cs := make([]vcs.Commit, 0, len(es))
	for _, e := range es {
		cs = append(cs, toCommit(e))
	}
	return cs
}

// clone deep-copies the cache (its maps are mutated by the Log call owning the copy).
func (lc logCache) clone() logCache {
	lc.start = maps.Clone(lc.start)
	lc.prev = maps.Clone(lc.prev)
	if lc.start == nil {
		lc.start = map[int]int64{}
	}
	if lc.prev == nil {
		lc.prev = map[int]int64{}
	}
	return lc
}

// storeLog publishes lc unless the cache was reset since gen was read.
func (r *Repo) storeLog(lc logCache, gen uint64) {
	r.mu.Lock()
	if r.logGen == gen {
		r.log = lc
	}
	r.mu.Unlock()
}

// resetLogLocked forgets the log cache (history changed). Must hold r.mu.
func (r *Repo) resetLogLocked() {
	r.log = logCache{}
	r.logGen++
}

// resolvePeg sets lc.peg to the newest revision of the URL's history.
func (r *Repo) resolvePeg(ctx context.Context, lc *logCache, wcRev int64) error {
	e, err := r.logPage(ctx, lc.url, "HEAD", 1, true)
	if fallback(ctx, err) {
		e, err = r.logPage(ctx, lc.url, strconv.FormatInt(wcRev, 10), 1, true)
	}
	if err != nil {
		return err
	}
	if len(e) > 0 {
		lc.peg = e[0].Revision
		lc.start[0] = lc.peg
	}
	return nil
}

// fallback reports whether a HEAD-pegged log failed for a reason worth
// retrying at the WC revision (path gone at HEAD) rather than auth/network.
func fallback(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || apperr.Code(err) != "" {
		return false
	}
	var ce *execx.CmdError
	return errors.As(err, &ce)
}

// logPage runs `svn log -r <peg>:1 URL@<peg>`.
func (r *Repo) logPage(ctx context.Context, u, peg string, limit int, quiet bool) ([]xLogEntry, error) {
	args := []string{"log", "--xml", "-l", strconv.Itoa(limit), "-r", peg + ":1"}
	if quiet {
		args = append(args, "-q")
	}
	out, err := r.run(ctx, true, append(args, u+"@"+peg)...)
	if err != nil {
		return nil, err
	}
	return parseLog(out)
}

// logRange runs `svn log -r <start>:1 URL@<peg>`.
func (r *Repo) logRange(ctx context.Context, u string, peg, start int64, limit int, quiet bool) ([]xLogEntry, error) {
	args := []string{"log", "--xml", "-l", strconv.Itoa(limit), "-r", strconv.FormatInt(start, 10) + ":1"}
	if quiet {
		args = append(args, "-q")
	}
	out, err := r.run(ctx, true, append(args, u+"@"+strconv.FormatInt(peg, 10))...)
	if err != nil {
		return nil, err
	}
	return parseLog(out)
}

func toCommit(e xLogEntry) vcs.Commit {
	rev := strconv.FormatInt(e.Revision, 10)
	subject, body := splitMessage(e.Msg)
	return vcs.Commit{
		Hash:      rev,
		ShortHash: "r" + rev,
		Parents:   []string{},
		Author:    e.Author,
		Time:      parseSVNTime(e.Date),
		Subject:   subject,
		Body:      body,
		Refs:      []string{},
	}
}

// parseRev accepts "1234" or "r1234".
func parseRev(s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "r"), 10, 64)
	if err != nil || n < 0 {
		return 0, apperr.New(ErrInvalidRevision.Code, "rev", s)
	}
	return n, nil
}

// CommitFiles lists the paths changed in revision hash ("1234" or "r1234").
// Paths under the working copy's URL are WC-relative; others keep their
// repository path as "^/branches/x/a.go".
func (r *Repo) CommitFiles(ctx context.Context, hash string) ([]vcs.FileChange, error) {
	rev, err := parseRev(hash)
	if err != nil {
		return nil, err
	}
	wi, err := r.info(ctx)
	if err != nil {
		return nil, err
	}
	n := strconv.FormatInt(rev, 10)
	out, err := r.run(ctx, true, "log", "-v", "--xml", "-r", n, wi.RepoRoot+"@"+n)
	if err != nil {
		return nil, err
	}
	entries, err := parseLog(out)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return []vcs.FileChange{}, nil
	}
	return changedPaths(entries[0].Paths, wcPrefix(wi.RelativeURL)), nil
}

// wcPrefix turns "^/trunk" (URI-encoded) into the repository path "/trunk".
func wcPrefix(rel string) string {
	p := strings.TrimPrefix(rel, "^")
	if d, err := url.PathUnescape(p); err == nil {
		p = d
	}
	p = strings.TrimSuffix(p, "/")
	if p != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

// mapRepoPath maps a repository path to a WC-relative path when it is under
// prefix, else to "^/…". The prefix itself maps to ".".
func mapRepoPath(p, prefix string) string {
	if prefix == "" {
		if q := strings.TrimPrefix(p, "/"); q != "" {
			return q
		}
		return "."
	}
	if p == prefix {
		return "."
	}
	if strings.HasPrefix(p, prefix+"/") {
		return p[len(prefix)+1:]
	}
	return "^" + p
}

// changedPaths maps `svn log -v` paths to FileChanges. A = added (renamed when
// copied from a path deleted in the same revision, copied otherwise), M =
// modified, D = deleted, R (replaced) = modified. Directory entries are
// dropped when files below them are listed (an added directory lists its files).
func changedPaths(paths []xLogPath, prefix string) []vcs.FileChange {
	deleted := map[string]bool{}
	for _, p := range paths {
		if p.Action == "D" {
			deleted[p.Path] = true
		}
	}
	renamedFrom := map[string]bool{}
	for _, p := range paths {
		if p.Action == "A" && p.CopyFromPath != "" && deleted[p.CopyFromPath] {
			renamedFrom[p.CopyFromPath] = true
		}
	}
	hasChild := func(dir string) bool {
		for _, q := range paths {
			if strings.HasPrefix(q.Path, dir+"/") {
				if q.Action == "D" && renamedFrom[q.Path] {
					continue
				}
				return true
			}
		}
		return false
	}
	res := []vcs.FileChange{}
	for _, p := range paths {
		if p.Action == "D" && renamedFrom[p.Path] {
			continue
		}
		if p.Kind == "dir" && hasChild(p.Path) {
			continue
		}
		c := vcs.FileChange{Path: mapRepoPath(p.Path, prefix)}
		switch p.Action {
		case "A":
			c.Kind = vcs.Added
			if p.CopyFromPath != "" {
				c.OldPath = mapRepoPath(p.CopyFromPath, prefix)
				c.Kind = vcs.Copied
				if renamedFrom[p.CopyFromPath] {
					c.Kind = vcs.Renamed
				}
			}
		case "D":
			c.Kind = vcs.Deleted
		default: // M, R
			c.Kind = vcs.Modified
		}
		res = append(res, c)
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	return res
}
