package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

func repoJSON(i int) string {
	return fmt.Sprintf(`{"full_name":"o/r%d","name":"r%d","owner":{"login":"o"},"description":"d","private":true,"fork":false,"archived":false,"language":"Go","stargazers_count":%d,"updated_at":"2026-01-02T03:04:05Z","clone_url":"https://github.com/o/r%d.git","ssh_url":"git@github.com:o/r%d.git","default_branch":"main"}`, i, i, i, i, i)
}

func TestReposPaginates(t *testing.T) {
	var srv *httptest.Server
	var headers http.Header
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header
		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next", <%s/user/repos?page=3>; rel="last"`, srv.URL, srv.URL))
			fmt.Fprintf(w, "[%s,%s]", repoJSON(1), repoJSON(2))
		case "2":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=1>; rel="prev", <%s/user/repos?page=3>; rel="next"`, srv.URL, srv.URL))
			fmt.Fprintf(w, "[%s]", repoJSON(3))
		default:
			fmt.Fprintf(w, "[%s]", repoJSON(4))
		}
	}))
	defer srv.Close()
	repos, capped, err := newTestClient("tok", srv.URL).Repos(context.Background())
	if err != nil || capped || len(repos) != 4 {
		t.Fatalf("repos=%d capped=%v err=%v", len(repos), capped, err)
	}
	r := repos[0]
	if r.FullName != "o/r1" || r.Owner != "o" || !r.Private || r.Language != "Go" || r.Stars != 1 || r.UpdatedAt != 1767323045 || r.SSHURL != "git@github.com:o/r1.git" || r.DefaultBranch != "main" {
		t.Fatalf("repo = %+v", r)
	}
	if headers.Get("Authorization") != "Bearer tok" || headers.Get("User-Agent") != "SourceHub" || headers.Get("X-GitHub-Api-Version") != "2022-11-28" || !strings.Contains(headers.Get("Accept"), "github+json") {
		t.Fatalf("headers = %v", headers)
	}
}

func TestReposDoesNotFollowOffHostLink(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("token sent to another host")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<%s/x>; rel="next"`, other.URL))
		fmt.Fprintf(w, "[%s]", repoJSON(1))
	}))
	defer srv.Close()
	repos, capped, err := newTestClient("tok", srv.URL).Repos(context.Background())
	if err != nil || len(repos) != 1 || !capped {
		t.Fatalf("%v %d capped=%v", err, len(repos), capped)
	}
}

func TestReposCapped(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos>; rel="next"`, srv.URL))
		var sb strings.Builder
		sb.WriteString("[")
		for i := 0; i < 100; i++ {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(repoJSON(i))
		}
		sb.WriteString("]")
		fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()
	repos, capped, err := newTestClient("tok", srv.URL).Repos(context.Background())
	if err != nil || !capped || len(repos) != MaxRepos {
		t.Fatalf("len=%d capped=%v err=%v", len(repos), capped, err)
	}
}

func TestUserOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"login":"octo","name":"Octo Cat","avatar_url":"https://a/x.png"}`)
	}))
	defer srv.Close()
	a, err := newTestClient("t", srv.URL).User(context.Background())
	if err != nil || a.Login != "octo" || a.Name != "Octo Cat" || a.AvatarURL != "https://a/x.png" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestUserUnauthorizedMapsGithubAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	_, err := newTestClient("bad", srv.URL).User(context.Background())
	if apperr.Code(err) != "github_auth" {
		t.Fatalf("err = %v", err)
	}
}

func TestRateLimitedMapsCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(403)
	}))
	defer srv.Close()
	_, _, err := newTestClient("t", srv.URL).Repos(context.Background())
	if apperr.Code(err) != "github_rate_limited" {
		t.Fatalf("err = %v", err)
	}
	// A plain 403 (no quota exhausted) is an auth problem.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer srv2.Close()
	if _, err := newTestClient("t", srv2.URL).User(context.Background()); apperr.Code(err) != "github_auth" {
		t.Fatalf("403: %v", err)
	}
}

func TestOfflineAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	base := srv.URL
	srv.Close()
	if _, err := newTestClient("t", base).User(context.Background()); apperr.Code(err) != "github_offline" {
		t.Fatalf("err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTestClient("t", base).User(ctx); apperr.Code(err) != "canceled" {
		t.Fatalf("canceled: %v", err)
	}
}

func TestClientTargetsGitHubOnly(t *testing.T) {
	if c := NewClient("x"); c.base != "https://api.github.com" {
		t.Fatalf("base = %q", c.base)
	}
}

type fakeGit struct {
	calls [][]string
	stdin []string
	out   string
	err   error
}

func (f *fakeGit) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	f.stdin = append(f.stdin, string(stdin))
	return []byte(f.out), f.err
}

func TestCredentialFillParsesToken(t *testing.T) {
	f := &fakeGit{out: "protocol=https\nhost=github.com\nusername=octo\npassword=ghp_abc\n"}
	tok, err := Fill(context.Background(), f)
	if err != nil || tok != "ghp_abc" {
		t.Fatalf("%q %v", tok, err)
	}
	if strings.Join(f.calls[0], " ") != "credential fill" || !strings.HasPrefix(f.stdin[0], "protocol=https\nhost=github.com\n") {
		t.Fatalf("call = %v stdin = %q", f.calls, f.stdin)
	}
}

func cmdErr(stderr string) error { return &execx.CmdError{ExitCode: 128, Stderr: stderr} }

func TestCredentialFillClassifiesFailures(t *testing.T) {
	cleanUser := "warning: failed to probe 'https://github.com/' to detect provider\nfatal: could not read Username for 'https://github.com': terminal prompts disabled"
	cases := map[string]struct {
		f    *fakeGit
		want string
	}{
		"clean no credential (username)": {&fakeGit{err: cmdErr(cleanUser)}, "github_no_credential"},
		"clean no credential (password)": {&fakeGit{err: cmdErr("fatal: could not read Password for 'https://octo@github.com': terminal prompts disabled")}, "github_no_credential"},
		"empty output, exit 0":           {&fakeGit{out: ""}, "github_no_credential"},
		"helper failure first":           {&fakeGit{err: cmdErr("fatal: unable to reach host\n" + cleanUser)}, "github_credential_store_error"},
		"helper error line":              {&fakeGit{err: cmdErr("error: keychain locked\n" + cleanUser)}, "github_credential_store_error"},
		"other fatal only":               {&fakeGit{err: cmdErr("fatal: credential helper failed")}, "github_credential_store_error"},
		"plain error":                    {&fakeGit{err: errors.New("boom")}, "github_credential_store_error"},
		"username without password":      {&fakeGit{out: "username=octo\n"}, "github_credential_store_error"},
		"username and empty password":    {&fakeGit{out: "username=octo\npassword=\n"}, "github_credential_store_error"},
	}
	for name, c := range cases {
		if _, err := Fill(context.Background(), c.f); apperr.Code(err) != c.want {
			t.Errorf("%s: err = %v, want %s", name, err, c.want)
		}
	}
}

func TestCredentialFillPropagatesCancel(t *testing.T) {
	f := &fakeGit{err: apperr.New("canceled")}
	if _, err := Fill(context.Background(), f); apperr.Code(err) != "canceled" {
		t.Fatalf("err = %v", err)
	}
}

func TestApproveSendsTokenOnStdinOnly(t *testing.T) {
	f := &fakeGit{}
	if err := Approve(context.Background(), f, "octo", "secret"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(f.calls[0], " "), "secret") {
		t.Fatal("token in args")
	}
	if !strings.Contains(f.stdin[0], "username=octo\npassword=secret\n") || strings.Join(f.calls[0], " ") != "credential approve" {
		t.Fatalf("%v %q", f.calls, f.stdin)
	}
}

func TestSecondaryRateLimitsKeepSession(t *testing.T) {
	cases := map[string]func(w http.ResponseWriter){
		"403 Retry-After": func(w http.ResponseWriter) { w.Header().Set("Retry-After", "60"); w.WriteHeader(403) },
		"429":             func(w http.ResponseWriter) { w.WriteHeader(429) },
		"403 message": func(w http.ResponseWriter) {
			w.WriteHeader(403)
			fmt.Fprint(w, `{"message":"You have exceeded a secondary rate limit."}`)
		},
	}
	for name, h := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(w) }))
		_, _, err := newTestClient("t", srv.URL).Repos(context.Background())
		srv.Close()
		if apperr.Code(err) != "github_rate_limited" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestRedirectToOtherHostRefused(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("token followed a redirect to another host")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := newTestClient("t", srv.URL).User(context.Background()); err == nil {
		t.Fatal("redirect followed")
	}
}

func TestPageCapStopsEndlessLinks(t *testing.T) {
	var srv *httptest.Server
	hits := 0
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos>; rel="next"`, srv.URL))
		fmt.Fprint(w, "[]") // empty pages never reach the repo cap
	}))
	defer srv.Close()
	_, capped, err := newTestClient("t", srv.URL).Repos(context.Background())
	if err != nil || !capped || hits > MaxRepos/100+2 {
		t.Fatalf("hits=%d capped=%v err=%v", hits, capped, err)
	}
}

func TestMalformedUpdatedAtIsZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"full_name":"o/x","name":"x","owner":{"login":"o"},"updated_at":"garbage"}]`)
	}))
	defer srv.Close()
	repos, _, err := newTestClient("t", srv.URL).Repos(context.Background())
	if err != nil || repos[0].UpdatedAt != 0 {
		t.Fatalf("%+v %v", repos, err)
	}
}

func TestValidToken(t *testing.T) {
	for _, ok := range []string{"ghp_abcDEF123", "github_pat_11AAA_xyz"} {
		if !ValidToken(ok) {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "a b", "tok\n", "tok\x00", "tök", " tok"} {
		if ValidToken(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}
