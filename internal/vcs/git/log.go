package git

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"
)

const defaultLogLimit = 500

const logFormat = "--format=%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%b"

// Log returns one page of history from HEAD, newest first. A repo with no commits yields an empty slice.
func (r *Repo) Log(ctx context.Context, q vcs.LogQuery) ([]vcs.Commit, error) {
	ok, err := r.headCommitExists(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []vcs.Commit{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultLogLimit
	}
	skip := q.Skip
	if skip < 0 {
		skip = 0
	}
	out, err := r.read(ctx, "log", "-z", logFormat,
		"--skip="+strconv.Itoa(skip), "-n", strconv.Itoa(limit), "HEAD", "--")
	if err != nil {
		return nil, err
	}
	return parseLog(out)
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
			return nil, fmt.Errorf("không đọc được lịch sử commit (%d trường)", len(f))
		}
		t, err := strconv.ParseInt(f[5], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("thời gian commit không hợp lệ: %q", f[5])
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
		return nil, fmt.Errorf("không tìm thấy commit %s", hash)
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
