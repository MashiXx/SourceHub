package svn

import (
	"context"
	"strings"
	"testing"
	"time"

	"sourcehub/internal/vcs"
)

func nodeAt(g vcs.RevGraph, rev int64, kind string) *vcs.GraphNode {
	for i := range g.Nodes {
		if g.Nodes[i].Rev == rev && g.Nodes[i].Kind == kind {
			return &g.Nodes[i]
		}
	}
	return nil
}

func TestSVNRevisionGraphBranchesAndTags(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "a\n")
	commitAll(t, f.wc, "add a") // r2
	sv(t, "", "copy", "-m", "branch b1", f.url+"/trunk", f.url+"/branches/b1") // r3
	b1 := f.dir + "/b1wc"
	sv(t, "", "checkout", f.url+"/branches/b1", b1)
	writeFile(t, b1, "b.txt", "b\n")
	commitAll(t, b1, "work on b1") // r4
	sv(t, "", "copy", "-m", "branch b2", f.url+"/trunk", f.url+"/branches/b2") // r5
	sv(t, "", "copy", "-m", "tag v1", f.url+"/trunk", f.url+"/tags/v1")        // r6
	sv(t, f.wc, "update")
	sv(t, f.wc, "merge", f.url+"/branches/b1")
	sv(t, f.wc, "commit", "-m", "merge b1") // r7

	g, err := f.repo.RevisionGraph(bg, 0)
	if err != nil {
		t.Fatal(err)
	}
	lanes := map[string]vcs.GraphLane{}
	for _, l := range g.Lanes {
		lanes[l.ID] = l
	}
	for id, kind := range map[string]string{"/trunk": "trunk", "/branches/b1": "branch", "/branches/b2": "branch", "/tags/v1": "tag"} {
		if lanes[id].Kind != kind {
			t.Errorf("lane %s = %+v, want kind %s", id, lanes[id], kind)
		}
	}
	if len(g.Lanes) != 4 || g.Lanes[0].ID != "/trunk" || g.Lanes[3].Kind != "tag" {
		t.Errorf("lane order = %+v", g.Lanes)
	}
	if g.Truncated || g.Scanned != 7 || g.Oldest != 1 {
		t.Errorf("scan = truncated %v scanned %d oldest %d", g.Truncated, g.Scanned, g.Oldest)
	}
	if n := nodeAt(g, 1, "create"); n == nil || n.Lane != "/trunk" {
		t.Errorf("trunk create = %+v", n)
	}
	if n := nodeAt(g, 3, "copy"); n == nil || n.Lane != "/branches/b1" || n.From != "/trunk" || n.FromRev != 2 || n.Message != "branch b1" || n.Author == "" {
		t.Errorf("b1 copy = %+v", n)
	}
	if n := nodeAt(g, 5, "copy"); n == nil || n.Lane != "/branches/b2" || n.From != "/trunk" {
		t.Errorf("b2 copy = %+v", n)
	}
	if n := nodeAt(g, 6, "copy"); n == nil || n.Lane != "/tags/v1" || n.From != "/trunk" || n.FromRev != 5 && n.FromRev != 2 {
		t.Errorf("v1 copy = %+v", n)
	}
	m := nodeAt(g, 7, "merge")
	if m == nil || m.Lane != "/trunk" || m.From != "/branches/b1" || !strings.HasPrefix(m.Revs, "3-") {
		t.Errorf("merge = %+v", m)
	}
	if n := nodeAt(g, 4, "head"); n == nil || n.Lane != "/branches/b1" {
		t.Errorf("b1 head = %+v", n)
	}
	// trunk's newest revision is the merge: marked on that node, no separate head node.
	if m != nil && !m.Head {
		t.Error("merge node should carry Head")
	}
	if nodeAt(g, 7, "head") != nil {
		t.Error("duplicate head node on the merge")
	}
}

func TestSVNRevisionGraphLimit(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 5; i++ {
		writeFile(t, f.wc, "a.txt", strings.Repeat("x", i+1))
		commitAll(t, f.wc, "c")
	}
	g, err := f.repo.RevisionGraph(bg, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Truncated || g.Scanned != 3 || g.Oldest != 4 {
		t.Errorf("limit 3: %+v", g)
	}
	// A bound above the maximum is clamped, not an error.
	if g, err = f.repo.RevisionGraph(bg, 1<<30); err != nil || g.Truncated {
		t.Errorf("huge limit: %v truncated %v", err, g.Truncated)
	}
}

func TestBuildGraphProjectLayoutAndDelete(t *testing.T) {
	es := []xLogEntry{ // newest first, as svn prints
		{Revision: 5, Author: "u", Msg: "rm\nbody", Paths: []xLogPath{{Action: "D", Kind: "dir", Path: "/proj/branches/old"}}},
		{Revision: 4, Author: "u", Msg: "mv", Paths: []xLogPath{
			{Action: "D", Kind: "dir", Path: "/proj/branches/a"},
			{Action: "A", Kind: "dir", Path: "/proj/branches/b", CopyFromPath: "/proj/branches/a", CopyFromRev: 3},
		}},
		{Revision: 3, Author: "u", Msg: "x", Paths: []xLogPath{{Action: "A", Kind: "dir", Path: "/proj/branches/old", CopyFromPath: "/elsewhere/dir", CopyFromRev: 1}}},
		{Revision: 2, Author: "u", Msg: "touch", Paths: []xLogPath{{Action: "M", Kind: "file", Path: "/proj/branches/a/f.txt"}, {Action: "M", Kind: "file", Path: "/proj/trunk/deep/trunk"}}},
		{Revision: 1, Author: "u", Msg: "init", Paths: []xLogPath{{Action: "A", Kind: "dir", Path: "/proj"}, {Action: "A", Kind: "dir", Path: "/proj/branches"}}},
	}
	g := buildGraph(es, 5)
	if n := nodeAt(g, 5, "delete"); n == nil || n.Lane != "/proj/branches/old" || n.Message != "rm" {
		t.Errorf("delete = %+v", n)
	}
	if n := nodeAt(g, 4, "copy"); n == nil || n.Lane != "/proj/branches/b" || n.From != "/proj/branches/a" || n.FromRev != 3 {
		t.Errorf("rename copy = %+v", n)
	}
	if n := nodeAt(g, 3, "copy"); n == nil || n.From != "/elsewhere/dir" {
		t.Errorf("foreign copy = %+v", n)
	}
	var base string
	for _, l := range g.Lanes {
		if l.ID == "/proj/trunk" {
			base = l.Base
		}
	}
	if base != "/proj" {
		t.Errorf("trunk base = %q (lanes %+v)", base, g.Lanes)
	}
	// "/proj/branches" itself (the folder) is no lane.
	for _, l := range g.Lanes {
		if l.ID == "/proj/branches" || l.ID == "/proj" {
			t.Errorf("unexpected lane %+v", l)
		}
	}
}

func TestSVNRevisionGraphMergeProbeDeadline(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "a\n")
	commitAll(t, f.wc, "add a")
	sv(t, "", "copy", "-m", "branch b1", f.url+"/trunk", f.url+"/branches/b1")
	sv(t, f.wc, "update")
	sv(t, f.wc, "propset", "svn:ignore", "x", ".") // a property change: becomes a probe candidate
	sv(t, f.wc, "commit", "-m", "prop")
	old := mergeProbeTimeout
	mergeProbeTimeout = 100 * time.Millisecond
	defer func() { mergeProbeTimeout = old }()
	rec := &recorder{inner: f.repo.exec, hook: func(args []string) {
		if len(args) > 0 && args[0] == "diff" {
			time.Sleep(400 * time.Millisecond) // a slow server
		}
	}}
	f.repo.exec = rec
	g, err := f.repo.RevisionGraph(bg, 0)
	if err != nil {
		t.Fatalf("deadline in the probe phase must not drop the graph: %v", err)
	}
	if !g.MergesPartial || len(g.Lanes) < 2 {
		t.Errorf("partial = %v lanes = %d", g.MergesPartial, len(g.Lanes))
	}
	// A user cancel still fails.
	ctx, cancel := context.WithCancel(bg)
	rec.hook = func(args []string) {
		if len(args) > 0 && args[0] == "diff" {
			cancel()
			time.Sleep(50 * time.Millisecond)
		}
	}
	mergeProbeTimeout = 5 * time.Second
	if _, err := f.repo.RevisionGraph(ctx, 0); err == nil {
		t.Error("cancel should return an error")
	}
}

func TestSVNRevisionGraphNoProbesIsNotPartial(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "a\n")
	commitAll(t, f.wc, "add a")
	g, err := f.repo.RevisionGraph(bg, 0)
	if err != nil || g.MergesPartial {
		t.Errorf("partial = %v err = %v", g.MergesPartial, err)
	}
}
