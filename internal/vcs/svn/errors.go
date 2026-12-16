package svn

import (
	"context"
	"errors"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

// Known errors (apperr codes; the frontend translates "err.<code>").
var (
	ErrSVNNotFound       = apperr.New("svn_not_found")
	ErrAmendUnsupported  = apperr.New("svn_amend_unsupported")
	ErrPushUnsupported   = apperr.New("svn_push_unsupported")
	ErrNothingSelected   = apperr.New("nothing_selected")
	ErrEmptyMessage      = apperr.New("empty_commit_message")
	ErrCheckoutNotEmpty  = apperr.New("checkout_dir_not_empty")
	ErrAuthRequired      = apperr.New("svn_auth_required")
	ErrCertUntrusted     = apperr.New("svn_cert_untrusted")
	ErrDiscardNotUnvers  = apperr.New("discard_not_untracked")
	ErrDiscardNested     = apperr.New("discard_nested_repo")
	ErrDiscardLink       = apperr.New("discard_link")
	ErrInvalidPath       = apperr.New("invalid_path")
	ErrPathOutsideRepo   = apperr.New("path_outside_repo")
	ErrPathInAdminDir    = apperr.New("path_in_admin_dir")
	ErrSVNTooOld         = apperr.New("svn_too_old")
	ErrSVNVersionUnknown = apperr.New("svn_version_unknown")
	ErrBadXML            = apperr.New("svn_bad_output")
	ErrInvalidRevision   = apperr.New("svn_invalid_revision")
	ErrInvalidURL        = apperr.New("svn_invalid_url")
	// Repository browser.
	ErrNotFile      = apperr.New("svn_not_file")       // Cat of a folder
	ErrPathNotFound = apperr.New("svn_path_not_found") // params {url}
	// SVN phase 3 (branch/tag, merge, locks, changelists, properties).
	ErrDestExists        = apperr.New("svn_dest_exists")         // params {url}
	ErrInvalidMergeRange = apperr.New("svn_invalid_merge_range") // params {revs}
	ErrMergeMixedRev     = apperr.New("svn_merge_mixed_revision")
	ErrInvalidProperty   = apperr.New("svn_invalid_property")   // params {name}
	ErrInvalidChangelist = apperr.New("svn_invalid_changelist") // params {name}
	ErrAlreadyLocked     = apperr.New("svn_already_locked")
	// A selected unversioned directory that is or holds a symlink/junction or
	// a nested .svn/.git (params {path}).
	ErrCommitUnsafeDir = apperr.New("svn_commit_unsafe_dir")
	// A selected unversioned directory with more files than Status lists one
	// by one (params {path, limit}).
	ErrCommitDirTooLarge = apperr.New("svn_commit_dir_too_large")
	// Committing exactly the selected rows would (or svn says it must) also
	// commit other rows: params {path, children} — the selected directory or
	// move, and every extra path the commit would need. Nothing is committed.
	ErrCommitNeedsChildren = apperr.New("svn_commit_needs_children")
)

func pathErr(base *apperr.Error, path string) *apperr.Error {
	return apperr.New(base.Code, "path", path)
}

// scrubber removes a secret from error text and command args.
type scrubber struct{ secret string }

func (s scrubber) str(v string) string {
	if s.secret == "" {
		return v
	}
	return strings.ReplaceAll(v, s.secret, "***")
}

// err returns err with the secret removed from every place the frontend could
// see it: CmdError args/stderr/stdout and apperr detail. Other error types are
// flattened to scrubbed text when they mention the secret.
func (s scrubber) err(err error) error {
	if err == nil || s.secret == "" {
		return err
	}
	var ce *execx.CmdError
	if errors.As(err, &ce) {
		c := *ce
		c.Args = make([]string, len(ce.Args))
		for i, a := range ce.Args {
			c.Args[i] = s.str(a)
		}
		c.Stderr = s.str(ce.Stderr)
		c.Stdout = s.str(ce.Stdout)
		return &c
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if !strings.Contains(ae.Detail, s.secret) && !strings.Contains(ae.Error(), s.secret) {
			return err
		}
		c := *ae
		c.Detail = s.str(ae.Detail)
		c.Err = errors.New(s.str(ae.Error()))
		if ae.Params != nil {
			c.Params = make(map[string]any, len(ae.Params))
			for k, v := range ae.Params {
				if sv, ok := v.(string); ok {
					v = s.str(sv)
				}
				c.Params[k] = v
			}
		}
		return &c
	}
	if strings.Contains(err.Error(), s.secret) {
		return errors.New(s.str(err.Error()))
	}
	return err
}

// classify maps svn authentication / certificate failures to coded errors
// (params {url}); anything else is returned unchanged. err must already be scrubbed.
func classify(ctx context.Context, err error, url string) error {
	if err == nil || ctx.Err() != nil {
		return err
	}
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		return err
	}
	text := ce.Stderr + "\n" + ce.Stdout
	switch {
	case strings.Contains(text, "E230001"):
		return apperr.Wrap(ErrCertUntrusted.Code, ce, "url", url)
	case isAuthFailure(text):
		return apperr.Wrap(ErrAuthRequired.Code, ce, "url", url)
	}
	return err
}

func isAuthFailure(text string) bool {
	if strings.Contains(text, "E170001") || strings.Contains(text, "E215004") {
		return true
	}
	l := strings.ToLower(text)
	return strings.Contains(text, "E170013") &&
		(strings.Contains(l, "authoriz") || strings.Contains(l, "authentic") || strings.Contains(l, "credentials"))
}

// isCoded reports whether err carries an apperr code (auth, cert, ...).
func isCoded(err error) bool { return apperr.Code(err) != "" }
