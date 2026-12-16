package app

import (
	"context"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

type extrasFake struct {
	fakeRepo
	removed []string
}

func (f *extrasFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, Worktrees: true, Remotes: true}
}
func (f *extrasFake) Worktrees(context.Context) ([]vcs.Worktree, error) { return nil, nil }
func (f *extrasFake) WorktreeAdd(context.Context, string, string, bool) error {
	return nil
}
func (f *extrasFake) WorktreeRemove(_ context.Context, p string, _ bool) error {
	f.removed = append(f.removed, p)
	return nil
}

func TestGitExtrasUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	_, e1 := a.Submodules(info.ID)
	_, e2 := a.Worktrees(info.ID)
	_, e3 := a.LFSInfo(info.ID)
	_, e4 := a.Remotes(info.ID)
	for name, err := range map[string]error{
		"submodules": e1, "worktrees": e2, "lfs": e3, "remotes": e4,
		"wtadd": a.WorktreeAdd(info.ID, "x", "b", true), "lfstrack": a.LFSTrack(info.ID, "*.x", false),
		"radd": a.RemoteAdd(info.ID, "o", "https://e.com/x"), "rrm": a.RemoteRemove(info.ID, "o"),
	} {
		if apperr.Code(err) != "unsupported" {
			t.Errorf("%s err = %v", name, err)
		}
	}
}

func TestWorktreeRemoveRefusesOpenTab(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	f := &extrasFake{}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		g := &extrasFake{}
		g.root = root
		if f.root == "" {
			f = g
		}
		return g, nil
	}
	main, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.WorktreeRemove(main.ID, other.Root, false); apperr.Code(err) != "worktree_open" {
		t.Fatalf("open worktree: err = %v", err)
	}
	if err := a.WorktreeRemove(main.ID, other.Root+"-closed", false); err != nil {
		t.Fatalf("closed worktree: %v", err)
	}
}
