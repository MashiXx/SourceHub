package execx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sourcehub/internal/apperr"
)

var gitTestEnv = []string{
	"GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "LANGUAGE=C",
	"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
	"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	"GIT_CONFIG_NOSYSTEM=1",
}

func gitRepo(t *testing.T) (string, func(args ...string)) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), gitTestEnv...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("config", "core.autocrlf", "false")
	run("config", "commit.gpgsign", "false")
	return dir, run
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCmdErrorCommitNothingToCommit(t *testing.T) {
	dir, run := gitRepo(t)
	write(t, dir, "a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "init")

	_, err := Runner{Bin: "git", Env: gitTestEnv}.Run(context.Background(), dir, "commit", "-m", "again")
	var ce *CmdError
	if !errors.As(err, &ce) {
		t.Fatalf("want CmdError, got %T %v", err, err)
	}
	if !strings.Contains(err.Error(), "nothing to commit") {
		t.Fatalf("error lacks stdout reason: %q", err.Error())
	}
}

func TestCmdErrorStreamMergeConflict(t *testing.T) {
	dir, run := gitRepo(t)
	write(t, dir, "a.txt", "base\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	write(t, dir, "a.txt", "other\n")
	run("commit", "-q", "-am", "other")
	run("checkout", "-q", "main")
	write(t, dir, "a.txt", "main\n")
	run("commit", "-q", "-am", "main")

	err := Runner{Bin: "git", Env: gitTestEnv}.Stream(context.Background(), dir, nil, "merge", "--no-edit", "other")
	var ce *CmdError
	if !errors.As(err, &ce) {
		t.Fatalf("want CmdError, got %T %v", err, err)
	}
	if !strings.Contains(err.Error(), "CONFLICT") {
		t.Fatalf("error lacks CONFLICT: %q", err.Error())
	}
}

func TestCmdErrorMessageRules(t *testing.T) {
	cases := []struct {
		name string
		e    CmdError
		want string
	}{
		{"stderr fatal wins", CmdError{Stderr: "fatal: bad\n", Stdout: "noise"}, "fatal: bad"},
		{"stderr only", CmdError{Stderr: "hint\n"}, "hint"},
		{"stdout only", CmdError{Stdout: "\nnothing to commit\n"}, "nothing to commit"},
		{"both", CmdError{Stderr: "warn", Stdout: "CONFLICT x"}, "warn\nCONFLICT x"},
	}
	for _, c := range cases {
		if got := c.e.Error(); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	e := CmdError{Args: []string{"x"}, ExitCode: 2}
	if apperr.Code(&e) != "" || !strings.Contains(e.Error(), `"code":"command_failed"`) || !strings.Contains(e.Error(), `"exitCode":2`) {
		t.Errorf("empty fallback: %q", e.Error())
	}
}

func TestCancelErrorIsCoded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	_, err := helper("sleep").Run(ctx, "", "-test.run=^TestHelperProcess$")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want Canceled, got %v", err)
	}
	if apperr.Code(err) != "canceled" || strings.Contains(err.Error(), "context") {
		t.Fatalf("message = %q", err.Error())
	}
}

func TestTimeoutErrorIsCoded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := helper("sleep").Stream(ctx, "", nil, "-test.run=^TestHelperProcess$")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want DeadlineExceeded, got %v", err)
	}
	if apperr.Code(err) != "timeout" || strings.Contains(err.Error(), "deadline") {
		t.Fatalf("message = %q", err.Error())
	}
}
