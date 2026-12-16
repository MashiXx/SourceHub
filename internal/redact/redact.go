// Package redact removes credentials from text before it is shown: URLs with
// user:password@, --password values, http.extraheader / Authorization header
// values, bearer tokens and GitHub tokens.
package redact

import (
	"regexp"
	"strings"
)

// Mask replaces a secret value.
const Mask = "***"

// URL drops user:password@ from a URL before it is shown. The userinfo ends
// at the last '@' before the path, so a password containing '@' is removed
// whole. Strings without "://" are returned unchanged (scp-style git@host:x
// has no password).
func URL(u string) string {
	i := strings.Index(u, "://")
	if i < 0 {
		return u
	}
	rest := u[i+3:]
	auth := rest
	if sl := strings.IndexAny(rest, "/?#"); sl >= 0 {
		auth = rest[:sl]
	}
	if at := strings.LastIndex(auth, "@"); at >= 0 {
		return u[:i+3] + rest[at+1:]
	}
	return u
}

var (
	// userinfo of any URL inside free text; greedy so it runs to the last '@'
	// of the authority (a password may contain '@').
	urlUserinfoRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/?#'"]*@`)
	// cheap gate: does the text mention anything else we mask?
	secretHintRe = regexp.MustCompile(`(?i)authorization|extraheader|password|bearer|gh[pousr]_|github_pat_`)
	authHeaderRe = regexp.MustCompile(`(?i)(authorization\s*:\s*)[^\r\n]*`)
	extraHdrRe   = regexp.MustCompile(`(?i)(extraheader\s*=\s*)[^\r\n]*`)
	passwordRe   = regexp.MustCompile(`(?i)(--password(?:=|\s+))("[^"]*"|'[^']*'|\S+)`)
	// password=<value> as printed by `git credential fill`, or any *password= key.
	passAssignRe = regexp.MustCompile(`(?i)(password\s*=\s*)[^\s&;'"]+`)
	bearerRe     = regexp.MustCompile(`(?i)(\bbearer\s+)[^\s"']+`)
	ghTokenRe    = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`)
)

// Text masks credentials anywhere in free text such as git/svn stderr or a
// command line: URL userinfo is removed; values of Authorization headers,
// http.extraheader, --password and bearer/GitHub tokens become "***".
func Text(s string) string {
	if strings.Contains(s, "://") {
		s = urlUserinfoRe.ReplaceAllString(s, "$1")
	}
	if !secretHintRe.MatchString(s) {
		return s
	}
	s = extraHdrRe.ReplaceAllString(s, "${1}"+Mask)
	s = authHeaderRe.ReplaceAllString(s, "${1}"+Mask)
	s = passwordRe.ReplaceAllString(s, "${1}"+Mask)
	s = passAssignRe.ReplaceAllString(s, "${1}"+Mask)
	s = bearerRe.ReplaceAllString(s, "${1}"+Mask)
	s = ghTokenRe.ReplaceAllString(s, Mask)
	return s
}

// Args returns a redacted copy of a process argument list: the value after
// --password (or of --password=…) is masked (--username is kept), the value
// of any http.extraheader / http.<url>.extraheader config (as passed with
// -c) is masked, and every argument also goes through Text (URL userinfo,
// Authorization, tokens). args itself is not modified.
func Args(args []string) []string {
	out := make([]string, len(args))
	maskNext := false
	for i, a := range args {
		switch {
		case maskNext:
			out[i] = Mask
			maskNext = false
			continue
		case a == "--password":
			out[i] = a
			maskNext = true
			continue
		case strings.HasPrefix(a, "--password="):
			out[i] = "--password=" + Mask
			continue
		}
		if k, ok := extraHeaderKey(a); ok {
			out[i] = k + "=" + Mask
			continue
		}
		if k, ok := passwordKey(a); ok {
			out[i] = k + "=" + Mask
			continue
		}
		out[i] = Text(a)
	}
	return out
}

// passwordKey reports whether a assigns a value to a key containing
// "password" — svn --config-option [--config-option=]FILE:SECTION:…password=V,
// git -c …password=V — and returns everything before the value's '='.
func passwordKey(a string) (string, bool) {
	i := strings.Index(strings.ToLower(a), "password")
	if i < 0 {
		return "", false
	}
	j := strings.IndexByte(a[i:], '=')
	if j < 0 {
		return "", false
	}
	return a[:i+j], true
}

// extraHeaderKey reports whether a is a git config assignment of
// http.extraheader or http.<url>.extraheader (optionally glued to -c) and
// returns the part before '='.
func extraHeaderKey(a string) (string, bool) {
	eq := strings.IndexByte(a, '=')
	if eq < 0 {
		return "", false
	}
	key := strings.ToLower(strings.TrimPrefix(a[:eq], "-c"))
	if strings.HasPrefix(key, "http.") && strings.HasSuffix(key, ".extraheader") {
		return a[:eq], true
	}
	return "", false
}
