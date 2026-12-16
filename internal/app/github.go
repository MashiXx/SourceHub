package app

import (
	"context"
	"strings"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/github"
	"sourcehub/internal/vcs/git"
)

// githubAPI is the part of github.Client the app uses (a fake in tests).
type githubAPI interface {
	User(ctx context.Context) (github.Account, error)
	Repos(ctx context.Context) ([]github.Repo, bool, error)
}

// githubState is the in-memory GitHub connection. The token lives only here
// (and in the user's git credential helper); settings keep just the login.
type githubState struct {
	token   string
	account github.Account
	repos   []github.Repo
	capped  bool
	loaded  bool
	cancel  context.CancelFunc // pending interactive credential fill
}

// GitHubState is what the UI shows about the connection.
type GitHubState struct {
	Connected bool           `json:"connected"`
	Account   github.Account `json:"account"`
	// SavedLogin is the account connected in an earlier session ("" if none):
	// shown with a "Reconnect" action when Connected is false.
	SavedLogin string `json:"savedLogin"`
}

// GitHubRepoList is the account's repositories; Capped is true when the list
// was cut at github.MaxRepos.
type GitHubRepoList struct {
	Repos  []github.Repo `json:"repos"`
	Capped bool          `json:"capped"`
}

func (a *App) githubStateLocked() GitHubState {
	return GitHubState{Connected: a.gh.token != "", Account: a.gh.account, SavedLogin: a.set.GitHubLogin}
}

// GitHubStatus reports the connection without any network or credential call.
func (a *App) GitHubStatus() GitHubState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.githubStateLocked()
}

// credGit runs `git <pre...> credential ...` so config overrides precede the subcommand.
type credGit struct {
	execx.Runner
	pre []string
}

func (c credGit) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	return c.Runner.RunInput(ctx, dir, stdin, append(append([]string{}, c.pre...), args...)...)
}

// credRunner returns the runner for `git credential`. No repo and no write
// queue are involved. Git falls back to an askpass program (GIT_ASKPASS,
// core.askPass, SSH_ASKPASS) before it checks GIT_TERMINAL_PROMPT, so those are
// emptied for both modes: an inherited editor askpass must never pop up a
// window (or ask for an account password instead of a token). silent also
// makes Git Credential Manager fail instead of opening its sign-in window.
func (a *App) credRunner(silent bool) (github.GitRunner, error) {
	if a.ghRunner != nil {
		return a.ghRunner(silent), nil
	}
	if gi := a.ensureGit(); !gi.OK {
		return nil, a.gitErr
	}
	r := git.NewRunner(a.gitPath)
	r.Env = append(r.Env, "GIT_ASKPASS=", "SSH_ASKPASS=")
	pre := []string{"-c", "core.askPass="}
	if silent {
		r.Env = append(r.Env, "GCM_INTERACTIVE=never")
		pre = append(pre, "-c", "credential.interactive=never")
	}
	return credGit{Runner: r, pre: pre}, nil
}

func (a *App) newGitHubClient(token string) githubAPI {
	if a.newGitHub != nil {
		return a.newGitHub(token)
	}
	return github.NewClient(token)
}

// GitHubConnect signs in with the token from the user's credential helper
// (`git credential fill`: a cached token, or Git Credential Manager's browser
// sign-in, which may take minutes; GitHubCancelConnect aborts it).
func (a *App) GitHubConnect() (github.Account, error) {
	acc, err := a.githubFill(false)
	return acc, apperr.Public(err)
}

// GitHubReconnect is GitHubConnect without any sign-in window: used at
// startup/when the tab opens for a remembered login. Fails with
// github_no_credential when the helper has nothing cached.
func (a *App) GitHubReconnect() GitHubState {
	_, _ = a.githubFill(true)
	return a.GitHubStatus()
}

// GitHubCancelConnect aborts a pending GitHubConnect.
func (a *App) GitHubCancelConnect() {
	a.mu.Lock()
	cancel := a.gh.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// beginConnect returns a cancellable context registered as the pending
// sign-in (GitHubCancelConnect aborts it); a newer attempt replaces the old one.
func (a *App) beginConnect() (context.Context, func()) {
	ctx, cancel := context.WithCancel(a.root)
	a.mu.Lock()
	if a.gh.cancel != nil {
		a.gh.cancel()
	}
	a.gh.cancel = cancel
	a.mu.Unlock()
	return ctx, func() {
		cancel()
		a.mu.Lock()
		a.gh.cancel = nil
		a.mu.Unlock()
	}
}

func (a *App) githubFill(silent bool) (github.Account, error) {
	runner, err := a.credRunner(silent)
	if err != nil {
		return github.Account{}, err
	}
	ctx, done := a.beginConnect()
	defer done()
	var token string
	err = callSafe(func() (e error) { token, e = github.Fill(ctx, runner); return })
	if err != nil {
		return github.Account{}, err
	}
	// The helper already holds this credential: never `approve` it again.
	return a.githubSignIn(ctx, token)
}

// GitHubPATConnect signs in with a personal access token, verified with GitHub
// first. It is then stored through the credential helper (`git credential
// approve`) ONLY when a silent `credential fill` clearly reports that no GitHub
// credential exists (not on helper errors); otherwise it is kept in memory for this session so the user's own git
// credentials are never overwritten. It is never written to settings or logged.
func (a *App) GitHubPATConnect(token string) (github.Account, error) {
	token = strings.TrimSpace(token)
	if !github.ValidToken(token) {
		return github.Account{}, apperr.New("github_auth")
	}
	runner, err := a.credRunner(true)
	if err != nil {
		return github.Account{}, apperr.Public(err)
	}
	ctx, done := a.beginConnect() // cancellable from the UI like GitHubConnect
	defer done()
	acc, err := a.githubSignIn(ctx, token)
	if err != nil {
		return github.Account{}, apperr.Public(err)
	}
	// Store the PAT only when git plainly says no GitHub credential exists. Any
	// other outcome (existing credential, helper failure, username without
	// password, cancel) keeps it session-only so nothing of the user's is overwritten.
	_ = callSafe(func() error {
		if _, ferr := github.Fill(ctx, runner); apperr.Code(ferr) == "github_no_credential" {
			_ = github.Approve(ctx, runner, acc.Login, token) // best effort
		}
		return nil
	})
	return acc, nil
}

// githubSignIn verifies token with GET /user and, only on success, keeps it in memory.
func (a *App) githubSignIn(ctx context.Context, token string) (github.Account, error) {
	var acc github.Account
	err := callSafe(func() (e error) { acc, e = a.newGitHubClient(token).User(ctx); return })
	if err != nil {
		return github.Account{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gh.token, a.gh.account = token, acc
	a.gh.repos, a.gh.capped, a.gh.loaded = nil, false, false
	a.set.GitHubLogin = acc.Login
	if err := a.saveLocked(); err != nil {
		go a.send(EventSettingsError, SettingsError{Error: apperr.Public(err).Error()})
	}
	return acc, nil
}

// GitHubDisconnect makes the app forget the account (memory, cache, saved
// login). It does NOT run `git credential reject`: the credential stays in the
// helper so the user's own `git push` keeps working.
func (a *App) GitHubDisconnect() {
	a.GitHubCancelConnect()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gh.token, a.gh.account = "", github.Account{}
	a.gh.repos, a.gh.capped, a.gh.loaded = nil, false, false
	a.set.GitHubLogin = ""
	if err := a.saveLocked(); err != nil {
		go a.send(EventSettingsError, SettingsError{Error: apperr.Public(err).Error()})
	}
}

// GitHubRepos returns the account's repositories, cached for the session
// (refresh re-fetches). Not connected → github_auth. A 401 drops the in-memory
// token (the UI then offers Reconnect) but never rejects the stored credential.
func (a *App) GitHubRepos(refresh bool) (GitHubRepoList, error) {
	a.mu.Lock()
	token := a.gh.token
	if token == "" {
		a.mu.Unlock()
		return GitHubRepoList{}, apperr.New("github_auth")
	}
	if a.gh.loaded && !refresh {
		l := GitHubRepoList{Repos: append([]github.Repo{}, a.gh.repos...), Capped: a.gh.capped}
		a.mu.Unlock()
		return l, nil
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.root, 10*time.Minute)
	defer cancel()
	var repos []github.Repo
	var capped bool
	err := callSafe(func() (e error) { repos, capped, e = a.newGitHubClient(token).Repos(ctx); return })
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		if apperr.Code(err) == "github_auth" && a.gh.token == token {
			a.gh.token, a.gh.account = "", github.Account{}
			a.gh.repos, a.gh.loaded = nil, false
		}
		return GitHubRepoList{}, apperr.Public(err)
	}
	if a.gh.token != token { // disconnected or reconnected meanwhile
		return GitHubRepoList{}, apperr.New("github_auth")
	}
	a.gh.repos, a.gh.capped, a.gh.loaded = repos, capped, true
	return GitHubRepoList{Repos: append([]github.Repo{}, repos...), Capped: capped}, nil
}

// SetGitHubSSH remembers the HTTPS (false) / SSH (true) choice of the clone list.
func (a *App) SetGitHubSSH(ssh bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.GitHubSSH = ssh
	return a.saveLocked()
}
