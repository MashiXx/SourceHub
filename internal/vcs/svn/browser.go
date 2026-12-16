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
