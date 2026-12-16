package git

import (
	"bytes"
	"context"
	"errors"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// ExplorerTree lists the working tree for the project explorer:
//
//   - tracked files: `ls-files --cached --stage` (gitlinks, mode 160000, are
//     folders; a submodule's own files are not listed);
//   - untracked files: `ls-files --others --exclude-standard` (each file; a
//     nested repository is one folder);
//   - ignored: `ls-files --others --ignored --exclude-standard --directory`
//     (an ignored folder is one entry, not expanded);
//
// then the local states from `status --porcelain=v2` are laid over them
// (staged deletions are added, since they left the index). Every parent
// folder gets its own entry (see vcs.BuildExplorerSnapshot). Read-only: none
// of it goes through the write queue (like Status).
func (r *Repo) ExplorerTree(ctx context.Context) (vcs.ExplorerSnapshot, error) {
	m := map[string]*vcs.ExplorerEntry{}
	put := func(p, local string, dir bool) {
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			return
		}
		m[p] = &vcs.ExplorerEntry{Path: p, Local: local, Dir: dir}
	}

	out, err := r.read(ctx, "ls-files", "-z", "--cached", "--stage")
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	for _, rec := range splitNul(out) {
		// <mode> <object> <stage>\t<path>; a conflicted path has up to 3 stages.
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok {
			return vcs.ExplorerSnapshot{}, apperr.New("status_parse", "record", rec)
		}
		put(p, vcs.LocalUnchanged, strings.HasPrefix(meta, "160000 "))
	}

	out, err = r.read(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	for _, p := range splitNul(out) {
		put(p, vcs.LocalUntracked, strings.HasSuffix(p, "/"))
	}

	out, err = r.read(ctx, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	for _, p := range splitNul(out) {
		put(p, vcs.LocalIgnored, strings.HasSuffix(p, "/"))
	}

	out, err = r.read(ctx, "status", "--porcelain=v2", "-z", "--untracked-files=no")
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	states, err := parseExplorerStatus(out)
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	for p, local := range states {
		if e, ok := m[p]; ok {
			e.Local = local
		} else {
			put(p, local, false)
		}
	}
	return vcs.BuildExplorerSnapshot(ctx, r.root, m)
}

// parseExplorerStatus maps each path of `status --porcelain=v2 -z` output to
// its explorer state (untracked/ignored records are not expected: the caller
// lists those itself).
func parseExplorerStatus(out []byte) (map[string]string, error) {
	res := map[string]string{}
	recs := bytes.Split(out, []byte{0})
	for i := 0; i < len(recs); i++ {
		rec := string(recs[i])
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '1':
			f := strings.SplitN(rec, " ", 9)
			if len(f) != 9 || len(f[1]) != 2 {
				return nil, apperr.New("status_parse", "record", rec)
			}
			res[f[8]] = explorerLocal(f[1][0], f[1][1])
		case '2':
			f := strings.SplitN(rec, " ", 10)
			if len(f) != 10 || len(f[1]) != 2 || i+1 >= len(recs) {
				return nil, apperr.New("status_parse", "record", rec)
			}
			i++ // the original path: no longer in the index, not listed
			res[f[9]] = explorerLocal(f[1][0], f[1][1])
		case 'u':
			f := strings.SplitN(rec, " ", 11)
			if len(f) != 11 {
				return nil, apperr.New("status_parse", "record", rec)
			}
			res[f[10]] = vcs.LocalConflicted
		case '#', '?', '!':
		default:
			return nil, apperr.New("status_parse", "record", rec)
		}
	}
	return res, nil
}

// explorerLocal picks one state for an XY status pair. A file gone from disk
// is "missing" whatever the index says; then a staged delete, a rename, an
// addition (a copy or an intent-to-add counts as one), and any other change.
func explorerLocal(x, y byte) string {
	switch {
	case y == 'D':
		return vcs.LocalMissing
	case x == 'D':
		return vcs.LocalDeleted
	case x == 'R' || y == 'R':
		return vcs.LocalRenamed
	case x == 'A' || x == 'C' || y == 'A':
		return vcs.LocalAdded
	case x != '.' || y != '.':
		return vcs.LocalModified
	}
	return vcs.LocalUnchanged
}

func splitNul(out []byte) []string {
	var res []string
	for _, b := range bytes.Split(out, []byte{0}) {
		if len(b) > 0 {
			res = append(res, string(b))
		}
	}
	return res
}

// ExplorerRemote lists what a pull would bring: the files the upstream
// changed since the merge base, `diff --name-status HEAD...@{upstream}`, as
// of the last fetch (no network). Without commits or an upstream it is empty,
// not an error. Rev is the upstream commit's short hash.
func (r *Repo) ExplorerRemote(ctx context.Context) ([]vcs.ExplorerRemote, error) {
	res := []vcs.ExplorerRemote{}
	ok, err := r.headCommitExists(ctx)
	if err != nil || !ok {
		return res, err
	}
	out, err := r.read(ctx, "log", "-1", "--format=%H%x1f%h", "@{upstream}", "--")
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ce *execx.CmdError
		if errors.As(err, &ce) {
			return res, nil // no upstream configured (or it is gone)
		}
		return nil, err
	}
	full, short, _ := strings.Cut(strings.TrimSpace(string(out)), "\x1f")
	if full == "" {
		return res, nil
	}
	out, err = r.read(ctx, "diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "HEAD..."+full, "--")
	if err != nil {
		return nil, err
	}
	f := splitNul(out)
	for i := 0; i+1 < len(f); i += 2 {
		state := "modified"
		switch f[i][0] {
		case 'A':
			state = "added"
		case 'D':
			state = "deleted"
		}
		res = append(res, vcs.ExplorerRemote{Path: f[i+1], State: state, Rev: short})
	}
	return res, nil
}

// lastCommitsArgBudget bounds the path bytes of one git call (Windows
// command lines are limited to 32 767 characters).
const lastCommitsArgBudget = 16000

// lastCommitsTimeout bounds one ExplorerLastCommits call; when it runs out
// the commits found so far are returned (a variable so tests can lower it).
var lastCommitsTimeout = 20 * time.Second

// onLastCommitRecord, when set (tests only), runs for each commit record a
// last-commits walk delivers (also after the walk was stopped).
var onLastCommitRecord func()

// ExplorerLastCommits returns the newest commit reachable from HEAD that
// touched each path (a folder: anything inside it). Paths that are not in
// HEAD's tree (untracked, ignored, newly added, deleted) are dropped first
// (`ls-tree`), so a walk never has to search the whole history for a path it
// cannot find. One `git log --name-only` walk serves a whole batch of paths
// and its process is stopped as soon as every path of the batch is resolved.
// The call is bounded by lastCommitsTimeout: past it, the commits found so
// far are returned without an error. More than vcs.ExplorerLastCommitsMax
// paths fail with over_limit.
func (r *Repo) ExplorerLastCommits(ctx context.Context, paths []string) (map[string]vcs.Commit, error) {
	if len(paths) > vcs.ExplorerLastCommitsMax {
		return nil, apperr.New("over_limit", "max", vcs.ExplorerLastCommitsMax)
	}
	res := map[string]vcs.Commit{}
	want := map[string][]string{} // cleaned path → the keys asked for
	for _, p := range paths {
		c := cleanExplorerPath(p)
		if c == "" {
			continue
		}
		want[c] = append(want[c], p)
	}
	if len(want) == 0 {
		return res, nil
	}
	ok, err := r.headCommitExists(ctx)
	if err != nil || !ok {
		return res, err
	}
	wctx, cancel := context.WithTimeout(ctx, lastCommitsTimeout)
	defer cancel()
	err = forBatches(want, func(batch []string) error {
		inHead, err := r.inHeadTree(wctx, batch)
		if err != nil || len(inHead) == 0 {
			return err
		}
		return r.lastCommitsBatch(wctx, inHead, want, res)
	})
	if err != nil {
		if ctx.Err() == nil && errors.Is(wctx.Err(), context.DeadlineExceeded) {
			return res, nil // out of time: what was found so far
		}
		return nil, err
	}
	return res, nil
}

// forBatches calls fn with the keys of want in batches whose total length
// fits on one command line.
func forBatches(want map[string][]string, fn func([]string) error) error {
	var batch []string
	size := 0
	for c := range want {
		if size+len(c)+3 > lastCommitsArgBudget && len(batch) > 0 {
			if err := fn(batch); err != nil {
				return err
			}
			batch, size = nil, 0
		}
		batch = append(batch, c)
		size += len(c) + 3
	}
	if len(batch) > 0 {
		return fn(batch)
	}
	return nil
}

// inHeadTree returns the paths of batch that are a file or folder of HEAD's
// tree. `ls-tree` (not recursive) prints the matching entry itself, or for a
// folder possibly its direct children, so a path is present when an output
// name equals it or lies under it.
func (r *Repo) inHeadTree(ctx context.Context, batch []string) ([]string, error) {
	args := append([]string{"--literal-pathspecs", "ls-tree", "-z", "--name-only", "HEAD", "--"}, batch...)
	out, err := r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, name := range splitNul(out) {
		for p := name; p != ""; p = parentOf(p) {
			found[p] = true
		}
	}
	var res []string
	for _, c := range batch {
		if found[c] {
			res = append(res, c)
		}
	}
	return res, nil
}

const lastCommitFormat = "--format=%x1e%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%s"

// lastCommitsBatch walks `git log --name-only HEAD -- batch`, streaming its
// output, and kills the process once every path of batch has its commit.
// Without -z, git prints one name per line and C-quotes names holding
// control characters, quotes or backslashes (core.quotepath=false keeps
// other non-ASCII bytes as they are).
func (r *Repo) lastCommitsBatch(ctx context.Context, batch []string, want map[string][]string, res map[string]vcs.Commit) error {
	left := make(map[string]bool, len(batch))
	for _, c := range batch {
		left[c] = true
	}
	sctx, stop := context.WithCancel(ctx)
	defer stop()
	var cur *vcs.Commit
	var perr error
	onLine := func(line string) {
		if line[0] == 0x1e && onLastCommitRecord != nil {
			onLastCommitRecord()
		}
		if len(left) == 0 || perr != nil {
			return
		}
		if line[0] == 0x1e {
			c, err := parseLastCommitHeader(line[1:])
			if err != nil {
				perr = err
				stop()
				return
			}
			cur = &c
			return
		}
		if cur == nil {
			return
		}
		name := line
		if strings.HasPrefix(name, "\"") {
			if u, err := strconv.Unquote(name); err == nil {
				name = u
			}
		}
		for p := name; p != ""; p = parentOf(p) {
			if left[p] {
				delete(left, p)
				for _, k := range want[p] {
					res[k] = *cur
				}
			}
		}
		if len(left) == 0 {
			stop() // every path resolved: no need to walk older history
		}
	}
	args := append([]string{"--literal-pathspecs", "log", lastCommitFormat, "--name-only",
		"--no-renames", "--no-show-signature", "HEAD", "--"}, batch...)
	rr := r.runner
	rr.Env = append(append([]string{}, rr.Env...), "GIT_OPTIONAL_LOCKS=0")
	err := rr.StreamStdout(sctx, r.root, onLine, withBase(args)...)
	if perr != nil {
		return perr
	}
	if err != nil && ctx.Err() == nil && sctx.Err() != nil {
		return nil // stopped on purpose
	}
	return err
}

func parseLastCommitHeader(head string) (vcs.Commit, error) {
	f := strings.SplitN(head, "\x1f", 7)
	if len(f) != 7 {
		return vcs.Commit{}, apperr.New("log_parse", "fields", len(f))
	}
	t, err := strconv.ParseInt(f[5], 10, 64)
	if err != nil {
		return vcs.Commit{}, apperr.New("log_bad_time", "value", f[5])
	}
	return vcs.Commit{Hash: f[0], ShortHash: f[1], Parents: splitLogList(f[2], " "),
		Author: f[3], Email: f[4], Time: t, Subject: f[6], Refs: []string{}}, nil
}

func cleanExplorerPath(p string) string {
	// '\' is a separator only on Windows; elsewhere it is a legal file-name character.
	if filepath.Separator == '\\' {
		p = strings.ReplaceAll(p, "\\", "/")
	}
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}

func parentOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}
