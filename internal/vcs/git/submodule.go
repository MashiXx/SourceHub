package git

import (
	"context"
	"path/filepath"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.SubmoduleManager = (*Repo)(nil)

// defaultSubmoduleProtocols is the transport allowlist of `git submodule
// update`. It is the clone allowlist (cloneProtocols) minus file: a malicious
// .gitmodules could otherwise make git copy files from any local path
// (CVE-2022-39253 class), and ext:: helpers run commands. file:// submodules
// are therefore refused unless the user clones them by hand. GIT_ALLOW_PROTOCOL
// takes precedence over protocol.*.allow config, so a repo's or the user's
// config cannot widen it either.
const defaultSubmoduleProtocols = "GIT_ALLOW_PROTOCOL=https:http:ssh:git"

// submoduleProtocols is a variable only so the test fixture can allow local
// file:// submodules; product code never changes it.
var submoduleProtocols = defaultSubmoduleProtocols

// Submodules lists submodules recursively (nested ones included).
func (r *Repo) Submodules(ctx context.Context) ([]vcs.Submodule, error) {
	out, err := r.read(ctx, "submodule", "status", "--recursive")
	if err != nil {
		return nil, err
	}
	list := parseSubmoduleStatus(string(out))
	for i := range list {
		list[i].AbsPath = filepath.Join(r.root, filepath.FromSlash(list[i].Path))
	}
	return list, nil
}

// parseSubmoduleStatus parses `git submodule status` lines:
// "<flag><sha> <path>[ (<describe>)]", flag ' ' ok, '-' uninitialized,
// '+' checked out at another commit, 'U' merge conflict.
func parseSubmoduleStatus(out string) []vcs.Submodule {
	list := []vcs.Submodule{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 43 {
			continue
		}
		s := vcs.Submodule{State: "ok"}
		switch line[0] {
		case '-':
			s.State = "uninitialized"
		case '+':
			s.State = "modified"
		case 'U':
			s.State = "conflict"
		}
		rest := line[1:]
		sp := strings.IndexByte(rest, ' ')
		if sp < 0 {
			continue
		}
		s.Hash, rest = rest[:sp], rest[sp+1:]
		// The describe part is " (…)" at the end; a path may itself contain spaces or parentheses.
		if strings.HasSuffix(rest, ")") {
			if i := strings.Index(rest, " ("); i >= 0 {
				s.Describe = strings.TrimSuffix(rest[i+2:], ")")
				rest = rest[:i]
			}
		}
		s.Path = rest
		list = append(list, s)
	}
	return list
}

// SubmoduleUpdate updates (and with init, registers and clones) submodules.
func (r *Repo) SubmoduleUpdate(ctx context.Context, paths []string, init bool, progress func(string)) error {
	return r.queue.DoCtx(ctx, func() error {
		// Only paths that are listed submodules (so nothing option-like or outside the repo
		// reaches git); decided inside the job so the list cannot go stale.
		out, err := r.runNow(ctx, nil, "submodule", "status", "--recursive")
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, s := range parseSubmoduleStatus(string(out)) {
			known[s.Path] = true
		}
		for _, p := range paths {
			if !known[p] {
				return apperr.New("submodule_unknown", "path", p)
			}
		}
		args := []string{"submodule", "update", "--recursive", "--progress"}
		if init {
			args = append(args, "--init")
		}
		if len(paths) > 0 {
			args = append(args, "--")
			args = append(args, paths...)
		}
		rr := r.runner
		rr.Env = append(append([]string{}, rr.Env...), submoduleProtocols)
		return rr.Stream(ctx, r.root, progress, withBase(args)...)
	})
}
