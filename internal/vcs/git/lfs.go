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

var _ vcs.LFSManager = (*Repo)(nil)

// lfsProbeArgs is the command that decides whether git-lfs is usable;
// replaced in tests to simulate a machine without it.
var lfsProbeArgs = []string{"lfs", "version"}

func (r *Repo) lfsInstalled(ctx context.Context) (bool, error) {
	if _, err := r.read(ctx, lfsProbeArgs...); err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// LFSInfo never fails because git-lfs is missing: Installed is then false.
func (r *Repo) LFSInfo(ctx context.Context) (vcs.LFSInfo, error) {
	info := vcs.LFSInfo{Tracked: []string{}}
	ok, err := r.lfsInstalled(ctx)
	if err != nil || !ok {
		return info, err
	}
	info.Installed = true
	if out, err := r.read(ctx, "lfs", "track"); err == nil {
		info.Tracked = parseLFSTrack(string(out))
	} else if ctx.Err() != nil {
		return info, ctx.Err()
	}
	// ls-files fails on an unborn branch: no LFS files yet.
	if out, err := r.read(ctx, "lfs", "ls-files", "--name-only"); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(l) != "" {
				info.Files++
			}
		}
	} else if ctx.Err() != nil {
		return info, ctx.Err()
	}
	return info, nil
}

// parseLFSTrack extracts the patterns of `git lfs track`:
//
//	Listing tracked patterns
//	    *.psd (.gitattributes)
//	Listing excluded patterns
func parseLFSTrack(out string) []string {
	list := []string{}
	in := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "Listing tracked patterns"):
			in = true
		case strings.HasPrefix(line, "Listing excluded patterns"):
			in = false
		case in && strings.HasPrefix(line, " "):
			p := strings.TrimSpace(line)
			if i := strings.LastIndex(p, " ("); i > 0 && strings.HasSuffix(p, ")") {
				p = p[:i]
			}
			if p != "" {
				list = append(list, p)
			}
		}
	}
	return list
}

func validLFSPattern(p string) bool {
	if strings.TrimSpace(p) == "" || strings.HasPrefix(p, "-") {
		return false
	}
	for _, c := range p {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

func (r *Repo) LFSTrack(ctx context.Context, pattern string, untrack bool) error {
	if !validLFSPattern(pattern) {
		return apperr.New("invalid_lfs_pattern", "pattern", pattern)
	}
	return r.queue.DoCtx(ctx, func() error {
		if ok, err := r.lfsInstalled(ctx); err != nil {
			return err
		} else if !ok {
			return apperr.New("lfs_not_installed")
		}
		verb := "track"
		if untrack {
			verb = "untrack"
		}
		_, err := r.runNow(ctx, nil, "lfs", verb, "--", pattern)
		return err
	})
}

func (r *Repo) LFSPull(ctx context.Context, progress func(string)) error {
	return r.queue.DoCtx(ctx, func() error {
		if ok, err := r.lfsInstalled(ctx); err != nil {
			return err
		} else if !ok {
			return apperr.New("lfs_not_installed")
		}
		return r.streamNow(ctx, progress, "lfs", "pull")
	})
}
