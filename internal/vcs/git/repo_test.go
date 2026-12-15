package git

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func envValue(env []string, key string) (string, bool) {
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			return kv[len(key)+1:], true
		}
	}
	return "", false
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // registers restore
	os.Unsetenv(key)
}

func stubUserSSH(t *testing.T, set bool) {
	old := userSSHCommand
	userSSHCommand = func(string) bool { return set }
	t.Cleanup(func() { userSSHCommand = old })
}

func TestNewRunnerRespectsCoreSSHCommand(t *testing.T) {
	unsetEnv(t, "GIT_SSH_COMMAND")
	unsetEnv(t, "GIT_SSH")
	stubUserSSH(t, true)
	if v, ok := envValue(NewRunner("git").Env, "GIT_SSH_COMMAND"); ok {
		t.Fatalf("core.sshCommand set by user, but runner overrides GIT_SSH_COMMAND=%q", v)
	}
}

func TestNewRunnerSSHBatchMode(t *testing.T) {
	stubUserSSH(t, false)
	unsetEnv(t, "GIT_SSH_COMMAND")
	unsetEnv(t, "GIT_SSH")
	env := NewRunner("git").Env
	v, ok := envValue(env, "GIT_SSH_COMMAND")
	if !ok || !strings.Contains(v, "BatchMode=yes") || !strings.Contains(v, "StrictHostKeyChecking=accept-new") {
		t.Fatalf("GIT_SSH_COMMAND = %q (%v)", v, ok)
	}
	for _, kv := range []string{"GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "LANGUAGE=C"} {
		k, want, _ := strings.Cut(kv, "=")
		if got, _ := envValue(env, k); got != want {
			t.Errorf("%s = %q", k, got)
		}
	}
}

func TestNewRunnerRespectsUserSSH(t *testing.T) {
	for _, key := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		unsetEnv(t, "GIT_SSH_COMMAND")
		unsetEnv(t, "GIT_SSH")
		t.Setenv(key, "plink")
		if v, ok := envValue(NewRunner("git").Env, "GIT_SSH_COMMAND"); ok {
			t.Errorf("%s set by user, but runner overrides GIT_SSH_COMMAND=%q", key, v)
		}
	}
}

func TestWriteHonoursCtxWhileQueued(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	release := make(chan struct{})
	started := make(chan struct{})
	go r.queue.Do(func() error { close(started); <-release; return nil })
	<-started
	defer close(release)

	ctx, cancel := context.WithTimeout(bg, 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := r.write(ctx, "status")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("write did not give up while queued")
	}
}

func TestRepoCloseThenWrite(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := Open(NewRunner("git"), dir)
	r.Close()
	r.Close()
	if _, err := r.write(bg, "status"); err == nil {
		t.Fatal("want error after Close")
	}
}
