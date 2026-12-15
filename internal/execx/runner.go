// Package execx runs external VCS processes: capture, streaming progress, cancellation.
package execx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Runner runs one binary (e.g. git) with extra environment variables.
type Runner struct {
	Bin string
	Env []string
}

// CmdError is returned when the process exits non-zero.
type CmdError struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *CmdError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = fmt.Sprintf("lệnh thất bại (mã %d): %s", e.ExitCode, strings.Join(e.Args, " "))
	}
	return msg
}

func (r Runner) command(ctx context.Context, dir string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, r.Bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), r.Env...)
	applyProcAttr(cmd)
	return cmd
}

// Run executes and returns stdout.
func (r Runner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.RunInput(ctx, dir, nil, args...)
}

// RunInput executes with stdin and returns stdout.
func (r Runner) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := r.command(ctx, dir, args)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return stdout.Bytes(), r.wrap(ctx, args, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// Stream executes and calls onLine for each stderr line (split on \r or \n).
// Stdout is discarded. Cancelling ctx kills the process and returns ctx.Err().
func (r Runner) Stream(ctx context.Context, dir string, onLine func(string), args ...string) error {
	cmd := r.command(ctx, dir, args)
	pipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	var all strings.Builder
	sc := bufio.NewScanner(pipe)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	sc.Split(splitCRLF)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		all.WriteString(line)
		all.WriteByte('\n')
		if onLine != nil {
			onLine(line)
		}
	}
	err = cmd.Wait()
	if err != nil {
		return r.wrap(ctx, args, err, lastLines(all.String(), 20))
	}
	return nil
}

func (r Runner) wrap(ctx context.Context, args []string, err error, stderr string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return &CmdError{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr}
	}
	return err
}

func splitCRLF(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
