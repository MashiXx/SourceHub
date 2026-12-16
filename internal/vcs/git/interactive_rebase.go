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
// never tracked) holding an interactive rebase's todo, message editor script and
// message files. It must outlive the first `git rebase` call: the editor runs
// again when the rebase continues after a stop. A `binding` file ties it to
// that one rebase (see boundRebaseEnv), so a leftover can never leak into a
// later rebase.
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
		orig := make(map[string]string, len(current))
		for _, c := range current {
			orig[c.Hash] = c.Message
		}
		todo, err := writeRebaseFiles(dir, items, orig)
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
			startErr := err
			err = r.stopped(ctx, err, "rebase_dirty")
			if err == nil {
				r.bindRebaseTmp(ctx, dir)
				// Stopped right after making a reword/squash commit: a hook (commit-msg…)
				// refused the message. Say why instead of a bare "rebase stopped".
				if r.hookStop(ctx) {
					err = apperr.Wrap("rebase_hook_failed", startErr)
				}
			}
		} else {
			r.bindRebaseTmp(ctx, dir)
		}
		r.cleanRebaseTmp(ctx)
		return err
	})
}

// rebaseIdentity names the rebase in progress (its original HEAD and onto), "" when none.
func (r *Repo) rebaseIdentity(ctx context.Context) string {
	p, err := r.opPaths(ctx)
	if err != nil {
		return ""
	}
	d := p["rebase-merge"]
	oh, onto := readTrim(filepath.Join(d, "orig-head")), readTrim(filepath.Join(d, "onto"))
	if oh == "" || onto == "" {
		return ""
	}
	return oh + " " + onto
}

// bindRebaseTmp ties dir to the rebase now in progress (nothing when it already ended).
func (r *Repo) bindRebaseTmp(ctx context.Context, dir string) {
	if id := r.rebaseIdentity(ctx); id != "" {
		_ = os.WriteFile(filepath.Join(dir, "binding"), []byte(id+"\n"), 0o600)
	}
}

// boundRebaseEnv is the message-editor environment for Continue/Skip, only while
// the interactive rebase this app started is the one in progress. A folder left by
// a rebase that ended elsewhere (terminal abort, crash) is deleted and never used.
func (r *Repo) boundRebaseEnv(ctx context.Context) []string {
	d, err := r.rebaseTmpDir(ctx)
	if err != nil || !exists(filepath.Join(d, "editor.sh")) {
		return nil
	}
	if op, _, err := r.opState(ctx); err == nil && op == opRebase {
		if want := readTrim(filepath.Join(d, "binding")); want != "" && want == r.rebaseIdentity(ctx) {
			return rebaseEditorEnv(d)
		}
	}
	_ = os.RemoveAll(d)
	return nil
}

// lastDone returns the command and hash of the last started todo item.
func (r *Repo) lastDone(ctx context.Context) (cmd, hash string) {
	p, err := r.opPaths(ctx)
	if err != nil {
		return "", ""
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(readTrim(filepath.Join(p["rebase-merge"], "done")), "\r", "")), "\n")
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 2 {
		return "", ""
	}
	return f[0], f[1]
}

// commitIdentity is a commit's author ident, author date and message: what git copies
// from the original commit when it picks it.
func (r *Repo) commitIdentity(ctx context.Context, rev string) (string, error) {
	out, err := r.runNow(ctx, nil, "log", "-1", "--date=raw", "--format=%an%x00%ae%x00%ad%x00%B", rev)
	return strings.TrimSpace(string(out)), err
}

// hookStop: the rebase stopped right after picking a reword item without conflicts, i.e.
// a hook (commit-msg…) refused the new message and the commit still carries the OLD one.
// git leaves no reliable marker for this: the `amend` file exists only when the pick was a
// fast-forward (HEAD is still the original commit), not after earlier items changed.
// So it is detected by the state itself: last started item is `reword`, no unmerged
// paths, and HEAD has the original commit's author, author date AND message (a new commit
// that is a plain copy of it). A conflict resolved to exactly HEAD's content is not
// matched, because HEAD is then the previous commit (different message/author/date), and
// "index == HEAD" is deliberately not used. Only reword is checked: git does not run
// commit-msg for squash/fixup, and a squash stopped on conflicts also writes `amend`.
func (r *Repo) hookStop(ctx context.Context) bool {
	cmd, h := r.lastDone(ctx)
	if (cmd != "reword" && cmd != "r") || h == "" {
		return false
	}
	if n, err := r.countConflicts(ctx); err != nil || n > 0 {
		return false
	}
	orig, err := r.resolveCommit(ctx, h, "commit_not_found", "hash")
	if err != nil {
		return false
	}
	want, err1 := r.commitIdentity(ctx, orig)
	got, err2 := r.commitIdentity(ctx, "HEAD")
	return err1 == nil && err2 == nil && want == got
}

// applyPendingMessage runs before Continue of a hook-failed reword stop: git
// made the commit with its default message and will not reopen the editor, so the
// message from the dialog is applied with `commit --amend` (hooks run again; a
// failure is returned, not swallowed).
func (r *Repo) applyPendingMessage(ctx context.Context) error {
	if !r.hookStop(ctx) || r.boundRebaseEnv(ctx) == nil {
		return nil
	}
	d, err := r.rebaseTmpDir(ctx)
	if err != nil {
		return nil
	}
	_, h := r.lastDone(ctx)
	msgs, _ := filepath.Glob(filepath.Join(d, "*.msg"))
	for _, m := range msgs {
		if h == "" || !strings.HasPrefix(strings.TrimSuffix(filepath.Base(m), ".msg"), h) {
			continue
		}
		want, err := os.ReadFile(m)
		if err != nil {
			return err
		}
		// hookStop guarantees HEAD still has the original message, so a message the
		// user amended by hand is never overwritten. Same cleanup as the editor path
		// (--cleanup=strip: `#` lines are removed, as git does for edited messages).
		if strings.TrimSpace(string(want)) == "" {
			return nil
		}
		if _, err := r.runNow(ctx, nil, "commit", "--amend", "--allow-empty", "-q", "--cleanup=strip", "-F", m); err != nil {
			return apperr.Wrap("rebase_hook_failed", err)
		}
		return nil
	}
	return nil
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
func writeRebaseFiles(dir string, items []vcs.RebaseItem, original map[string]string) (string, error) {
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
	isFold := func(a string) bool { return a == "squash" || a == "fixup" }
	for i := 0; i < len(kept); {
		head := kept[i]
		j := i + 1
		for j < len(kept) && isFold(kept[j].Action) {
			j++
		}
		chain := kept[i+1 : j]
		hasSquash, custom := false, ""
		for _, f := range chain {
			if f.Action == "squash" {
				hasSquash = true
				if strings.TrimSpace(f.Message) != "" {
					custom = f.Message // the last custom message wins
				}
			}
		}
		switch {
		case !hasSquash:
			// No squash: git opens the editor only for the reworded head (fixups
			// keep the message as is).
			if head.Action == "reword" {
				if err := write(head.Hash, head.Message); err != nil {
					return "", err
				}
			}
		case custom != "":
			if err := write(chain[len(chain)-1].Hash, custom); err != nil {
				return "", err
			}
		case head.Action == "reword":
			// The editor opens at the end of the chain with git's combined message;
			// rebuild it from the new head message plus the squashed messages.
			msg := strings.TrimRight(head.Message, "\r\n")
			for _, f := range chain {
				if f.Action == "squash" {
					msg += "\n\n" + strings.TrimRight(original[f.Hash], "\r\n")
				}
			}
			if err := write(chain[len(chain)-1].Hash, msg); err != nil {
				return "", err
			}
		}
		i = j
	}
	if err := os.WriteFile(filepath.Join(dir, "editor.sh"), []byte(editorScript), 0o700); err != nil {
		return "", err
	}
	todo := filepath.Join(dir, "todo.txt")
	return todo, os.WriteFile(todo, []byte(sb.String()), 0o600)
}
