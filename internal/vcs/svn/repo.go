// Package svn implements vcs.Repository on top of the svn CLI (--xml output).
//
// SVN has no index: staging is virtual. The Repo keeps an in-memory set of
// selected paths (Stage adds, Unstage removes) and Commit commits exactly the
// selected changes.
package svn

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// cmdRunner is the subset of execx.Runner the Repo uses (replaceable in tests).
type cmdRunner interface {
	Run(ctx context.Context, dir string, args ...string) ([]byte, error)
	RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error)
}

// Repo is an SVN working copy.
type Repo struct {
	root  string
	bin   string // svn binary (its version decides how a password is passed)
	exec  cmdRunner
	queue *execx.Queue

	// selLock serializes selection changes (Stage/Unstage) with a running
	// Commit: Commit holds it for its whole queue job, so the selection it
	// snapshots is exactly the one it clears afterwards.
	selLock chan struct{}
	// expandBudget caps how many files of unversioned directories Status lists
	// one by one (maxUntrackedExpand; smaller in tests).
	expandBudget int

	pwOnce  sync.Once
	pwStdin bool // svn ≥ 1.10: password via --password-from-stdin

	mu       sync.Mutex
	selected map[string]uint64 // virtual staging: slash-separated path → version (selGen when marked)
	selGen   uint64            // selection generation: bumped by every selection change
	wcGen    uint64            // repo-state generation: bumped when a WC write job starts and ends
	wcActive int               // WC write jobs running (see write)
	behind   int               // from the last Fetch (check for updates)
	// remoteLocks: repository locks (path → owner) of items this working copy
	// does not hold the token of, as the last Fetch (`status -u`) saw them.
	remoteLocks map[string]string
	user        string
	pass        string
	commitRev   int64 // newest revision committed through this Repo (mixed-revision WC)
	repoURL     string
	log         logCache
	// beforePrune, when set (tests only), runs in Status after the snapshot
	// and before the selection-prune decision.
	beforePrune func()
	logGen      uint64 // bumped whenever the log cache is reset (stale Log results are not stored)
}

var (
	_ vcs.Repository       = (*Repo)(nil)
	_ vcs.Resolver         = (*Repo)(nil)
	_ vcs.Cleaner          = (*Repo)(nil)
	_ vcs.CredentialSetter = (*Repo)(nil)
	_ vcs.SVNBrancher      = (*Repo)(nil)
	_ vcs.SVNMerger        = (*Repo)(nil)
	_ vcs.Locker           = (*Repo)(nil)
	_ vcs.Changelister     = (*Repo)(nil)
	_ vcs.PropertyEditor   = (*Repo)(nil)
	_ vcs.Ignorer          = (*Repo)(nil)
	_ vcs.Explorer         = (*Repo)(nil)
)

// NewRunner returns a Runner for the svn binary whose messages are stable
// English (LC_MESSAGES=C) so error codes parse the same everywhere. XML output
// is always UTF-8. On macOS/Linux svn converts paths and messages through the
// locale's character set, so LC_CTYPE must be UTF-8 there: with LC_ALL=C any
// non-ASCII file name fails with E000022 (an app started from Finder has no
// LANG at all). Windows svn uses the wide-char APIs and ignores it.
func NewRunner(bin string) execx.Runner {
	return execx.Runner{Bin: bin, Unset: svnUnsetEnv, Env: svnLocaleEnv}
}

// Open returns a Repo for root (the working-copy root, the folder holding .svn).
func Open(r execx.Runner, root string) *Repo {
	return &Repo{
		root: root, bin: r.Bin, exec: r, queue: execx.NewQueue(),
		selLock: make(chan struct{}, 1), expandBudget: maxUntrackedExpand,
		selected: map[string]uint64{},
	}
}

func (r *Repo) Kind() vcs.Kind { return vcs.KindSVN }
func (r *Repo) Root() string   { return r.root }
func (r *Repo) Capabilities() vcs.Capabilities {
	return vcs.Capabilities{
		Staging: true, VirtualStaging: true,
		Fetch: true, Branches: true, Cleanup: true, Resolve: true, Conflicts3: true, Blame: true, FileHistory: true,
		FileOps: true, UpdateToRev: true, Ignore: true,
		SVNBranch: true, SVNMerge: true, Locks: true, Changelists: true, Properties: true, RepoBrowser: true,
		Explorer: true,
	}
}

// Close releases the write queue (later writes fail with
// execx.ErrQueueClosed) and forgets the session credentials.
func (r *Repo) Close() {
	r.queue.Close()
	r.SetCredentials("", "")
}

// SetCredentials stores credentials in memory for network commands until
// Close (session-scoped). The user name is passed as --username; the password
// on stdin (--password-from-stdin, svn ≥ 1.10), or — only for svn 1.8/1.9 —
// as --password, where other local processes could read it from the command
// line. svn may cache them in its own DPAPI-protected auth store. They are
// scrubbed from every error. Empty user clears.
func (r *Repo) SetCredentials(user, pass string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.user, r.pass = user, pass
	if user == "" {
		r.pass = ""
	}
}

// credentials for one command.
type credentials struct {
	user, pass string
	stdin      bool // pass the password on stdin (svn ≥ 1.10)
}

func (r *Repo) creds() credentials {
	r.mu.Lock()
	c := credentials{user: r.user, pass: r.pass}
	r.mu.Unlock()
	if c.user != "" {
		c.stdin = r.passwordViaStdin()
	}
	return c
}

// PasswordViaStdin reports whether a password set with SetCredentials is
// passed to svn on stdin (svn ≥ 1.10, see StdinPasswordSupported). When false
// (svn 1.8/1.9 or an unknown version) it goes into the process arguments
// (--password), visible to other local processes: callers should warn the
// user before submitting a password.
func (r *Repo) PasswordViaStdin() bool { return r.passwordViaStdin() }

// passwordViaStdin reports (once per Repo) whether this svn supports
// --password-from-stdin.
func (r *Repo) passwordViaStdin() bool {
	r.pwOnce.Do(func() { r.pwStdin = stdinPasswordOK(r.bin) })
	return r.pwStdin
}

// cmdArgs appends --non-interactive and, for network commands, credentials.
// With c.stdin the password goes to the returned stdin, never into args.
func cmdArgs(network bool, c credentials, args []string) ([]string, []byte) {
	out := append(append([]string{}, args...), "--non-interactive")
	if !network || c.user == "" {
		return out, nil
	}
	out = append(out, "--username", c.user)
	if c.stdin {
		return append(out, "--password-from-stdin"), []byte(c.pass + "\n")
	}
	return append(out, "--password", c.pass), nil
}

// run executes svn in the WC root. Errors are scrubbed of the password and
// auth/certificate failures become coded errors.
func (r *Repo) run(ctx context.Context, network bool, args ...string) ([]byte, error) {
	c := r.creds()
	full, stdin := cmdArgs(network, c, args)
	out, err := r.exec.RunInput(ctx, r.root, stdin, full...)
	if err != nil {
		err = classify(ctx, scrubber{c.pass}.err(err), r.urlForErrors())
	}
	return out, err
}

// lockSelection takes selLock (see Repo), or fails when ctx ends first.
func (r *Repo) lockSelection(ctx context.Context) error {
	select {
	case r.selLock <- struct{}{}:
		return nil
	case <-ctx.Done():
		code := "canceled"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "timeout"
		}
		e := apperr.New(code)
		e.Err = ctx.Err()
		return e
	}
}

func (r *Repo) unlockSelection() { <-r.selLock }

// write runs fn as one job on the repo's queue (no overlapping WC writes).
// The repo-state generation is bumped when fn starts and when it ends, so a
// Status snapshot that overlapped it never prunes the selection.
func (r *Repo) write(ctx context.Context, fn func() error) error {
	return r.queue.DoCtx(ctx, func() error {
		r.mu.Lock()
		r.wcGen++
		r.wcActive++
		r.mu.Unlock()
		defer func() {
			r.mu.Lock()
			r.wcGen++
			r.wcActive--
			r.mu.Unlock()
		}()
		return fn()
	})
}

// stdoutStreamer is implemented by execx.Runner: live stdout lines.
type stdoutStreamer interface {
	StreamStdoutInput(ctx context.Context, dir string, stdin []byte, onLine func(string), args ...string) error
}

// runProgress runs a long command and reports its stdout lines (svn prints
// progress there) to progress: live when the runner can stream, otherwise
// replayed when the command ends.
func runProgress(ctx context.Context, ex cmdRunner, dir string, stdin []byte, progress func(string), args []string) error {
	if s, ok := ex.(stdoutStreamer); ok && progress != nil {
		return s.StreamStdoutInput(ctx, dir, stdin, func(l string) {
			if l = strings.TrimSpace(l); l != "" {
				progress(l)
			}
		}, args...)
	}
	out, err := ex.RunInput(ctx, dir, stdin, args...)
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

// localArg turns a WC-relative path into one command-line target that svn can
// neither read as an option (a file named "-r" or "--force") nor split at an
// "@" as a peg revision: "./" prefix plus a trailing "@".
func localArg(rel string) string { return pegEscape("./" + rel) }

var svnUnsetEnv, svnLocaleEnv = svnLocale(runtime.GOOS)

// svnLocale returns the inherited variables to drop and the locale to set.
func svnLocale(goos string) (unset, env []string) {
	switch goos {
	case "windows":
		return nil, []string{"LC_ALL=C", "LC_MESSAGES=C", "LANGUAGE=C"}
	case "darwin":
		// macOS has no C.UTF-8; en_US.UTF-8 always exists.
		return []string{"LC_ALL"}, []string{"LC_CTYPE=en_US.UTF-8", "LC_MESSAGES=C", "LANGUAGE=C"}
	default:
		return []string{"LC_ALL"}, []string{"LC_CTYPE=C.UTF-8", "LC_MESSAGES=C", "LANGUAGE=C"}
	}
}
