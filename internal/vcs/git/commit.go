package git

import (
	"context"
	"errors"
	"strings"

	"sourcehub/internal/execx"

	"sourcehub/internal/apperr"
)

var errEmptyMessage = apperr.New("empty_commit_message")

// Commit records the staged changes with message; amend rewrites HEAD (rewording works with nothing staged).
func (r *Repo) Commit(ctx context.Context, message string, amend bool) error {
	if strings.TrimSpace(message) == "" {
		return errEmptyMessage
	}
	args := []string{"commit", "-F", "-"}
	if amend {
		args = append(args, "--amend")
	}
	_, err := r.writeInput(ctx, []byte(message), args...)
	return err
}

// HeadMessage returns HEAD's full message, or "" when the repo has no commits.
func (r *Repo) HeadMessage(ctx context.Context) (string, error) {
	ok, err := r.headCommitExists(ctx)
	if err != nil || !ok {
		return "", err
	}
	out, err := r.read(ctx, "log", "-1", "--format=%B")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// headCommitExists reports whether HEAD resolves to a commit.
func (r *Repo) headCommitExists(ctx context.Context) (bool, error) {
	_, err := r.read(ctx, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var ce *execx.CmdError
	if errors.As(err, &ce) && ce.ExitCode == 1 {
		return false, nil
	}
	return false, err
}
