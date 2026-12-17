// Package app is the Wails-bound service the frontend calls.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sourcehub/internal/apperr"
	"sourcehub/internal/detect"
	"sourcehub/internal/execx"
	"sourcehub/internal/fsx"
	"sourcehub/internal/github"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
	"sourcehub/internal/vcs/git"
	"sourcehub/internal/vcs/svn"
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
	// errStaleRepo: the call was made on behalf of an older instance of the
	// repo (the tab was closed, or closed and reopened, meanwhile).
	errStaleRepo = apperr.New("stale_repo")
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
	// Generation identifies this open instance of the repo: it increases on
	// every open across the app's lifetime, so a close + reopen of the same ID
	// gets a new value. Calls made for an async UI flow pass it back and are
	// rejected with "stale_repo" when it no longer matches.
	Generation int `json:"generation"`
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
	// EventSettingsError: saving settings failed in the background (opening or
	// closing a tab); payload SettingsError.
	EventSettingsError = "settings:error"
)

// SettingsError carries a structured settings_save_failed error.
type SettingsError struct {
	Error string `json:"error"`
}

// SettingsNotice is what the user should hear about the settings file once,
// at startup.
type SettingsNotice struct {
	// BackupPath: the settings file was corrupt; it was moved here and
	// defaults are used.
	BackupPath string `json:"backupPath"`
	// ReadOnly: the settings file could not be read (e.g. locked); this
	// session uses defaults and does not save. ReadError says why.
	ReadOnly  bool   `json:"readOnly"`
	ReadError string `json:"readError"`
}

type OpProgress struct {
	OpID   string `json:"opId"`
	RepoID string `json:"repoId"`
	Line   string `json:"line"`
}

type OpDone struct {
	OpID   string `json:"opId"`
	RepoID string `json:"repoId"`
	Kind   string `json:"kind"`  // "fetch" | "pull" | "push" | "clone"
	Error  string `json:"error"` // "" on success, "canceled" on cancel, else structured JSON or raw git text
	// Repo is the opened repository when a repo-less op (clone) succeeded.
	Repo *RepoInfo `json:"repo,omitempty"`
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
	Error  string `json:"error"` // structured JSON, code "watch_failed" or "watch_degraded"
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
	// watchDegraded is the structured watch_degraded error while the root is
	// watched but a linked git directory (worktree/submodule) is not ("" when
	// fully healthy); guarded by App.mu.
	watchDegraded string
}

type App struct {
	settingsPath string
	// settingsReadOnly is set when the settings file exists but could not be
	// read (e.g. locked by antivirus/OneDrive): the session runs on defaults
	// and never saves, so the user's file is not overwritten.
	settingsReadOnly bool
	// settingsBackup is where a corrupt settings file was moved at startup
	// ("" if none); reported once by SettingsNotice.
	settingsBackup  string
	settingsReadErr string
	settingsNoticed bool
	emit            func(name string, data any)

	// root is cancelled on Shutdown; every operation derives from it.
	root       context.Context
	rootCancel context.CancelFunc

	// browse: cancel funcs of running repository-browser reads by token (see browse.go).
	browse sync.Map

	gitOnce sync.Once
	gitPath string
	git     GitInfo
	gitErr  error

	svnOnce sync.Once
	svnPath string
	svn     GitInfo
	svnErr  error

	gh        githubState // guarded by mu
	ghRunner  func(silent bool) github.GitRunner
	newGitHub func(token string) githubAPI

	// console: process lines for the Console panel (see console.go).
	console *console

	checkoutMu     sync.Mutex
	checkoutCancel context.CancelFunc // non-nil while a checkout runs

	mu  sync.Mutex
	ctx context.Context // Wails runtime context (nil until startup); guarded by mu
	set *settings.Settings
	// layouts is the dock layout store (layouts.json), read on first use; see layouts.go.
	layouts         *settings.Layouts
	layoutsReadOnly bool
	layoutsBackup   string // corrupt layouts.json moved here; reported once by LayoutsLoad
	repos           map[string]*openedRepo
	ops             map[string]*runningOp
	opSeq           int
	genSeq          int // last RepoInfo.Generation handed out

	// Injectable for tests.
	findGit  func() (path, version string, err error)
	findSVN  func() (path, version string, err error)
	openRepo func(root string, kind vcs.Kind) (vcs.Repository, error)
	// watch blocks until ctx is done (nil) or watching fails (error); nil
	// disables watching. onDegraded reports a partial failure (watching goes on).
	watch func(ctx context.Context, root string, onChange func(refs bool), onDegraded func(error)) error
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
	a.console = newConsole(func(lines []ConsoleLine) { a.send(EventConsoleLines, lines) }, a.consoleRepoFor, realClock{})
	a.set, a.settingsReadOnly, a.settingsBackup, a.settingsReadErr = loadSettings(settingsPath)
	a.openRepo = a.openVCSRepo
	a.watch = defaultWatch
	return a
}

// loadSettings loads settings, falling back to defaults. readOnly is true when
// the file exists but could not be read: saving would destroy it. backup is
// where a corrupt file was moved ("" if it was fine).
func loadSettings(path string) (s *settings.Settings, readOnly bool, backup, readErr string) {
	if path == "" {
		return &settings.Settings{Theme: "system", KindChoice: map[string]vcs.Kind{}}, false, "", ""
	}
	s, backup, err := settings.LoadReport(path)
	if err != nil || s == nil {
		if err != nil {
			log.Printf("settings: cannot read %s: %v; using defaults and not saving this session", path, err)
			readErr = err.Error()
		}
		s, readOnly = &settings.Settings{Theme: "system"}, true
	}
	if backup != "" {
		log.Printf("settings: %s was corrupt; moved to %s, using defaults", path, backup)
	}
	if s.KindChoice == nil {
		s.KindChoice = map[string]vcs.Kind{}
	}
	return s, readOnly, backup, readErr
}

// SettingsNotice reports, once per run, a settings file that was corrupt
// (moved to a backup) or unreadable (session is read-only). Later calls
// return an empty notice.
func (a *App) SettingsNotice() SettingsNotice {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.settingsNoticed {
		return SettingsNotice{}
	}
	a.settingsNoticed = true
	return SettingsNotice{BackupPath: a.settingsBackup, ReadOnly: a.settingsReadOnly, ReadError: a.settingsReadErr}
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
	// One process observer app-wide: every git/svn run feeds the console.
	execx.SetObserverFiltered(a.console.observe, consoleWants)
	go a.console.run(a.root)
	a.ensureGit()
}

// shutdown is called by Wails on exit.
func (a *App) shutdown(context.Context) {
	execx.SetObserver(nil)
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

// saveBackgroundLocked saves settings for a call that does not return the
// error (open/close tab): a failure is emitted as settings:error instead.
// a.mu must be held.
func (a *App) saveBackgroundLocked() {
	if err := a.saveLocked(); err != nil {
		log.Printf("settings: %v", err)
		go a.send(EventSettingsError, SettingsError{Error: apperr.Public(err).Error()})
	}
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

// repoID is the filesystem-aware identity of a repository root (see fsx.PathKey).
func repoID(root string) string { return fsx.PathKey(root) }

func (a *App) GitInfo() GitInfo { return a.ensureGit() }

// SVNInfo reports whether a usable svn command-line client (>= 1.8) was found.
func (a *App) SVNInfo() GitInfo { return a.ensureSVN() }

func (a *App) PickFolder() (string, error) {
	a.mu.Lock()
	ctx := a.ctx
	title := "Choose repository folder"
	if a.set.Language == "vi" {
		title = "Chọn thư mục repo"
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

// kindChoiceLocked looks up a stored kind choice by filesystem-aware path identity.
func (a *App) kindChoiceLocked(root string) (vcs.Kind, bool) {
	if k, ok := a.set.KindChoice[root]; ok {
		return k, true
	}
	for p, k := range a.set.KindChoice {
		if fsx.SamePath(p, root) {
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
	// Every successful open lists the repository as a project (unsorted, when
	// absent); the event is sent after a.mu is released.
	projectsChanged := false
	defer func() {
		if projectsChanged {
			a.send(EventProjectsChanged, nil)
		}
	}()

	a.mu.Lock()
	kind := res.Kind
	if forced != "" {
		kind = forced
		for p := range a.set.KindChoice {
			if fsx.SamePath(p, root) {
				delete(a.set.KindChoice, p)
			}
		}
		a.set.KindChoice[root] = forced
		a.saveBackgroundLocked()
	} else if res.Ambiguous {
		k, ok := a.kindChoiceLocked(root)
		if !ok {
			a.mu.Unlock()
			return RepoInfo{}, apperr.New("ambiguous_repo", "root", root)
		}
		kind = k
	}
	if r, ok := a.repos[id]; ok {
		if projectsChanged = a.addProjectLocked(r.info); projectsChanged {
			a.saveBackgroundLocked()
		}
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
	a.genSeq++
	info.Generation = a.genSeq
	or := &openedRepo{info: info, repo: repo}
	a.repos[id] = or
	a.set.Touch(settings.RecentRepo{Path: root, Name: info.Name, Kind: info.Kind, OpenedAt: time.Now().Unix()})
	if !containsFold(a.set.OpenTabs, root) {
		a.set.OpenTabs = append(a.set.OpenTabs, root)
	}
	projectsChanged = a.addProjectLocked(info)
	a.saveBackgroundLocked()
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
func (a *App) runWatch(ctx context.Context, or *openedRepo, watchFn func(context.Context, string, func(bool), func(error)) error) {
	id, root := or.info.ID, or.info.Root
	defer recoverLog("watch " + root) // emit callbacks must not crash the app
	err := callSafe(func() error {
		return watchFn(ctx, root, func(refs bool) {
			if ctx.Err() == nil {
				a.changed(id, refs)
			}
		}, func(err error) {
			if ctx.Err() == nil && err != nil {
				a.watchDegraded(or, err)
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

// watchDegraded records a partial watcher failure (a linked git directory
// cannot be watched: ref changes may go unnoticed) on this open instance and
// emits watch:error with code "watch_degraded". A full failure (watchErr)
// takes precedence in WatchStatus.
func (a *App) watchDegraded(or *openedRepo, err error) {
	log.Printf("watch %s degraded: %v", or.info.Root, err)
	msg := apperr.Public(err).Error()
	if apperr.Code(err) != "watch_degraded" {
		msg = apperr.New("watch_degraded").WithDetail(err.Error()).Error()
	}
	a.mu.Lock()
	open := a.repos[or.info.ID] == or
	if open && or.watchErr == "" {
		or.watchDegraded = msg
	}
	a.mu.Unlock()
	if open {
		a.send(EventWatchError, WatchError{RepoID: or.info.ID, Error: msg})
	}
}

// WatchStatus returns the repo's watcher health as structured JSON: code
// "watch_failed" when auto-refresh stopped, "watch_degraded" when it runs
// but misses part of the repo (linked git dir), or "" while auto-refresh works
// or the repo is not open. The frontend checks it right after registering a
// tab, because a watcher can fail before OpenRepo returns and its watch:error
// event may arrive first.
func (a *App) WatchStatus(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.repos[id]; ok {
		if r.watchErr != "" {
			return r.watchErr
		}
		return r.watchDegraded
	}
	return ""
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if fsx.SamePath(x, s) {
			return true
		}
	}
	return false
}

func removeFold(list []string, s string) []string {
	out := list[:0:0]
	for _, x := range list {
		if !fsx.SamePath(x, s) {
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
	a.saveBackgroundLocked()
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
		a.saveBackgroundLocked()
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
	s.Projects = append([]settings.Project{}, a.set.Projects...)
	s.Groups = append([]settings.ProjectGroup{}, a.set.Groups...)
	s.KindChoice = make(map[string]vcs.Kind, len(a.set.KindChoice))
	for k, v := range a.set.KindChoice {
		s.KindChoice[k] = v
	}
	s.ExplorerPrefs = make(map[string]json.RawMessage, len(a.set.ExplorerPrefs))
	for k, v := range a.set.ExplorerPrefs {
		s.ExplorerPrefs[k] = append(json.RawMessage(nil), v...)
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

// repoGen returns the open repository for id if it is still the instance
// with the given generation; else stale_repo (or repo_not_open).
func (a *App) repoGen(id string, generation int) (vcs.Repository, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.repos[id]
	if !ok {
		return nil, errRepoNotOpen
	}
	if r.info.Generation != generation {
		return nil, errStaleRepo
	}
	return r.repo, nil
}

// withRepoGen is withRepo for calls bound to one open instance (generation):
// a call made for a closed or reopened tab fails with stale_repo.
func (a *App) withRepoGen(id string, generation int, acc access, fn func(ctx context.Context, r vcs.Repository) error) error {
	if _, err := a.repoGen(id, generation); err != nil {
		return err
	}
	return a.withRepo(id, acc, func(ctx context.Context, r vcs.Repository) error {
		if _, err := a.repoGen(id, generation); err != nil { // reopened in between
			return err
		}
		return fn(ctx, r)
	})
}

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

// UnpushedCommits returns the hashes of the commits HEAD has that its upstream lacks (Git).
// Repositories without the capability (SVN), without an upstream or on a detached HEAD give none.
func (a *App) UnpushedCommits(id string) (hs []string, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		u, ok := r.(vcs.UnpushedLister)
		if !ok {
			return nil
		}
		hs, e = u.UnpushedHashes(ctx)
		return
	})
	if hs == nil {
		hs = []string{}
	}
	return
}

// RemoteHeads asks the upstream remote (ls-remote, no fetch) for the current branch's head and
// returns it with the local tracking ref's hash: {"remote": ..., "tracking": ...}. Empty for
// SVN, a detached HEAD or no upstream. Background use: it never prompts and fails quietly.
func (a *App) RemoteHeads(id string) (hs map[string]string, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		l, ok := r.(vcs.RemoteHeadsLister)
		if !ok {
			return nil
		}
		hs, e = l.RemoteHeads(ctx)
		return
	})
	if hs == nil {
		hs = map[string]string{}
	}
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
// commands (SVN). They are never logged or saved by SourceHub. generation is
// the RepoInfo.Generation the sign-in prompt was shown for: a submission that
// arrives after the tab was closed (or closed and reopened) fails with
// stale_repo instead of signing in the new instance.
func (a *App) SetCredentials(id string, generation int, user, pass string) error {
	r, err := a.repoGen(id, generation)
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
	ctx, cancel := context.WithCancel(execx.WithUser(a.root))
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
		_ = a.SetCredentials(info.ID, info.Generation, user, pass)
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

// CredentialInfo says how an open repo's network commands receive a password.
type CredentialInfo struct {
	// ViaStdin is false only for SVN clients older than 1.10, which get the
	// password as a --password argument (visible to other local processes).
	ViaStdin bool `json:"viaStdin"`
}

// CredentialInfo reports how the repo's svn passes a password (see the type).
func (a *App) CredentialInfo(id string) (CredentialInfo, error) {
	r, err := a.repo(id)
	if err != nil {
		return CredentialInfo{}, err
	}
	if p, ok := r.(interface{ PasswordViaStdin() bool }); ok {
		return CredentialInfo{ViaStdin: p.PasswordViaStdin()}, nil
	}
	if r.Kind() == vcs.KindSVN {
		return CredentialInfo{ViaStdin: svnVersionAtLeast(a.ensureSVN().Version, 1, 10)}, nil
	}
	return CredentialInfo{ViaStdin: true}, nil
}

// svnVersionAtLeast compares a "1.14.3"-style version; unparsable is false.
func svnVersionAtLeast(v string, major, minor int) bool {
	var ma, mi int
	if n, _ := fmt.Sscanf(v, "%d.%d", &ma, &mi); n < 2 {
		return false
	}
	return ma > major || (ma == major && mi >= minor)
}
