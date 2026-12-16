package svn

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.RepoBrowser = (*Repo)(nil)

// pegRev validates a revision typed or sent by the UI: "" and "HEAD" (any case)
// mean the newest revision, otherwise digits only. Anything else (a leading "-",
// a "r" prefix, "HEAD~1", spaces) is refused, so the value can safely follow an "@".
func pegRev(rev string) (string, error) {
	rev = strings.TrimSpace(rev)
	if rev == "" || strings.EqualFold(rev, "HEAD") {
		return "HEAD", nil
	}
	if !isDigits(rev) || len(rev) > 18 {
		return "", apperr.New(ErrInvalidRevision.Code, "rev", rev)
	}
	return rev, nil
}

// browseTarget resolves u ("^/x" or an escaped URL) and appends the peg revision. The last
// "@" of a URL is the peg, so a name holding "@" is safe as long as the URL is percent-escaped
// (List returns it that way) and always gets an explicit peg here.
func (r *Repo) browseTarget(ctx context.Context, u, rev string) (base, target string, err error) {
	peg, err := pegRev(rev)
	if err != nil {
		return "", "", err
	}
	base, err = r.resolveURL(ctx, u)
	if err != nil {
		return "", "", err
	}
	base = strings.TrimRight(base, "/")
	return base, base + "@" + peg, nil
}

// List lists the folder u at rev (one `svn list`, not recursive): folders first, then files,
// each group by name ignoring case.
func (r *Repo) List(ctx context.Context, u, rev string) ([]vcs.RemoteEntry, error) {
	base, target, err := r.browseTarget(ctx, u, rev)
	if err != nil {
		return nil, err
	}
	out, err := r.run(ctx, true, "list", "--xml", target)
	if err != nil {
		if isAbsent(ctx, err) {
			return nil, apperr.Wrap(ErrPathNotFound.Code, err, "url", base)
		}
		return nil, err
	}
	entries, err := parseList(out)
	if err != nil {
		return nil, err
	}
	res := make([]vcs.RemoteEntry, 0, len(entries))
	for _, e := range entries {
		re := vcs.RemoteEntry{
			Name: e.Name, Kind: e.Kind, Rev: strconv.FormatInt(e.Commit.Revision, 10),
			Author: e.Commit.Author, Time: parseSVNTime(e.Commit.Date), Lock: e.Lock.Owner,
			URL: base + "/" + escapePath(e.Name),
		}
		if e.Kind == "file" {
			re.Size = e.size()
		}
		res = append(res, re)
	}
	sort.SliceStable(res, func(i, j int) bool {
		if (res[i].Kind == "dir") != (res[j].Kind == "dir") {
			return res[i].Kind == "dir"
		}
		return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name)
	})
	return res, nil
}

// Cat reads the file u at rev for the preview. The size comes from `svn list` first, so a
// file over the diff cap (2 MB; 10 MB for images) is reported TooLarge without being fetched.
func (r *Repo) Cat(ctx context.Context, u, rev string) (vcs.FileDiff, error) {
	base, target, err := r.browseTarget(ctx, u, rev)
	if err != nil {
		return vcs.FileDiff{}, err
	}
	name := base
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if d, err := url.PathUnescape(name); err == nil {
		name = d
	}
	res := vcs.FileDiff{Path: name}
	// The kind comes from `svn info` (a folder holding one child of the same name would
	// otherwise look like the file); the size from `svn list`, before anything is fetched.
	iout, err := r.run(ctx, true, "info", "--xml", target)
	if err != nil {
		// `svn info URL@rev` on a missing URL reports W170000 (+E200009), which
		// isAbsent deliberately does not cover (Task 11 fix); urlMissing does.
		if isAbsent(ctx, err) || urlMissing(ctx, err) {
			return res, apperr.Wrap(ErrPathNotFound.Code, err, "url", base)
		}
		return res, err
	}
	infos, err := parseInfo(iout)
	if err != nil {
		return res, err
	}
	if len(infos) == 0 || infos[0].Kind != "file" {
		return res, apperr.New(ErrNotFile.Code, "url", base)
	}
	out, err := r.run(ctx, true, "list", "--xml", target)
	if err != nil {
		if isAbsent(ctx, err) {
			return res, apperr.Wrap(ErrPathNotFound.Code, err, "url", base)
		}
		return res, err
	}
	entries, err := parseList(out)
	if err != nil {
		return res, err
	}
	if len(entries) != 1 || entries[0].Kind != "file" {
		return res, apperr.New(ErrNotFile.Code, "url", base)
	}
	imgMIME := vcs.ImageMIME(name)
	limit := int64(maxDiffBytes)
	if imgMIME != "" {
		limit = vcs.MaxImageBytes
	}
	if entries[0].size() > limit {
		res.TooLarge = true
		return res, nil
	}
	data, err := r.run(ctx, true, "cat", target)
	if err != nil {
		if isAbsent(ctx, err) {
			return res, apperr.Wrap(ErrPathNotFound.Code, err, "url", base)
		}
		return res, err
	}
	res, err = r.finishDiff(ctx, res, imgMIME, limit, nil, data, target, true, "")
	if err == nil && res.Old == "" && res.New != "" && !utf8.ValidString(res.New) {
		res.NotUTF8 = true
	}
	return res, err
}

// maxRevisionPaths caps the changed paths returned for one revision.
const maxRevisionPaths = 5000

// RevisionInfo reads revision rev of the whole repository (`svn log -v -r N ROOT@N`), so it
// works for any revision, also one outside the working copy's own history. url only marks
// which changed paths lie at or under the path the user was looking at.
func (r *Repo) RevisionInfo(ctx context.Context, u, rev string) (vcs.RevisionInfo, error) {
	n, err := parseRev(rev)
	if err != nil {
		return vcs.RevisionInfo{}, err
	}
	base, err := r.resolveURL(ctx, u)
	if err != nil {
		return vcs.RevisionInfo{}, err
	}
	wi, err := r.info(ctx)
	if err != nil {
		return vcs.RevisionInfo{}, err
	}
	root := strings.TrimRight(wi.RepoRoot, "/")
	sel, inRepo := "", false
	if base == root || strings.HasPrefix(base, root+"/") { // path-segment boundary: not a sibling "repo2"
		inRepo = true
		sel = strings.TrimRight(strings.TrimPrefix(base, root), "/")
		if d, e := url.PathUnescape(sel); e == nil {
			sel = d
		}
	}
	ns := strconv.FormatInt(n, 10)
	out, err := r.run(ctx, true, "log", "-v", "--xml", "-r", ns, root+"@"+ns)
	if err != nil {
		if revMissing(ctx, err) || pathMissingAtRev(ctx, err) {
			return vcs.RevisionInfo{}, apperr.New("svn_revision_not_found", "rev", ns)
		}
		return vcs.RevisionInfo{}, err
	}
	es, err := parseLog(out)
	if err != nil {
		return vcs.RevisionInfo{}, err
	}
	if len(es) != 1 {
		return vcs.RevisionInfo{}, apperr.New("svn_revision_not_found", "rev", ns)
	}
	info := vcs.RevisionInfo{Commit: toCommit(es[0]), Paths: []vcs.RevisionPath{}, Selection: sel}
	for i, p := range es[0].Paths {
		if i >= maxRevisionPaths {
			info.MorePaths = len(es[0].Paths) - maxRevisionPaths
			break
		}
		info.Paths = append(info.Paths, vcs.RevisionPath{
			Action: p.Action, Kind: p.Kind, Path: p.Path, CopyFromPath: p.CopyFromPath, CopyFromRev: p.CopyFromRev,
			InSelection: inRepo && (sel == "" || p.Path == sel || strings.HasPrefix(p.Path, sel+"/")),
		})
	}
	return info, nil
}
