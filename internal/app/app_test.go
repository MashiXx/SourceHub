package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/fsx"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
)

// fakeRepo implements vcs.Repository; fetch is overridable.
type fakeRepo struct {
	root   string
	fetch  func(ctx context.Context, progress func(string)) error
	closed bool
}

func (f *fakeRepo) Kind() vcs.Kind                 { return vcs.KindGit }
func (f *fakeRepo) Root() string                   { return f.root }
func (f *fakeRepo) Capabilities() vcs.Capabilities { return vcs.Capabilities{Staging: true} }
func (f *fakeRepo) Status(context.Context) (vcs.Status, error) {
	return vcs.Status{Branch: "main"}, nil
}
func (f *fakeRepo) Stage(context.Context, []string) error           { return nil }
func (f *fakeRepo) Unstage(context.Context, []string) error         { return nil }
func (f *fakeRepo) Discard(context.Context, []vcs.FileChange) error { return nil }
func (f *fakeRepo) Commit(context.Context, string, bool) error      { return nil }
func (f *fakeRepo) HeadMessage(context.Context) (string, error)     { return "", nil }
func (f *fakeRepo) Log(context.Context, vcs.LogQuery) ([]vcs.Commit, error) {
	return nil, nil
}
func (f *fakeRepo) CommitFiles(context.Context, string) ([]vcs.FileChange, error) {
	return nil, nil
}
func (f *fakeRepo) FileDiff(context.Context, vcs.DiffRequest) (vcs.FileDiff, error) {
	return vcs.FileDiff{}, nil
}
func (f *fakeRepo) Branches(context.Context) ([]vcs.Branch, error) { return nil, nil }
func (f *fakeRepo) Fetch(ctx context.Context, p func(string)) error {
	if f.fetch != nil {
		return f.fetch(ctx, p)
	}
	return nil
}
func (f *fakeRepo) Pull(context.Context, vcs.PullOptions, func(string)) error { return nil }
func (f *fakeRepo) Push(context.Context, vcs.PushOptions, func(string)) error { return nil }
func (f *fakeRepo) Close()                                                    { f.closed = true }

type event struct {
	name string
	data any
}

type recorder struct {
	mu     sync.Mutex
	events []event
	ch     chan event
}

func newRecorder() *recorder { return &recorder{ch: make(chan event, 100)} }

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, event{name, data})
	r.mu.Unlock()
	r.ch <- event{name, data}
}

// next returns the next event other than projects:changed (sent when an open
// adds a project; tests that care read r.events).
func (r *recorder) next(t *testing.T) event {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e := <-r.ch:
			if e.name == EventProjectsChanged {
				continue
			}
			return e
		case <-timeout:
			t.Fatal("timed out waiting for event")
			return event{}
		}
	}
}

// newTestApp returns an App with a fake repo opener and no watcher.
func newTestApp(t *testing.T) (*App, *recorder, string, map[string]*fakeRepo) {
	t.Helper()
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	rec := newRecorder()
	a := NewApp(settingsPath, rec.emit)
	t.Cleanup(func() { shutdownApp(a) })
	fakes := map[string]*fakeRepo{}
	var mu sync.Mutex
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) {
		mu.Lock()
		defer mu.Unlock()
		f := &fakeRepo{root: root}
		fakes[root] = f
		return f, nil
	}
	a.watch = nil
	return a, rec, settingsPath, fakes
}

func makeRepoDir(t *testing.T, markers ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, m := range markers {
		if err := os.Mkdir(filepath.Join(dir, m), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOpenRepoTwiceSameID(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	a := NewApp(settingsPath, nil)
	a.watch = nil
	t.Cleanup(func() { shutdownApp(a) })
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	i1, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	i2, err := a.OpenRepo(sub)
	if err != nil {
		t.Fatal(err)
	}
	if i1.ID != i2.ID || i1.ID != strings.ToLower(filepath.Clean(dir)) {
		t.Fatalf("ids differ: %q %q", i1.ID, i2.ID)
	}
	if i1.Kind != vcs.KindGit || !i1.Capabilities.Staging || i1.Name != filepath.Base(dir) {
		t.Fatalf("info %+v", i1)
	}
	if tabs := a.GetSettings().OpenTabs; len(tabs) != 1 {
		t.Fatalf("tabs = %v", tabs)
	}
	if _, err := a.Status(i1.ID); err != nil {
		t.Fatalf("status on real repo: %v", err)
	}
}

func TestOpenNonRepo(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	_, err := a.OpenRepo(t.TempDir())
	if apperr.Code(err) != "not_repo" || !isWireJSON(err.Error()) {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenAmbiguousThenChoose(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	dir := makeRepoDir(t, ".git", ".svn")
	_, err := a.OpenRepo(dir)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "ambiguous_repo" {
		t.Fatalf("err = %v", err)
	}
	if got := wireParams(t, err.Error())["root"]; got != filepath.Clean(dir) {
		t.Fatalf("root in error = %v", got)
	}
	info, err := a.OpenRepoAs(dir, vcs.KindGit)
	if err != nil {
		t.Fatal(err)
	}
	a.CloseRepo(info.ID)
	if _, err := a.OpenRepo(dir); err != nil {
		t.Fatalf("second open asked again: %v", err)
	}
	s, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if s.KindChoice[filepath.Clean(dir)] != vcs.KindGit {
		t.Fatalf("KindChoice = %v", s.KindChoice)
	}
}

func TestOpenSVNMissing(t *testing.T) {
	a := NewApp(filepath.Join(t.TempDir(), "settings.json"), nil)
	a.watch = nil
	a.findSVN = func() (string, string, error) {
		return "", "", apperr.Wrap("svn_not_found", errors.New("exec: not found"))
	}
	_, err := a.OpenRepo(makeRepoDir(t, ".svn"))
	if apperr.Code(err) != "svn_not_found" {
		t.Fatalf("err = %v", err)
	}
	if a.SVNInfo().OK {
		t.Fatal("SVNInfo().OK = true")
	}
}

func TestResolveUnsupportedOnGit(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Resolve(info.ID, []string{"a"}); apperr.Code(err) != "unsupported" {
		t.Fatalf("Resolve err = %v", err)
	}
	if err := a.SetCredentials(info.ID, info.Generation, "u", "p"); apperr.Code(err) != "unsupported" {
		t.Fatalf("SetCredentials err = %v", err)
	}
}

func TestOpenGitMissing(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	a := NewApp(settingsPath, nil)
	a.watch = nil
	a.findGit = func() (string, string, error) {
		return "", "", apperr.Wrap("git_not_found", errors.New("exec: not found"))
	}
	_, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if apperr.Code(err) != "git_not_found" {
		t.Fatalf("err = %v", err)
	}
	if gi := a.GitInfo(); gi.OK || !strings.Contains(gi.Error, `"code":"git_not_found"`) {
		t.Fatalf("GitInfo = %+v", gi)
	}
}

func TestOpenRecordsRecentAndTabs(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	d1 := makeRepoDir(t, ".git")
	d2 := makeRepoDir(t, ".git")
	if _, err := a.OpenRepo(d1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenRepo(d2); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.OpenTabs) != 2 || s.OpenTabs[0] != d1 || s.OpenTabs[1] != d2 {
		t.Fatalf("OpenTabs = %v", s.OpenTabs)
	}
	if len(s.Recent) != 2 || s.Recent[0].Path != d2 || s.Recent[0].Name != filepath.Base(d2) ||
		s.Recent[0].Kind != vcs.KindGit || s.Recent[0].OpenedAt == 0 {
		t.Fatalf("Recent = %+v", s.Recent)
	}
	if r := a.RecentRepos(); len(r) != 2 {
		t.Fatalf("RecentRepos = %v", r)
	}

	// A fresh App restores the tabs; a vanished folder is dropped.
	if err := os.RemoveAll(filepath.Join(d1, ".git")); err != nil {
		t.Fatal(err)
	}
	b := NewApp(settingsPath, nil)
	b.openRepo = a.openRepo
	b.watch = nil
	infos := b.RestoreTabs()
	if len(infos) != 1 || infos[0].Root != d2 {
		t.Fatalf("restored %+v", infos)
	}
	if tabs := b.GetSettings().OpenTabs; len(tabs) != 1 || tabs[0] != d2 {
		t.Fatalf("tabs after restore = %v", tabs)
	}
}

func TestCloseRepoRemovesTab(t *testing.T) {
	a, _, settingsPath, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.CloseRepo(info.ID)
	if !fakes[dir].closed {
		t.Fatal("repo not closed")
	}
	s, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.OpenTabs) != 0 {
		t.Fatalf("OpenTabs = %v", s.OpenTabs)
	}
	if _, err := a.Status(info.ID); err == nil {
		t.Fatal("status after close should fail")
	}
}

func TestOpEmitsDoneAndChanged(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		p("Receiving objects: 100%")
		return nil
	}
	opID := a.StartFetch(info.ID)
	if opID == "" {
		t.Fatal("empty op id")
	}
	e := rec.next(t)
	if e.name != EventOpProgress || e.data.(OpProgress) != (OpProgress{OpID: opID, RepoID: info.ID, Line: "Receiving objects: 100%"}) {
		t.Fatalf("progress event = %+v", e)
	}
	e = rec.next(t)
	if e.name != EventOpDone || e.data.(OpDone) != (OpDone{OpID: opID, RepoID: info.ID, Kind: "fetch"}) {
		t.Fatalf("done event = %+v", e)
	}
	e = rec.next(t)
	if e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID, Refs: true}) {
		t.Fatalf("changed event = %+v", e)
	}
}

func TestCancelOpEmitsCanceled(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	opID := a.StartFetch(info.ID)
	<-started
	a.CancelOp(opID)
	e := rec.next(t)
	if e.name != EventOpDone || e.data.(OpDone).Error != "canceled" || e.data.(OpDone).OpID != opID {
		t.Fatalf("done event = %+v", e)
	}
}

func TestUnknownRepoID(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	if _, err := a.Status("nope"); apperr.Code(err) != "repo_not_open" || !isWireJSON(err.Error()) {
		t.Fatalf("Status err = %v", err)
	}
	if err := a.Stage("nope", []string{"a"}); err == nil {
		t.Fatal("Stage should fail")
	}
	if _, err := a.Log("nope", vcs.LogQuery{}); err == nil {
		t.Fatal("Log should fail")
	}
	opID := a.StartPush("nope", false)
	if opID == "" {
		t.Fatal("empty op id")
	}
	e := rec.next(t)
	d, ok := e.data.(OpDone)
	if e.name != EventOpDone || !ok || d.OpID != opID || d.Kind != "push" || wireCode(t, d.Error) != "repo_not_open" {
		t.Fatalf("event = %+v", e)
	}
}

func TestMutationEmitsChanged(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Stage(info.ID, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID}) {
		t.Fatalf("stage event = %+v", e)
	}
	if err := a.Unstage(info.ID, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.data.(RepoChanged).Refs {
		t.Fatalf("unstage event = %+v", e)
	}
	if err := a.Discard(info.ID, nil); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.data.(RepoChanged).Refs {
		t.Fatalf("discard event = %+v", e)
	}
	if err := a.Commit(info.ID, "m", false); err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID, Refs: true}) {
		t.Fatalf("commit event = %+v", e)
	}
}

func TestSetTheme(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	if err := a.SetTheme("neon"); err == nil {
		t.Fatal("invalid theme accepted")
	}
	if err := a.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "dark" || a.GetSettings().Theme != "dark" {
		t.Fatalf("theme = %q", s.Theme)
	}
}

func shutdownApp(a *App) {
	_, shutdown := Lifecycle(a)
	shutdown(context.Background())
}

func TestCloseRepoCancelsRunningOp(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	opID := a.StartFetch(info.ID)
	<-started
	a.CloseRepo(info.ID)
	e := rec.next(t)
	d, ok := e.data.(OpDone)
	if e.name != EventOpDone || !ok || d.OpID != opID || d.Error != "canceled" {
		t.Fatalf("done event = %+v", e)
	}
}

func TestOpPanicBecomesError(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		panic("boom in fetch")
	}
	opID := a.StartFetch(info.ID)
	e := rec.next(t)
	d, ok := e.data.(OpDone)
	if e.name != EventOpDone || !ok || d.OpID != opID || wireCode(t, d.Error) != "internal" || !strings.Contains(d.Error, "boom in fetch") {
		t.Fatalf("done event = %+v", e)
	}
	// The app still works afterwards.
	if _, err := a.Status(info.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCorruptSettingsRecoverAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewApp(path, nil)
	a.watch = nil
	if a.settingsReadOnly {
		t.Fatal("corrupt settings must not make the session read-only")
	}
	if err := a.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Load(path)
	if err != nil || s.Theme != "dark" {
		t.Fatalf("saved settings: %+v %v", s, err)
	}
	baks, _ := filepath.Glob(path + ".corrupt-*.bak")
	if len(baks) != 1 {
		t.Fatalf("backups: %v", baks)
	}
	if b, err := os.ReadFile(baks[0]); err != nil || string(b) != "{oops" {
		t.Fatalf("backup: %q %v", b, err)
	}
}

// Wails binds every exported method; lifecycle hooks must not be callable from JS.
func TestLifecycleNotBound(t *testing.T) {
	ctxType := reflect.TypeOf((*context.Context)(nil)).Elem()
	typ := reflect.TypeOf(&App{})
	for i := 0; i < typ.NumMethod(); i++ {
		m := typ.Method(i)
		if m.Name == "Startup" || m.Name == "Shutdown" {
			t.Errorf("lifecycle method %s is exported (bound to the frontend)", m.Name)
		}
		for j := 1; j < m.Type.NumIn(); j++ {
			if m.Type.In(j) == ctxType {
				t.Errorf("exported method %s takes a context.Context", m.Name)
			}
		}
	}
}

func TestLifecycleShutdownCancelsOps(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	startup, shutdown := Lifecycle(a)
	a.findGit = func() (string, string, error) { return "git", "2.0", nil }
	startup(context.Background())
	a.StartFetch(info.ID)
	<-started
	shutdown(context.Background())
	if e := rec.next(t); e.name != EventOpDone || e.data.(OpDone).Error != "canceled" {
		t.Fatalf("done event = %+v", e)
	}
}

func TestSetLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := NewApp(path, nil)
	if a.GetSettings().Language != "en" {
		t.Fatalf("default language = %q", a.GetSettings().Language)
	}
	if err := a.SetLanguage("vi"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetLanguage("fr"); err == nil {
		t.Fatal("want error for unsupported language")
	}
	if got := NewApp(path, nil).GetSettings().Language; got != "vi" {
		t.Fatalf("persisted language = %q", got)
	}
}

func TestOpenInExplorerUnknownRepo(t *testing.T) {
	a := NewApp(filepath.Join(t.TempDir(), "settings.json"), nil)
	if err := a.OpenInExplorer("nope"); err == nil {
		t.Fatal("want error")
	}
	if err := a.OpenInTerminal("nope"); err == nil {
		t.Fatal("want error")
	}
}

func TestCorruptSettingsBackupFailureIsReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		t.Skip("relies on Windows refusing to rename an open file")
	}
	// An open handle (no FILE_SHARE_DELETE) makes moving the corrupt file aside fail.
	h, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a := NewApp(path, nil)
	a.watch = nil
	if !a.settingsReadOnly {
		t.Fatal("session must be read-only when the corrupt file can't be backed up")
	}
	if err := a.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{oops" {
		t.Fatalf("corrupt settings overwritten: %q", b)
	}
}

func isWireJSON(s string) bool {
	var m map[string]any
	return json.Unmarshal([]byte(s), &m) == nil && m["code"] != nil
}

func wireMap(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not a structured error: %q", s)
	}
	return m
}

func wireCode(t *testing.T, s string) string {
	t.Helper()
	c, _ := wireMap(t, s)["code"].(string)
	return c
}

func wireParams(t *testing.T, s string) map[string]any {
	t.Helper()
	p, _ := wireMap(t, s)["params"].(map[string]any)
	return p
}

// A second Start* while an op runs on the same repo returns "" and emits nothing.
func TestOneOpPerRepo(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		close(started)
		<-release
		return nil
	}
	op1 := a.StartFetch(info.ID)
	<-started
	if op2 := a.StartPull(info.ID, false); op2 != "" {
		t.Fatalf("second op started: %q", op2)
	}
	if op3 := a.StartPush(info.ID, false); op3 != "" {
		t.Fatalf("third op started: %q", op3)
	}
	close(release)
	if e := rec.next(t); e.name != EventOpDone || e.data.(OpDone).OpID != op1 {
		t.Fatalf("event = %+v", e)
	}
	rec.next(t) // repo:changed
	// Once done, a new op may start.
	if op4 := a.StartFetch(info.ID); op4 == "" || op4 == op1 {
		t.Fatalf("op after completion = %q", op4)
	}
}

// Known op failures are structured; raw git failures stay plain text.
func TestOpErrorWire(t *testing.T) {
	a, rec, _, fakes := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		return fmt.Errorf("push: %w", apperr.New("no_remote"))
	}
	a.StartFetch(info.ID)
	if d := rec.next(t).data.(OpDone); wireCode(t, d.Error) != "no_remote" {
		t.Fatalf("done = %+v", d)
	}
	rec.next(t)
	fakes[dir].fetch = func(ctx context.Context, p func(string)) error {
		return errors.New("fatal: could not read from remote repository")
	}
	a.StartFetch(info.ID)
	if d := rec.next(t).data.(OpDone); d.Error != "fatal: could not read from remote repository" {
		t.Fatalf("done = %+v", d)
	}
}

func TestWatchErrorEmitted(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, root string, onChange func(bool), _ func(error)) error{
		"error": func(ctx context.Context, root string, onChange func(bool), _ func(error)) error {
			return errors.New("boom")
		},
		"panic": func(ctx context.Context, root string, onChange func(bool), _ func(error)) error { panic("kaput") },
	} {
		t.Run(name, func(t *testing.T) {
			a, rec, _, _ := newTestApp(t)
			a.watch = fn
			info, err := a.OpenRepo(makeRepoDir(t, ".git"))
			if err != nil {
				t.Fatal(err)
			}
			e := rec.next(t)
			we, ok := e.data.(WatchError)
			if e.name != EventWatchError || !ok || we.RepoID != info.ID || wireCode(t, we.Error) != "watch_failed" {
				t.Fatalf("event = %+v", e)
			}
		})
	}
}

func TestWatchChangeForwardsRefs(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	a.watch = func(ctx context.Context, root string, onChange func(bool), _ func(error)) error {
		onChange(false)
		onChange(true)
		<-ctx.Done()
		return nil
	}
	info, err := a.OpenRepo(makeRepoDir(t, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{false, true} {
		if e := rec.next(t); e.name != EventRepoChanged || e.data.(RepoChanged) != (RepoChanged{RepoID: info.ID, Refs: want}) {
			t.Fatalf("event = %+v", e)
		}
	}
	a.CloseRepo(info.ID)
	select {
	case e := <-rec.ch:
		t.Fatalf("event after clean close: %+v", e)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestBoundErrorsAreStructured(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	for name, err := range map[string]error{
		"theme":    a.SetTheme("neon"),
		"language": a.SetLanguage("fr"),
	} {
		if !isWireJSON(err.Error()) {
			t.Errorf("%s: %q", name, err.Error())
		}
	}
	_, err := a.OpenRepoAs(t.TempDir(), "hg")
	if apperr.Code(err) != "invalid_repo_kind" || wireParams(t, err.Error())["kind"] != "hg" {
		t.Fatalf("OpenRepoAs = %v", err)
	}
}

// A watcher that fails before OpenRepo returns must stay observable: the
// failure is stored on the repo and returned by WatchStatus, even if the
// frontend missed the watch:error event (it had not registered the tab yet).
func TestWatchStatusImmediateFailure(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	a.watch = func(ctx context.Context, root string, onChange func(bool), _ func(error)) error {
		return errors.New("instant failure")
	}
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e := rec.next(t); e.name != EventWatchError {
		t.Fatalf("event = %+v", e)
	}
	ws := a.WatchStatus(info.ID)
	if wireCode(t, ws) != "watch_failed" || !strings.Contains(ws, "instant failure") {
		t.Fatalf("WatchStatus = %q", ws)
	}
	if a.WatchStatus("nope") != "" {
		t.Fatal("unknown repo must report no watch error")
	}

	// Close forgets the failure; a reopen with a healthy watcher reports none.
	a.CloseRepo(info.ID)
	if ws := a.WatchStatus(info.ID); ws != "" {
		t.Fatalf("after close WatchStatus = %q", ws)
	}
	started := make(chan struct{})
	a.watch = func(ctx context.Context, root string, onChange func(bool), _ func(error)) error {
		close(started)
		<-ctx.Done()
		return nil
	}
	info2, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if ws := a.WatchStatus(info2.ID); ws != "" {
		t.Fatalf("healthy reopen WatchStatus = %q", ws)
	}
}

// A watcher of a closed-and-reopened repo that fails late must not mark the
// new instance as failed nor emit watch:error for it.
func TestWatchStaleFailureIgnoredAfterReopen(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	release := make(chan struct{})
	first := true
	var mu sync.Mutex
	a.watch = func(ctx context.Context, root string, onChange func(bool), _ func(error)) error {
		mu.Lock()
		isFirst := first
		first = false
		mu.Unlock()
		if isFirst {
			<-release // ignores ctx: simulates a watcher that fails while closing
			return errors.New("late failure")
		}
		<-ctx.Done()
		return nil
	}
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.CloseRepo(info.ID)
	info2, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	quiet := time.After(200 * time.Millisecond)
wait:
	for {
		select {
		case e := <-rec.ch:
			if e.name != EventProjectsChanged { // the first open listed the project
				t.Fatalf("unexpected event %+v", e)
			}
		case <-quiet:
			break wait
		}
	}
	if ws := a.WatchStatus(info2.ID); ws != "" {
		t.Fatalf("WatchStatus = %q", ws)
	}
}

func TestRepoIDFollowsVolumeCaseSensitivity(t *testing.T) {
	old := fsx.CaseInsensitive
	t.Cleanup(func() { fsx.CaseInsensitive = old })
	fsx.CaseInsensitive = func(string) bool { return false }
	if repoID(filepath.Join("r", "Repo")) == repoID(filepath.Join("r", "repo")) {
		t.Fatal("case-distinct repos must get different ids on a case-sensitive volume")
	}
	a := &App{set: &settings.Settings{KindChoice: map[string]vcs.Kind{filepath.Join("r", "Repo"): vcs.KindGit}}}
	if _, ok := a.kindChoiceLocked(filepath.Join("r", "repo")); ok {
		t.Fatal("kind choice of Repo must not apply to repo")
	}
	if containsFold([]string{filepath.Join("r", "Repo")}, filepath.Join("r", "repo")) {
		t.Fatal("tab list must keep case-distinct repos apart")
	}
	fsx.CaseInsensitive = func(string) bool { return true }
	if repoID(filepath.Join("r", "Repo")) != repoID(filepath.Join("r", "repo")) {
		t.Fatal("same repo on a case-insensitive volume must share an id")
	}
	if _, ok := a.kindChoiceLocked(filepath.Join("r", "repo")); !ok {
		t.Fatal("kind choice must apply case-insensitively there")
	}
}
