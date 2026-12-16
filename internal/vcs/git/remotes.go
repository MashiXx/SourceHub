package git

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var _ vcs.RemoteManager = (*Repo)(nil)

// Remotes lists configured remotes with their fetch and push URLs. Both are
// redacted (user:password@ removed): they end up on screen.
func (r *Repo) Remotes(ctx context.Context) ([]vcs.Remote, error) {
	out, err := r.read(ctx, "remote")
	if err != nil {
		return nil, err
	}
	list := []vcs.Remote{}
	for _, name := range strings.Split(string(out), "\n") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		fetch, err := r.read(ctx, "remote", "get-url", "--", name)
		if err != nil {
			return nil, err
		}
		push, err := r.read(ctx, "remote", "get-url", "--push", "--", name)
		if err != nil {
			return nil, err
		}
		list = append(list, vcs.Remote{
			Name:     name,
			FetchURL: displayURL(strings.TrimSpace(string(fetch))),
			PushURL:  displayURL(strings.TrimSpace(string(push))),
		})
	}
	return list, nil
}

// validRemoteName: not empty, no leading "-", no whitespace/control
// characters, and a valid ref component (git check-ref-format).
func (r *Repo) validRemoteName(ctx context.Context, name string) error {
	bad := apperr.New("invalid_remote_name", "name", name)
	if name == "" || strings.HasPrefix(name, "-") {
		return bad
	}
	for _, c := range name {
		if unicode.IsSpace(c) || unicode.IsControl(c) {
			return bad
		}
	}
	if _, err := r.read(ctx, "check-ref-format", "refs/remotes/"+name+"/x"); err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil {
			return bad
		}
		return err
	}
	return nil
}

func validRemoteURL(u string) error {
	bad := apperr.New("invalid_remote_url", "url", redactURL(u))
	if strings.TrimSpace(u) == "" || ValidateCloneSource(u) != nil {
		return bad
	}
	for _, c := range u {
		if unicode.IsControl(c) {
			return bad
		}
	}
	return nil
}

func mapRemoteErr(err error, name string) error {
	var ce *execx.CmdError
	if err == nil || !errors.As(err, &ce) {
		return err
	}
	err = redactErr(err)
	msg := err.Error()
	switch {
	case strings.Contains(msg, "already exists"):
		return apperr.Wrap("remote_exists", err, "name", name)
	case strings.Contains(msg, "No such remote") || strings.Contains(msg, "no such remote"):
		return apperr.Wrap("remote_not_found", err, "name", name)
	}
	return err
}

func (r *Repo) RemoteAdd(ctx context.Context, name, url string) error {
	if err := r.validRemoteName(ctx, name); err != nil {
		return err
	}
	if err := validRemoteURL(url); err != nil {
		return err
	}
	_, err := r.write(ctx, "remote", "add", "--", name, strings.TrimSpace(url))
	return mapRemoteErr(err, name)
}

func (r *Repo) RemoteRemove(ctx context.Context, name string) error {
	if err := r.validRemoteName(ctx, name); err != nil {
		return err
	}
	_, err := r.write(ctx, "remote", "remove", "--", name)
	return mapRemoteErr(err, name)
}

func (r *Repo) RemoteRename(ctx context.Context, oldName, newName string) error {
	if err := r.validRemoteName(ctx, oldName); err != nil {
		return err
	}
	if err := r.validRemoteName(ctx, newName); err != nil {
		return err
	}
	_, err := r.write(ctx, "remote", "rename", "--", oldName, newName)
	if err != nil && strings.Contains(err.Error(), "already exists") {
		return apperr.Wrap("remote_exists", err, "name", newName)
	}
	return mapRemoteErr(err, oldName)
}

func (r *Repo) RemoteSetURL(ctx context.Context, name, url string, push bool) error {
	if err := r.validRemoteName(ctx, name); err != nil {
		return err
	}
	if err := validRemoteURL(url); err != nil {
		return err
	}
	args := []string{"remote", "set-url"}
	if push {
		args = append(args, "--push")
	}
	_, err := r.write(ctx, append(args, "--", name, strings.TrimSpace(url))...)
	return mapRemoteErr(err, name)
}

// displayURL is redactURL for the remotes list. For http(s)/ftp the whole
// userinfo goes (a token is often the "user" of https://TOKEN@host/…); for
// ssh:// and git:// the user name (git@) is kept, since it is part of the
// address and not a secret, and only a ":password" is dropped.
func displayURL(u string) string {
	i := strings.Index(u, "://")
	if i < 0 {
		return u
	}
	switch strings.ToLower(u[:i]) {
	case "http", "https", "ftp", "ftps":
		return redactURL(u)
	}
	rest := u[i+3:]
	auth := rest
	if sl := strings.IndexAny(rest, "/?#"); sl >= 0 {
		auth = rest[:sl]
	}
	at := strings.LastIndex(auth, "@")
	if at < 0 {
		return u
	}
	user := auth[:at]
	if c := strings.Index(user, ":"); c >= 0 {
		user = user[:c]
	}
	return u[:i+3] + user + rest[at:]
}
