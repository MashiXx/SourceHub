// Package app is the Wails-bound service the frontend calls.
package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sourcehub/internal/apperr"
	"sourcehub/internal/detect"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
	"sourcehub/internal/vcs/git"
	"sourcehub/internal/vcs/svn"
	"sourcehub/internal/watch"
)

// Signatures of exported methods are the frontend contract: do not change them.

// Errors returned by bound methods are JSON (see internal/apperr): known app
// errors carry a code the frontend translates; raw git output stays plain text.
var (
	errRepoNotOpen     = apperr.New("repo_not_open")
	errUnsupported     = apperr.New("unsupported")
	errNoWailsCtx      = apperr.New("app_not_ready")
	errInvalidTheme    = apperr.New("invalid_theme")
	errInvalidLanguage = apperr.New("invalid_language")
)

const (
	readTimeout   = 60 * time.Second
	writeTimeout  = 5 * time.Minute
	watchDebounce = 400 * time.Millisecond
)

type RepoInfo struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Root         string           `json:"root"`
	Kind         vcs.Kind         `json:"kind"`
	Capabilities vcs.Capabilities `json:"capabilities"`
}

type GitInfo struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Error   string `json:"error"`
}

// Event names and payloads emitted to the frontend.
const (
	EventOpProgress  = "op:progress"  // OpProgress
	EventOpDone      = "op:done"      // OpDone
	EventRepoChanged = "repo:changed" // RepoChanged
	EventWatchError  = "watch:error"  // WatchError
)

type OpProgress struct {
	OpID   string `json:"opId"`
	RepoID string `json:"repoId"`
	Line   string `json:"line"`
}

type OpDone struct {
	OpID   string `json:"opId"`
	RepoID string `json:"repoId"`
	Kind   string `json:"kind"`  // "fetch" | "pull" | "push"
	Error  string `json:"error"` // "" on success, "canceled" on cancel, else structured JSON or raw git text
}

// RepoChanged: Refs is true when HEAD/refs (history, branches) may have
// changed, false for working-tree/index-only changes.
type RepoChanged struct {
	RepoID string `json:"repoId"`
	Refs   bool   `json:"refs"`
}

// WatchError: auto-refresh for the repo stopped (or never started).
type WatchError struct {
	RepoID string `json:"repoId"`
	Error  string `json:"error"` // structured JSON, code "watch_failed"
}

// openedRepo is one open tab.
type openedRepo struct {
	info        RepoInfo
	repo        vcs.Repository
	cancelWatch context.CancelFunc
	// watchErr is the structured watch_failed error once the watcher stopped
	// ("" while healthy); guarded by App.mu. Kept so a failure that happens
	// before the frontend registered the tab is still observable (WatchStatus).
	watchErr string
}

type App struct {
	settingsPath string
	// settingsReadOnly is set when the settings file exists but could not be
	// read (e.g. locked by antivirus/OneDrive): the session runs on defaults
	// and never saves, so the user's file is not overwritten.
	settingsReadOnly bool
	emit             func(name string, data any)

	// root is cancelled on Shutdown; every operation derives from it.
	root       context.Context
	rootCancel context.CancelFunc

	gitOnce sync.Once
	gitPath string
	git     GitInfo
	gitErr  error

	svnOnce sync.Once
	svnPath string
	svn     GitInfo
	svnErr  error

	checkoutMu     sync.Mutex
	checkoutCancel context.CancelFunc // non-nil while a checkout runs

	mu    sync.Mutex
	ctx   context.Context // Wails runtime context (nil until startup); guarded by mu
	set   *settings.Settings
	repos map[string]*openedRepo
	ops   map[string]*runningOp
	opSeq int

	// Injectable for tests.
	findGit  func() (path, version string, err error)
	findSVN  func() (path, version string, err error)
	openRepo func(root string, kind vcs.Kind) (vcs.Repository, error)
	// watch blocks until ctx is done (nil) or watching fails (error); nil disables watching.
	watch func(ctx context.Context, root string, onChange func(refs bool)) error
}

// NewApp creates the service. emit may be nil (events are then dropped).
func NewApp(settingsPath string, emit func(name string, data any)) *App {
	a := &App{
		settingsPath: settingsPath,
		emit:         emit,
		repos:        map[string]*openedRepo{},
		ops:          map[string]*runningOp{},
		findGit:      git.FindGit,
		findSVN:      svn.FindSVN,
	}
	a.root, a.rootCancel = context.WithCancel(context.Background())
	a.set, a.settingsReadOnly = loadSettings(settingsPath)
	a.openRepo = a.openVCSRepo
	a.watch = func(ctx context.Context, root string, onChange func(refs bool)) error {
		return watch.Watch(ctx, root, nil, watchDebounce, onChange)
	}
	return a
}

// loadSettings loads settings, falling back to defaults. readOnly is true when
// the file exists but could not be read: saving would destroy it.
func loadSettings(path string) (s *settings.Settings, readOnly bool) {
	if path == "" {
		return &settings.Settings{Theme: "system", KindChoice: map[string]vcs.Kind{}}, false
	}
	s, err := settings.Load(path)
	if err != nil || s == nil {
		if err != nil {
			log.Printf("settings: cannot read %s: %v; using defaults and not saving this session", path, err)
		}
		s, readOnly = &settings.Settings{Theme: "system"}, true
	}
	if s.KindChoice == nil {
		s.KindChoice = map[string]vcs.Kind{}
	}
	return s, readOnly
}

// Lifecycle returns the Wails OnStartup/OnShutdown hooks for a. They are not
// methods of App because Wails binds every exported method to the frontend.
func Lifecycle(a *App) (startup, shutdown func(ctx context.Context)) {
	return a.startup, a.shutdown
}

// startup is called by Wails with the runtime context.
func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
	a.ensureGit()
}

// shutdown is called by Wails on exit.
func (a *App) shutdown(context.Context) {
	a.rootCancel()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, op := range a.ops {
		op.cancel()
	}
	for _, r := range a.repos {
		closeRepo(r)
	}
	a.repos = map[string]*openedRepo{}
}

func (a *App) ensureGit() GitInfo {
	a.gitOnce.Do(func() {
		path, version, err := a.findGit()
		a.gitPath = path
		a.git = GitInfo{OK: err == nil, Version: version}
		if err != nil {
			a.gitErr = apperr.Public(err)
			a.git.Error = a.gitErr.Error()
		}
	})
	return a.git
}

func (a *App) ensureSVN() GitInfo {
	a.svnOnce.Do(func() {
		path, version, err := a.findSVN()
		a.svnPath = path
		a.svn = GitInfo{OK: err == nil, Version: version}
		if err != nil {
			a.svnErr = apperr.Public(err)
			a.svn.Error = a.svnErr.Error()
		}
	})
	return a.svn
}

func (a *App) openVCSRepo(root string, kind vcs.Kind) (vcs.Repository, error) {
	if kind == vcs.KindSVN {
		if si := a.ensureSVN(); !si.OK {
			return nil, a.svnErr
		}
		return svn.Open(svn.NewRunner(a.svnPath), root), nil
	}
	if gi := a.ensureGit(); !gi.OK {
		return nil, a.gitErr
	}
	return git.Open(git.NewRunner(a.gitPath), root), nil
}

func (a *App) send(name string, data any) {
	if a.emit != nil {
		a.emit(name, data)
	}
}

func (a *App) changed(id string, refs bool) {
	a.send(EventRepoChanged, RepoChanged{RepoID: id, Refs: refs})
}

// saveLocked persists settings; a.mu must be held. Failures are non-fatal.
func (a *App) saveLocked() error {
	if a.settingsPath == "" || a.settingsReadOnly {
		return nil
	}
	if err := a.set.Save(a.settingsPath); err != nil {
		return apperr.Wrap("settings_save_failed", err)
	}
	return nil
}

func repoID(root string) string { return strings.ToLower(filepath.Clean(root)) }

func (a *App) GitInfo() GitInfo { return a.ensureGit() }

// SVNInfo reports whether a usable svn command-line client (>= 1.8) was found.
func (a *App) SVNInfo() GitInfo { return a.ensureSVN() }

func (a *App) PickFolder() (string, error) {
	a.mu.Lock()
	ctx := a.ctx
	title := "Chọn thư mục repo"
	if a.set.Language == "en" {
		title = "Choose repository folder"
	}
	a.mu.Unlock()
	if ctx == nil {
		return "", errNoWailsCtx
	}
	dir, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
	if err != nil {
		return "", apperr.Wrap("pick_folder_failed", err)
	}
	return dir, nil
}

func (a *App) OpenRepo(path string) (RepoInfo, error) {
	info, err := a.open(path, "")
	return info, apperr.Public(err)
}

func (a *App) OpenRepoAs(path string, kind vcs.Kind) (RepoInfo, error) {
	if kind != vcs.KindGit && kind != vcs.KindSVN {
		return RepoInfo{}, apperr.New("invalid_repo_kind", "kind", string(kind))
	}
	info, err := a.open(path, kind)
	return info, apperr.Public(err)
}

// kindChoiceLocked looks up a stored kind choice case-insensitively.
func (a *App) kindChoiceLocked(root string) (vcs.Kind, bool) {
	if k, ok := a.set.KindChoice[root]; ok {
		return k, true
	}
	for p, k := range a.set.KindChoice {
		if strings.EqualFold(filepath.Clean(p), root) {
			return k, true
		}
	}
	return "", false
}

func (a *App) open(path string, forced vcs.Kind) (RepoInfo, error) {
	res, err := detect.Detect(path)
	if err != nil {
		if apperr.Code(err) == "" {
			err = apperr.Wrap("open_failed", err, "path", path)
		}
		return RepoInfo{}, err
	}
	root := res.Root
	id := repoID(root)

	a.mu.Lock()
	kind := res.Kind
	if forced != "" {
		kind = forced
		for p := range a.set.KindChoice {
			if strings.EqualFold(filepath.Clean(p), root) {
				delete(a.set.KindChoice, p)
			}
		}
		a.set.KindChoice[root] = forced
		_ = a.saveLocked()
	} else if res.Ambiguous {
		k, ok := a.kindChoiceLocked(root)
		if !ok {
			a.mu.Unlock()
			return RepoInfo{}, apperr.New("ambiguous_repo", "root", root)
		}
		kind = k
	}
	if r, ok := a.repos[id]; ok {
		a.mu.Unlock()
		return r.info, nil
	}
	a.mu.Unlock()

	repo, err := a.openRepo(root, kind)
	if err != nil {
		return RepoInfo{}, err
	}
	info := RepoInfo{ID: id, Name: filepath.Base(root), Root: root, Kind: repo.Kind(), Capabilities: repo.Capabilities()}

	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.repos[id]; ok { // lost a race with another open of the same root
		closeRepo(&openedRepo{repo: repo})
		return r.info, nil
	}
	or := &openedRepo{info: info, repo: repo}
	a.repos[id] = or
	a.set.Touch(settings.RecentRepo{Path: root, Name: info.Name, Kind: info.Kind, OpenedAt: time.Now().Unix()})
	if !containsFold(a.set.OpenTabs, root) {
		a.set.OpenTabs = append(a.set.OpenTabs, root)
	}
	_ = a.saveLocked()
	if a.watch != nil {
		ctx, cancel := context.WithCancel(a.root)
		or.cancelWatch = cancel
		go a.runWatch(ctx, or, a.watch)
	}
	return info, nil
}

// runWatch runs the repo's watcher; if it fails to start or stops (error or
// panic) while the repo is still open, it records the failure on the repo
// (see WatchStatus) and emits watch:error.
func (a *App) runWatch(ctx context.Context, or *openedRepo, watchFn func(context.Context, string, func(bool)) error) {
	id, root := or.info.ID, or.info.Root
	defer recoverLog("watch " + root) // emit callbacks must not crash the app
	err := callSafe(func() error {
		return watchFn(ctx, root, func(refs bool) {
			if ctx.Err() == nil {
				a.changed(id, refs)
			}
		})
	})
	if err == nil || ctx.Err() != nil {
		return
	}
	log.Printf("watch %s: %v", root, err)
	detail := err.Error()
	if pe, ok := err.(*panicError); ok {
		detail = fmt.Sprint(pe.v)
	}
	msg := apperr.New("watch_failed").WithDetail(detail).Error()
	a.mu.Lock()
	open := a.repos[id] == or
	if open {
		or.watchErr = msg
	}
	a.mu.Unlock()
	if !open { // closed (or closed and reopened) meanwhile: not this instance's news
		return
	}
	a.send(EventWatchError, WatchError{RepoID: id, Error: msg})
}

// WatchStatus returns the repo's watcher failure (structured JSON, code
// "watch_failed") or "" while auto-refresh works or the repo is not open.
// The frontend checks it right after registering a tab, because a watcher can
// fail before OpenRepo returns and its watch:error event may arrive first.
func (a *App) WatchStatus(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.repos[id]; ok {
		return r.watchErr
	}
	return ""
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(filepath.Clean(x), filepath.Clean(s)) {
			return true
		}
	}
	return false
}

func removeFold(list []string, s string) []string {
	out := list[:0:0]
	for _, x := range list {
		if !strings.EqualFold(filepath.Clean(x), filepath.Clean(s)) {
			out = append(out, x)
		}
	}
	return out
}

func closeRepo(r *openedRepo) {
	if r.cancelWatch != nil {
		r.cancelWatch()
	}
	switch c := r.repo.(type) {
	case interface{ Close() }:
		c.Close()
	case interface{ Close() error }:
		_ = c.Close()
	}
}

func (a *App) CloseRepo(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.repos[id]
	if !ok {
		return
	}
	delete(a.repos, id)
	// Cancel the repo's fetch/pull/push first; each still emits its op:done.
	for _, op := range a.ops {
		if op.repoID == id {
			op.cancel()
		}
	}
	closeRepo(r)
	a.set.OpenTabs = removeFold(a.set.OpenTabs, r.info.Root)
	_ = a.saveLocked()
}

func (a *App) RestoreTabs() []RepoInfo {
	a.mu.Lock()
	tabs := append([]string(nil), a.set.OpenTabs...)
	a.mu.Unlock()

	out := []RepoInfo{}
	var failed []string
	for _, p := range tabs {
		info, err := a.OpenRepo(p)
		if err != nil {
			failed = append(failed, p)
			continue
		}
		out = append(out, info)
	}
	if len(failed) > 0 {
		a.mu.Lock()
		for _, p := range failed {
			a.set.OpenTabs = removeFold(a.set.OpenTabs, p)
		}
		_ = a.saveLocked()
		a.mu.Unlock()
	}
	return out
}

func (a *App) RecentRepos() []settings.RecentRepo {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]settings.RecentRepo{}, a.set.Recent...)
}

func (a *App) GetSettings() settings.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := *a.set
	s.Recent = append([]settings.RecentRepo{}, a.set.Recent...)
	s.OpenTabs = append([]string{}, a.set.OpenTabs...)
	s.KindChoice = make(map[string]vcs.Kind, len(a.set.KindChoice))
	for k, v := range a.set.KindChoice {
		s.KindChoice[k] = v
	}
	return s
}

func (a *App) SetTheme(theme string) error {
	switch theme {
	case "system", "dark", "light":
	default:
		return errInvalidTheme
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.Theme = theme
	return a.saveLocked()
}

// SetLanguage stores the UI language: "vi" or "en".
func (a *App) SetLanguage(lang string) error {
	if lang != "vi" && lang != "en" {
		return errInvalidLanguage
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.Language = lang
	return a.saveLocked()
}

// OpenInExplorer shows the repo folder in Windows Explorer (file manager elsewhere).
func (a *App) OpenInExplorer(id string) error {
	root, err := a.rootOf(id)
	if err != nil {
		return err
	}
	if err := launchExplorer(root); err != nil {
		return apperr.Wrap("open_explorer_failed", err)
	}
	return nil
}

// OpenInTerminal opens a terminal in the repo folder (Windows Terminal if installed, else cmd).
func (a *App) OpenInTerminal(id string) error {
	root, err := a.rootOf(id)
	if err != nil {
		return err
	}
	if err := launchTerminal(root); err != nil {
		return apperr.Wrap("open_terminal_failed", err)
	}
	return nil
}

func (a *App) rootOf(id string) (string, error) {
	r, err := a.repo(id)
	if err != nil {
		return "", err
	}
	return r.Root(), nil
}

// repo returns the open repository for id.
func (a *App) repo(id string) (vcs.Repository, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.repos[id]
	if !ok {
		return nil, errRepoNotOpen
	}
	return r.repo, nil
}

// access says what a bound call does and which repo:changed it emits.
type access int

const (
	readOnly      access = iota // no event
	writeWorktree               // repo:changed{refs:false}: index/working tree only
	writeRefs                   // repo:changed{refs:true}: HEAD/refs may have moved
)

// withRepo runs fn with a timeout context; on success of a mutation it emits
// repo:changed. Errors are returned in their frontend form (apperr.Public).
func (a *App) withRepo(id string, acc access, fn func(ctx context.Context, r vcs.Repository) error) error {
	r, err := a.repo(id)
	if err != nil {
		return err
	}
	timeout := readTimeout
	if acc != readOnly {
		timeout = writeTimeout
	}
	ctx, cancel := context.WithTimeout(a.root, timeout)
	defer cancel()
	if err := callSafe(func() error { return fn(ctx, r) }); err != nil {
		return apperr.Public(err)
	}
	if acc != readOnly {
		a.changed(id, acc == writeRefs)
	}
	return nil
}

func (a *App) Status(id string) (st vcs.Status, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		st, e = r.Status(ctx)
		return
	})
	return
}

func (a *App) Stage(id string, paths []string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error { return r.Stage(ctx, paths) })
}

func (a *App) Unstage(id string, paths []string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error { return r.Unstage(ctx, paths) })
}

func (a *App) Discard(id string, changes []vcs.FileChange) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error { return r.Discard(ctx, changes) })
}

func (a *App) Commit(id, message string, amend bool) error {
	return a.withRepo(id, writeRefs, func(ctx context.Context, r vcs.Repository) error { return r.Commit(ctx, message, amend) })
}

func (a *App) HeadMessage(id string) (msg string, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		msg, e = r.HeadMessage(ctx)
		return
	})
	return
}

func (a *App) Log(id string, q vcs.LogQuery) (cs []vcs.Commit, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		cs, e = r.Log(ctx, q)
		return
	})
	return
}

func (a *App) CommitFiles(id, hash string) (fs []vcs.FileChange, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		fs, e = r.CommitFiles(ctx, hash)
		return
	})
	return
}

func (a *App) FileDiff(id string, req vcs.DiffRequest) (d vcs.FileDiff, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		d, e = r.FileDiff(ctx, req)
		return
	})
	return
}

func (a *App) Branches(id string) (bs []vcs.Branch, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		bs, e = r.Branches(ctx)
		return
	})
	return
}

// Resolve marks conflicted paths as resolved (SVN).
func (a *App) Resolve(id string, paths []string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		rs, ok := r.(vcs.Resolver)
		if !ok {
			return errUnsupported
		}
		return rs.Resolve(ctx, paths)
	})
}

// Cleanup releases stale working-copy locks (svn cleanup).
func (a *App) Cleanup(id string) error {
	return a.withRepo(id, writeRefs, func(ctx context.Context, r vcs.Repository) error {
		c, ok := r.(vcs.Cleaner)
		if !ok {
			return errUnsupported
		}
		return c.Cleanup(ctx)
	})
}

// SetCredentials stores a username/password in memory for the repo's network
// commands (SVN). They are never logged or saved by SourceHub.
func (a *App) SetCredentials(id, user, pass string) error {
	r, err := a.repo(id)
	if err != nil {
		return err
	}
	cs, ok := r.(vcs.CredentialSetter)
	if !ok {
		return errUnsupported
	}
	cs.SetCredentials(user, pass)
	return nil
}

// Checkout checks out an SVN URL into dir (which must be empty or missing),
// then opens it. user/pass may be empty. CancelCheckout stops it.
func (a *App) Checkout(url, dir, user, pass string) (RepoInfo, error) {
	if si := a.ensureSVN(); !si.OK {
		return RepoInfo{}, a.svnErr
	}
	a.checkoutMu.Lock()
	if a.checkoutCancel != nil {
		a.checkoutMu.Unlock()
		return RepoInfo{}, apperr.New("busy")
	}
	ctx, cancel := context.WithCancel(a.root)
	a.checkoutCancel = cancel
	a.checkoutMu.Unlock()
	defer func() {
		cancel()
		a.checkoutMu.Lock()
		a.checkoutCancel = nil
		a.checkoutMu.Unlock()
	}()
	dir = filepath.Clean(dir)
	err := callSafe(func() error {
		return svn.Checkout(ctx, svn.NewRunner(a.svnPath), url, dir, user, pass, nil)
	})
	if err != nil {
		if ctx.Err() != nil {
			return RepoInfo{}, apperr.New("canceled")
		}
		return RepoInfo{}, apperr.Public(err)
	}
	info, err := a.OpenRepoAs(dir, vcs.KindSVN)
	if err == nil && user != "" {
		_ = a.SetCredentials(info.ID, user, pass)
	}
	return info, err
}

// CancelCheckout stops a running Checkout; it is a no-op otherwise.
func (a *App) CancelCheckout() {
	a.checkoutMu.Lock()
	defer a.checkoutMu.Unlock()
	if a.checkoutCancel != nil {
		a.checkoutCancel()
	}
}
