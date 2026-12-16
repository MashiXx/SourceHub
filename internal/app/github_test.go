package app

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"sourcehub/internal/apperr"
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
	if got := strings.Join(cred.calls, "|"); got != "credential fill|credential approve" {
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
	cred.err = apperr.New("command_failed")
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
	acc, err := a.GitHubPATConnect("  ghp_PATSECRET  ")
	if err != nil || acc.Login != "octo" {
		t.Fatalf("%+v %v", acc, err)
	}
	if len(cred.calls) != 1 || cred.calls[0] != "credential approve" || !strings.Contains(cred.stdin[0], "password=ghp_PATSECRET\n") {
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
