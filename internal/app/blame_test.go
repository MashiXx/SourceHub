package app

import (
	"context"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

type blameFake struct{ historyFake }

func (f *blameFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Blame: true, FileHistory: true}
}
func (f *blameFake) Blame(_ context.Context, p, rev string) ([]vcs.BlameLine, error) {
	f.calls = append(f.calls, "blame:"+p+":"+rev)
	return []vcs.BlameLine{{Line: 1, Text: "x", Hash: "h"}}, nil
}
func (f *blameFake) FileLog(_ context.Context, p string, q vcs.LogQuery) ([]vcs.Commit, error) {
	f.calls = append(f.calls, "filelog:"+p)
	return []vcs.Commit{{Hash: "h", Path: p}}, nil
}

func TestBlameBindings(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	f := &blameFake{}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	ls, err := a.Blame(info.ID, "a.txt", "r1")
	if err != nil || len(ls) != 1 || ls[0].Hash != "h" {
		t.Fatalf("blame %+v %v", ls, err)
	}
	cs, err := a.FileLog(info.ID, "a.txt", vcs.LogQuery{})
	if err != nil || len(cs) != 1 || cs[0].Path != "a.txt" {
		t.Fatalf("filelog %+v %v", cs, err)
	}
	if len(f.calls) != 2 || f.calls[0] != "blame:a.txt:r1" {
		t.Fatalf("calls %v", f.calls)
	}
}

func TestBlameBindingsUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	_, e1 := a.Blame(info.ID, "a", "")
	_, e2 := a.FileLog(info.ID, "a", vcs.LogQuery{})
	for _, err := range []error{e1, e2} {
		if apperr.Code(err) != "unsupported" {
			t.Fatalf("err = %v", err)
		}
	}
}
