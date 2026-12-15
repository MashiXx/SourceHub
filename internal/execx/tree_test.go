package execx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// helperTree is run in the child: it spawns a grandchild that inherits
// stdout/stderr and sleeps, writes the grandchild PID to EXECX_PIDFILE,
// then waits for it (like git.exe → mingw git → git-remote-https).
func helperTree() {
	gc := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	gc.Env = append(os.Environ(), "EXECX_HELPER=sleep")
	gc.Stdout = os.Stdout
	gc.Stderr = os.Stderr
	if err := gc.Start(); err != nil {
		os.Exit(3)
	}
	_ = os.WriteFile(os.Getenv("EXECX_PIDFILE"), []byte(strconv.Itoa(gc.Process.Pid)), 0o644)
	_ = gc.Wait()
	os.Exit(0)
}

// runTreeCancel runs the tree helper through call, cancels once the
// grandchild is up, and checks call returns promptly and the grandchild died.
func runTreeCancel(t *testing.T, call func(ctx context.Context, r Runner) error) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	r := Runner{Bin: os.Args[0], Env: []string{"EXECX_HELPER=tree", "EXECX_PIDFILE=" + pidFile}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pidCh := make(chan int, 1)
	cancelAt := make(chan time.Time, 1)
	go func() {
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(pidFile); err == nil && len(b) > 0 {
				if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
					pidCh <- pid
					time.Sleep(300 * time.Millisecond)
					cancelAt <- time.Now()
					cancel()
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		pidCh <- 0
		cancelAt <- time.Now()
		cancel()
	}()

	type res struct {
		err error
		at  time.Time
	}
	done := make(chan res, 1)
	go func() { err := call(ctx, r); done <- res{err, time.Now()} }()

	pid := <-pidCh
	if pid == 0 {
		t.Fatal("grandchild never started")
	}
	t.Cleanup(func() { killPID(pid) })

	var got res
	select {
	case got = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("call never returned")
	}
	at := <-cancelAt
	if !errors.Is(got.err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", got.err)
	}
	if d := got.at.Sub(at); d > 2500*time.Millisecond {
		t.Fatalf("returned %v after cancel, want <= 2.5s", d)
	}
	alive := true
	for i := 0; i < 50 && alive; i++ {
		alive = processAlive(pid)
		if alive {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if alive {
		t.Fatalf("grandchild %d still running after cancel", pid)
	}
}

func TestStreamCancelKillsTree(t *testing.T) {
	runTreeCancel(t, func(ctx context.Context, r Runner) error {
		return r.Stream(ctx, "", nil, "-test.run=^TestHelperProcess$")
	})
}

func TestRunCancelKillsTree(t *testing.T) {
	runTreeCancel(t, func(ctx context.Context, r Runner) error {
		_, err := r.Run(ctx, "", "-test.run=^TestHelperProcess$")
		return err
	})
}
