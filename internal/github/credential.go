package github

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

// GitRunner is the part of execx.Runner used for `git credential`.
type GitRunner interface {
	RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error)
}

// FillTimeout bounds `git credential fill`: Git Credential Manager's browser
// sign-in can take minutes.
const FillTimeout = 5 * time.Minute

const credHost = "protocol=https\nhost=github.com\n"

// noCredentialRe is git's own message when no helper knows the host and
// prompting is off.
var noCredentialRe = regexp.MustCompile(`^fatal: could not read (Username|Password) for '[^']*': terminal prompts disabled$`)

// cleanNoCredential reports whether stderr is exactly "no credential": git's
// own "could not read Username/Password ... terminal prompts disabled" is the
// ONLY fatal line, and no helper printed an error. Anything else (a helper
// failure, a locked keychain, GCM unable to refresh) is not proof that no
// credential exists.
func cleanNoCredential(stderr string) bool {
	fatals := 0
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "error:"):
			return false
		case strings.HasPrefix(l, "fatal:"):
			fatals++
			if !noCredentialRe.MatchString(l) {
				return false
			}
		}
	}
	return fatals == 1
}

// Fill asks the user's credential helper for github.com credentials
// (`git credential fill`). Results:
//   - a token → returned;
//   - github_no_credential → git says plainly that no credential exists
//     (the only case in which the PAT may be stored);
//   - github_credential_store_error → anything else (helper failure, or a
//     username without a password): existing credentials may exist.
//
// Cancellation and timeout are returned as such.
func Fill(ctx context.Context, r GitRunner) (token string, err error) {
	ctx, cancel := context.WithTimeout(ctx, FillTimeout)
	defer cancel()
	out, err := r.RunInput(ctx, "", []byte(credHost+"\n"), "credential", "fill")
	if err != nil {
		if c := apperr.Code(err); c == "canceled" || c == "timeout" {
			return "", err
		}
		var ce *execx.CmdError
		if errors.As(err, &ce) && cleanNoCredential(ce.Stderr) {
			return "", apperr.New("github_no_credential")
		}
		return "", apperr.New("github_credential_store_error")
	}
	sawUser := false
	for _, l := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(strings.TrimRight(l, "\r"), "=")
		if !ok {
			continue
		}
		if k == "password" && v != "" {
			return v, nil
		}
		if k == "username" && v != "" {
			sawUser = true
		}
	}
	if sawUser {
		return "", apperr.New("github_credential_store_error") // an entry exists without a password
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
