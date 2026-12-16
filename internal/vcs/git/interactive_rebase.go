package git

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.InteractiveRebaser = (*Repo)(nil)

// rebaseTmpName is the directory (inside the git dir, so it is per worktree and
// never tracked) holding an interactive rebase's todo and message files. It
// must outlive the first `git rebase` call: reword/squash messages are read by
// `exec` lines that run when the rebase continues after a stop.
const rebaseTmpName = "sourcehub-rebase"

// todoEnv is the environment variable the sequence editor reads the todo path
// from, so no path is ever embedded in a shell command.
const todoEnv = "SOURCEHUB_REBASE_TODO"

func (r *Repo) rebaseTmpDir(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--git-path", rebaseTmpName)
	if err != nil {
		return "", err
	}
	p := filepath.FromSlash(strings.TrimSpace(string(out)))
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.root, p)
	}
	return p, nil
}

// cleanRebaseTmp removes the temporary files once no rebase is stopped.
// Errors are ignored: leftovers are removed by the next interactive rebase.
func (r *Repo) cleanRebaseTmp(ctx context.Context) {
	if op, _, err := r.opState(ctx); err != nil || op != "" {
		return
	}
	if d, err := r.rebaseTmpDir(ctx); err == nil {
		_ = os.RemoveAll(d)
	}
}

// shQuote single-quotes s for sh (a ' becomes '\'').
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// rebaseRange validates base and returns the commits base..HEAD, oldest first.
// Caller holds the queue (or only reads).
func (r *Repo) rebaseRange(ctx context.Context, base string) (string, []vcs.RebaseItem, error) {
	b, err := r.resolveCommit(ctx, base, "ref_not_found", "ref")
	if err != nil {
		return "", nil, err
	}
	if _, err := r.runNow(ctx, nil, "symbolic-ref", "-q", "HEAD"); err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		return "", nil, apperr.New("rebase_detached")
	}
	if _, err := r.runNow(ctx, nil, "merge-base", "--is-ancestor", b, "HEAD"); err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		return "", nil, apperr.New("rebase_base_not_ancestor", "ref", base)
	}
	rng := b + "..HEAD"
	out, err := r.runNow(ctx, nil, "rev-list", "--merges", "-n", "1", rng)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(string(out)) != "" {
		return "", nil, apperr.New("rebase_has_merges")
	}
	out, err = r.runNow(ctx, nil, "log", "--topo-order", "--reverse", "--format=%H%x1f%s%x1f%B%x1e", rng)
	if err != nil {
		return "", nil, err
	}
	var items []vcs.RebaseItem
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.TrimLeft(rec, "\r\n")
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 3)
		if len(f) != 3 {
			return "", nil, apperr.New("log_parse", "fields", len(f))
		}
		items = append(items, vcs.RebaseItem{Hash: f[0], Subject: f[1], Action: "pick", Message: strings.TrimRight(f[2], "\r\n")})
	}
	if len(items) == 0 {
		return "", nil, apperr.New("rebase_nothing")
	}
	return b, items, nil
}

func (r *Repo) RebaseTodo(ctx context.Context, base string) ([]vcs.RebaseItem, error) {
	_, items, err := r.rebaseRange(ctx, base)
	return items, err
}

// validateRebase checks items against the commits now in the range (stale
// lists are refused) and the rules git would otherwise fail on half-way.
func validateRebase(current, items []vcs.RebaseItem) error {
	if len(items) != len(current) {
		return apperr.New("rebase_changed")
	}
	known := make(map[string]bool, len(current))
	for _, c := range current {
		known[c.Hash] = true
	}
	for _, it := range items {
		switch it.Action {
		case "pick", "reword", "squash", "fixup", "drop", "edit":
		default:
			return apperr.New("rebase_bad_action", "action", it.Action)
		}
		if !known[it.Hash] {
			return apperr.New("rebase_changed")
		}
		delete(known, it.Hash) // a hash listed twice finds nothing the second time
	}
	kept := false
	for _, it := range items {
		switch it.Action {
		case "drop":
		case "squash", "fixup":
			if !kept {
				return apperr.New("rebase_squash_first")
			}
		default:
			kept = true
		}
		if it.Action == "reword" && strings.TrimSpace(it.Message) == "" {
			return apperr.New("rebase_empty_message", "hash", it.Hash)
		}
	}
	return nil
}

func (r *Repo) RunInteractiveRebase(ctx context.Context, base string, items []vcs.RebaseItem) error {
	return r.queue.DoCtx(ctx, func() error {
		if err := r.idle(ctx); err != nil {
			return err
		}
		b, current, err := r.rebaseRange(ctx, base)
		if err != nil {
			return err
		}
		if err := validateRebase(current, items); err != nil {
			return err
		}
		dir, err := r.rebaseTmpDir(ctx)
		if err != nil {
			return err
		}
		_ = os.RemoveAll(dir) // leftovers of a rebase that ended outside the app
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		todo, err := r.writeRebaseFiles(dir, items)
		if err != nil {
			_ = os.RemoveAll(dir)
			return err
		}

		rr := r.runner
		rr.Env = append(append([]string{}, rr.Env...),
			"GIT_EDITOR=:", "GIT_MERGE_AUTOEDIT=no",
			// The environment beats `sequence.editor` / the user's own setting.
			// sh expands "$todoEnv"; git appends its todo file as "$@".
			"GIT_SEQUENCE_EDITOR=cp \"$"+todoEnv+"\"",
			todoEnv+"="+filepath.ToSlash(todo))
		_, err = rr.RunInput(ctx, r.root, nil, withBase([]string{"rebase", "-i", "--no-autosquash", b})...)
		if err != nil {
			err = r.stopped(ctx, err, "rebase_dirty")
		}
		r.cleanRebaseTmp(ctx)
		return err
	})
}

// writeRebaseFiles writes the todo list and one message file per reword/squash
// message into dir (messages go through files, never argv) and returns the
// todo path. Reword is `pick` + an amend of the picked commit; a squash with a
// custom message is `fixup` + an amend with the final message.
func (r *Repo) writeRebaseFiles(dir string, items []vcs.RebaseItem) (string, error) {
	var sb strings.Builder
	n := 0
	amend := func(msg string) error {
		n++
		p := filepath.Join(dir, "msg"+strconv.Itoa(n)+".txt")
		if err := os.WriteFile(p, []byte(strings.TrimRight(msg, "\r\n")+"\n"), 0o600); err != nil {
			return err
		}
		sb.WriteString("exec git commit --amend --allow-empty -q -F " + shQuote(filepath.ToSlash(p)) + "\n")
		return nil
	}
	for _, it := range items {
		switch {
		case it.Action == "reword":
			sb.WriteString("pick " + it.Hash + "\n")
			if err := amend(it.Message); err != nil {
				return "", err
			}
		case it.Action == "squash" && strings.TrimSpace(it.Message) != "":
			sb.WriteString("fixup " + it.Hash + "\n")
			if err := amend(it.Message); err != nil {
				return "", err
			}
		default:
			sb.WriteString(it.Action + " " + it.Hash + "\n")
		}
	}
	todo := filepath.Join(dir, "todo.txt")
	return todo, os.WriteFile(todo, []byte(sb.String()), 0o600)
}
