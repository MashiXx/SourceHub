package execx

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"sourcehub/internal/redact"
)

// MaxObservedLine caps the bytes of one reported line; longer lines are cut
// on a rune boundary and end with "…" (a binary blob or a huge line must not
// become a megabyte console entry).
const MaxObservedLine = 4096

// maxObservedRaw is how much of one line the observer buffers before the
// cut. A long line is redacted (redact.Text) on this kept text and only then
// cut to MaxObservedLine, so a credential URL straddling the cut is masked
// whole instead of leaking the start of its password; past this cap bytes are
// discarded until the next line break (memory stays bounded).
const maxObservedRaw = 64 << 10

// truncateLine applies MaxObservedLine.
func truncateLine(s string) string {
	if len(s) <= MaxObservedLine {
		return s
	}
	cut := MaxObservedLine
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// ProcEvent is one thing that happened to a process run by a Runner, as seen
// by the observer (see SetObserver).
//
// Kind is "start" (Bin, Args, Dir set), "out" / "err" (Line set: one line as
// split by the runner, \r or \n; progress lines a tool prints on stderr for
// Stream are "out"; at most MaxObservedLine bytes, and a line that had to be
// cut was passed through redact.Text first), or "exit" (Code, Millis set; Code is -1 when the process
// could not start or was killed). Every event of a process carries the same
// Proc and User. Stdin is never reported.
type ProcEvent struct {
	Proc   uint64
	Kind   string // "start" | "out" | "err" | "exit"
	Bin    string
	Args   []string
	Dir    string
	Line   string
	Code   int
	Millis int64
	User   bool
}

// observerSet is the installed observer; want (may be nil = all) decides at
// start whether a process's output lines are reported at all.
type observerSet struct {
	fn   func(ProcEvent)
	want func(bin string, args []string, user bool) bool
}

var (
	observer atomic.Pointer[observerSet]
	procSeq  atomic.Uint64
)

// SetObserver installs the one process observer (nil = off). fn is called
// synchronously from the goroutines that run and read the process (the
// caller's for start/exit, os/exec's pipe copiers for lines), so it must be
// fast and must never block: hand events to a buffer and return.
func SetObserver(fn func(ProcEvent)) { SetObserverFiltered(fn, nil) }

// SetObserverFiltered is SetObserver with want, called once per process
// before it starts: when it returns false the process's output is neither
// split into lines nor reported (only "start" and "exit" are). nil want
// reports everything.
func SetObserverFiltered(fn func(ProcEvent), want func(bin string, args []string, user bool) bool) {
	if fn == nil {
		observer.Store(nil)
		return
	}
	observer.Store(&observerSet{fn: fn, want: want})
}

type userKey struct{}

// WithUser marks ctx as carrying a user-initiated operation (a button the
// user pressed: fetch, pull, update…); processes run with it report User.
func WithUser(ctx context.Context) context.Context {
	return context.WithValue(ctx, userKey{}, true)
}

// IsUser reports whether ctx was marked with WithUser.
func IsUser(ctx context.Context) bool {
	v, _ := ctx.Value(userKey{}).(bool)
	return v
}

// procObs reports one process's events; a nil *procObs (no observer) does
// nothing, so the unobserved path costs one atomic load.
type procObs struct {
	fn      func(ProcEvent)
	id      uint64
	user    bool
	output  bool // report out/err lines
	started time.Time
}

// observeStart reports "start" and returns the process's reporter, or nil
// when no observer is installed.
func observeStart(ctx context.Context, bin, dir string, args []string) *procObs {
	set := observer.Load()
	if set == nil {
		return nil
	}
	user := IsUser(ctx)
	argv := append([]string(nil), args...)
	p := &procObs{fn: set.fn, id: procSeq.Add(1), user: user, started: time.Now()}
	p.output = set.want == nil || set.want(bin, argv, user)
	p.fn(ProcEvent{Proc: p.id, Kind: "start", Bin: bin, Args: argv, Dir: dir, User: user})
	return p
}

// wantsOutput reports whether out/err lines should be produced.
func (p *procObs) wantsOutput() bool { return p != nil && p.output }

// line reports one output line ("out" or "err").
func (p *procObs) line(kind, s string) {
	if p.wantsOutput() {
		if len(s) > MaxObservedLine {
			// Redact before cutting (see maxObservedRaw); short lines are redacted
			// later, off the pipe goroutine, by the console.
			s = truncateLine(redact.Text(s))
		}
		p.fn(ProcEvent{Proc: p.id, Kind: kind, Line: s, User: p.user})
	}
}

// lineFunc returns an onLine callback reporting kind, or nil when output is not wanted.
func (p *procObs) lineFunc(kind string) func(string) {
	if !p.wantsOutput() {
		return nil
	}
	return func(s string) { p.line(kind, s) }
}

// tee returns w, plus a line splitter reporting kind when output is wanted.
// The returned flush must be called after the process ended.
func (p *procObs) tee(w io.Writer, kind string) (io.Writer, func()) {
	if !p.wantsOutput() {
		return w, func() {}
	}
	// limit: bytes past the cap are discarded until the next line break.
	lw := &lineWriter{onLine: p.lineFunc(kind), limit: maxObservedRaw}
	return io.MultiWriter(w, lw), lw.flush
}

// exit reports "exit" for a process that ended with err (from runCmd).
func (p *procObs) exit(cmd *exec.Cmd, err error) {
	if p == nil {
		return
	}
	code := -1
	var ee *exec.ExitError
	switch {
	case err == nil:
		code = 0
	case errors.As(err, &ee):
		code = ee.ExitCode()
	case cmd.ProcessState != nil:
		code = cmd.ProcessState.ExitCode()
	}
	p.fn(ProcEvent{Proc: p.id, Kind: "exit", Code: code, Millis: time.Since(p.started).Milliseconds(), User: p.user})
}
