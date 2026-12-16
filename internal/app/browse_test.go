package app

import (
	"context"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// browseRepo is a fake repository that supports the repository browser: List blocks until
// its context ends (a slow network read), the other reads answer at once.
type browseRepo struct {
	fakeRepo
	started chan struct{}
	caps    bool
}

func (b *browseRepo) Capabilities() vcs.Capabilities { return vcs.Capabilities{RepoBrowser: b.caps} }
func (b *browseRepo) List(ctx context.Context, url, rev string) ([]vcs.RemoteEntry, error) {
	close(b.started)
	<-ctx.Done()
	return nil, ctx.Err()
}
func (b *browseRepo) Cat(context.Context, string, string) (vcs.FileDiff, error) {
	return vcs.FileDiff{Path: "a.txt", New: "x"}, nil
}
func (b *browseRepo) RevisionInfo(context.Context, string, string) (vcs.RevisionInfo, error) {
	return vcs.RevisionInfo{}, nil
}

func (b *browseRepo) RevisionGraph(context.Context, int) (vcs.RevGraph, error) {
	return vcs.RevGraph{Scanned: 1}, nil
}

func TestSVNBrowseCancel(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	br := &browseRepo{started: make(chan struct{}), caps: true}
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) { br.root = root; return br, nil }
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := a.SVNList(info.ID, "https://x/y", "", "tok-1")
		done <- err
	}()
	<-br.started
	a.SVNBrowseCancel("nope") // unknown tokens are ignored
	select {
	case err := <-done:
		t.Fatalf("returned early: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	a.SVNBrowseCancel("tok-1")
	select {
	case err := <-done:
		if apperr.Code(err) != "canceled" {
			t.Fatalf("err = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the read")
	}
	if _, ok := a.browse.Load("tok-1"); ok {
		t.Error("token not forgotten")
	}
	// Other reads work and need no token.
	if d, err := a.SVNCat(info.ID, "https://x/y/a.txt", "", ""); err != nil || d.New != "x" {
		t.Errorf("SVNCat = %+v, %v", d, err)
	}
	if g, err := a.SVNRevisionGraph(info.ID, 10, ""); err != nil || g.Scanned != 1 {
		t.Errorf("SVNRevisionGraph = %+v, %v", g, err)
	}
}

func TestSVNBrowseUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git")) // a plain repo: no RepoBrowser
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SVNList(info.ID, "https://x", "", ""); apperr.Code(err) != "unsupported" {
		t.Errorf("List: %v", err)
	}
	if _, err := a.SVNCat(info.ID, "https://x/a", "", ""); apperr.Code(err) != "unsupported" {
		t.Errorf("Cat: %v", err)
	}
	if _, err := a.SVNRevisionGraph(info.ID, 1, ""); apperr.Code(err) != "unsupported" {
		t.Errorf("Graph: %v", err)
	}
	b := &browseRepo{started: make(chan struct{}), caps: false} // implements it but the capability is off
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) { b.root = root; return b, nil }
	info2, _ := a.OpenRepo(makeRepoDir(t, ".git"))
	if _, err := a.SVNCat(info2.ID, "https://x/a", "", ""); apperr.Code(err) != "unsupported" {
		t.Errorf("capability off: %v", err)
	}
}
