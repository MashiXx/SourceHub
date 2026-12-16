// Package git implements vcs.Repository on top of the git CLI.
package git

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
)

var errNotImplemented = apperr.New("not_implemented")

// Repo is a Git working tree.
type Repo struct {
	root   string
	runner execx.Runner
	queue  *execx.Queue

	opMu        sync.Mutex
	opPathCache map[string]string // see opPaths
}

var (
	_ vcs.Repository        = (*Repo)(nil)
	_ vcs.Explorer          = (*Repo)(nil)
	_ vcs.ExplorerHistorian = (*Repo)(nil)
)

// sshCommand makes ssh fail fast instead of waiting on a prompt nobody can
// see (passphrase, unknown host key); new host keys are accepted, changed ones rejected.
const sshCommand = "ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new"

// NewRunner returns a Runner for the given git binary with the env every git call needs.
// GIT_SSH_COMMAND (batch-mode ssh, so a hidden prompt can never hang) is only
// set when the user has not chosen an ssh via GIT_SSH_COMMAND, GIT_SSH or a
// global/system core.sshCommand (the env var would override that setting).
func NewRunner(bin string) execx.Runner {
	env := []string{
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
		"LANGUAGE=C",
	}
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" && !userSSHCommand(bin) {
		env = append(env, "GIT_SSH_COMMAND="+sshCommand)
	}
	return execx.Runner{Bin: bin, Env: env}
}

// Open returns a Repo for root (the working-tree top level).
func Open(r execx.Runner, root string) *Repo {
	return &Repo{root: root, runner: r, queue: execx.NewQueue()}
}

func (r *Repo) Kind() vcs.Kind { return vcs.KindGit }
func (r *Repo) Root() string   { return r.root }
func (r *Repo) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, Stash: true, Rebase: true,
		Amend: true, Push: true, Fetch: true, Branches: true, BranchOps: true, Tags: true, LineStaging: true,
		HistoryEdit: true, InteractiveRebase: true, Conflicts3: true, Blame: true, FileHistory: true,
		FileOps: true, Ignore: true,
		Submodules: true, Worktrees: true, LFS: true, Remotes: true,
		Explorer: true, ExplorerLastCommits: true}
}

// Close releases the write queue; later writes fail with execx.ErrQueueClosed.
func (r *Repo) Close() { r.queue.Close() }

var baseArgs = []string{"-c", "core.quotepath=false", "-c", "color.ui=false"}

func withBase(args []string) []string {
	return append(append([]string{}, baseArgs...), args...)
}

// read runs a read-only git command (no optional locks).
func (r *Repo) read(ctx context.Context, args ...string) ([]byte, error) {
	rr := r.runner
	rr.Env = append(append([]string{}, rr.Env...), "GIT_OPTIONAL_LOCKS=0")
	return rr.Run(ctx, r.root, withBase(args)...)
}

// write runs a mutating git command through the repo's queue.
func (r *Repo) write(ctx context.Context, args ...string) ([]byte, error) {
	var out []byte
	err := r.queue.DoCtx(ctx, func() error {
		var e error
		out, e = r.runner.Run(ctx, r.root, withBase(args)...)
		return e
	})
	return out, err
}

// writeInput is write with stdin.
func (r *Repo) writeInput(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	var out []byte
	err := r.queue.DoCtx(ctx, func() error {
		var e error
		out, e = r.runner.RunInput(ctx, r.root, stdin, withBase(args)...)
		return e
	})
	return out, err
}

// stream runs a long mutating command through the queue, reporting progress lines.
func (r *Repo) stream(ctx context.Context, progress func(string), args ...string) error {
	return r.queue.DoCtx(ctx, func() error {
		return r.runner.Stream(ctx, r.root, progress, withBase(args)...)
	})
}

// runNow runs a mutating git command (stdin may be nil) without going through
// the queue: the caller must already be inside a queue job.
func (r *Repo) runNow(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	return r.runner.RunInput(ctx, r.root, stdin, withBase(args)...)
}

// streamNow is stream for a caller already inside a queue job.
func (r *Repo) streamNow(ctx context.Context, progress func(string), args ...string) error {
	return r.runner.Stream(ctx, r.root, progress, withBase(args)...)
}

// userSSHCommand reports whether core.sshCommand is set in global/system config.
// Replaceable in tests.
var userSSHCommand = func(bin string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := execx.Runner{Bin: bin}.Run(ctx, "", "config", "--get", "core.sshCommand")
	return err == nil && strings.TrimSpace(string(out)) != ""
}
