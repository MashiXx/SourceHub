package git

import (
	"context"
	"os"
	"path/filepath"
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
		// Refuse a dirty tree ourselves: rebase.autoStash=true in the user's config
		// would otherwise stash and re-apply silently (see the decision in the log).
		out, err := r.runNow(ctx, nil, "status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(out)) != "" {
			return apperr.New("rebase_dirty")
		}
		dir, err := r.rebaseTmpDir(ctx)
		if err != nil {
			return err
		}
		_ = os.RemoveAll(dir) // leftovers of a rebase that ended outside the app
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		todo, err := writeRebaseFiles(dir, items)
		if err != nil {
			_ = os.RemoveAll(dir)
			return err
		}

		rr := r.runner
		rr.Env = append(append([]string{}, rr.Env...), "GIT_MERGE_AUTOEDIT=no",
			// The environment beats `sequence.editor` / the user's own setting.
			// sh expands "$todoEnv"; git appends its todo file as "$@".
			"GIT_SEQUENCE_EDITOR=cp \"$"+todoEnv+"\"",
			todoEnv+"="+filepath.ToSlash(todo))
		rr.Env = append(rr.Env, rebaseEditorEnv(dir)...)
		_, err = rr.RunInput(ctx, r.root, nil, withBase([]string{
			"-c", "rebase.autoStash=false", "-c", "rebase.updateRefs=false",
			"rebase", "-i", "--no-autosquash", b})...)
		if err != nil {
			err = r.stopped(ctx, err, "rebase_dirty")
		}
		r.cleanRebaseTmp(ctx)
		return err
	})
}

// editorEnv names the variables the message editor reads.
const (
	editorScriptEnv = "SOURCEHUB_REBASE_EDITOR"
	editorDirEnv    = "SOURCEHUB_REBASE_DIR"
)

// editorScript is the GIT_EDITOR of an interactive rebase. git passes the message
// file; the script finds the commit being processed (the last line of the
// rebase's `done` list: reword, or the last squash/fixup of a chain) and, when
// the dialog gave that commit a message (<full hash>.msg), copies it over. Any
// other message stays git's default. Because it is keyed on the commit, a Skip
// of a conflicted commit can never put its message on another commit.
const editorScript = `#!/bin/sh
f="$1"
dn=$(git rev-parse --git-path rebase-merge/done 2>/dev/null) || exit 0
[ -f "$dn" ] || exit 0
h=$(tail -n 1 "$dn" | cut -d' ' -f2 | tr -d '\r')
[ -n "$h" ] || exit 0
for m in "$` + editorDirEnv + `"/*.msg; do
  [ -f "$m" ] || continue
  b=$(basename "$m" .msg)
  case "$b" in
    "$h"*) cat "$m" > "$f"; exit 0 ;;
  esac
done
exit 0
`

// rebaseEditorEnv is the environment that makes git use the message editor.
func rebaseEditorEnv(dir string) []string {
	return []string{
		"GIT_EDITOR=sh \"$" + editorScriptEnv + "\"",
		editorScriptEnv + "=" + filepath.ToSlash(filepath.Join(dir, "editor.sh")),
		editorDirEnv + "=" + filepath.ToSlash(dir),
	}
}

// writeRebaseFiles writes the todo list, the message editor script and one
// <full hash>.msg per commit whose message the editor must set (messages go
// through files, never argv); it returns the todo path. reword/squash/fixup are
// git's own actions, so hooks and skip/continue behave as in plain git. A
// message is keyed on the commit at which git opens the editor: the reworded
// commit, or the last squash/fixup of a chain (a custom squash message wins over
// the chain head's reword message). Dropped commits are listed last so they
// cannot split a squash chain.
func writeRebaseFiles(dir string, items []vcs.RebaseItem) (string, error) {
	var sb, drops strings.Builder
	var kept []vcs.RebaseItem
	for _, it := range items {
		if it.Action == "drop" {
			drops.WriteString("drop " + it.Hash + "\n")
			continue
		}
		kept = append(kept, it)
		sb.WriteString(it.Action + " " + it.Hash + "\n")
	}
	sb.WriteString(drops.String())
	write := func(hash, msg string) error {
		return os.WriteFile(filepath.Join(dir, hash+".msg"), []byte(strings.TrimRight(msg, "\r\n")+"\n"), 0o600)
	}
	chain := ""
	for i, it := range kept {
		chainItem := it.Action == "squash" || it.Action == "fixup"
		if !chainItem {
			chain = ""
			if it.Action == "reword" {
				chain = it.Message
			}
		} else if it.Action == "squash" && strings.TrimSpace(it.Message) != "" {
			chain = it.Message
		}
		endsChain := i+1 >= len(kept) || (kept[i+1].Action != "squash" && kept[i+1].Action != "fixup")
		if endsChain && strings.TrimSpace(chain) != "" {
			if err := write(it.Hash, chain); err != nil {
				return "", err
			}
		}
		if endsChain {
			chain = ""
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "editor.sh"), []byte(editorScript), 0o700); err != nil {
		return "", err
	}
	todo := filepath.Join(dir, "todo.txt")
	return todo, os.WriteFile(todo, []byte(sb.String()), 0o600)
}
