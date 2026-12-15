// Package git implements vcs.Repository on top of the git CLI.
package git

import (
	"context"
	"errors"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

var errNotImplemented = errors.New("chưa hỗ trợ")

// Repo is a Git working tree.
type Repo struct {
	root   string
	runner execx.Runner
	queue  *execx.Queue
}

var _ vcs.Repository = (*Repo)(nil)

// NewRunner returns a Runner for the given git binary with the env every git call needs.
func NewRunner(bin string) execx.Runner {
	return execx.Runner{Bin: bin, Env: []string{
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
		"LANGUAGE=C",
	}}
}

// Open returns a Repo for root (the working-tree top level).
func Open(r execx.Runner, root string) *Repo {
	return &Repo{root: root, runner: r, queue: execx.NewQueue()}
}

func (r *Repo) Kind() vcs.Kind { return vcs.KindGit }
func (r *Repo) Root() string   { return r.root }
func (r *Repo) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{Staging: true, Stash: true, Rebase: true}
}

// Close releases the write queue.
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
	err := r.queue.Do(func() error {
		var e error
		out, e = r.runner.Run(ctx, r.root, withBase(args)...)
		return e
	})
	return out, err
}

// writeInput is write with stdin.
func (r *Repo) writeInput(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	var out []byte
	err := r.queue.Do(func() error {
		var e error
		out, e = r.runner.RunInput(ctx, r.root, stdin, withBase(args)...)
		return e
	})
	return out, err
}

// stream runs a long mutating command through the queue, reporting progress lines.
func (r *Repo) stream(ctx context.Context, progress func(string), args ...string) error {
	return r.queue.Do(func() error {
		return r.runner.Stream(ctx, r.root, progress, withBase(args)...)
	})
}
