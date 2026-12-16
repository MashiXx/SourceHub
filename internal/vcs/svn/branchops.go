package svn

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// Layout reports where the working copy sits in the repository and, for a
// standard layout (trunk / branches / tags below a project folder), the URLs
// of those three folders. A non-standard layout is not an error: Standard is
// false and the URLs are empty (the UI still lets the user type a URL).
func (r *Repo) Layout(ctx context.Context) (vcs.SVNLayout, error) {
	wi, err := r.info(ctx)
	if err != nil {
		return vcs.SVNLayout{}, err
	}
	l := parseLayout(wi.RelativeURL)
	res := vcs.SVNLayout{
		RepoRoot: wi.RepoRoot, URL: wi.URL, RelativeURL: wi.RelativeURL,
		Revision: r.effectiveRev(wi), Kind: l.Kind, Name: l.Name, Standard: l.Kind != "",
	}
	if res.Standard {
		base := strings.TrimSuffix(wi.RepoRoot, "/") + escapePath(l.Base)
		res.TrunkURL, res.BranchesURL, res.TagsURL = base+"/trunk", base+"/branches", base+"/tags"
	}
	return res, nil
}

// resolveURL turns "^/x" into an absolute URL below the repository root and
// rejects anything that is not a URL (a leading "-" would become an option).
func (r *Repo) resolveURL(ctx context.Context, u string) (string, error) {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "^/") {
		wi, err := r.info(ctx)
		if err != nil {
			return "", err
		}
		u = strings.TrimSuffix(wi.RepoRoot, "/") + u[1:]
	}
	if !strings.Contains(u, "://") || strings.HasPrefix(u, "-") || strings.ContainsAny(u, "\r\n") {
		return "", apperr.New(ErrInvalidURL.Code, "url", u)
	}
	return u, nil
}

// SVNBranchTag copies srcURL to dstURL on the server (`svn copy`, no working
// copy involved) with message as the commit message. Missing parent folders of
// dstURL are created. An existing destination is refused (svn_dest_exists).
func (r *Repo) SVNBranchTag(ctx context.Context, srcURL, dstURL, message string) error {
	if strings.TrimSpace(message) == "" {
		return ErrEmptyMessage
	}
	src, err := r.resolveURL(ctx, srcURL)
	if err != nil {
		return err
	}
	dst, err := r.resolveURL(ctx, dstURL)
	if err != nil {
		return err
	}
	message = strings.ReplaceAll(message, "\r\n", "\n")
	return r.write(ctx, func() error {
		if _, err := r.run(ctx, true, "info", "--xml", dst+"@"); err == nil {
			return apperr.New(ErrDestExists.Code, "url", dst)
		} else if !isAbsent(ctx, err) && !urlMissing(ctx, err) {
			return err
		}
		mf, cleanMsg, err := writeTemp("sourcehub-svn-msg-*.txt", []byte(message))
		if err != nil {
			return err
		}
		defer cleanMsg()
		_, err = r.run(ctx, true, "copy", "--parents", "--encoding", "UTF-8", "-F", mf, src, dst)
		return err
	})
}

// Switch points the working copy at url (rev "" = HEAD). Text conflicts are
// postponed and show up as conflicted in Status.
func (r *Repo) Switch(ctx context.Context, u, rev string, progress func(string)) error {
	full, err := r.resolveURL(ctx, u)
	if err != nil {
		return err
	}
	args := []string{"switch", "--accept", "postpone"}
	if rev = strings.TrimSpace(rev); rev != "" && !strings.EqualFold(rev, "HEAD") {
		n, err := parseRev(rev)
		if err != nil {
			return err
		}
		args = append(args, "-r", strconv.FormatInt(n, 10))
	}
	args = append(args, full)
	return r.write(ctx, func() error {
		if err := r.runProgress(ctx, progress, args...); err != nil {
			return mapMixed(err)
		}
		r.mu.Lock()
		r.behind = 0
		r.commitRev = 0
		r.remoteLocks = nil
		r.resetLogLocked()
		r.mu.Unlock()
		return nil
	})
}

// mapMixed turns svn's mixed-revision refusal (E195020) into a coded error.
func mapMixed(err error) error {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return err
	}
	if strings.Contains(err.Error(), "E195020") || strings.Contains(strings.ToLower(err.Error()), "mixed-revision") {
		return apperr.Wrap(ErrMergeMixedRev.Code, err)
	}
	return err
}

// urlMissing reports whether `svn info URL@` failed only because the URL does
// not exist (W170000 "non-existent in revision", then E200009). Scoped to the
// destination check of SVNBranchTag: an "Illegal repository URL" E170000 or any
// other code is a real error.
func urlMissing(ctx context.Context, err error) bool {
	var ce *execx.CmdError
	if ctx.Err() != nil || isCoded(err) || !errors.As(err, &ce) {
		return false
	}
	found := false
	for _, line := range strings.Split(ce.Stderr+"\n"+ce.Stdout, "\n") {
		switch svnCode(line) {
		case "":
		case "W170000":
			found = true
		case "E200009":
		default:
			return false
		}
	}
	return found
}
