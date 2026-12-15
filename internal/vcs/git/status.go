package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"
)

// Owned by Task 3.

// maxPathsPerCall bounds how many paths go on one git command line (Windows limit ~32K chars).
const maxPathsPerCall = 100

// Status returns branch info and the staged/unstaged change lists.
func (r *Repo) Status(ctx context.Context) (vcs.Status, error) {
	out, err := r.read(ctx, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}, err
	}
	return parseStatusV2(out)
}

// Stage adds the given paths (including deletions) to the index.
func (r *Repo) Stage(ctx context.Context, paths []string) error {
	return r.chunked(ctx, paths, "add", "-A", "--")
}

// Unstage removes the given paths from the index, keeping working-tree files.
func (r *Repo) Unstage(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if !r.hasHead(ctx) {
		return r.chunked(ctx, paths, "rm", "--cached", "-r", "-q", "--")
	}
	return r.chunked(ctx, paths, "restore", "--staged", "--")
}

// Discard throws away unstaged working-tree changes. Untracked files are deleted;
// tracked files are restored from the index (so staged parts are kept).
func (r *Repo) Discard(ctx context.Context, changes []vcs.FileChange) error {
	var restore []string
	var remove []string
	for _, c := range changes {
		if c.Kind == vcs.Untracked {
			abs, err := r.insideRoot(c.Path)
			if err != nil {
				return err
			}
			remove = append(remove, abs)
		} else {
			restore = append(restore, c.Path)
		}
	}
	if err := r.chunked(ctx, restore, "restore", "--worktree", "--"); err != nil {
		return err
	}
	if len(remove) == 0 {
		return nil
	}
	return r.queue.Do(func() error {
		for _, abs := range remove {
			if err := os.RemoveAll(abs); err != nil {
				return err
			}
		}
		return nil
	})
}

// insideRoot resolves a repo-relative path and rejects anything that escapes the
// working tree, is the root itself, or points into .git.
func (r *Repo) insideRoot(rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("đường dẫn không hợp lệ: %q", rel)
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
	sub, err := filepath.Rel(root, abs)
	if err != nil || sub == "." || sub == ".." || strings.HasPrefix(sub, ".."+string(filepath.Separator)) || filepath.IsAbs(sub) {
		return "", fmt.Errorf("đường dẫn nằm ngoài repo: %q", rel)
	}
	first := strings.SplitN(filepath.ToSlash(sub), "/", 2)[0]
	if strings.EqualFold(first, ".git") {
		return "", fmt.Errorf("không thể xóa trong .git: %q", rel)
	}
	return abs, nil
}

// hasHead reports whether HEAD resolves to a commit.
func (r *Repo) hasHead(ctx context.Context) bool {
	_, err := r.read(ctx, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// chunked runs `prefix... <paths>` through the write queue in groups of maxPathsPerCall.
func (r *Repo) chunked(ctx context.Context, paths []string, prefix ...string) error {
	for start := 0; start < len(paths); start += maxPathsPerCall {
		end := min(start+maxPathsPerCall, len(paths))
		args := append(append([]string{}, prefix...), paths[start:end]...)
		if _, err := r.write(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

func changeKind(c byte) vcs.ChangeKind {
	switch c {
	case 'A':
		return vcs.Added
	case 'D':
		return vcs.Deleted
	case 'R':
		return vcs.Renamed
	case 'C':
		return vcs.Copied
	case 'T':
		return vcs.TypeChange
	default:
		return vcs.Modified
	}
}

// parseStatusV2 parses `git status --porcelain=v2 --branch -z` output.
func parseStatusV2(out []byte) (vcs.Status, error) {
	st := vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}
	recs := bytes.Split(out, []byte{0})
	var oid string
	for i := 0; i < len(recs); i++ {
		rec := string(recs[i])
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			if err := parseHeader(&st, &oid, rec); err != nil {
				return st, err
			}
		case '1':
			// 1 XY sub mH mI mW hH hI path
			f := strings.SplitN(rec, " ", 9)
			if len(f) != 9 || len(f[1]) != 2 {
				return st, fmt.Errorf("status: bản ghi không hợp lệ: %q", rec)
			}
			addXY(&st, f[1], f[8], "")
		case '2':
			// 2 XY sub mH mI mW hH hI Xscore path \0 origPath
			f := strings.SplitN(rec, " ", 10)
			if len(f) != 10 || len(f[1]) != 2 || i+1 >= len(recs) {
				return st, fmt.Errorf("status: bản ghi không hợp lệ: %q", rec)
			}
			i++
			addXY(&st, f[1], f[9], string(recs[i]))
		case 'u':
			// u XY sub m1 m2 m3 mW h1 h2 h3 path
			f := strings.SplitN(rec, " ", 11)
			if len(f) != 11 {
				return st, fmt.Errorf("status: bản ghi không hợp lệ: %q", rec)
			}
			st.Unstaged = append(st.Unstaged, vcs.FileChange{Path: f[10], Kind: vcs.Conflicted})
		case '?':
			if len(rec) < 3 {
				return st, fmt.Errorf("status: bản ghi không hợp lệ: %q", rec)
			}
			st.Unstaged = append(st.Unstaged, vcs.FileChange{Path: rec[2:], Kind: vcs.Untracked})
		case '!':
			// ignored
		default:
			return st, fmt.Errorf("status: bản ghi không rõ: %q", rec)
		}
	}
	if !st.NoCommits && len(oid) >= 7 {
		st.HeadShort = oid[:7]
	}
	return st, nil
}

func addXY(st *vcs.Status, xy, path, orig string) {
	x, y := xy[0], xy[1]
	if x != '.' {
		c := vcs.FileChange{Path: path, Kind: changeKind(x), Staged: true}
		if x == 'R' || x == 'C' {
			c.OldPath = orig
		}
		st.Staged = append(st.Staged, c)
	}
	if y != '.' {
		c := vcs.FileChange{Path: path, Kind: changeKind(y)}
		if y == 'R' || y == 'C' {
			c.OldPath = orig
		}
		st.Unstaged = append(st.Unstaged, c)
	}
}

func parseHeader(st *vcs.Status, oid *string, rec string) error {
	key, val, _ := strings.Cut(strings.TrimPrefix(rec, "# "), " ")
	switch key {
	case "branch.oid":
		if val == "(initial)" {
			st.NoCommits = true
		} else {
			*oid = val
		}
	case "branch.head":
		if val == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = val
		}
	case "branch.upstream":
		st.Upstream = val
	case "branch.ab":
		a, b, ok := strings.Cut(val, " ")
		if !ok {
			return fmt.Errorf("status: branch.ab không hợp lệ: %q", rec)
		}
		ahead, err1 := strconv.Atoi(strings.TrimPrefix(a, "+"))
		behind, err2 := strconv.Atoi(strings.TrimPrefix(b, "-"))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("status: branch.ab không hợp lệ: %q", rec)
		}
		st.Ahead, st.Behind = ahead, behind
	}
	return nil
}
