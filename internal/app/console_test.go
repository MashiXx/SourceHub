package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sourcehub/internal/execx"
)

// fakeClock is a manual clock: After fires only when Advance passes its deadline.
type fakeClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []fakeWaiter
}

type fakeWaiter struct {
	at time.Time
	ch chan time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{now: time.Unix(1_800_000_000, 0)} }

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) After(d time.Duration) <-chan time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- f.now
		return ch
	}
	f.waiters = append(f.waiters, fakeWaiter{at: f.now.Add(d), ch: ch})
	return ch
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
	kept := f.waiters[:0]
	for _, w := range f.waiters {
		if !w.at.After(f.now) {
			w.ch <- f.now
		} else {
			kept = append(kept, w)
		}
	}
	f.waiters = kept
}

type emitRecorder struct {
	mu     sync.Mutex
	events [][]ConsoleLine
}

func (r *emitRecorder) emit(lines []ConsoleLine) {
	r.mu.Lock()
	r.events = append(r.events, lines)
	r.mu.Unlock()
}

func (r *emitRecorder) snapshot() (events int, lines []ConsoleLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		lines = append(lines, e...)
	}
	return len(r.events), lines
}

func noRepo(string) (string, string) { return "", "" }

func feedProc(c *console, id uint64, bin string, args []string, dir string, user bool, out []string, errs []string, code int) {
	c.observe(execx.ProcEvent{Proc: id, Kind: "start", Bin: bin, Args: args, Dir: dir, User: user})
	for _, l := range out {
		c.observe(execx.ProcEvent{Proc: id, Kind: "out", Line: l, User: user})
	}
	for _, l := range errs {
		c.observe(execx.ProcEvent{Proc: id, Kind: "err", Line: l, User: user})
	}
	c.observe(execx.ProcEvent{Proc: id, Kind: "exit", Code: code, Millis: 12, User: user})
}

func TestConsoleRedactsSecrets(t *testing.T) {
	rec := &emitRecorder{}
	c := newConsole(rec.emit, noRepo, newFakeClock())
	feedProc(c, 1, `C:\Program Files\Git\cmd\git.exe`,
		[]string{"-c", "http.extraheader=AUTHORIZATION: bearer T0KEN", "push", "https://u:p4ss@host/r.git"}, "", true,
		[]string{"To https://u:p4ss@host/r.git"},
		[]string{"fatal: unable to access 'https://u:p4ss@host/r.git/': Authorization: Bearer T0KEN"}, 128)
	feedProc(c, 2, "/usr/bin/svn",
		[]string{"--non-interactive", "--username", "me", "--password", "hunter2", "update", "--", "./a@"}, "", true,
		[]string{"Updating '.':", "U    a"}, []string{"svn: E170001: --password hunter2 rejected"}, 1)
	c.drain()
	h := c.history()
	if len(h) == 0 {
		t.Fatal("no history")
	}
	_, emitted := rec.snapshot()
	for _, l := range append(h, emitted...) {
		for _, s := range []string{"p4ss", "T0KEN", "hunter2", "u:"} {
			if strings.Contains(l.Text, s) {
				t.Errorf("secret %q in line %+v", s, l)
			}
		}
	}
	if h[0].Kind != "cmd" || !strings.HasPrefix(h[0].Text, "git ") || !strings.Contains(h[0].Text, "push https://host/r.git") {
		t.Errorf("cmd line = %q", h[0].Text)
	}
	var sawMe bool
	for _, l := range h {
		if l.Kind == "cmd" && strings.HasPrefix(l.Text, "svn ") && strings.Contains(l.Text, "--username me") {
			sawMe = true
		}
	}
	if !sawMe {
		t.Errorf("svn cmd line missing or username masked: %+v", h)
	}
}

func TestConsoleBatchesAndCaps(t *testing.T) {
	rec := &emitRecorder{}
	clk := newFakeClock()
	c := newConsole(rec.emit, noRepo, clk)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.run(ctx)

	const n = 20000
	start := clk.Now()
	c.observe(execx.ProcEvent{Proc: 7, Kind: "start", Bin: "svn", Args: []string{"update"}})
	for i := 0; i < n; i++ {
		c.observe(execx.ProcEvent{Proc: 7, Kind: "out", Line: fmt.Sprintf("U    f%d.txt", i)})
		if i%100 == 99 {
			clk.Advance(time.Millisecond) // 20 000 lines over 200 ms of fake time
		}
	}
	c.observe(execx.ProcEvent{Proc: 7, Kind: "exit", Code: 0, Millis: 200})

	h := c.history()
	if len(h) != consoleRingSize {
		t.Fatalf("history len = %d, want %d", len(h), consoleRingSize)
	}
	if last := h[len(h)-1]; last.Kind != "exit" || h[len(h)-2].Text != fmt.Sprintf("U    f%d.txt", n-1) {
		t.Fatalf("tail = %+v %+v", h[len(h)-2], last)
	}
	for i := 1; i < len(h); i++ {
		if h[i].Seq != h[i-1].Seq+1 {
			t.Fatalf("seq gap at %d: %d -> %d", i, h[i-1].Seq, h[i].Seq)
		}
	}
	lastSeq := h[len(h)-1].Seq

	deadline := time.Now().Add(10 * time.Second)
	for {
		_, lines := rec.snapshot()
		if len(lines) > 0 && lines[len(lines)-1].Seq == lastSeq {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("last line never emitted (%d lines emitted)", len(lines))
		}
		clk.Advance(consoleFlushEvery)
		time.Sleep(time.Millisecond)
	}
	events, lines := rec.snapshot()
	elapsed := clk.Now().Sub(start)
	maxEvents := int(elapsed/consoleFlushEvery) + 1
	if events > maxEvents {
		t.Errorf("%d events in %v of fake time: more than one per %v", events, elapsed, consoleFlushEvery)
	}
	if per := len(lines) / events; per < 40 {
		t.Errorf("only %d lines per event (%d events)", per, events)
	}
	for _, e := range rec.events {
		if len(e) > consoleRingSize {
			t.Errorf("event of %d lines exceeds the ring", len(e))
		}
	}
	for i := 1; i < len(lines); i++ {
		if lines[i].Seq <= lines[i-1].Seq {
			t.Fatalf("emitted out of order at %d", i)
		}
	}
}

func TestClassifyCommand(t *testing.T) {
	for _, c := range []struct {
		bin  string
		args []string
		want string
	}{
		{"git", []string{"-c", "x=y", "fetch"}, "network"},
		{"/usr/bin/git", []string{"-c", "core.quotepath=false", "-c", "color.ui=false", "status", "--porcelain=v2"}, "read"},
		{"git", []string{"status"}, "read"},
		{`C:\Git\cmd\git.exe`, []string{"-C", "/r", "--no-pager", "push", "origin"}, "network"},
		{"git", []string{"--git-dir=/r/.git", "pull"}, "network"},
		{"git", []string{"clone", "https://h/r"}, "network"},
		{"git", []string{"ls-remote", "origin"}, "network"},
		{"git", []string{"submodule", "update", "--init"}, "network"},
		{"git", []string{"submodule", "status"}, "read"},
		{"git", []string{"lfs", "pull"}, "network"},
		{"git", []string{"lfs", "ls-files"}, "read"},
		{"git", []string{"commit", "-m", "x"}, "write"},
		{"git", []string{"cherry-pick", "abc"}, "write"},
		{"git", []string{"checkout", "main"}, "write"},
		{"git", []string{"branch", "-d", "x"}, "write"},
		{"git", []string{"branch", "-m", "a", "b"}, "write"},
		{"git", []string{"branch", "--list"}, "read"},
		{"git", []string{"tag", "v1"}, "write"},
		{"git", []string{"stash", "push"}, "write"},
		{"git", []string{"stash", "list"}, "read"},
		{"git", []string{"stash", "show", "-p"}, "read"},
		{"git", []string{"add", "--", "a"}, "write"},
		{"git", []string{"update-index", "--add"}, "write"},
		{"git", []string{"apply", "--cached"}, "write"},
		{"git", []string{"worktree", "add", "../x"}, "write"},
		{"git", []string{"worktree", "list"}, "read"},
		{"git", []string{"remote", "set-url", "origin", "u"}, "write"},
		{"git", []string{"remote", "-v"}, "read"},
		{"git", []string{"config", "user.name", "Me"}, "write"},
		{"git", []string{"config", "--get", "user.name"}, "read"},
		{"git", []string{"config", "--unset", "x.y"}, "write"},
		{"git", []string{"log", "--oneline"}, "read"},
		{"git", []string{"diff"}, "read"},
		{"svn", []string{"update"}, "write"},
		{"svn", []string{"--non-interactive", "--username", "me", "up", "--", "./a@"}, "write"},
		{"svn", []string{"switch", "^/branches/x"}, "write"},
		{"svn", []string{"commit", "-m", "x"}, "write"},
		{"svn", []string{"cleanup"}, "write"},
		{"svn", []string{"info", "https://svn.example/r"}, "network"},
		{"svn", []string{"info", "--xml", "./a@"}, "read"},
		{"svn", []string{"status", "-u"}, "network"},
		{"svn", []string{"status", "--xml"}, "read"},
		{"svn", []string{"log", "--xml", "https://svn.example/r@5"}, "network"},
		{"svn", []string{"list", "^/trunk"}, "network"},
		{"svn", []string{"cat", "./a@BASE"}, "read"},
		{"svn.exe", []string{"diff"}, "read"},
		{"code", []string{"--goto", "x"}, "read"},
	} {
		if got := classifyCommand(c.bin, c.args); got != c.want {
			t.Errorf("classifyCommand(%q, %q) = %q, want %q", c.bin, c.args, got, c.want)
		}
	}
}

func TestConsoleReadClassKeepsOnlyCmdAndExit(t *testing.T) {
	if consoleWants("git", []string{"status"}, false) {
		t.Error("background read output must not be requested")
	}
	if !consoleWants("git", []string{"status"}, true) || !consoleWants("git", []string{"fetch"}, true) || !consoleWants("svn", []string{"update"}, false) {
		t.Error("user / write output must be requested")
	}
	c := newConsole(func([]ConsoleLine) {}, noRepo, newFakeClock())
	feedProc(c, 1, "git", []string{"status", "--porcelain"}, "", false, []string{"1 .M N... a.txt"}, []string{"warning: x"}, 0)
	feedProc(c, 2, "git", []string{"log"}, "", true, []string{"commit abc"}, nil, 0)
	var kinds []string
	for _, l := range c.history() {
		kinds = append(kinds, fmt.Sprintf("%d:%s:%s", l.Proc, l.Kind, l.Class))
	}
	want := "1:cmd:read,1:exit:read,2:cmd:read,2:out:read,2:exit:read"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("history = %s, want %s", got, want)
	}
}

// Background network reads (svn status -u after an op, svn log/cat/list for
// history, blame and the repo browser) must not flood the ring: they keep
// only cmd and exit unless a user started them.
func TestConsoleBackgroundNetworkKeepsOnlyCmdAndExit(t *testing.T) {
	for _, a := range [][]string{
		{"status", "-u", "--xml"},
		{"log", "--xml", "https://h/r/trunk@5"},
		{"cat", "https://h/r/trunk/a.txt"},
		{"list", "--xml", "https://h/r/trunk"},
		{"--non-interactive", "status", "--show-updates"},
	} {
		if consoleWants("svn", a, false) {
			t.Errorf("consoleWants(svn %q, background) = true", a)
		}
	}
	if consoleWants("git", []string{"fetch"}, false) {
		t.Error("background git fetch output must not be requested")
	}
	c := newConsole(func([]ConsoleLine) {}, noRepo, newFakeClock())
	feedProc(c, 1, "svn", []string{"status", "-u", "--xml"}, "", false, []string{"<status>", "<entry/>"}, []string{"svn: warn"}, 0)
	feedProc(c, 2, "svn", []string{"log", "--xml", "https://h/r"}, "", false, []string{"<log>"}, nil, 0)
	feedProc(c, 3, "svn", []string{"status", "-u", "--xml"}, "", true, []string{"<status>"}, nil, 0)
	feedProc(c, 4, "svn", []string{"update"}, "", false, []string{"U a.txt"}, nil, 0)
	var kinds []string
	for _, l := range c.history() {
		kinds = append(kinds, fmt.Sprintf("%d:%s", l.Proc, l.Kind))
	}
	want := "1:cmd,1:exit,2:cmd,2:exit,3:cmd,3:out,3:exit,4:cmd,4:out,4:exit"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("history = %s, want %s", got, want)
	}
}

func TestConsoleLineFields(t *testing.T) {
	clk := newFakeClock()
	c := newConsole(func([]ConsoleLine) {}, noRepo, clk)
	feedProc(c, 3, "git", []string{"fetch", "origin"}, "", true, []string{"From h"}, []string{"fatal: nope"}, 1)
	h := c.history()
	if len(h) != 4 {
		t.Fatalf("history = %+v", h)
	}
	if h[2].Kind != "err" || h[3].Kind != "exit" || h[3].Code != 1 || h[3].Millis != 12 || !h[3].User || h[3].Class != "network" {
		t.Fatalf("lines = %+v", h)
	}
	if h[0].Time != clk.Now().UnixMilli() {
		t.Fatalf("time = %d", h[0].Time)
	}
	c.clear()
	if len(c.history()) != 0 {
		t.Fatal("clear kept lines")
	}
	feedProc(c, 4, "git", []string{"push"}, "", true, nil, nil, 0)
	if h2 := c.history(); len(h2) != 2 || h2[0].Seq <= h[3].Seq {
		t.Fatalf("after clear = %+v", h2)
	}
}

func TestConsoleRepoIDByRoot(t *testing.T) {
	a := NewApp("", nil)
	base := t.TempDir()
	root := filepath.Join(base, "proj")
	other := filepath.Join(base, "proj2")
	id := repoID(root)
	a.repos[id] = &openedRepo{info: RepoInfo{ID: id, Root: root}}
	for dir, want := range map[string]string{
		root:                          id,
		filepath.Join(root, "sub"):    id,
		other:                         "",
		"":                            "",
		filepath.Join(base, "x", "y"): "",
	} {
		if got, _ := a.consoleRepoFor(dir); got != want {
			t.Errorf("consoleRepoFor(%q) = %q, want %q", dir, got, want)
		}
	}
	c := newConsole(func([]ConsoleLine) {}, a.consoleRepoFor, newFakeClock())
	feedProc(c, 1, "svn", []string{"add", "--", filepath.Join(root, "dir", "a b.txt"), other}, root, true, nil, nil, 0)
	h := c.history()
	if h[0].RepoID != id || h[1].RepoID != id {
		t.Fatalf("repo ids = %q %q", h[0].RepoID, h[1].RepoID)
	}
	if want := `svn add -- "` + filepath.Join("dir", "a b.txt") + `" ` + other; h[0].Text != want {
		t.Fatalf("cmd text = %q, want %q", h[0].Text, want)
	}
}

func TestConsoleNeverRecordsCredentialOutput(t *testing.T) {
	for _, c := range []struct {
		bin  string
		args []string
	}{
		{"git", []string{"credential", "fill"}},
		{"git", []string{"-c", "x=y", "credential", "approve"}},
		{"git", []string{"credential-manager", "get"}},
		{"svn", []string{"auth", "--show-passwords"}},
		{"svn", []string{"--non-interactive", "auth"}},
	} {
		if consoleWants(c.bin, c.args, true) {
			t.Errorf("consoleWants(%q, %q, user) = true", c.bin, c.args)
		}
	}
	c := newConsole(func([]ConsoleLine) {}, noRepo, newFakeClock())
	feedProc(c, 1, "git", []string{"credential", "fill"}, "", true, []string{"protocol=https", "password=T0K"}, []string{"pw T0K"}, 0)
	var kinds []string
	for _, l := range c.history() {
		kinds = append(kinds, l.Kind)
		if strings.Contains(l.Text, "T0K") {
			t.Fatalf("credential output recorded: %+v", l)
		}
	}
	if strings.Join(kinds, ",") != "cmd,exit" {
		t.Fatalf("kinds = %v", kinds)
	}
}

func TestConsoleLargeDrainIsLinearAndKeepsTail(t *testing.T) {
	rec := &emitRecorder{}
	c := newConsole(rec.emit, noRepo, newFakeClock())
	const n = consoleMaxPending - 1 // stay below the pending cap: nothing dropped
	c.observe(execx.ProcEvent{Proc: 1, Kind: "start", Bin: "git", Args: []string{"log"}, User: true})
	for i := 0; i < n; i++ {
		c.observe(execx.ProcEvent{Proc: 1, Kind: "out", Line: fmt.Sprintf("l%d", i), User: true})
	}
	start := time.Now()
	out := c.takeOutbox()
	h := c.history()
	if d := time.Since(start); d > 400*time.Millisecond { // quadratic trimming took ~0.9 s here
		t.Fatalf("drain of %d lines took %v", n, d)
	}
	for _, got := range [][]ConsoleLine{out, h} {
		if len(got) != consoleRingSize {
			t.Fatalf("len = %d", len(got))
		}
		if got[0].Text != fmt.Sprintf("l%d", n-consoleRingSize) || got[len(got)-1].Text != fmt.Sprintf("l%d", n-1) {
			t.Fatalf("ends = %q .. %q", got[0].Text, got[len(got)-1].Text)
		}
		for i := 1; i < len(got); i++ {
			if got[i].Seq != got[i-1].Seq+1 {
				t.Fatalf("order broken at %d", i)
			}
		}
	}
}
