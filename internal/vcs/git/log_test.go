package git

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

func logQuery(skip, limit int) vcs.LogQuery { return vcs.LogQuery{Skip: skip, Limit: limit} }

func TestLogPaging(t *testing.T) {
	dir, run := newTestRepo(t)
	for i := 1; i <= 7; i++ {
		run("commit", "-q", "--allow-empty", "-m", fmt.Sprintf("c%d", i))
	}
	r := openTest(t, dir)
	p1, err := r.Log(bg, logQuery(0, 5))
	if err != nil {
		t.Fatal(err)
	}
	if len(p1) != 5 {
		t.Fatalf("page1 len = %d", len(p1))
	}
	for i, want := range []string{"c7", "c6", "c5", "c4", "c3"} {
		if p1[i].Subject != want {
			t.Fatalf("page1[%d] = %q want %q", i, p1[i].Subject, want)
		}
	}
	p2, err := r.Log(bg, logQuery(5, 5))
	if err != nil {
		t.Fatal(err)
	}
	if len(p2) != 2 || p2[0].Subject != "c2" || p2[1].Subject != "c1" {
		t.Fatalf("page2 = %+v", p2)
	}
	if len(p2[1].Parents) != 0 || len(p2[0].Parents) != 1 || p2[0].Parents[0] != p2[1].Hash {
		t.Fatalf("parents wrong: %+v", p2)
	}
	c := p1[0]
	if len(c.Hash) != 40 || c.ShortHash == "" || c.Author != "Test" || c.Email != "test@example.com" || c.Time == 0 {
		t.Fatalf("fields wrong: %+v", c)
	}
	if p2[1].Refs == nil || p2[1].Body != "" {
		t.Fatalf("refs must be non-nil: %+v", p2[1])
	}
}

func TestLogNoCommits(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	log, err := r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if log == nil || len(log) != 0 {
		t.Fatalf("log = %#v", log)
	}
}

func TestLogRefs(t *testing.T) {
	dir, run := newTestRepo(t)
	run("commit", "-q", "--allow-empty", "-m", "one")
	run("tag", "v1")
	r := openTest(t, dir)
	log, err := r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || !slices.Contains(log[0].Refs, "HEAD -> main") || !slices.Contains(log[0].Refs, "tag: v1") {
		t.Fatalf("refs = %#v", log)
	}
}

func TestParseLogFieldsWithNewlines(t *testing.T) {
	rec := func(hash, parents, refs, subj, body string) string {
		return hash + "\x1f" + hash[:7] + "\x1f" + parents + "\x1f" + "Ann | B" + "\x1f" + "a@b.c" + "\x1f" +
			"1700000000" + "\x1f" + refs + "\x1f" + subj + "\x1f" + body
	}
	h1 := "1111111111111111111111111111111111111111"
	h2 := "2222222222222222222222222222222222222222"
	body := "line one | pipe\n\n\nline | four\n"
	out := rec(h1, h2, "HEAD -> main, origin/main, tag: v1", "subj | x", body) + "\x00" +
		"\n" + rec(h2, "", "", "root", "") + "\x00"
	cs, err := parseLog([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 {
		t.Fatalf("len = %d", len(cs))
	}
	c := cs[0]
	if c.Hash != h1 || c.ShortHash != "1111111" || c.Author != "Ann | B" || c.Email != "a@b.c" ||
		c.Time != 1700000000 || c.Subject != "subj | x" || c.Body != "line one | pipe\n\n\nline | four" {
		t.Fatalf("c0 = %#v", c)
	}
	if !slices.Equal(c.Refs, []string{"HEAD -> main", "origin/main", "tag: v1"}) || !slices.Equal(c.Parents, []string{h2}) {
		t.Fatalf("c0 refs/parents = %#v %#v", c.Refs, c.Parents)
	}
	if cs[1].Hash != h2 || cs[1].Parents == nil || len(cs[1].Parents) != 0 || cs[1].Refs == nil || len(cs[1].Refs) != 0 {
		t.Fatalf("c1 = %#v", cs[1])
	}
	empty, err := parseLog(nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty = %#v, %v", empty, err)
	}
}

func TestCommitFilesRootAndRename(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a", "alpha content that is long enough\n")
	writeFile(t, dir, "dir x/b.txt", "b\n")
	run("add", "-A")
	run("commit", "-q", "-m", "root")
	run("mv", "a", "b")
	run("commit", "-q", "-m", "rename")
	r := openTest(t, dir)
	log, err := r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	root, err := r.CommitFiles(bg, log[1].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(root) != 2 || root[0].Path != "a" || root[0].Kind != vcs.Added || root[1].Path != "dir x/b.txt" || root[1].Kind != vcs.Added {
		t.Fatalf("root files = %#v", root)
	}
	ren, err := r.CommitFiles(bg, log[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(ren) != 1 || ren[0].Kind != vcs.Renamed || ren[0].Path != "b" || ren[0].OldPath != "a" {
		t.Fatalf("rename files = %#v", ren)
	}
}

func TestCommitFilesMerge(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "base.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "feature")
	writeFile(t, dir, "feat.txt", "feat\n")
	run("add", "-A")
	run("commit", "-q", "-m", "feat")
	run("checkout", "-q", "main")
	writeFile(t, dir, "main.txt", "main\n")
	run("add", "-A")
	run("commit", "-q", "-m", "main")
	run("merge", "-q", "--no-ff", "--no-edit", "feature")
	r := openTest(t, dir)
	log, err := r.Log(bg, logQuery(0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(log[0].Parents) != 2 {
		t.Fatalf("not a merge: %#v", log[0])
	}
	files, err := r.CommitFiles(bg, log[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "feat.txt" || files[0].Kind != vcs.Added {
		t.Fatalf("merge files = %#v", files)
	}
}

func commitMsgAs(t *testing.T, dir string, run func(args ...string) string, name, msg string) {
	t.Helper()
	writeFile(t, dir, "f.txt", msg)
	run("add", "-A")
	run("-c", "user.name="+name, "-c", "user.email="+name+"@x.org", "commit", "-q", "-m", msg, "--author="+name+" <"+name+"@x.org>")
}

func subjects(cs []vcs.Commit) []string {
	var s []string
	for _, c := range cs {
		s = append(s, c.Subject)
	}
	return s
}

func TestLogSearchByMessage(t *testing.T) {
	dir, run := newTestRepo(t)
	commitMsgAs(t, dir, run, "alice", "add Login page")
	commitMsgAs(t, dir, run, "bob", "fix crash")
	commitMsgAs(t, dir, run, "bob", "login: a.b (regex chars)")
	r := openTest(t, dir)
	got, err := r.Log(bg, vcs.LogQuery{Search: "LOGIN", SearchKind: "message"})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v %v", subjects(got), err)
	}
	got, _ = r.Log(bg, vcs.LogQuery{Search: "a.b", SearchKind: "message"})
	if len(got) != 1 {
		t.Fatalf("fixed-strings expected: %v", subjects(got))
	}
	got, _ = r.Log(bg, vcs.LogQuery{Search: "nomatch", SearchKind: "message"})
	if len(got) != 0 {
		t.Fatalf("got %v", subjects(got))
	}
}

func TestLogSearchByAuthor(t *testing.T) {
	dir, run := newTestRepo(t)
	commitMsgAs(t, dir, run, "alice", "one")
	commitMsgAs(t, dir, run, "bob", "two")
	r := openTest(t, dir)
	got, err := r.Log(bg, vcs.LogQuery{Search: "ALICE", SearchKind: "author"})
	if err != nil || len(got) != 1 || got[0].Subject != "one" {
		t.Fatalf("got %v %v", subjects(got), err)
	}
	// kind "all" matches message OR author, newest first, no duplicates.
	got, err = r.Log(bg, vcs.LogQuery{Search: "o", SearchKind: "all"})
	if err != nil || len(got) != 2 || got[0].Subject != "two" {
		t.Fatalf("all: %v %v", subjects(got), err)
	}
	got, _ = r.Log(bg, vcs.LogQuery{Search: "o", SearchKind: "all", Skip: 1, Limit: 1})
	if len(got) != 1 || got[0].Subject != "one" {
		t.Fatalf("all paged: %v", subjects(got))
	}
}

func TestLogSearchByHashPrefix(t *testing.T) {
	dir, run := newTestRepo(t)
	commitMsgAs(t, dir, run, "alice", "one")
	commitMsgAs(t, dir, run, "alice", "two")
	full := strings.TrimSpace(run("rev-parse", "HEAD~1"))
	r := openTest(t, dir)
	got, err := r.Log(bg, vcs.LogQuery{Search: full[:7], SearchKind: "hash"})
	if err != nil || len(got) != 1 || got[0].Hash != full {
		t.Fatalf("got %v %v", got, err)
	}
	got, err = r.Log(bg, vcs.LogQuery{Search: "zzzzzzz", SearchKind: "hash"})
	if err != nil || len(got) != 0 {
		t.Fatalf("unknown: %v %v", got, err)
	}
	got, _ = r.Log(bg, vcs.LogQuery{Search: full[:7], SearchKind: "all"})
	if len(got) != 1 || got[0].Hash != full {
		t.Fatalf("all/hash: %v", got)
	}
}

func TestLogAllRefsIncludesOtherBranches(t *testing.T) {
	dir, run := newTestRepo(t)
	commitMsgAs(t, dir, run, "alice", "base")
	run("checkout", "-q", "-b", "feature")
	commitMsgAs(t, dir, run, "alice", "on feature")
	run("tag", "v1")
	run("checkout", "-q", "main")
	commitMsgAs(t, dir, run, "alice", "on main")
	r := openTest(t, dir)
	head, _ := r.Log(bg, vcs.LogQuery{})
	if len(head) != 2 {
		t.Fatalf("default stays HEAD-only: %v", subjects(head))
	}
	all, err := r.Log(bg, vcs.LogQuery{All: true})
	if err != nil || len(all) != 3 {
		t.Fatalf("all: %v %v", subjects(all), err)
	}
	seen := map[string]int{}
	for i, c := range all {
		seen[c.Hash] = i
	}
	for i, c := range all { // children before parents (graph layout relies on it)
		for _, p := range c.Parents {
			if j, ok := seen[p]; ok && j < i {
				t.Fatalf("parent %s listed before child %s", p, c.Hash)
			}
		}
	}
}

func TestUnpushedHashes(t *testing.T) {
	origin := t.TempDir()
	gitIn(t, origin)("init", "-q", "--bare", "-b", "main")
	dir, run := newTestRepo(t)
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("remote", "add", "origin", origin)
	run("push", "-q", "-u", "origin", "main")
	r := openTest(t, dir)
	if hs, err := r.UnpushedHashes(bg); err != nil || len(hs) != 0 {
		t.Fatalf("in sync: %v %v", hs, err)
	}
	run("commit", "-q", "--allow-empty", "-m", "local1")
	run("commit", "-q", "--allow-empty", "-m", "local2")
	h2 := strings.TrimSpace(run("rev-parse", "HEAD"))
	h1 := strings.TrimSpace(run("rev-parse", "HEAD~1"))
	// Another branch with a newer commit must not count.
	run("switch", "-q", "-c", "other")
	run("commit", "-q", "--allow-empty", "-m", "other-newer")
	run("switch", "-q", "main")
	hs, err := r.UnpushedHashes(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(hs, []string{h2, h1}) {
		t.Fatalf("unpushed = %v want [%s %s]", hs, h2, h1)
	}
	// No upstream: quietly none.
	run("switch", "-q", "other")
	if hs, err := r.UnpushedHashes(bg); err != nil || len(hs) != 0 {
		t.Fatalf("no upstream: %v %v", hs, err)
	}
	// Detached HEAD: none.
	run("switch", "-q", "--detach", "main")
	if hs, err := r.UnpushedHashes(bg); err != nil || len(hs) != 0 {
		t.Fatalf("detached: %v %v", hs, err)
	}
}
