package app

import (
	"context"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// conflictFake is a fakeRepo that implements vcs.ConflictResolver.
type conflictFake struct {
	historyFake
	mergeErr error
}

func (f *conflictFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, HistoryEdit: true, Conflicts3: true}
}
func (f *conflictFake) ConflictSides(_ context.Context, p string) (vcs.ConflictSides, error) {
	f.calls = append(f.calls, "sides:"+p)
	return vcs.ConflictSides{Path: p, Ours: "o"}, nil
}
func (f *conflictFake) ResolveContent(_ context.Context, p, exp, content string) error {
	return f.rec("content:" + p + ":" + exp + ":" + content)
}
func (f *conflictFake) ResolveSide(_ context.Context, p, side, hash string) error {
	return f.rec("side:" + p + ":" + side + ":" + hash)
}
func (f *conflictFake) Merge(ctx context.Context, ref string, o vcs.MergeOptions) error {
	if f.mergeErr != nil {
		return f.mergeErr
	}
	return f.historyFake.Merge(ctx, ref, o)
}

func TestConflictBindingsUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.ConflictSides(info.ID, "a")
	for name, err := range map[string]error{
		"sides":   err,
		"content": a.ResolveConflict(info.ID, "a", "", "x"),
		"side":    a.ResolveConflictSide(info.ID, "a", "ours", ""),
	} {
		if apperr.Code(err) != "unsupported" {
			t.Errorf("%s err = %v", name, err)
		}
	}
}

func TestConflictBindingsCallRepo(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	f := &conflictFake{}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.ConflictSides(info.ID, "a.txt")
	if err != nil || s.Ours != "o" {
		t.Fatalf("sides %+v %v", s, err)
	}
	if err := a.ResolveConflict(info.ID, "a.txt", "old", "new"); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID}) {
		t.Fatalf("event %+v", e)
	}
	if err := a.ResolveConflictSide(info.ID, "a.txt", "theirs", "h"); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.name != EventRepoChanged {
		t.Fatalf("event %+v", e)
	}
	if got := strings.Join(f.calls, " "); got != "sides:a.txt content:a.txt:old:new side:a.txt:theirs:h" {
		t.Fatalf("calls %s", got)
	}
}

// A squash merge that stopped on conflicts is reported as an error, but the
// working tree did change: repo:changed must still be emitted.
func TestSquashConflictsStillEmitsChanged(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	f := &conflictFake{mergeErr: apperr.New("squash_conflicts", "count", 2)}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Merge(info.ID, "feat", vcs.MergeOptions{Squash: true}); apperr.Code(err) != "squash_conflicts" {
		t.Fatalf("err = %v", err)
	}
	if e := rec.next(t); e.name != EventRepoChanged {
		t.Fatalf("event %+v", e)
	}
}
