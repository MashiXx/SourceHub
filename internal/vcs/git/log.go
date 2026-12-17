package git

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

const defaultLogLimit = 500

const logFormat = "--format=%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%b"

// Log returns one page of history, newest first: from HEAD, or from every branch, tag and remote
// when q.All (topologically ordered so children precede parents, which the graph relies on).
// q.Search filters it (see searchLog). A repo with no commits yields an empty slice.
func (r *Repo) Log(ctx context.Context, q vcs.LogQuery) ([]vcs.Commit, error) {
	ok, err := r.headCommitExists(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []vcs.Commit{}, nil
	}
	if q.Limit <= 0 {
		q.Limit = defaultLogLimit
	}
	q.Skip = max(q.Skip, 0)
	if strings.TrimSpace(q.Search) == "" {
		return r.logPage(ctx, q, nil)
	}
	return r.searchLog(ctx, q)
}

// logPage runs one `git log` page; extra holds the filter arguments.
func (r *Repo) logPage(ctx context.Context, q vcs.LogQuery, extra []string) ([]vcs.Commit, error) {
	args := []string{"log", "-z", logFormat, "--skip=" + strconv.Itoa(q.Skip), "-n", strconv.Itoa(q.Limit)}
	if q.All {
		args = append(args, "--topo-order")
	}
	args = append(args, extra...)
	if len(extra) > 0 && extra[0] == "--no-walk" {
		out, err := r.read(ctx, append(args, "--")...)
		if err != nil {
			return nil, err
		}
		return parseLog(out)
	}
	args = append(args, "HEAD")
	if q.All {
		args = append(args, "--branches", "--tags", "--remotes")
	}
	out, err := r.read(ctx, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	return parseLog(out)
}

// searchLog filters the history. "message" (subject and body) and "author" (name or email) are
// case-insensitive literal matches done by git; "hash" resolves a prefix to its commit;
// "all" (the default) is the union of the three, merged newest first.
func (r *Repo) searchLog(ctx context.Context, q vcs.LogQuery) ([]vcs.Commit, error) {
	term := strings.TrimSpace(q.Search)
	filters := map[string][]string{
		"message": {"--grep=" + term, "-i", "--fixed-strings"},
		"author":  {"--author=" + term, "-i", "--fixed-strings"},
	}
	switch q.SearchKind {
	case "message", "author":
		return r.logPage(ctx, q, filters[q.SearchKind])
	case "hash":
		return r.logByHash(ctx, term)
	}
	// Union: each source supplies its first Skip+Limit matches, the merge is cut afterwards.
	n := q.Skip + q.Limit
	sub := vcs.LogQuery{Limit: n, All: q.All}
	var all []vcs.Commit
	seen := map[string]bool{}
	add := func(cs []vcs.Commit) {
		for _, c := range cs {
			if !seen[c.Hash] {
				seen[c.Hash] = true
				all = append(all, c)
			}
		}
	}
	for _, k := range []string{"message", "author"} {
		cs, err := r.logPage(ctx, sub, filters[k])
		if err != nil {
			return nil, err
		}
		add(cs)
	}
	cs, err := r.logByHash(ctx, term)
	if err != nil {
		return nil, err
	}
	add(cs)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time > all[j].Time })
	if q.Skip >= len(all) {
		return []vcs.Commit{}, nil
	}
	return all[q.Skip:min(len(all), n)], nil
}

// logByHash returns the commit a hash prefix names, or nothing when it is unknown or ambiguous.
func (r *Repo) logByHash(ctx context.Context, prefix string) ([]vcs.Commit, error) {
	if len(prefix) < 4 || len(prefix) > 40 || strings.Trim(prefix, "0123456789abcdefABCDEF") != "" {
		return []vcs.Commit{}, nil
	}
	out, err := r.read(ctx, "rev-parse", "--verify", "-q", strings.ToLower(prefix)+"^{commit}")
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ce *execx.CmdError
		if errors.As(err, &ce) {
			return []vcs.Commit{}, nil
		}
		return nil, err
	}
	return r.logPage(ctx, vcs.LogQuery{Limit: 1}, []string{"--no-walk", strings.TrimSpace(string(out))})
}

// parseLog parses `log -z` output in logFormat: NUL-terminated records, \x1f-separated fields.
func parseLog(out []byte) ([]vcs.Commit, error) {
	commits := []vcs.Commit{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		s := strings.TrimLeft(string(rec), "\r\n")
		if s == "" {
			continue
		}
		f := strings.SplitN(s, "\x1f", 9)
		if len(f) != 9 {
			return nil, apperr.New("log_parse", "fields", len(f))
		}
		t, err := strconv.ParseInt(f[5], 10, 64)
		if err != nil {
			return nil, apperr.New("log_bad_time", "value", f[5])
		}
		c := vcs.Commit{
			Hash:      f[0],
			ShortHash: f[1],
			Parents:   splitLogList(f[2], " "),
			Author:    f[3],
			Email:     f[4],
			Time:      t,
			Refs:      splitLogList(f[6], ", "),
			Subject:   f[7],
			Body:      strings.TrimRight(f[8], "\r\n \t"),
		}
		commits = append(commits, c)
	}
	return commits, nil
}

func splitLogList(s, sep string) []string {
	res := []string{}
	if strings.TrimSpace(s) == "" {
		return res
	}
	for _, p := range strings.Split(s, sep) {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return res
}

// CommitFiles lists the files a commit changed relative to its first parent (or the empty tree for a root commit).
func (r *Repo) CommitFiles(ctx context.Context, hash string) ([]vcs.FileChange, error) {
	out, err := r.read(ctx, "rev-list", "--parents", "-n", "1", hash, "--")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return nil, apperr.New("commit_not_found", "hash", hash)
	}
	var args []string
	if len(fields) > 1 {
		args = []string{"diff-tree", "-r", "-z", "--name-status", "-M", "--no-commit-id", fields[1], fields[0], "--"}
	} else {
		args = []string{"diff-tree", "-r", "-z", "--name-status", "-M", "--root", "--no-commit-id", fields[0], "--"}
	}
	out, err = r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	return parseDiffTreeZ(out), nil
}

// parseDiffTreeZ parses `--name-status -z` output: "X\0path\0" or "R100\0old\0new\0".
func parseDiffTreeZ(out []byte) []vcs.FileChange {
	files := []vcs.FileChange{}
	parts := strings.Split(string(out), "\x00")
	for i := 0; i < len(parts); i++ {
		st := parts[i]
		if st == "" {
			continue
		}
		switch st[0] {
		case 'R', 'C':
			if i+2 >= len(parts) {
				return files
			}
			kind := vcs.Renamed
			if st[0] == 'C' {
				kind = vcs.Copied
			}
			files = append(files, vcs.FileChange{Path: parts[i+2], OldPath: parts[i+1], Kind: kind})
			i += 2
		default:
			if i+1 >= len(parts) {
				return files
			}
			files = append(files, vcs.FileChange{Path: parts[i+1], Kind: diffTreeKind(st[0])})
			i++
		}
	}
	return files
}

func diffTreeKind(c byte) vcs.ChangeKind {
	switch c {
	case 'A':
		return vcs.Added
	case 'D':
		return vcs.Deleted
	case 'T':
		return vcs.TypeChange
	case 'U':
		return vcs.Conflicted
	default:
		return vcs.Modified
	}
}

// unpushedMax caps how many unpushed commits UnpushedHashes returns.
const unpushedMax = 1000

// UnpushedHashes lists the commits reachable from HEAD but not from its upstream, newest first.
// A detached HEAD or a branch without an upstream has none (no error).
func (r *Repo) UnpushedHashes(ctx context.Context) ([]string, error) {
	if _, err := r.read(ctx, "symbolic-ref", "-q", "HEAD"); err != nil {
		return []string{}, nil // detached HEAD
	}
	if _, err := r.read(ctx, "rev-parse", "--verify", "-q", "@{upstream}"); err != nil {
		return []string{}, nil // no upstream (or it is gone)
	}
	out, err := r.read(ctx, "rev-list", "--max-count="+strconv.Itoa(unpushedMax), "@{upstream}..HEAD", "--")
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}
