// Package execx runs external VCS processes: capture, streaming progress, cancellation.
package execx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"sourcehub/internal/apperr"
)

// waitDelay bounds how long Wait keeps waiting for pipe I/O (held open by
// grandchildren) after the process exits or is cancelled.
const waitDelay = 2 * time.Second

// tailLines is how many trailing lines of output a CmdError keeps.
const tailLines = 20

// Runner runs one binary (e.g. git) with extra environment variables.
type Runner struct {
	Bin string
	Env []string
	// Unset lists environment variable names removed from the inherited
	// environment before Env is applied (e.g. a user's GIT_ALLOW_PROTOCOL).
	Unset []string
}

// CmdError is returned when the process exits non-zero.
type CmdError struct {
	Args     []string
	ExitCode int
	Stderr   string
	Stdout   string // last lines of stdout (git prints some reasons there, e.g. "nothing to commit", "CONFLICT")
}

func (e *CmdError) Error() string {
	se := strings.TrimSpace(e.Stderr)
	so := strings.TrimSpace(e.Stdout)
	if se != "" && (so == "" || strings.Contains(se, "error:") || strings.Contains(se, "fatal:")) {
		return se
	}
	var parts []string
	if se != "" {
		parts = append(parts, se)
	}
	if so != "" {
		parts = append(parts, so)
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	return apperr.New("command_failed", "exitCode", e.ExitCode, "command", strings.Join(e.Args, " ")).Error()
}

// ctxError turns context.Canceled / context.DeadlineExceeded into a coded
// error ("canceled" / "timeout"); errors.Is(err, context.Canceled) etc. still hold.
func ctxError(err error) error {
	if c := apperr.Code(err); c == "canceled" || c == "timeout" {
		return err
	}
	code := "canceled"
	if errors.Is(err, context.DeadlineExceeded) {
		code = "timeout"
	}
	e := apperr.New(code)
	e.Err = err
	return e
}

func (r Runner) command(ctx context.Context, dir string, args []string) (*exec.Cmd, *procTree) {
	cmd := exec.CommandContext(ctx, r.Bin, args...)
	cmd.Dir = dir
	env := os.Environ()
	if len(r.Unset) > 0 {
		kept := env[:0:0]
		for _, kv := range env {
			drop := false
			for _, n := range r.Unset {
				if len(kv) > len(n) && kv[len(n)] == '=' && strings.EqualFold(kv[:len(n)], n) {
					drop = true
					break
				}
			}
			if !drop {
				kept = append(kept, kv)
			}
		}
		env = kept
	}
	cmd.Env = append(env, r.Env...)
	return cmd, newProcTree(cmd)
}

// runCmd starts cmd inside its process tree and waits for it.
func runCmd(cmd *exec.Cmd, t *procTree) error {
	if err := cmd.Start(); err != nil {
		t.release()
		return err
	}
	t.started(cmd)
	err := cmd.Wait()
	t.release()
	// The process succeeded but something it spawned kept a pipe open past WaitDelay.
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		err = nil
	}
	return err
}

// Run executes and returns stdout.
func (r Runner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.RunInput(ctx, dir, nil, args...)
}

// RunInput executes with stdin and returns stdout.
func (r Runner) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd, tree := r.command(ctx, dir, args)
	obs := observeStart(ctx, r.Bin, dir, args)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	var flushOut, flushErr func()
	cmd.Stdout, flushOut = obs.tee(&stdout, "out")
	cmd.Stderr, flushErr = obs.tee(&stderr, "err")
	err := runCmd(cmd, tree)
	flushOut()
	flushErr()
	obs.exit(cmd, err)
	if err != nil {
		return stdout.Bytes(), r.wrap(ctx, args, err, stderr.String(), lastLines(stdout.String(), tailLines))
	}
	return stdout.Bytes(), nil
}

// Stream executes and calls onLine for each stderr line (split on \r or \n).
// The last lines of stdout are kept for the error. Cancelling ctx kills the
// whole process tree and returns an error matching ctx.Err(). The observer
// sees stderr (progress) lines as "out", like stdout.
func (r Runner) Stream(ctx context.Context, dir string, onLine func(string), args ...string) error {
	cmd, tree := r.command(ctx, dir, args)
	obs := observeStart(ctx, r.Bin, dir, args)
	errTail := &tail{n: tailLines}
	outTail := &tail{n: tailLines}
	errW := &lineWriter{onLine: func(line string) {
		errTail.add(line)
		if onLine != nil {
			onLine(line)
		}
	}}
	outW := &lineWriter{onLine: outTail.add}
	// Writers (not StderrPipe) so os/exec copies in its own goroutines and
	// WaitDelay can stop the copy if a grandchild holds the pipe open.
	// The observer splits its own (length-capped) copy of each stream.
	var obsErrFlush, obsOutFlush func()
	cmd.Stderr, obsErrFlush = obs.tee(errW, "out")
	cmd.Stdout, obsOutFlush = obs.tee(outW, "out")
	err := runCmd(cmd, tree)
	errW.flush()
	outW.flush()
	obsErrFlush()
	obsOutFlush()
	obs.exit(cmd, err)
	if err != nil {
		return r.wrap(ctx, args, err, errTail.String(), outTail.String())
	}
	return nil
}

// StreamStdout is Stream for tools that print progress on stdout (svn):
// onLine gets each stdout line; stderr is kept for the error.
func (r Runner) StreamStdout(ctx context.Context, dir string, onLine func(string), args ...string) error {
	return r.StreamStdoutInput(ctx, dir, nil, onLine, args...)
}

// StreamStdoutInput is StreamStdout with stdin (e.g. svn --password-from-stdin,
// so a secret never appears on the command line). nil stdin = no input.
func (r Runner) StreamStdoutInput(ctx context.Context, dir string, stdin []byte, onLine func(string), args ...string) error {
	cmd, tree := r.command(ctx, dir, args)
	obs := observeStart(ctx, r.Bin, dir, args)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	errTail := &tail{n: tailLines}
	outTail := &tail{n: tailLines}
	outW := &lineWriter{onLine: func(line string) {
		outTail.add(line)
		if onLine != nil {
			onLine(line)
		}
	}}
	errW := &lineWriter{onLine: errTail.add}
	var obsOutFlush, obsErrFlush func()
	cmd.Stdout, obsOutFlush = obs.tee(outW, "out")
	cmd.Stderr, obsErrFlush = obs.tee(errW, "err")
	err := runCmd(cmd, tree)
	outW.flush()
	errW.flush()
	obsOutFlush()
	obsErrFlush()
	obs.exit(cmd, err)
	if err != nil {
		return r.wrap(ctx, args, err, errTail.String(), outTail.String())
	}
	return nil
}

func (r Runner) wrap(ctx context.Context, args []string, err error, stderr, stdout string) error {
	if ctx.Err() != nil {
		return ctxError(ctx.Err())
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return &CmdError{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr, Stdout: stdout}
	}
	return err
}

// lineWriter splits written bytes on \r or \n and calls onLine for each
// non-empty line. Not safe for concurrent Write (os/exec uses one goroutine per stream).
// limit > 0 keeps at most limit bytes of a line and drops the rest of it
// (the observer truncates the kept part); 0 flushes every maxLine bytes.
type lineWriter struct {
	onLine func(string)
	buf    []byte
	limit  int
}

// keep appends p to the line buffer, honouring limit.
func (w *lineWriter) keep(p []byte) {
	if w.limit > 0 {
		if room := w.limit - len(w.buf); room < len(p) {
			p = p[:max(room, 0)]
		}
	}
	w.buf = append(w.buf, p...)
}

const maxLine = 1024 * 1024

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexAny(p, "\r\n")
		if i < 0 {
			w.keep(p)
			if w.limit == 0 && len(w.buf) >= maxLine {
				w.flush()
			}
			break
		}
		w.keep(p[:i])
		w.flush()
		p = p[i+1:]
	}
	return n, nil
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.onLine(string(w.buf))
	}
	w.buf = w.buf[:0]
}

// tail keeps the last n lines added.
type tail struct {
	n     int
	lines []string
}

func (t *tail) add(s string) {
	t.lines = append(t.lines, s)
	if len(t.lines) > 2*t.n {
		t.lines = append(t.lines[:0], t.lines[len(t.lines)-t.n:]...)
	}
}

func (t *tail) String() string {
	l := t.lines
	if len(l) > t.n {
		l = l[len(l)-t.n:]
	}
	return strings.Join(l, "\n")
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
