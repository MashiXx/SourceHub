package app

import (
	"context"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// explorerRepo is a fake repository with the project explorer: ExplorerRemote
// blocks until its context ends when block is set (a slow `svn status -u`).
type explorerRepo struct {
	fakeRepo
	caps    vcs.Capabilities
	block   bool
	started chan struct{}
	asked   []string
	user    []bool // execx.IsUser of each ExplorerRemote context
}

func (e *explorerRepo) Capabilities() vcs.Capabilities { return e.caps }
func (e *explorerRepo) ExplorerTree(context.Context) (vcs.ExplorerSnapshot, error) {
	return vcs.ExplorerSnapshot{Entries: []vcs.ExplorerEntry{{Path: "a.txt", Local: vcs.LocalModified, Size: 3}}}, nil
}
func (e *explorerRepo) ExplorerRemote(ctx context.Context) ([]vcs.ExplorerRemote, error) {
	e.user = append(e.user, execx.IsUser(ctx))
	if e.block {
		close(e.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []vcs.ExplorerRemote{{Path: "b.txt", State: "added", Rev: "7"}}, nil
}
func (e *explorerRepo) ExplorerLastCommits(_ context.Context, paths []string) (map[string]vcs.Commit, error) {
	e.asked = paths
	return map[string]vcs.Commit{"a.txt": {Hash: "abc"}}, nil
}

func openExplorer(t *testing.T, a *App, r *explorerRepo) string {
	t.Helper()
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) { r.root = root; return r, nil }
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	return info.ID
}

func TestExplorerBindings(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	r := &explorerRepo{caps: vcs.Capabilities{Explorer: true, ExplorerLastCommits: true}}
	id := openExplorer(t, a, r)

	snap, err := a.ExplorerTree(id)
	if err != nil || len(snap.Entries) != 1 || snap.Entries[0].Path != "a.txt" {
		t.Fatalf("ExplorerTree = %+v, %v", snap, err)
	}
	rem, err := a.ExplorerRemote(id)
	if err != nil || len(rem) != 1 || rem[0].State != "added" {
		t.Fatalf("ExplorerRemote = %+v, %v", rem, err)
	}
	cs, err := a.ExplorerLastCommits(id, []string{"a.txt", "d"})
	if err != nil || cs["a.txt"].Hash != "abc" || len(r.asked) != 2 {
		t.Fatalf("ExplorerLastCommits = %+v, %v (asked %v)", cs, err, r.asked)
	}
	r.asked = nil
	if _, err := a.ExplorerLastCommits(id, make([]string, vcs.ExplorerLastCommitsMax+1)); apperr.Code(err) != "over_limit" {
		t.Errorf("501 paths: %v", err)
	}
	if r.asked != nil {
		t.Error("an oversized request reached the backend")
	}
	if _, err := a.ExplorerTree("nope"); apperr.Code(err) != "repo_not_open" {
		t.Errorf("unknown repo: %v", err)
	}
}

func TestExplorerRemoteCancel(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	r := &explorerRepo{caps: vcs.Capabilities{Explorer: true}, block: true, started: make(chan struct{})}
	id := openExplorer(t, a, r)
	done := make(chan error, 1)
	go func() {
		_, err := a.ExplorerRemoteCancelable(id, "exp-1", true)
		done <- err
	}()
	<-r.started
	a.ExplorerRemoteCancel("other") // unknown tokens are ignored
	select {
	case err := <-done:
		t.Fatalf("returned early: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	a.ExplorerRemoteCancel("exp-1")
	select {
	case err := <-done:
		if apperr.Code(err) != "canceled" {
			t.Fatalf("err = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the read")
	}
	if _, ok := a.browse.Load("exp-1"); ok {
		t.Error("token not forgotten")
	}
}

// A refresh the user asked for runs as a user command (shown in the console
// like a fetch); automatic ones stay background reads.
func TestExplorerRemoteUserOrigin(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	r := &explorerRepo{caps: vcs.Capabilities{Explorer: true}}
	id := openExplorer(t, a, r)
	if _, err := a.ExplorerRemoteCancelable(id, "t1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExplorerRemoteCancelable(id, "t2", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExplorerRemote(id); err != nil {
		t.Fatal(err)
	}
	if len(r.user) != 3 || !r.user[0] || r.user[1] || r.user[2] {
		t.Fatalf("user flags = %v, want [true false false]", r.user)
	}
}

func TestExplorerUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git")) // a plain repo: no Explorer
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExplorerTree(info.ID); apperr.Code(err) != "unsupported" {
		t.Errorf("Tree: %v", err)
	}
	if _, err := a.ExplorerRemote(info.ID); apperr.Code(err) != "unsupported" {
		t.Errorf("Remote: %v", err)
	}
	if _, err := a.ExplorerLastCommits(info.ID, []string{"a"}); apperr.Code(err) != "unsupported" {
		t.Errorf("LastCommits: %v", err)
	}
	// Implements the interfaces, but the capabilities are off (SVN: no last commits).
	a2, _, _, _ := newTestApp(t)
	id := openExplorer(t, a2, &explorerRepo{caps: vcs.Capabilities{Explorer: true}})
	if _, err := a2.ExplorerLastCommits(id, []string{"a"}); apperr.Code(err) != "unsupported" {
		t.Errorf("LastCommits capability off: %v", err)
	}
	a3, _, _, _ := newTestApp(t)
	id3 := openExplorer(t, a3, &explorerRepo{})
	if _, err := a3.ExplorerTree(id3); apperr.Code(err) != "unsupported" {
		t.Errorf("Tree capability off: %v", err)
	}
}
