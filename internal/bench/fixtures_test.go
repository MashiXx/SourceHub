package bench

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fixture sizes (see docs/perf.md).
const (
	gitTracked      = 3000  // committed files modified in the working tree
	gitUntracked    = 2000  // new files (git status shows 5,000 changes)
	gitHistory      = 20000 // commits in the history repo
	gitWideCommit   = 2000  // files touched by one commit
	bigLines        = 20000 // big.txt: 20,000 lines × ~52 B ≈ 1 MB
	svnFiles        = 2000  // versioned files, all modified
	svnUnversioned  = 1000  // 500 loose files + 500 inside an unversioned directory
	svnRevisions    = 5000  // revisions in the SVN repository
	fixtureCommitTS = 1700000000
)

// enabled skips t unless the opt-in env var is set.
func enabled(tb testing.TB) {
	tb.Helper()
	if os.Getenv("SOURCEHUB_BENCH") != "1" {
		tb.Skip("set SOURCEHUB_BENCH=1 to run the large-repository measurements")
	}
	if testing.Short() {
		tb.Skip("skipped in -short mode")
	}
}

var (
	rootOnce sync.Once
	rootDir  string
	rootErr  error
)

// fixtureRoot is one temp dir for all fixtures, removed by TestMain.
func fixtureRoot() (string, error) {
	rootOnce.Do(func() {
		if d := os.Getenv("SOURCEHUB_BENCH_DIR"); d != "" { // reuse between runs
			rootDir, rootErr = d, os.MkdirAll(d, 0o755)
			return
		}
		rootDir, rootErr = os.MkdirTemp("", "sourcehub-bench-")
	})
	return rootDir, rootErr
}

func TestMain(m *testing.M) {
	code := m.Run()
	if rootDir != "" && os.Getenv("SOURCEHUB_BENCH_DIR") == "" {
		_ = os.RemoveAll(rootDir)
	}
	os.Exit(code)
}

func runIn(dir string, stdin io.Reader, bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %v\n%s", bin, strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func writeFile(p, s string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(s), 0o644)
}

// bigText is ~1 MB of distinct lines; rev changes every 100th line.
func bigText(rev int) string {
	var b strings.Builder
	b.Grow(bigLines * 54)
	for i := range bigLines {
		if rev > 0 && i%100 == 0 {
			fmt.Fprintf(&b, "%06d changed in revision %d — the quick brown fox %06d\n", i, rev, i)
			continue
		}
		fmt.Fprintf(&b, "%06d the quick brown fox jumps over the lazy dog %06d\n", i, i)
	}
	return b.String()
}

func widePath(i int) string { return fmt.Sprintf("wide/d%02d/f%04d.txt", i%40, i) }

// fixture memoises one generated repository.
type fixture struct {
	once  sync.Once
	dir   string
	err   error
	build func(dir string) error
	name  string
	took  time.Duration
}

func (f *fixture) get(tb testing.TB) string {
	tb.Helper()
	f.once.Do(func() {
		root, err := fixtureRoot()
		if err != nil {
			f.err = err
			return
		}
		f.dir = filepath.Join(root, f.name)
		if _, err := os.Stat(filepath.Join(f.dir, ".ready")); err == nil {
			return // reused via SOURCEHUB_BENCH_DIR
		}
		_ = os.RemoveAll(f.dir)
		start := time.Now()
		if f.err = f.build(f.dir); f.err == nil {
			f.err = os.WriteFile(filepath.Join(f.dir, ".ready"), nil, 0o644)
		}
		f.took = time.Since(start)
	})
	if f.err != nil {
		tb.Fatalf("fixture %s: %v", f.name, f.err)
	}
	return f.dir
}

// ---------------------------------------------------------------- git: status

// gitStatusRepo: 3,000 committed files (40 dirs) all modified + 2,000 untracked files.
var gitStatusRepo = &fixture{name: "git-status", build: func(dir string) error {
	wt := filepath.Join(dir, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		return err
	}
	if _, err := runIn(wt, nil, "git", "init", "-q", "-b", "main"); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"user.name", "Bench"}, {"user.email", "bench@example.com"}, {"core.autocrlf", "false"}} {
		if _, err := runIn(wt, nil, "git", "config", kv[0], kv[1]); err != nil {
			return err
		}
	}
	for i := range gitTracked {
		if err := writeFile(filepath.Join(wt, fmt.Sprintf("src/m%02d/file%04d.txt", i%40, i)), fmt.Sprintf("line one %d\nline two\n", i)); err != nil {
			return err
		}
	}
	if _, err := runIn(wt, nil, "git", "add", "-A"); err != nil {
		return err
	}
	if _, err := runIn(wt, nil, "git", "commit", "-q", "-m", "initial"); err != nil {
		return err
	}
	for i := range gitTracked {
		if err := writeFile(filepath.Join(wt, fmt.Sprintf("src/m%02d/file%04d.txt", i%40, i)), fmt.Sprintf("line one %d\nline two changed\n", i)); err != nil {
			return err
		}
	}
	for i := range gitUntracked {
		if err := writeFile(filepath.Join(wt, fmt.Sprintf("new/n%02d/u%04d.txt", i%20, i)), "untracked\n"); err != nil {
			return err
		}
	}
	return nil
}}

// ---------------------------------------------------------------- git: history

// gitHistoryRepo (built with git fast-import):
//
//	commit 1      adds wide/** (2,000 files), big.txt (1 MB), counter.txt
//	commit 2      modifies all 2,000 wide files and big.txt  (tagged "wide")
//	commit 3..N   modify counter.txt                          (N = 20,000)
//
// The working tree additionally has big.txt modified (for the working diff).
var gitHistoryRepo = &fixture{name: "git-history", build: func(dir string) error {
	wt := filepath.Join(dir, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		return err
	}
	if _, err := runIn(wt, nil, "git", "init", "-q", "-b", "main"); err != nil {
		return err
	}
	if _, err := runIn(wt, nil, "git", "config", "core.autocrlf", "false"); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	data := func(s string) { fmt.Fprintf(w, "data %d\n%s\n", len(s), s) }
	commit := func(n int, msg string, files map[string]string) {
		fmt.Fprintf(w, "commit refs/heads/main\nmark :%d\n", n)
		fmt.Fprintf(w, "author Bench Author <bench@example.com> %d +0000\n", fixtureCommitTS+n*60)
		fmt.Fprintf(w, "committer Bench Author <bench@example.com> %d +0000\n", fixtureCommitTS+n*60)
		data(msg)
		for p, c := range files {
			fmt.Fprintf(w, "M 644 inline %s\n", p)
			data(c)
		}
	}
	first := map[string]string{"big.txt": bigText(0), "counter.txt": "0\n"}
	second := map[string]string{"big.txt": bigText(2)}
	for i := range gitWideCommit {
		first[widePath(i)] = fmt.Sprintf("wide file %d\n", i)
		second[widePath(i)] = fmt.Sprintf("wide file %d (changed)\n", i)
	}
	commit(1, "initial import", first)
	commit(2, "touch 2,000 files", second)
	fmt.Fprintf(w, "reset refs/tags/wide\nfrom :2\n\n")
	for n := 3; n <= gitHistory; n++ {
		commit(n, fmt.Sprintf("change %d: bump counter\n\nBody line for commit %d.", n, n), map[string]string{"counter.txt": fmt.Sprintf("%d\n", n)})
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if _, err := runIn(wt, &buf, "git", "fast-import", "--quiet"); err != nil {
		return err
	}
	if _, err := runIn(wt, nil, "git", "reset", "-q", "--hard", "main"); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(wt, "big.txt"), []byte(bigText(99)), 0o644)
}}

// ---------------------------------------------------------------- svn

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

func svnProps(kv ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(kv); i += 2 {
		fmt.Fprintf(&b, "K %d\n%s\nV %d\n%s\n", len(kv[i]), kv[i], len(kv[i+1]), kv[i+1])
	}
	b.WriteString("PROPS-END\n")
	return b.String()
}

// svnDump writes an svnadmin dump stream: r1 = layout + 2,000 files + counter,
// r2..r(svnRevisions) = one counter.txt change each.
func svnDump(w *bufio.Writer) {
	rev := func(n int, msg string) {
		date := time.Unix(int64(fixtureCommitTS+n*60), 0).UTC().Format("2006-01-02T15:04:05.000000Z")
		p := svnProps("svn:author", "bench", "svn:date", date, "svn:log", msg)
		fmt.Fprintf(w, "Revision-number: %d\nProp-content-length: %d\nContent-length: %d\n\n%s\n", n, len(p), len(p), p)
	}
	empty := svnProps()
	dir := func(path string) {
		fmt.Fprintf(w, "Node-path: %s\nNode-kind: dir\nNode-action: add\nProp-content-length: %d\nContent-length: %d\n\n%s\n\n", path, len(empty), len(empty), empty)
	}
	file := func(path, action, text string) {
		if action == "add" {
			fmt.Fprintf(w, "Node-path: %s\nNode-kind: file\nNode-action: add\nProp-content-length: %d\nText-content-length: %d\nContent-length: %d\n\n%s%s\n\n",
				path, len(empty), len(text), len(empty)+len(text), empty, text)
			return
		}
		fmt.Fprintf(w, "Node-path: %s\nNode-kind: file\nNode-action: change\nText-content-length: %d\nContent-length: %d\n\n%s\n\n", path, len(text), len(text), text)
	}
	fmt.Fprintf(w, "SVN-fs-dump-format-version: 2\n\n")
	p0 := svnProps("svn:date", "2023-11-14T22:13:20.000000Z")
	fmt.Fprintf(w, "Revision-number: 0\nProp-content-length: %d\nContent-length: %d\n\n%s\n", len(p0), len(p0), p0)
	rev(1, "import layout and 2,000 files")
	for _, d := range []string{"trunk", "branches", "tags"} {
		dir(d)
	}
	for d := range 20 {
		dir(fmt.Sprintf("trunk/w%02d", d))
	}
	for i := range svnFiles {
		file(fmt.Sprintf("trunk/w%02d/f%04d.txt", i%20, i), "add", fmt.Sprintf("svn file %d\n", i))
	}
	file("trunk/counter.txt", "add", "1\n")
	for n := 2; n <= svnRevisions; n++ {
		rev(n, fmt.Sprintf("change %d: bump counter", n))
		file("trunk/counter.txt", "change", fmt.Sprintf("%d\n", n))
	}
}

// svnWC: checkout of trunk with all 2,000 files modified, 500 unversioned files
// in versioned dirs and 500 more inside one unversioned directory tree.
var svnWC = &fixture{name: "svn", build: func(dir string) error {
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if _, err := runIn(dir, nil, "svnadmin", "create", repo); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	svnDump(w)
	if err := w.Flush(); err != nil {
		return err
	}
	if _, err := runIn(dir, &buf, "svnadmin", "load", "--quiet", repo); err != nil {
		return err
	}
	wc := filepath.Join(dir, "wc")
	if _, err := runIn(dir, nil, "svn", "checkout", "--quiet", "--non-interactive", fileURL(repo)+"/trunk", wc); err != nil {
		return err
	}
	for i := range svnFiles {
		if err := writeFile(filepath.Join(wc, fmt.Sprintf("w%02d/f%04d.txt", i%20, i)), fmt.Sprintf("svn file %d\nmodified\n", i)); err != nil {
			return err
		}
	}
	for i := range svnUnversioned / 2 {
		if err := writeFile(filepath.Join(wc, fmt.Sprintf("w%02d/new%04d.txt", i%20, i)), "new\n"); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(wc, fmt.Sprintf("newdir/s%02d/n%04d.txt", i%10, i)), "new\n"); err != nil {
			return err
		}
	}
	return nil
}}
