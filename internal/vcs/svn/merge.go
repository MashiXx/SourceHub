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
	// Raw lines: the leading spaces are status columns (" U   path" is a
	// property-only change), which runProgress would trim away.
	collect := func(l string) {
		l = strings.TrimRight(l, "\r")
		lines = append(lines, l)
		if progress != nil {
			if l = strings.TrimSpace(l); l != "" {
				progress(l)
			}
		}
	}
	err = r.write(ctx, func() error {
		if err := r.runRaw(ctx, collect, args...); err != nil {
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
// property, lock, tree-conflict), a space, then the path. A line counts when
// any of the first three or the tree column carries a letter, so property-only
// changes (" U   path") and tree conflicts ("   C path") are kept. Action is
// the first column's letter, or, when blank, the property column's (property
// only) or "C" (tree conflict); Props is the property column. Header, summary
// lines and everything after "--- Recording mergeinfo" (which only lists the
// mergeinfo property of the target) are skipped.
func parseMerge(out string) []vcs.MergeEntry {
	res := []vcs.MergeEntry{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "--- Recording mergeinfo") {
			break
		}
		if len(line) < 6 || line[4] != ' ' {
			continue
		}
		cols := line[:4]
		if strings.Trim(cols, mergeActions+" ") != "" || strings.TrimSpace(cols) == "" {
			continue
		}
		path := strings.TrimSpace(line[5:])
		if path == "" {
			continue
		}
		act, props := strings.TrimSpace(cols[:1]), strings.TrimSpace(cols[1:2])
		if act == "" {
			if strings.TrimSpace(cols[3:4]) != "" {
				act = "C"
			} else {
				act, props = props, ""
			}
		}
		res = append(res, vcs.MergeEntry{Action: act, Props: props, Path: path})
	}
	return res
}

// runRaw is runProgress with untrimmed stdout lines.
func (r *Repo) runRaw(ctx context.Context, onLine func(string), args ...string) error {
	c := r.creds()
	full, stdin := cmdArgs(true, c, args)
	var err error
	if s, ok := r.exec.(stdoutStreamer); ok {
		err = s.StreamStdoutInput(ctx, r.root, stdin, onLine, full...)
	} else {
		var out []byte
		out, err = r.exec.RunInput(ctx, r.root, stdin, full...)
		for _, l := range strings.Split(string(out), "\n") {
			onLine(l)
		}
	}
	if err != nil {
		err = classify(ctx, scrubber{c.pass}.err(err), r.urlForErrors())
	}
	return err
}
