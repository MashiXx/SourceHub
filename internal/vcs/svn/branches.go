package svn

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"sourcehub/internal/vcs"
)

// branchListTimeout bounds the best-effort `svn ls` of branches/tags.
const branchListTimeout = 15 * time.Second

// layout describes where a working copy sits in the standard layout.
type layout struct {
	Base string // repository path of the project ("" at the repo root, else "/proj")
	Kind string // "trunk", "branch", "tag" or "" (not standard layout)
	Name string // branch or tag name ("trunk" for trunk)
}

// parseLayout reads a relative URL such as "^/proj/branches/x/src".
func parseLayout(rel string) layout {
	p := strings.TrimPrefix(rel, "^")
	if d, err := url.PathUnescape(p); err == nil {
		p = d
	}
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		base := ""
		if i > 0 {
			base = "/" + strings.Join(segs[:i], "/")
		}
		switch s {
		case "trunk":
			return layout{Base: base, Kind: "trunk", Name: "trunk"}
		case "branches", "tags":
			if i+1 < len(segs) && segs[i+1] != "" {
				k := "branch"
				if s == "tags" {
					k = "tag"
				}
				return layout{Base: base, Kind: k, Name: segs[i+1]}
			}
		}
	}
	return layout{}
}

// branchName derives the branch shown for a working copy from its relative
// URL: ^/trunk → "trunk", ^/branches/x/... → "x", ^/tags/v1 → "tags/v1",
// anything else → the relative URL itself.
func branchName(rel string) (string, layout) {
	l := parseLayout(rel)
	switch l.Kind {
	case "trunk", "branch":
		return l.Name, l
	case "tag":
		return "tags/" + l.Name, l
	}
	if d, err := url.PathUnescape(rel); err == nil {
		rel = d
	}
	return rel, l
}

// Branches returns the current branch plus, best effort (15 s, errors
// ignored), trunk (when not current) and the directories under
// <project>/branches and <project>/tags.
func (r *Repo) Branches(ctx context.Context) ([]vcs.Branch, error) {
	wi, err := r.info(ctx)
	if err != nil {
		return nil, err
	}
	name, l := branchName(wi.RelativeURL)
	cur := vcs.Branch{Name: name, Current: true, Hash: strconv.FormatInt(r.effectiveRev(wi), 10)}
	if l.Kind == "tag" {
		cur.Name, cur.Tag = l.Name, true
	}
	res := []vcs.Branch{cur}
	if l.Kind == "" {
		return res, nil
	}
	lctx, cancel := context.WithTimeout(ctx, branchListTimeout)
	defer cancel()
	base := strings.TrimSuffix(wi.RepoRoot, "/") + escapePath(l.Base)
	if l.Kind != "trunk" {
		if out, err := r.run(lctx, true, "list", "--xml", base); err == nil {
			if entries, err := parseList(out); err == nil {
				for _, e := range entries {
					if e.Kind == "dir" && e.Name == "trunk" {
						res = append(res, vcs.Branch{Name: "trunk", Hash: strconv.FormatInt(e.Commit.Revision, 10)})
					}
				}
			}
		}
	}
	for _, dir := range []struct {
		name string
		tag  bool
	}{{"branches", false}, {"tags", true}} {
		out, err := r.run(lctx, true, "list", "--xml", base+"/"+dir.name)
		if err != nil {
			continue
		}
		entries, err := parseList(out)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.Kind != "dir" {
				continue
			}
			if e.Name == cur.Name && dir.tag == cur.Tag && l.Kind != "trunk" {
				continue // already listed as current
			}
			res = append(res, vcs.Branch{Name: e.Name, Tag: dir.tag, Hash: strconv.FormatInt(e.Commit.Revision, 10)})
		}
	}
	return res, nil
}
