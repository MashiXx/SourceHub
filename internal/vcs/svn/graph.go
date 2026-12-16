package svn

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"sourcehub/internal/vcs"
)

// Revision graph limits: how many of the newest revisions are read.
const (
	defaultGraphRevs = 500
	maxGraphRevs     = 5000
	// maxMergeProbes bounds the `svn diff --properties-only` calls that look for svn:mergeinfo
	// changes (newest candidates first).
	maxMergeProbes = 100
	// mergeProbeWorkers probes run at once.
	mergeProbeWorkers = 4
)

// mergeProbeTimeout is the time budget of the whole probe phase; when it runs out the graph is
// built from the probes that finished (MergesPartial). A variable so tests can shorten it.
var mergeProbeTimeout = 20 * time.Second

// graphLane describes where a repository path sits in the standard layout.
type graphLane struct {
	vcs.GraphLane
	root bool // the path is the lane's own folder (/trunk, /branches/x), not something inside it
}

// laneOf classifies a repository path ("/proj/branches/x/src"): the first segment that is
// "trunk", or "branches"/"tags" followed by a name, ends the project base. ok is false for
// paths outside any lane (and for the "branches" / "tags" folders themselves).
func laneOf(p string) (graphLane, bool) {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		base := ""
		if i > 0 {
			base = "/" + strings.Join(segs[:i], "/")
		}
		switch {
		case s == "trunk":
			return graphLane{GraphLane: vcs.GraphLane{ID: base + "/trunk", Kind: "trunk", Name: "trunk", Base: base}, root: i == len(segs)-1}, true
		case (s == "branches" || s == "tags") && i+1 < len(segs) && segs[i+1] != "":
			kind := "branch"
			if s == "tags" {
				kind = "tag"
			}
			return graphLane{GraphLane: vcs.GraphLane{ID: base + "/" + s + "/" + segs[i+1], Kind: kind, Name: segs[i+1], Base: base}, root: i+1 == len(segs)-1}, true
		}
	}
	return graphLane{}, false
}

// mergeFound is a detected svn:mergeinfo gain: at Rev, lane Lane merged revisions Revs of From.
type mergeFound struct {
	Rev        int64
	Lane, From string
	Revs       string
}

// buildGraph builds the graph from the log entries (newest first, as svn prints them, read
// with `-v`). limit is what was asked of svn: a full page means older revisions may exist.
// merges are the svn:mergeinfo gains found separately (see mergeProbes).
func buildGraph(es []xLogEntry, limit int, merges ...mergeFound) vcs.RevGraph {
	g := vcs.RevGraph{Lanes: []vcs.GraphLane{}, Nodes: []vcs.GraphNode{}, Scanned: len(es)}
	byRev := map[int64]xLogEntry{}
	lanes := map[string]vcs.GraphLane{}
	first := map[string]int64{} // lane → oldest revision mentioning it (ordering)
	last := map[string]int64{}  // lane → newest revision touching it
	deadAt := map[string]bool{} // lane → its newest touch removed the lane
	note := func(l graphLane, rev int64) {
		lanes[l.ID] = l.GraphLane
		if f, ok := first[l.ID]; !ok || rev < f {
			first[l.ID] = rev
		}
	}
	node := func(e xLogEntry, lane, kind string) vcs.GraphNode {
		subject, _ := splitMessage(e.Msg)
		return vcs.GraphNode{Rev: e.Revision, Lane: lane, Kind: kind, Author: e.Author, Time: parseSVNTime(e.Date), Message: subject}
	}
	for i := len(es) - 1; i >= 0; i-- { // oldest first
		e := es[i]
		byRev[e.Revision] = e
		if g.Oldest == 0 || e.Revision < g.Oldest {
			g.Oldest = e.Revision
		}
		added := map[string]bool{}
		for _, p := range e.Paths {
			l, ok := laneOf(p.Path)
			if !ok {
				continue
			}
			note(l, e.Revision)
			if e.Revision >= last[l.ID] {
				if e.Revision > last[l.ID] {
					deadAt[l.ID] = false
				}
				last[l.ID] = e.Revision
			}
			if !l.root {
				continue
			}
			switch p.Action {
			case "A", "R":
				n := node(e, l.ID, "create")
				if p.CopyFromPath != "" {
					n.Kind, n.From, n.FromRev = "copy", p.CopyFromPath, p.CopyFromRev
					if src, ok := laneOf(p.CopyFromPath); ok {
						n.From = src.ID
						if _, known := lanes[src.ID]; !known {
							lanes[src.ID] = src.GraphLane // a source seen only as a reference still gets its lane
						}
					}
				}
				added[l.ID] = true
				g.Nodes = append(g.Nodes, n)
				deadAt[l.ID] = false
			case "D":
				g.Nodes = append(g.Nodes, node(e, l.ID, "delete"))
				if !added[l.ID] {
					deadAt[l.ID] = true
				}
			}
		}
	}
	for _, m := range merges {
		e, ok := byRev[m.Rev]
		if !ok {
			continue
		}
		n := node(e, m.Lane, "merge")
		n.From, n.Revs = m.From, m.Revs
		if src, ok := laneOf(m.From); ok {
			n.From = src.ID
			if _, known := lanes[src.ID]; !known {
				lanes[src.ID] = src.GraphLane
			}
		}
		g.Nodes = append(g.Nodes, n)
	}
	// Newest revision of each live lane: mark an existing node, or add a "head" node.
	for id, rev := range last {
		if deadAt[id] {
			continue
		}
		marked := false
		for i := range g.Nodes {
			if g.Nodes[i].Lane == id && g.Nodes[i].Rev == rev && g.Nodes[i].Kind != "delete" {
				g.Nodes[i].Head = true
				marked = true
			}
		}
		if !marked {
			n := node(byRev[rev], id, "head")
			n.Head = true
			g.Nodes = append(g.Nodes, n)
		}
	}
	for _, l := range lanes {
		g.Lanes = append(g.Lanes, l)
	}
	rank := map[string]int{"trunk": 0, "branch": 1, "tag": 2}
	sort.Slice(g.Lanes, func(i, j int) bool {
		a, b := g.Lanes[i], g.Lanes[j]
		if rank[a.Kind] != rank[b.Kind] {
			return rank[a.Kind] < rank[b.Kind]
		}
		if a.Base != b.Base {
			return a.Base < b.Base
		}
		if first[a.ID] != first[b.ID] {
			return first[a.ID] < first[b.ID]
		}
		return a.ID < b.ID
	})
	order := map[string]int{}
	for i, l := range g.Lanes {
		order[l.ID] = i
	}
	sort.SliceStable(g.Nodes, func(i, j int) bool {
		a, b := g.Nodes[i], g.Nodes[j]
		if a.Rev != b.Rev {
			return a.Rev < b.Rev
		}
		return order[a.Lane] < order[b.Lane]
	})
	g.Truncated = limit > 0 && len(es) >= limit && g.Oldest > 1
	return g
}

type probe struct {
	Rev  int64
	Lane string
}

// mergeProbes lists (revision, lane) pairs whose commit changed a property inside the lane
// (`prop-mods` in the verbose log), newest first, at most max: svn:mergeinfo is such a change.
func mergeProbes(es []xLogEntry, max int) []probe {
	var res []probe
	for _, e := range es {
		seen := map[string]bool{}
		for _, p := range e.Paths {
			if p.PropMods != "true" || p.Action != "M" || p.Kind == "file" { // svn:mergeinfo sits on folders in practice
				continue
			}
			l, ok := laneOf(p.Path)
			if !ok || seen[l.ID] {
				continue
			}
			seen[l.ID] = true
			res = append(res, probe{e.Revision, l.ID})
			if len(res) >= max {
				return res
			}
		}
	}
	return res
}

var mergedLine = regexp.MustCompile(`^\s+Merged\s+(/\S+?):r?([0-9][0-9,\-*]*)\s*$`)

// parseMergeinfoDiff reads the "Merged /branches/x:r3-4" lines of a properties-only diff
// (svn >= 1.8 prints one per merge source gained; "Reverse-merged" lines are ignored).
func parseMergeinfoDiff(out string) (from, revs []string) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if m := mergedLine.FindStringSubmatch(line); m != nil {
			from = append(from, m[1])
			revs = append(revs, m[2])
		}
	}
	return
}

// RevisionGraph reads the newest limit revisions of the repository (`svn log -v` of the root,
// default 500, at most 5000) and builds the graph in Go. Branch and tag creations come from
// copy-from information; merges are best effort: only the newest 100 revisions that changed a
// property are probed with `svn diff --properties-only` for new svn:mergeinfo entries, so
// merges older than that (or done without mergeinfo, e.g. cherry-picked by hand) are missing.
func (r *Repo) RevisionGraph(ctx context.Context, limit int) (vcs.RevGraph, error) {
	if limit <= 0 {
		limit = defaultGraphRevs
	}
	if limit > maxGraphRevs {
		limit = maxGraphRevs
	}
	wi, err := r.info(ctx)
	if err != nil {
		return vcs.RevGraph{}, err
	}
	root := strings.TrimRight(wi.RepoRoot, "/")
	out, err := r.run(ctx, true, "log", "--xml", "-v", "-l", strconv.Itoa(limit), root+"@HEAD")
	if err != nil {
		return vcs.RevGraph{}, err
	}
	es, err := parseLog(out)
	if err != nil {
		return vcs.RevGraph{}, err
	}
	probes := mergeProbes(es, maxMergeProbes)
	merges, partial := r.probeMerges(ctx, root, probes)
	if ctx.Err() == context.Canceled {
		return vcs.RevGraph{}, ctx.Err()
	}
	g := buildGraph(es, limit, merges...)
	g.MergesPartial = partial
	return g, nil
}

// probeMerges runs the merge probes on a small worker pool inside its own deadline. It returns
// what it found and whether some probe did not finish (deadline, or a user cancel which the
// caller turns into an error).
func (r *Repo) probeMerges(ctx context.Context, root string, probes []probe) ([]mergeFound, bool) {
	if len(probes) == 0 {
		return nil, false
	}
	pctx, cancel := context.WithTimeout(ctx, mergeProbeTimeout)
	defer cancel()
	found := make([][]mergeFound, len(probes))
	done := make([]bool, len(probes))
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < mergeProbeWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if pctx.Err() != nil {
					continue
				}
				p := probes[i]
				rev := strconv.FormatInt(p.Rev, 10)
				d, err := r.run(pctx, true, "diff", "-c", rev, "--properties-only", "--depth", "infinity", root+escapePath(p.Lane)+"@"+rev)
				if err != nil {
					if pctx.Err() == nil {
						done[i] = true // a probe that fails for its own reason (path moved, permissions) shows no merge
					}
					continue
				}
				done[i] = true
				from, revs := parseMergeinfoDiff(string(d))
				for k := range from {
					if src, ok := laneOf(from[k]); ok && src.ID == p.Lane {
						continue // mergeinfo of the lane onto itself
					}
					found[i] = append(found[i], mergeFound{Rev: p.Rev, Lane: p.Lane, From: from[k], Revs: revs[k]})
				}
			}
		}()
	}
	for i := range probes {
		next <- i
	}
	close(next)
	wg.Wait()
	var res []mergeFound
	partial := false
	for i := range probes {
		res = append(res, found[i]...)
		if !done[i] {
			partial = true
		}
	}
	return res, partial
}
