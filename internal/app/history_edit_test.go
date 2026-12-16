package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// historyFake is a fakeRepo that implements vcs.HistoryEditor and records calls.
type historyFake struct {
	fakeRepo
	calls []string
}

func (f *historyFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, HistoryEdit: true}
}

func (f *historyFake) rec(s string) error { f.calls = append(f.calls, s); return nil }

func (f *historyFake) Merge(_ context.Context, ref string, o vcs.MergeOptions) error {
	return f.rec(fmt.Sprintf("merge:%s:%v:%v", ref, o.NoFF, o.Squash))
}
func (f *historyFake) Rebase(_ context.Context, onto string) error { return f.rec("rebase:" + onto) }
func (f *historyFake) CherryPick(_ context.Context, h []string) error {
	return f.rec("pick:" + strings.Join(h, ","))
}
func (f *historyFake) Revert(_ context.Context, h []string) error {
	return f.rec("revert:" + strings.Join(h, ","))
}
func (f *historyFake) Reset(_ context.Context, target, mode string) error {
	return f.rec("reset:" + target + ":" + mode)
}
func (f *historyFake) ContinueOp(context.Context) error { return f.rec("continue") }
func (f *historyFake) SkipOp(context.Context) error     { return f.rec("skip") }
func (f *historyFake) AbortOp(context.Context) error    { return f.rec("abort") }

func TestHistoryEditUnsupported(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"merge":    a.Merge(info.ID, "x", vcs.MergeOptions{}),
		"rebase":   a.Rebase(info.ID, "x"),
		"pick":     a.CherryPick(info.ID, []string{"x"}),
		"revert":   a.Revert(info.ID, []string{"x"}),
		"reset":    a.Reset(info.ID, "x", "soft"),
		"continue": a.ContinueOp(info.ID),
		"skip":     a.SkipOp(info.ID),
		"abort":    a.AbortOp(info.ID),
	} {
		if apperr.Code(err) != "unsupported" {
			t.Errorf("%s err = %v", name, err)
		}
	}
}

func TestHistoryEditCallsRepoAndEmitsRefsChanged(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	f := &historyFake{}
	a.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	steps := []func() error{
		func() error { return a.Merge(info.ID, "feat", vcs.MergeOptions{NoFF: true}) },
		func() error { return a.Rebase(info.ID, "main") },
		func() error { return a.CherryPick(info.ID, []string{"h1", "h2"}) },
		func() error { return a.Revert(info.ID, []string{"h3"}) },
		func() error { return a.Reset(info.ID, "h4", "hard") },
		func() error { return a.ContinueOp(info.ID) },
		func() error { return a.SkipOp(info.ID) },
		func() error { return a.AbortOp(info.ID) },
	}
	for i, s := range steps {
		if err := s(); err != nil {
			t.Fatal(i, err)
		}
		if e := rec.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID, Refs: true}) {
			t.Fatalf("step %d event = %+v", i, e)
		}
	}
	want := "merge:feat:true:false rebase:main pick:h1,h2 revert:h3 reset:h4:hard continue skip abort"
	if got := strings.Join(f.calls, " "); got != want {
		t.Fatalf("calls = %s", got)
	}
}

type rebaseFake struct {
	historyFake
}

func (f *rebaseFake) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, HistoryEdit: true, InteractiveRebase: true}
}
func (f *rebaseFake) RebaseTodo(_ context.Context, base string) ([]vcs.RebaseItem, error) {
	f.calls = append(f.calls, "todo:"+base)
	return []vcs.RebaseItem{{Hash: "h1", Subject: "s", Action: "pick"}}, nil
}
func (f *rebaseFake) RunInteractiveRebase(_ context.Context, base string, items []vcs.RebaseItem) error {
	return f.rec(fmt.Sprintf("irebase:%s:%d", base, len(items)))
}

func TestInteractiveRebaseBindings(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	// Backend without the interface: unsupported.
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RebaseTodo(info.ID, "x"); apperr.Code(err) != "unsupported" {
		t.Fatalf("todo err = %v", err)
	}
	if err := a.InteractiveRebase(info.ID, "x", nil); apperr.Code(err) != "unsupported" {
		t.Fatalf("run err = %v", err)
	}

	a2, rec2, _, _ := newTestApp(t)
	_ = rec
	f := &rebaseFake{}
	a2.openRepo = func(root string, _ vcs.Kind) (vcs.Repository, error) {
		f.root = root
		return f, nil
	}
	info2, err := a2.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	items, err := a2.RebaseTodo(info2.ID, "b")
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	if err := a2.InteractiveRebase(info2.ID, "b", items); err != nil {
		t.Fatal(err)
	}
	if e := rec2.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info2.ID, Refs: true}) {
		t.Fatalf("event = %+v", e)
	}
	if got := strings.Join(f.calls, " "); got != "todo:b irebase:b:1" {
		t.Fatalf("calls = %s", got)
	}
}
