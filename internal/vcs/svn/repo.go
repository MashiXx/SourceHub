// Package svn implements vcs.Repository on top of the svn CLI (--xml output).
//
// SVN has no index: staging is virtual. The Repo keeps an in-memory set of
// selected paths (Stage adds, Unstage removes) and Commit commits exactly the
// selected changes.
package svn

import (
	"context"
	"os"
	"strings"
	"sync"

	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// cmdRunner is the subset of execx.Runner the Repo uses (replaceable in tests).
type cmdRunner interface {
	Run(ctx context.Context, dir string, args ...string) ([]byte, error)
}

// Repo is an SVN working copy.
type Repo struct {
	root  string
	exec  cmdRunner
	queue *execx.Queue

	mu        sync.Mutex
	selected  map[string]bool // virtual staging: slash-separated paths relative to root
	lastKeys  []string        // changed paths seen by the last Status (for Unstage of a covered path)
	behind    int             // from the last Fetch (check for updates)
	user      string
	pass      string
	commitRev int64 // newest revision committed through this Repo (mixed-revision WC)
	repoURL   string
	log       logCache
}

var (
	_ vcs.Repository       = (*Repo)(nil)
	_ vcs.Resolver         = (*Repo)(nil)
	_ vcs.Cleaner          = (*Repo)(nil)
	_ vcs.CredentialSetter = (*Repo)(nil)
)

// NewRunner returns a Runner for the svn binary with a C locale, so messages
// and error codes are stable English (XML output is always UTF-8).
func NewRunner(bin string) execx.Runner {
	return execx.Runner{Bin: bin, Env: []string{"LC_ALL=C", "LC_MESSAGES=C", "LANGUAGE=C"}}
}

// Open returns a Repo for root (the working-copy root, the folder holding .svn).
func Open(r execx.Runner, root string) *Repo {
	return &Repo{root: root, exec: r, queue: execx.NewQueue(), selected: map[string]bool{}}
}

func (r *Repo) Kind() vcs.Kind { return vcs.KindSVN }
func (r *Repo) Root() string   { return r.root }
func (r *Repo) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{
		Staging: true, VirtualStaging: true,
		Fetch: true, Branches: true, Cleanup: true, Resolve: true,
	}
}

// Close releases the write queue; later writes fail with execx.ErrQueueClosed.
func (r *Repo) Close() { r.queue.Close() }

// SetCredentials stores credentials in memory for network commands. They are
// passed as --username/--password (svn may then cache them in its own,
// DPAPI-protected auth store) and scrubbed from every error. Empty user clears.
func (r *Repo) SetCredentials(user, pass string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.user, r.pass = user, pass
	if user == "" {
		r.pass = ""
	}
}

func (r *Repo) creds() (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.user, r.pass
}

// cmdArgs appends --non-interactive and, for network commands, credentials.
func cmdArgs(network bool, user, pass string, args []string) []string {
	out := append(append([]string{}, args...), "--non-interactive")
	if network && user != "" {
		out = append(out, "--username", user, "--password", pass)
	}
	return out
}

// run executes svn in the WC root. Errors are scrubbed of the password and
// auth/certificate failures become coded errors.
func (r *Repo) run(ctx context.Context, network bool, args ...string) ([]byte, error) {
	user, pass := r.creds()
	out, err := r.exec.Run(ctx, r.root, cmdArgs(network, user, pass, args)...)
	if err != nil {
		err = classify(ctx, scrubber{pass}.err(err), r.urlForErrors())
	}
	return out, err
}

// write runs fn as one job on the repo's queue (no overlapping WC writes).
func (r *Repo) write(ctx context.Context, fn func() error) error {
	return r.queue.DoCtx(ctx, fn)
}

// stdoutStreamer is implemented by execx.Runner: live stdout lines.
type stdoutStreamer interface {
	StreamStdout(ctx context.Context, dir string, onLine func(string), args ...string) error
}

// runProgress runs a long command and reports its stdout lines (svn prints
// progress there) to progress: live when the runner can stream, otherwise
// replayed when the command ends.
func runProgress(ctx context.Context, ex cmdRunner, dir string, progress func(string), args []string) error {
	if s, ok := ex.(stdoutStreamer); ok && progress != nil {
		return s.StreamStdout(ctx, dir, func(l string) {
			if l = strings.TrimSpace(l); l != "" {
				progress(l)
			}
		}, args...)
	}
	out, err := ex.Run(ctx, dir, args...)
	if progress != nil {
		for _, l := range strings.Split(strings.ReplaceAll(string(out), "\r", "\n"), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				progress(l)
			}
		}
	}
	return err
}

func (r *Repo) urlForErrors() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.repoURL
}

// writeTemp writes data to a new temp file and returns its path and a cleanup func.
func writeTemp(pattern string, data []byte) (string, func(), error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", func() {}, err
	}
	name := f.Name()
	cleanup := func() { _ = os.Remove(name) }
	if _, err := f.Write(data); err != nil {
		f.Close()
		cleanup()
		return "", func() {}, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return name, cleanup, nil
}

// targetsFile writes paths (escaped with a trailing "@" so svn never reads a
// peg revision from them) one per line, UTF-8.
func targetsFile(paths []string) (string, func(), error) {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(pegEscape(p))
		b.WriteByte('\n')
	}
	return writeTemp("sourcehub-svn-targets-*.txt", []byte(b.String()))
}

// pegEscape appends "@" so an "@" inside a path is not taken as a peg revision.
func pegEscape(p string) string { return p + "@" }
