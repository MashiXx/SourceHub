package svn

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

var bg = context.Background()

// fixture is a fresh repository (standard layout) with a trunk checkout.
type fixture struct {
	dir  string // temp dir holding repo/ and wc/
	url  string // repository root URL
	wc   string // working copy of trunk
	repo *Repo
}

func requireSVN(t *testing.T) {
	t.Helper()
	for _, b := range []string{"svn", "svnadmin"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skipf("%s not on PATH", b)
		}
	}
}

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // file:///C:/...
	}
	return "file://" + p
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	requireSVN(t)
	dir := t.TempDir()
	repoDir := filepath.Join(dir, "repo")
	run(t, "", "svnadmin", "create", repoDir)
	f := &fixture{dir: dir, url: fileURL(repoDir), wc: filepath.Join(dir, "wc")}
	sv(t, "", "mkdir", "-m", "init layout", f.url+"/trunk", f.url+"/branches", f.url+"/tags")
	sv(t, "", "checkout", f.url+"/trunk", f.wc)
	f.repo = openTest(t, f.wc)
	return f
}

func openTest(t *testing.T, wc string) *Repo {
	t.Helper()
	r := Open(NewRunner("svn"), wc)
	t.Cleanup(r.Close)
	return r
}

// checkout makes another working copy of trunk.
func (f *fixture) checkout(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(f.dir, name)
	sv(t, "", "checkout", f.url+"/trunk", p)
	return p
}

func run(t *testing.T, dir, bin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	// Same locale as the app's runner (UTF-8 paths on macOS/Linux, English messages).
	unset, env := svnLocale(runtime.GOOS)
	for _, kv := range os.Environ() {
		if !slices.ContainsFunc(unset, func(n string) bool { return strings.HasPrefix(kv, n+"=") }) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", bin, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// sv runs svn non-interactively in dir and fails the test on error.
func sv(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return run(t, dir, "svn", append(args, "--non-interactive")...)
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// commitAll adds everything and commits in wc.
func commitAll(t *testing.T, wc, msg string) {
	t.Helper()
	sv(t, wc, "add", "--force", "--depth", "infinity", ".")
	sv(t, wc, "commit", "-m", msg)
}

// recorder wraps a cmdRunner and records each call's args and stdin.
type recorder struct {
	inner  cmdRunner
	mu     sync.Mutex
	calls  [][]string
	stdins [][]byte
	fail   func(args []string) error // optional injected failure
	hook   func(args []string)       // optional, runs before the command (may block)
}

func (r *recorder) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.RunInput(ctx, dir, nil, args...)
}

func (r *recorder) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, append([]string{}, args...))
	r.stdins = append(r.stdins, append([]byte(nil), stdin...))
	fail, hook := r.fail, r.hook
	r.mu.Unlock()
	if hook != nil {
		hook(args)
	}
	if fail != nil {
		if err := fail(args); err != nil {
			return nil, err
		}
	}
	return r.inner.RunInput(ctx, dir, stdin, args...)
}

func (r *recorder) all() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]string{}, r.calls...)
}

func (r *recorder) allStdin() [][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]byte{}, r.stdins...)
}
