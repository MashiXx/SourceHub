package bench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"sourcehub/internal/vcs"
	"sourcehub/internal/vcs/git"
	"sourcehub/internal/vcs/svn"
)

var bg = context.Background()

func openGit(tb testing.TB, dir string) *git.Repo {
	tb.Helper()
	bin, _, err := git.FindGit()
	if err != nil {
		tb.Skipf("git: %v", err)
	}
	r := git.Open(git.NewRunner(bin), dir)
	tb.Cleanup(r.Close)
	return r
}

func openSVN(tb testing.TB, dir string) *svn.Repo {
	tb.Helper()
	bin, _, err := svn.FindSVN()
	if err != nil {
		tb.Skipf("svn: %v", err)
	}
	r := svn.Open(svn.NewRunner(bin), dir)
	tb.Cleanup(r.Close)
	return r
}

func paths(cs []vcs.FileChange) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Path
	}
	return out
}

// ---------------------------------------------------------------- operations

// op is one measured backend call. setup (optional) runs untimed before each call.
type op struct {
	name  string
	setup func(tb testing.TB)
	run   func(tb testing.TB) string // returns a short "result" note
}

// must panics on error (a panic fails the test or benchmark with the error).
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func gitOps(tb testing.TB) []op {
	st := openGit(tb, filepath.Join(gitStatusRepo.get(tb), "wt"))
	hist := openGit(tb, filepath.Join(gitHistoryRepo.get(tb), "wt"))
	var all []string
	wideOut, err := runIn(filepath.Join(gitHistoryRepo.get(tb), "wt"), nil, "git", "rev-parse", "wide^{commit}")
	if err != nil {
		tb.Fatal(err)
	}
	wide := strings.TrimSpace(wideOut)
	return []op{
		{name: "git Status (3,000 modified + 2,000 untracked)", run: func(tb testing.TB) string {
			s := must(st.Status(bg))
			all = append(append([]string{}, paths(s.Unstaged)...), paths(s.Staged)...)
			return fmt.Sprintf("%d unstaged, %d staged", len(s.Unstaged), len(s.Staged))
		}},
		{name: "git Stage all 5,000 paths (stdin pathspec)",
			setup: func(tb testing.TB) {
				if len(all) == 0 {
					s := must(st.Status(bg))
					all = paths(s.Unstaged)
				}
				_ = st.Unstage(bg, all)
			},
			run: func(tb testing.TB) string {
				if err := st.Stage(bg, all); err != nil {
					tb.Fatal(err)
				}
				return fmt.Sprintf("%d paths", len(all))
			}},
		{name: "git Status (5,000 staged)", run: func(tb testing.TB) string {
			s := must(st.Status(bg))
			return fmt.Sprintf("%d staged", len(s.Staged))
		}},
		{name: "git Unstage all 5,000 paths",
			setup: func(tb testing.TB) { _ = st.Stage(bg, all) },
			run: func(tb testing.TB) string {
				if err := st.Unstage(bg, all); err != nil {
					tb.Fatal(err)
				}
				return fmt.Sprintf("%d paths", len(all))
			}},
		{name: "git Log first page (500 of 20,000)", run: func(tb testing.TB) string {
			c := must(hist.Log(bg, vcs.LogQuery{Skip: 0, Limit: 500}))
			return fmt.Sprintf("%d commits", len(c))
		}},
		{name: "git Log page at skip 10,000 (500)", run: func(tb testing.TB) string {
			c := must(hist.Log(bg, vcs.LogQuery{Skip: 10000, Limit: 500}))
			return fmt.Sprintf("%d commits", len(c))
		}},
		{name: "git Log last page (skip 19,500)", run: func(tb testing.TB) string {
			c := must(hist.Log(bg, vcs.LogQuery{Skip: 19500, Limit: 500}))
			return fmt.Sprintf("%d commits", len(c))
		}},
		{name: "git CommitFiles (2,001-file commit)", run: func(tb testing.TB) string {
			fs := must(hist.CommitFiles(bg, wide))
			return fmt.Sprintf("%d files", len(fs))
		}},
		{name: "git FileDiff 1 MB file, working tree", run: func(tb testing.TB) string {
			d := must(hist.FileDiff(bg, vcs.DiffRequest{Path: "big.txt"}))
			return fmt.Sprintf("%d+%d bytes", len(d.Old), len(d.New))
		}},
		{name: "git FileDiff 1 MB file, in commit", run: func(tb testing.TB) string {
			d := must(hist.FileDiff(bg, vcs.DiffRequest{Path: "big.txt", Commit: wide}))
			return fmt.Sprintf("%d+%d bytes", len(d.Old), len(d.New))
		}},
	}
}

func svnOps(tb testing.TB) []op {
	wc := filepath.Join(svnWC.get(tb), "wc")
	r := openSVN(tb, wc)
	var all []string
	load := func(tb testing.TB) {
		if len(all) == 0 {
			s := must(r.Status(bg))
			all = append(paths(s.Unstaged), paths(s.Staged)...)
		}
	}
	return []op{
		{name: "svn Status (2,000 modified + 1,000 unversioned)",
			setup: func(tb testing.TB) { load(tb); _ = r.Unstage(bg, all) },
			run: func(tb testing.TB) string {
				s := must(r.Status(bg))
				return fmt.Sprintf("%d unstaged, %d marked", len(s.Unstaged), len(s.Staged))
			}},
		{name: "svn Stage (mark all 3,000) + Status",
			setup: func(tb testing.TB) { load(tb); _ = r.Unstage(bg, all); must(r.Status(bg)) },
			run: func(tb testing.TB) string {
				if err := r.Stage(bg, all); err != nil {
					tb.Fatal(err)
				}
				s := must(r.Status(bg))
				return fmt.Sprintf("%d marked", len(s.Staged))
			}},
		{name: "svn Stage (mark all 3,000), call only",
			setup: func(tb testing.TB) { load(tb); _ = r.Unstage(bg, all); must(r.Status(bg)) },
			run: func(tb testing.TB) string {
				if err := r.Stage(bg, all); err != nil {
					tb.Fatal(err)
				}
				return fmt.Sprintf("%d paths", len(all))
			}},
		{name: "svn Status (all 3,000 marked)",
			setup: func(tb testing.TB) { load(tb); _ = r.Stage(bg, all) },
			run: func(tb testing.TB) string {
				s := must(r.Status(bg))
				return fmt.Sprintf("%d marked", len(s.Staged))
			}},
		{name: "svn Unstage (unmark all 3,000), call only",
			setup: func(tb testing.TB) { load(tb); _ = r.Stage(bg, all); must(r.Status(bg)) },
			run: func(tb testing.TB) string {
				if err := r.Unstage(bg, all); err != nil {
					tb.Fatal(err)
				}
				return fmt.Sprintf("%d paths", len(all))
			}},
		{name: "svn Log first page (500 of 5,000 revisions)", run: func(tb testing.TB) string {
			c := must(r.Log(bg, vcs.LogQuery{Skip: 0, Limit: 500}))
			return fmt.Sprintf("%d revisions", len(c))
		}},
		{name: "svn Log page at skip 2,500 (cold boundary)",
			setup: func(tb testing.TB) {
				// A fresh Repo has no cached page boundary, so skip 2,500 needs the quiet lookup.
				r2 := openSVN(tb, wc)
				must(r2.Log(bg, vcs.LogQuery{Skip: 0, Limit: 500}))
				r = r2
			},
			run: func(tb testing.TB) string {
				c := must(r.Log(bg, vcs.LogQuery{Skip: 2500, Limit: 500}))
				return fmt.Sprintf("%d revisions", len(c))
			}},
		{name: "svn FileDiff working file vs BASE", run: func(tb testing.TB) string {
			d := must(r.FileDiff(bg, vcs.DiffRequest{Path: "w00/f0000.txt"}))
			return fmt.Sprintf("%d+%d bytes", len(d.Old), len(d.New))
		}},
	}
}

// ---------------------------------------------------------------- report

type result struct {
	name, note       string
	min, median, max time.Duration
	runs             int
}

func measure(tb testing.TB, o op, runs int) result {
	var ds []time.Duration
	note := ""
	// One untimed warm-up (file-system cache, git index stat cache).
	if o.setup != nil {
		o.setup(tb)
	}
	o.run(tb)
	for range runs {
		if o.setup != nil {
			o.setup(tb)
		}
		start := time.Now()
		note = o.run(tb)
		ds = append(ds, time.Since(start))
	}
	slices.Sort(ds)
	return result{name: o.name, note: note, min: ds[0], median: ds[len(ds)/2], max: ds[len(ds)-1], runs: runs}
}

func ms(d time.Duration) string { return fmt.Sprintf("%.0f", float64(d.Microseconds())/1000) }

// TestPerfReport measures every operation and prints a markdown table (docs/perf.md).
func TestPerfReport(t *testing.T) {
	enabled(t)
	runs := 5
	if s := os.Getenv("SOURCEHUB_BENCH_RUNS"); s != "" {
		fmt.Sscan(s, &runs)
	}
	var rows []result
	start := time.Now()
	ops := gitOps(t)
	t.Logf("git fixtures: status %v, history %v", gitStatusRepo.took.Round(time.Millisecond), gitHistoryRepo.took.Round(time.Millisecond))
	if _, _, err := svn.FindSVN(); err == nil {
		ops = append(ops, svnOps(t)...)
		t.Logf("svn fixture: %v", svnWC.took.Round(time.Millisecond))
	}
	t.Logf("fixtures ready after %v", time.Since(start).Round(time.Millisecond))
	for _, o := range ops {
		rows = append(rows, measure(t, o, runs))
	}
	_, gv, _ := git.FindGit()
	_, sv, _ := svn.FindSVN()
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s/%s, %d logical CPUs, %s; git %s; svn %s; %d timed runs after 1 warm-up\n\n",
		runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version(), gv, sv, runs)
	b.WriteString("| Operation | min ms | median ms | max ms | result |\n|---|---:|---:|---:|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", r.name, ms(r.min), ms(r.median), ms(r.max), r.note)
	}
	t.Log(b.String())
	if out := os.Getenv("SOURCEHUB_BENCH_OUT"); out != "" {
		_ = os.WriteFile(out, []byte(b.String()), 0o644)
	}
}

// ---------------------------------------------------------------- go test -bench

func benchOps(b *testing.B, ops []op) {
	for _, o := range ops {
		b.Run(strings.NewReplacer(" ", "_", ",", "").Replace(o.name), func(b *testing.B) {
			for b.Loop() {
				if o.setup != nil {
					b.StopTimer()
					o.setup(b)
					b.StartTimer()
				}
				o.run(b)
			}
		})
	}
}

func BenchmarkGit(b *testing.B) {
	enabled(b)
	benchOps(b, gitOps(b))
}

func BenchmarkSVN(b *testing.B) {
	enabled(b)
	if _, _, err := svn.FindSVN(); err != nil {
		b.Skip("svn not found")
	}
	benchOps(b, svnOps(b))
}

// TestSVNSelectionScaling times the in-memory virtual-staging calls (no svn
// process runs) at growing sizes, to show how they scale with the selection.
func TestSVNSelectionScaling(t *testing.T) {
	enabled(t)
	var b strings.Builder
	b.WriteString("\n| marked paths | Stage ms | Unstage ms |\n|---:|---:|---:|\n")
	for _, n := range []int{1000, 3000, 10000, 20000} {
		r := svn.Open(svn.NewRunner("svn"), t.TempDir())
		ps := make([]string, n)
		for i := range ps {
			ps[i] = fmt.Sprintf("dir%02d/sub/file%05d.txt", i%50, i)
		}
		start := time.Now()
		if err := r.Stage(bg, ps); err != nil {
			t.Fatal(err)
		}
		st := time.Since(start)
		start = time.Now()
		if err := r.Unstage(bg, ps); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "| %d | %s | %s |\n", n, ms(st), ms(time.Since(start)))
		r.Close()
	}
	t.Log(b.String())
}
