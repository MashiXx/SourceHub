// Package github talks to the GitHub REST API (list the signed-in user's
// repositories to clone) and obtains the access token from the user's git
// credential helper. The token is held in memory only and is sent solely to
// https://api.github.com.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"sourcehub/internal/apperr"
)

const (
	apiBase        = "https://api.github.com"
	requestTimeout = 30 * time.Second
	// MaxRepos caps the list; Repos reports capped=true when more exist.
	MaxRepos = 3000
)

// Account is the signed-in GitHub user.
type Account struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

// Repo is one repository the account can clone.
type Repo struct {
	FullName      string `json:"fullName"`
	Name          string `json:"name"`
	Owner         string `json:"owner"`
	Description   string `json:"description"`
	Private       bool   `json:"private"`
	Fork          bool   `json:"fork"`
	Archived      bool   `json:"archived"`
	Language      string `json:"language"`
	Stars         int    `json:"stars"`
	UpdatedAt     int64  `json:"updatedAt"` // unix seconds
	CloneURL      string `json:"cloneUrl"`
	SSHURL        string `json:"sshUrl"`
	DefaultBranch string `json:"defaultBranch"`
}

// Client calls the GitHub API with one token.
type Client struct {
	token string
	http  *http.Client
	base  string
}

// NewClient returns a client for api.github.com (the only host the token is sent to).
func NewClient(token string) *Client {
	return &Client{token: token, http: &http.Client{}, base: apiBase}
}

// newTestClient points a client at a test server.
func newTestClient(token, base string) *Client {
	return &Client{token: token, http: &http.Client{}, base: base}
}

var (
	errAuth        = func() error { return apperr.New("github_auth") }
	errRateLimited = func() error { return apperr.New("github_rate_limited") }
)

// User returns the account the token belongs to (401 → github_auth).
func (c *Client) User(ctx context.Context) (Account, error) {
	var u struct {
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if _, err := c.get(ctx, c.base+"/user", &u); err != nil {
		return Account{}, err
	}
	if u.Login == "" {
		return Account{}, errAuth()
	}
	return Account{Login: u.Login, Name: u.Name, AvatarURL: u.AvatarURL}, nil
}

type apiRepo struct {
	FullName    string `json:"full_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Fork        bool   `json:"fork"`
	Archived    bool   `json:"archived"`
	Language    string `json:"language"`
	Stars       int    `json:"stargazers_count"`
	UpdatedAt   string `json:"updated_at"`
	CloneURL    string `json:"clone_url"`
	SSHURL      string `json:"ssh_url"`
	DefaultBr   string `json:"default_branch"`
	Owner       struct {
		Login string `json:"login"`
	} `json:"owner"`
}

// Repos lists the repositories of the account (owner, collaborator,
// organization member), most recently updated first, following Link
// pagination up to MaxRepos. capped is true when the list was cut.
func (c *Client) Repos(ctx context.Context) (repos []Repo, capped bool, err error) {
	next := c.base + "/user/repos?per_page=100&sort=updated&affiliation=owner,collaborator,organization_member"
	for next != "" {
		var page []apiRepo
		h, err := c.get(ctx, next, &page)
		if err != nil {
			return nil, false, err
		}
		for _, r := range page {
			if len(repos) >= MaxRepos {
				return repos, true, nil
			}
			t, _ := time.Parse(time.RFC3339, r.UpdatedAt)
			repos = append(repos, Repo{
				FullName: r.FullName, Name: r.Name, Owner: r.Owner.Login, Description: r.Description,
				Private: r.Private, Fork: r.Fork, Archived: r.Archived, Language: r.Language,
				Stars: r.Stars, UpdatedAt: t.Unix(), CloneURL: r.CloneURL, SSHURL: r.SSHURL, DefaultBranch: r.DefaultBr,
			})
		}
		next = nextLink(h.Get("Link"))
		if next != "" && !c.sameHost(next) {
			break // never follow a link off the API host
		}
	}
	return repos, false, nil
}

func (c *Client) sameHost(u string) bool {
	a, err1 := url.Parse(u)
	b, err2 := url.Parse(c.base)
	return err1 == nil && err2 == nil && a.Scheme == b.Scheme && a.Host == b.Host
}

// nextLink extracts the rel="next" URL of a Link header ("" if none).
func nextLink(h string) string {
	for _, part := range strings.Split(h, ",") {
		seg := strings.Split(part, ";")
		if len(seg) < 2 {
			continue
		}
		for _, p := range seg[1:] {
			if strings.TrimSpace(p) == `rel="next"` {
				return strings.Trim(strings.TrimSpace(seg[0]), "<>")
			}
		}
	}
	return ""
}

func (c *Client) get(ctx context.Context, u string, out any) (http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "SourceHub")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, apperr.Wrap("canceled", err)
		}
		return nil, apperr.New("github_offline")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, errAuth()
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.StatusCode == http.StatusTooManyRequests {
			return nil, errRateLimited()
		}
		return nil, errAuth()
	case resp.StatusCode != http.StatusOK:
		return nil, apperr.New("github_error", "status", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out); err != nil {
		return nil, apperr.New("github_error", "status", resp.StatusCode)
	}
	return resp.Header, nil
}
