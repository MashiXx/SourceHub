package svn

import (
	"context"
	"regexp"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var (
	rangeRE   = regexp.MustCompile(`^r?(\d+):r?(\d+)$`)
	changesRE = regexp.MustCompile(`^-?r?\d+(,-?r?\d+)*$`)
)

// mergeRevArgs turns the UI's revs into svn arguments: "100:120" → -r 100:120;
// "-c 105,107" (or "105,107") → -c 105,107 (a negative number reverse-merges
// that change). Anything else is refused, so no argument can be read as an option.
func mergeRevArgs(revs string) ([]string, error) {
	revs = strings.TrimSpace(revs)
	if m := rangeRE.FindStringSubmatch(revs); m != nil {
		return []string{"-r", m[1] + ":" + m[2]}, nil
	}
	list := strings.TrimSpace(strings.TrimPrefix(revs, "-c"))
	if list != "" && changesRE.MatchString(list) {
		return []string{"-c", strings.ReplaceAll(list, "r", "")}, nil
	}
	return nil, apperr.New(ErrInvalidMergeRange.Code, "revs", revs)
}

// MergeRange merges the given revisions of srcURL into the working copy root.
func (r *Repo) MergeRange(ctx context.Context, srcURL, revs string, dryRun bool, progress func(string)) ([]vcs.MergeEntry, error) {
	rev, err := mergeRevArgs(revs)
	if err != nil {
		return nil, err
	}
	return r.merge(ctx, srcURL, rev, dryRun, progress)
}

// MergeAuto runs svn's automatic merge (everything of srcURL not merged yet).
func (r *Repo) MergeAuto(ctx context.Context, srcURL string, dryRun bool, progress func(string)) ([]vcs.MergeEntry, error) {
	return r.merge(ctx, srcURL, nil, dryRun, progress)
}

func (r *Repo) merge(ctx context.Context, srcURL string, revArgs []string, dryRun bool, progress func(string)) ([]vcs.MergeEntry, error) {
	src, err := r.resolveURL(ctx, srcURL)
	if err != nil {
		return nil, err
	}
	args := append([]string{"merge", "--accept", "postpone"}, revArgs...)
	if dryRun {
		// A dry run only reads: it runs outside the write queue and leaves the
		// working copy (files, properties, mergeinfo) untouched.
		out, err := r.run(ctx, true, append(args, "--dry-run", src)...)
		if err != nil {
			return nil, mapMixed(err)
		}
		return parseMerge(string(out)), nil
	}
	args = append(args, src)
	var lines []string
	collect := func(l string) {
		lines = append(lines, l)
		if progress != nil {
			progress(l)
		}
	}
	err = r.write(ctx, func() error {
		if err := r.runProgress(ctx, collect, args...); err != nil {
			return mapMixed(err)
		}
		r.mu.Lock()
		r.resetLogLocked()
		r.mu.Unlock()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return parseMerge(strings.Join(lines, "\n")), nil
}

const mergeActions = "ADUCGERM"

// parseMerge reads `svn merge` notifications: four status columns (action,
// property, lock, tree-conflict), a space, then the path. Header, summary and
// mergeinfo lines don't match and are skipped.
func parseMerge(out string) []vcs.MergeEntry {
	res := []vcs.MergeEntry{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if len(line) < 6 || line[4] != ' ' || !strings.ContainsRune(mergeActions, rune(line[0])) {
			continue
		}
		cols := line[:4]
		if strings.Trim(cols, mergeActions+" ") != "" {
			continue
		}
		path := strings.TrimSpace(line[5:])
		if path == "" {
			continue
		}
		res = append(res, vcs.MergeEntry{Action: cols[:1], Props: strings.TrimSpace(cols[1:2]), Path: path})
	}
	return res
}
