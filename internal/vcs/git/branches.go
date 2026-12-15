package git

import (
	"context"
	"strings"

	"sourcehub/internal/vcs"
)

// Branches lists local branches, remote-tracking branches and tags.
func (r *Repo) Branches(ctx context.Context) ([]vcs.Branch, error) {
	out, err := r.read(ctx, "for-each-ref",
		"--format=%(refname)%1f%(objectname:short)%1f%(upstream:short)%1f%(HEAD)",
		"refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}
	branches := []vcs.Branch{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x1f")
		if len(f) < 4 {
			continue
		}
		b := vcs.Branch{Hash: f[1], Upstream: f[2], Current: strings.TrimSpace(f[3]) == "*"}
		switch ref := f[0]; {
		case strings.HasPrefix(ref, "refs/heads/"):
			b.Name = strings.TrimPrefix(ref, "refs/heads/")
		case strings.HasPrefix(ref, "refs/remotes/"):
			b.Name = strings.TrimPrefix(ref, "refs/remotes/")
			b.Remote = true
			if strings.HasSuffix(b.Name, "/HEAD") {
				continue
			}
		case strings.HasPrefix(ref, "refs/tags/"):
			b.Name = strings.TrimPrefix(ref, "refs/tags/")
			b.Tag = true
		default:
			continue
		}
		branches = append(branches, b)
	}
	return branches, nil
}
