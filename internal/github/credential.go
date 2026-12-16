package github

import (
	"context"
	"strings"
	"time"

	"sourcehub/internal/apperr"
)

// GitRunner is the part of execx.Runner used for `git credential`.
type GitRunner interface {
	RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error)
}

// FillTimeout bounds `git credential fill`: Git Credential Manager's browser
// sign-in can take minutes.
const FillTimeout = 5 * time.Minute

const credHost = "protocol=https\nhost=github.com\n"

// Fill asks the user's credential helper for github.com credentials
// (`git credential fill`). A helper that returns a user but no password, or
// nothing, counts as "no token" (github_no_credential).
func Fill(ctx context.Context, r GitRunner) (token string, err error) {
	ctx, cancel := context.WithTimeout(ctx, FillTimeout)
	defer cancel()
	out, err := r.RunInput(ctx, "", []byte(credHost+"\n"), "credential", "fill")
	if err != nil {
		if c := apperr.Code(err); c == "canceled" || c == "timeout" {
			return "", err
		}
		return "", apperr.New("github_no_credential")
	}
	for _, l := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimRight(l, "\r"), "="); ok && k == "password" && v != "" {
			return v, nil
		}
	}
	return "", apperr.New("github_no_credential")
}

// Approve tells the credential helper the credentials work, so it stores them
// (`git credential approve`). The token only travels on stdin.
func Approve(ctx context.Context, r GitRunner, login, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	in := credHost + "username=" + login + "\npassword=" + token + "\n\n"
	_, err := r.RunInput(ctx, "", []byte(in), "credential", "approve")
	return err
}
