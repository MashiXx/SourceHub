package app

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/github"
)

type fakeCred struct {
	mu    sync.Mutex
	calls []string // "credential fill" / "credential approve"
	stdin []string
	out   string
	err   error
}

func (f *fakeCred) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.Join(args, " "))
	f.stdin = append(f.stdin, string(stdin))
	if args[len(args)-1] == "fill" {
		return []byte(f.out), f.err
	}
	return nil, nil
}

type fakeGH struct {
	acc    github.Account
	repos  []github.Repo
	capped bool
	err    error
	calls  int
}

func (f *fakeGH) User(ctx context.Context) (github.Account, error) { return f.acc, f.err }
func (f *fakeGH) Repos(ctx context.Context) ([]github.Repo, bool, error) {
	f.calls++
	return f.repos, f.capped, f.err
}

func ghApp(t *testing.T) (*App, *fakeCred, *fakeGH, string) {
	a, _, settingsPath, _ := newTestApp(t)
	cred := &fakeCred{out: "username=octo\npassword=ghp_SECRET\n"}
	gh := &fakeGH{acc: github.Account{Login: "octo", Name: "Octo"}, repos: []github.Repo{{FullName: "o/a"}}}
	a.ghRunner = func(silent bool) github.GitRunner { return cred }
	a.newGitHub = func(token string) githubAPI { return gh }
	return a, cred, gh, settingsPath
}

func TestGitHubConnectFillsApprovesAndSavesLoginOnly(t *testing.T) {
	a, cred, _, settingsPath := ghApp(t)
	acc, err := a.GitHubConnect()
	if err != nil || acc.Login != "octo" {
		t.Fatalf("%+v %v", acc, err)
	}
	if got := strings.Join(cred.calls, "|"); got != "credential fill" { // never approve what the helper already has
		t.Fatalf("calls = %s", got)
	}
	st := a.GitHubStatus()
	if !st.Connected || st.Account.Login != "octo" || st.SavedLogin != "octo" {
		t.Fatalf("state = %+v", st)
	}
	b, _ := os.ReadFile(settingsPath)
	if strings.Contains(string(b), "SECRET") || !strings.Contains(string(b), `"githubLogin": "octo"`) && !strings.Contains(string(b), `"githubLogin":"octo"`) {
		t.Fatalf("settings = %s", b)
	}
}

func TestGitHubConnectWithoutCredentialDoesNotApprove(t *testing.T) {
	a, cred, _, _ := ghApp(t)
	cred.err = &execx.CmdError{ExitCode: 128, Stderr: "fatal: could not read Username for 'https://github.com': terminal prompts disabled"}
	if _, err := a.GitHubConnect(); err == nil || !strings.Contains(err.Error(), "github_no_credential") {
		t.Fatalf("err = %v", err)
	}
	if len(cred.calls) != 1 {
		t.Fatalf("calls = %v", cred.calls)
	}
}

func TestGitHubConnectRejectedTokenIsNotApprovedOrRejected(t *testing.T) {
	a, cred, gh, _ := ghApp(t)
	gh.err = apperr.New("github_auth")
	if _, err := a.GitHubConnect(); err == nil || !strings.Contains(err.Error(), "github_auth") {
		t.Fatalf("err = %v", err)
	}
	for _, c := range cred.calls {
		if c != "credential fill" {
			t.Fatalf("unexpected credential call %q", c)
		}
	}
	if a.GitHubStatus().Connected {
		t.Fatal("connected with a rejected token")
	}
}

func TestDisconnectDoesNotReject(t *testing.T) {
	a, cred, _, settingsPath := ghApp(t)
	if _, err := a.GitHubConnect(); err != nil {
		t.Fatal(err)
	}
	cred.calls = nil
	a.GitHubDisconnect()
	if len(cred.calls) != 0 {
		t.Fatalf("disconnect ran git: %v", cred.calls)
	}
	st := a.GitHubStatus()
	if st.Connected || st.SavedLogin != "" {
		t.Fatalf("state = %+v", st)
	}
	if _, err := a.GitHubRepos(false); err == nil || !strings.Contains(err.Error(), "github_auth") {
		t.Fatalf("repos after disconnect: %v", err)
	}
	if b, _ := os.ReadFile(settingsPath); strings.Contains(string(b), "octo") {
		t.Fatalf("login still in settings: %s", b)
	}
}

func TestPATNeverWrittenToSettings(t *testing.T) {
	a, cred, _, settingsPath := ghApp(t)
	cred.err = &execx.CmdError{ExitCode: 128, Stderr: "fatal: could not read Username for 'https://github.com': terminal prompts disabled"} // no existing credential
	acc, err := a.GitHubPATConnect("  ghp_PATSECRET  ")
	if err != nil || acc.Login != "octo" {
		t.Fatalf("%+v %v", acc, err)
	}
	if len(cred.calls) != 2 || cred.calls[1] != "credential approve" || !strings.Contains(cred.stdin[1], "password=ghp_PATSECRET\n") {
		t.Fatalf("calls = %v stdin = %q", cred.calls, cred.stdin)
	}
	_ = a.SetGitHubSSH(true)
	b, _ := os.ReadFile(settingsPath)
	if strings.Contains(string(b), "PATSECRET") {
		t.Fatalf("PAT in settings: %s", b)
	}
	if _, err := a.GitHubPATConnect("   "); err == nil {
		t.Fatal("empty PAT accepted")
	}
}

func TestGitHubReposCachedAndRefresh(t *testing.T) {
	a, _, gh, _ := ghApp(t)
	if _, err := a.GitHubConnect(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		l, err := a.GitHubRepos(false)
		if err != nil || len(l.Repos) != 1 {
			t.Fatalf("%+v %v", l, err)
		}
	}
	if gh.calls != 1 {
		t.Fatalf("calls = %d, want cached", gh.calls)
	}
	gh.capped = true
	l, _ := a.GitHubRepos(true)
	if gh.calls != 2 || !l.Capped {
		t.Fatalf("refresh: calls=%d %+v", gh.calls, l)
	}
}

func TestGitHubReposUnauthorizedDropsTokenWithoutReject(t *testing.T) {
	a, cred, gh, _ := ghApp(t)
	if _, err := a.GitHubConnect(); err != nil {
		t.Fatal(err)
	}
	cred.calls = nil
	gh.err = apperr.New("github_auth")
	if _, err := a.GitHubRepos(true); err == nil || !strings.Contains(err.Error(), "github_auth") {
		t.Fatalf("err = %v", err)
	}
	st := a.GitHubStatus()
	if st.Connected || st.SavedLogin != "octo" {
		t.Fatalf("state = %+v (want Reconnect state)", st)
	}
	if len(cred.calls) != 0 {
		t.Fatalf("credential calls on 401: %v", cred.calls)
	}
}

func TestGitHubReconnectSilent(t *testing.T) {
	a, cred, _, _ := ghApp(t)
	var sawSilent bool
	a.ghRunner = func(silent bool) github.GitRunner { sawSilent = silent; return cred }
	if st := a.GitHubReconnect(); !st.Connected || !sawSilent {
		t.Fatalf("state = %+v silent=%v", st, sawSilent)
	}
}

func TestPATApprovedOnlyWhenNoExistingCredential(t *testing.T) {
	a, cred, _, _ := ghApp(t) // fill finds an existing credential
	if _, err := a.GitHubPATConnect("ghp_PAT"); err != nil {
		t.Fatal(err)
	}
	for _, c := range cred.calls {
		if c == "credential approve" {
			t.Fatalf("PAT approved over an existing credential: %v", cred.calls)
		}
	}
	if !a.GitHubStatus().Connected {
		t.Fatal("PAT session not kept in memory")
	}
}

func TestPATRejectedBeforeAnyRequest(t *testing.T) {
	a, cred, gh, _ := ghApp(t)
	for _, bad := range []string{"", "has space", "tab\there", "ünï"} {
		if _, err := a.GitHubPATConnect(bad); err == nil || !strings.Contains(err.Error(), "github_auth") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
	if len(cred.calls) != 0 || gh.calls != 0 || a.GitHubStatus().Connected {
		t.Fatal("something ran for an invalid token")
	}
}

func TestCredRunnerSuppressesAskpass(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	a.gitPath = "git"
	a.findGit = func() (string, string, error) { return "git", "2.40.0", nil }
	for _, silent := range []bool{false, true} {
		r, err := a.credRunner(silent)
		if err != nil {
			t.Fatal(err)
		}
		cg := r.(credGit)
		env := strings.Join(cg.Env, " ")
		pre := strings.Join(cg.pre, " ")
		for _, want := range []string{"GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_TERMINAL_PROMPT=0"} {
			if !strings.Contains(env, want) {
				t.Errorf("silent=%v: env lacks %s: %s", silent, want, env)
			}
		}
		if !strings.Contains(pre, "core.askPass=") {
			t.Errorf("silent=%v: pre = %q", silent, pre)
		}
		if silent != (strings.Contains(env, "GCM_INTERACTIVE=never") && strings.Contains(pre, "credential.interactive=never")) {
			t.Errorf("silent=%v: wrong interactivity settings: %s / %s", silent, env, pre)
		}
	}
}

func TestRateLimitedKeepsSession(t *testing.T) {
	a, _, gh, _ := ghApp(t)
	if _, err := a.GitHubConnect(); err != nil {
		t.Fatal(err)
	}
	gh.err = apperr.New("github_rate_limited")
	if _, err := a.GitHubRepos(true); err == nil || !strings.Contains(err.Error(), "github_rate_limited") {
		t.Fatalf("err = %v", err)
	}
	if !a.GitHubStatus().Connected {
		t.Fatal("a rate limit disconnected the user")
	}
}

func TestPATNotApprovedWhenFillIsInconclusive(t *testing.T) {
	cases := map[string]func(c *fakeCred){
		"helper failure": func(c *fakeCred) {
			c.err = &execx.CmdError{ExitCode: 128, Stderr: "fatal: network down\nfatal: could not read Username for 'https://github.com': terminal prompts disabled"}
		},
		"plain command error": func(c *fakeCred) { c.err = apperr.New("command_failed") },
		"username only":       func(c *fakeCred) { c.out = "username=octo\n" },
	}
	for name, setup := range cases {
		a, cred, _, _ := ghApp(t)
		setup(cred)
		if _, err := a.GitHubPATConnect("ghp_PAT"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, c := range cred.calls {
			if c == "credential approve" {
				t.Errorf("%s: PAT approved after an inconclusive fill: %v", name, cred.calls)
			}
		}
		if !a.GitHubStatus().Connected {
			t.Errorf("%s: session not kept", name)
		}
	}
}

func TestPATConnectIsCancellable(t *testing.T) {
	a, _, _, _ := ghApp(t)
	started := make(chan struct{})
	a.newGitHub = func(token string) githubAPI { return blockingGH{started} }
	done := make(chan error, 1)
	go func() { _, err := a.GitHubPATConnect("ghp_PAT"); done <- err }()
	<-started
	a.GitHubCancelConnect()
	if err := <-done; err == nil {
		t.Fatal("cancel did not stop the PAT sign-in")
	}
}

type blockingGH struct{ started chan struct{} }

func (b blockingGH) User(ctx context.Context) (github.Account, error) {
	close(b.started)
	<-ctx.Done()
	return github.Account{}, apperr.New("canceled")
}
func (b blockingGH) Repos(ctx context.Context) ([]github.Repo, bool, error) { return nil, false, nil }
