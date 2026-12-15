// Package app is the Wails-bound service the frontend calls.
package app

import (
	"context"
	"errors"

	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
)

// Owned by Task 7. Signatures are the frontend contract: do not change them.

var errNotImplemented = errors.New("chưa hỗ trợ")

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
	Error  string `json:"error"` // "" on success, "canceled" on cancel
}

type RepoChanged struct {
	RepoID string `json:"repoId"`
}

type App struct {
	ctx          context.Context
	settingsPath string
	emit         func(name string, data any)
}

// NewApp creates the service. emit may be nil until Startup provides the Wails emitter.
func NewApp(settingsPath string, emit func(name string, data any)) *App {
	return &App{settingsPath: settingsPath, emit: emit}
}

// Startup is called by Wails with the runtime context.
func (a *App) Startup(ctx context.Context) { a.ctx = ctx }

// Shutdown is called by Wails on exit.
func (a *App) Shutdown(ctx context.Context) {}

func (a *App) GitInfo() GitInfo                { return GitInfo{} }
func (a *App) PickFolder() (string, error)     { return "", errNotImplemented }
func (a *App) OpenRepo(path string) (RepoInfo, error) {
	return RepoInfo{}, errNotImplemented
}
func (a *App) OpenRepoAs(path string, kind vcs.Kind) (RepoInfo, error) {
	return RepoInfo{}, errNotImplemented
}
func (a *App) CloseRepo(id string)                   {}
func (a *App) RestoreTabs() []RepoInfo               { return nil }
func (a *App) RecentRepos() []settings.RecentRepo    { return nil }
func (a *App) GetSettings() settings.Settings        { return settings.Settings{} }
func (a *App) SetTheme(theme string) error           { return errNotImplemented }
func (a *App) Status(id string) (vcs.Status, error)  { return vcs.Status{}, errNotImplemented }
func (a *App) Stage(id string, paths []string) error { return errNotImplemented }
func (a *App) Unstage(id string, paths []string) error {
	return errNotImplemented
}
func (a *App) Discard(id string, changes []vcs.FileChange) error { return errNotImplemented }
func (a *App) Commit(id, message string, amend bool) error      { return errNotImplemented }
func (a *App) HeadMessage(id string) (string, error)            { return "", errNotImplemented }
func (a *App) Log(id string, q vcs.LogQuery) ([]vcs.Commit, error) {
	return nil, errNotImplemented
}
func (a *App) CommitFiles(id, hash string) ([]vcs.FileChange, error) {
	return nil, errNotImplemented
}
func (a *App) FileDiff(id string, req vcs.DiffRequest) (vcs.FileDiff, error) {
	return vcs.FileDiff{}, errNotImplemented
}
func (a *App) Branches(id string) ([]vcs.Branch, error)        { return nil, errNotImplemented }
func (a *App) StartFetch(id string) string                     { return "" }
func (a *App) StartPull(id string, rebase bool) string         { return "" }
func (a *App) StartPush(id string, forceWithLease bool) string { return "" }
func (a *App) CancelOp(opID string)                            {}
