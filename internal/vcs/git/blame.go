package git

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var (
	_ vcs.Blamer        = (*Repo)(nil)
	_ vcs.FileHistorian = (*Repo)(nil)
)

var zeroHash = strings.Repeat("0", 40)

// blameHeader matches the "<hash> <orig-line> <final-line> [<group-size>]" line that starts each blamed line.
var blameHeader = regexp.MustCompile(`^[0-9a-f]{40} \d+ (\d+)( \d+)?$`)

// Blame annotates path as of rev ("" = the working file, uncommitted lines included).
func (r *Repo) Blame(ctx context.Context, path, rev string) ([]vcs.BlameLine, error) {
	_, rel, err := r.lineTarget(path)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, "\x00\r\n") {
		return nil, apperr.New("invalid_revision", "rev", rev)
	}
	args := []string{"blame", "--porcelain"}
	if rev != "" {
		args = append(args, rev)
	}
	out, err := r.read(ctx, append(args, "--", rel)...)
	if err != nil {
		var ce *execx.CmdError
		if errors.As(err, &ce) && ctx.Err() == nil &&
			(strings.Contains(ce.Stderr, "no such path") || strings.Contains(ce.Stderr, "no such ref") || strings.Contains(ce.Stderr, "unknown revision")) {
			return nil, apperr.New("blame_untracked", "path", rel)
		}
		return nil, err
	}
	return parseBlame(out, rel)
}

// parseBlame parses `git blame --porcelain`: per line a header, the commit's
// metadata (first time the commit appears only), then "\t<text>".
func parseBlame(out []byte, rel string) ([]vcs.BlameLine, error) {
	type meta struct {
		author, summary string
		time            int64
	}
	metas := map[string]*meta{}
	lines := []vcs.BlameLine{}
	var cur string
	var curLine int
	for len(out) > 0 {
		var ln []byte
		if i := bytes.IndexByte(out, '\n'); i >= 0 {
			ln, out = out[:i], out[i+1:]
		} else {
			ln, out = out, nil
		}
		if len(ln) > 0 && ln[0] == '\t' {
			text := ln[1:]
			if bytes.IndexByte(text, 0) >= 0 {
				return nil, apperr.New("blame_binary", "path", rel)
			}
			if !utf8.Valid(text) {
				return nil, apperr.New("blame_not_utf8", "path", rel)
			}
			bl := vcs.BlameLine{Line: curLine, Text: strings.TrimSuffix(string(text), "\r"), Hash: cur}
			if cur == zeroHash {
				bl.Uncommitted = true
			} else if m := metas[cur]; m != nil {
				bl.Author, bl.Time, bl.Summary = m.author, m.time, m.summary
			}
			lines = append(lines, bl)
			continue
		}
		s := string(ln)
		if m := blameHeader.FindStringSubmatch(s); m != nil {
			cur = s[:40]
			curLine, _ = strconv.Atoi(m[1])
			if metas[cur] == nil {
				metas[cur] = &meta{}
			}
			continue
		}
		k, v, _ := strings.Cut(s, " ")
		m := metas[cur]
		if m == nil {
			continue
		}
		switch k {
		case "author":
			m.author = v
		case "author-time":
			m.time, _ = strconv.ParseInt(v, 10, 64)
		case "summary":
			m.summary = v
		}
	}
	return lines, nil
}

// fileLogFormat starts each record with \x1e; with -z the diff entries follow the record's NUL.
const fileLogFormat = "--format=%x1e%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%b"

// FileLog lists the commits that changed path, following renames.
func (r *Repo) FileLog(ctx context.Context, path string, q vcs.LogQuery) ([]vcs.Commit, error) {
	_, rel, err := r.lineTarget(path)
	if err != nil {
		return nil, err
	}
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
	// git's --skip miscounts under --follow (it skips before rename filtering),
	// so fetch Skip+Limit commits and drop the first Skip ourselves.
	out, err := r.read(ctx, "--literal-pathspecs", "log", "--follow", "-z", "-M", "--name-status",
		fileLogFormat, "-n", strconv.Itoa(q.Skip+q.Limit), "HEAD", "--", rel)
	if err != nil {
		return nil, err
	}
	all, err := parseFileLog(out, rel)
	if err != nil {
		return nil, err
	}
	if q.Skip >= len(all) {
		return []vcs.Commit{}, nil
	}
	return all[q.Skip:], nil
}

// parseFileLog parses `log --follow -z --name-status` output. The path a commit
// had is read from its entry; commits without one (merges) keep the path
// tracked so far, which a rename moves to its old name for the older commits.
func parseFileLog(out []byte, rel string) ([]vcs.Commit, error) {
	commits := []vcs.Commit{}
	cur := rel
	for _, rec := range bytes.Split(out, []byte{0x1e}) {
		if len(bytes.TrimSpace(rec)) == 0 {
			continue
		}
		head, entries, _ := bytes.Cut(rec, []byte{0})
		cs, err := parseLog(append(append([]byte{}, head...), 0))
		if err != nil || len(cs) != 1 {
			if err == nil {
				err = apperr.New("log_parse", "fields", 0)
			}
			return nil, err
		}
		c := cs[0]
		c.Path = cur
		parts := strings.Split(strings.TrimLeft(string(entries), "\r\n"), "\x00")
		if len(parts) > 0 && parts[0] != "" {
			switch parts[0][0] {
			case 'R', 'C':
				if len(parts) >= 3 {
					c.Path, c.OldPath = parts[2], parts[1]
					if parts[0][0] == 'R' {
						cur = parts[1]
					}
				}
			default:
				if len(parts) >= 2 {
					c.Path = parts[1]
				}
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}
