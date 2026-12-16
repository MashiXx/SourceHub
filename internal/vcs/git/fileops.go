package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/vcs"
)

var (
	_ vcs.FileOps = (*Repo)(nil)
	_ vcs.Ignorer = (*Repo)(nil)
)

// Add stages paths (new files included).
func (r *Repo) Add(ctx context.Context, paths []string) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.Stage(ctx, keys)
}

// Remove runs `git rm -r -f` (with --cached the files stay on disk). -f lets
// it delete files with local or staged changes: the UI has asked already.
func (r *Repo) Remove(ctx context.Context, paths []string, keepLocal bool) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	cmd := []string{"rm", "-r", "-f", "-q"}
	if keepLocal {
		cmd = append(cmd, "--cached")
	}
	_, err = r.writeInput(ctx, nulJoin(keys), pathspecArgs(cmd...)...)
	return err
}

// Move renames from to to with `git mv` (the target's folder is created). An
// untracked path is renamed on disk only.
func (r *Repo) Move(ctx context.Context, from, to string) error {
	fromRel, toRel, err := vcs.CheckMove(r.root, from, to, isGitDir)
	if err != nil {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		dst := filepath.Join(r.root, filepath.FromSlash(toRel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		tracked := true
		if _, err := r.runNow(ctx, nil, "--literal-pathspecs", "ls-files", "--error-unmatch", "-z", "--", fromRel); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			tracked = false
		}
		if !tracked {
			return os.Rename(filepath.Join(r.root, filepath.FromSlash(fromRel)), dst)
		}
		_, err := r.runNow(ctx, nil, "--literal-pathspecs", "mv", "--", fromRel, toRel)
		return err
	})
}

// Ignore appends one anchored line per path to the root .gitignore (see
// ignoreLine); lines already present are skipped. A directory gets a trailing
// "/". The file is created when missing and always ends with a newline.
func (r *Repo) Ignore(ctx context.Context, paths []string) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.queue.DoCtx(ctx, func() error {
		file := filepath.Join(r.root, ".gitignore")
		old, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		text := string(old)
		nl := "\n"
		if strings.Contains(text, "\r\n") {
			nl = "\r\n"
		}
		have := map[string]bool{}
		for _, l := range strings.Split(text, "\n") {
			have[strings.TrimRight(l, "\r")] = true
		}
		var add strings.Builder
		for _, k := range keys {
			isDir := false
			if fi, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(k))); err == nil && fi.IsDir() {
				isDir = true
			}
			line := ignoreLine(k, isDir)
			if have[line] {
				continue
			}
			have[line] = true
			add.WriteString(line + nl)
		}
		if add.Len() == 0 {
			return nil
		}
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += nl // guard: the last line had no newline
		}
		return os.WriteFile(file, []byte(text+add.String()), 0o644)
	})
}

// ignoreLine is the .gitignore line that ignores exactly rel (slash-separated):
// anchored with a leading "/", with glob characters, a leading "#" or "!" and
// trailing spaces escaped by a backslash, and a trailing "/" for a directory.
func ignoreLine(rel string, isDir bool) string {
	var b strings.Builder
	b.WriteByte('/')
	for _, c := range rel {
		switch c {
		case '*', '?', '[', ']', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	s := b.String()
	// "/" is first, so a leading "#" or "!" is never special; trailing spaces are.
	trimmed := strings.TrimRight(s, " ")
	if n := len(s) - len(trimmed); n > 0 {
		s = trimmed + strings.Repeat(`\ `, n)
	}
	if isDir {
		s += "/"
	}
	return s
}

func isGitDir(name string) bool { return strings.EqualFold(name, ".git") }

// keys validates paths and returns their clean root-relative keys.
func (r *Repo) keys(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	root, err := filepath.Abs(r.root)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		abs, err := r.insideRoot(p)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, err
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, nil
}
