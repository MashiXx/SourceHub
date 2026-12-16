package app

import (
	"context"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// lineFake is a fakeRepo that implements vcs.LineStager.
type lineFake struct {
	fakeRepo
	calls []string
}

func (f *lineFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, LineStaging: true}
}

func (f *lineFake) SetIndexContent(_ context.Context, path, expected, content string) error {
	f.calls = append(f.calls, "index:"+path+":"+expected+":"+content)
	return nil
}

func (f *lineFake) SetWorkingContent(_ context.Context, path, expected, content string) error {
	f.calls = append(f.calls, "work:"+path+":"+expected+":"+content)
	return nil
}

func TestLineStagingUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.StageLines(info.ID, "a", "", "x"); apperr.Code(err) != "unsupported" {
		t.Fatalf("StageLines err = %v", err)
	}
	if err := a.DiscardLines(info.ID, "a", "", "x"); apperr.Code(err) != "unsupported" {
		t.Fatalf("DiscardLines err = %v", err)
	}
}

func TestLineStagingCallsRepoAndEmitsChanged(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	f := &lineFake{}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.StageLines(info.ID, "a.txt", "old", "new"); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID}) {
		t.Fatalf("stage lines event = %+v", e)
	}
	if err := a.DiscardLines(info.ID, "a.txt", "w", "x"); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.data.(RepoChanged).Refs {
		t.Fatalf("discard lines event = %+v", e)
	}
	want := []string{"index:a.txt:old:new", "work:a.txt:w:x"}
	if len(f.calls) != 2 || f.calls[0] != want[0] || f.calls[1] != want[1] {
		t.Fatalf("calls = %v", f.calls)
	}
}
