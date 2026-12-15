package git

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sourcehub/internal/vcs"

	"sourcehub/internal/apperr"
)

const (
	fxOID  = "1111111111111111111111111111111111111111"
	fxOID2 = "2222222222222222222222222222222222222222"
)

func TestParseStatusV2Fixture(t *testing.T) {
	recs := []string{
		"# branch.oid " + fxOID,
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"1 .M N... 100644 100644 100644 " + fxOID + " " + fxOID + " src/a b.go",
		"1 A. N... 000000 100644 100644 " + strings.Repeat("0", 40) + " " + fxOID + " new.txt",
		"1 MM N... 100644 100644 100644 " + fxOID + " " + fxOID2 + " both.txt",
		"2 R. N... 100644 100644 100644 " + fxOID + " " + fxOID + " R100 dir/new name.txt",
		"dir/old name.txt",
		"u UU N... 100644 100644 100644 100644 " + fxOID + " " + fxOID + " " + fxOID + " conflict.txt",
		"? thư mục/x.txt",
		"! ignored.log",
	}
	out := []byte(strings.Join(recs, "\x00") + "\x00")

	st, err := parseStatusV2(out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Branch != "main" || st.Upstream != "origin/main" || st.HeadShort != "1111111" {
		t.Errorf("branch info: %+v", st)
	}
	if st.Ahead != 2 || st.Behind != 1 {
		t.Errorf("ahead/behind = %d/%d", st.Ahead, st.Behind)
	}
	if st.Detached || st.NoCommits {
		t.Errorf("unexpected flags: %+v", st)
	}

	wantStaged := []vcs.FileChange{
		{Path: "new.txt", Kind: vcs.Added, Staged: true},
		{Path: "both.txt", Kind: vcs.Modified, Staged: true},
		{Path: "dir/new name.txt", OldPath: "dir/old name.txt", Kind: vcs.Renamed, Staged: true},
	}
	wantUnstaged := []vcs.FileChange{
		{Path: "src/a b.go", Kind: vcs.Modified},
		{Path: "both.txt", Kind: vcs.Modified},
		{Path: "conflict.txt", Kind: vcs.Conflicted},
		{Path: "thư mục/x.txt", Kind: vcs.Untracked},
	}
	assertChanges(t, "staged", st.Staged, wantStaged)
	assertChanges(t, "unstaged", st.Unstaged, wantUnstaged)
}

func TestParseStatusV2DetachedAndInitial(t *testing.T) {
	st, err := parseStatusV2([]byte("# branch.oid " + fxOID2 + "\x00# branch.head (detached)\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Detached || st.HeadShort != "2222222" || st.Branch != "" {
		t.Errorf("detached: %+v", st)
	}
	if st.Staged == nil || st.Unstaged == nil {
		t.Error("slices must be non-nil")
	}

	st, err = parseStatusV2([]byte("# branch.oid (initial)\x00# branch.head main\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if !st.NoCommits || st.HeadShort != "" || st.Branch != "main" {
		t.Errorf("initial: %+v", st)
	}
}

func assertChanges(t *testing.T, name string, got, want []vcs.FileChange) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d entries %+v, want %d %+v", name, len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %+v, want %+v", name, i, got[i], want[i])
		}
	}
}

func TestStatusUnicodePaths(t *testing.T) {
	dir, _ := newTestRepo(t)
	const p = "thư mục/tệp mới.txt"
	writeFile(t, dir, p, "xin chào\n")
	r := openTest(t, dir)

	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Unstaged) != 1 || st.Unstaged[0].Path != p || st.Unstaged[0].Kind != vcs.Untracked {
		t.Fatalf("unstaged = %+v", st.Unstaged)
	}
	if len(st.Staged) != 0 {
		t.Fatalf("staged = %+v", st.Staged)
	}

	if err := r.Stage(bg, []string{p}); err != nil {
		t.Fatal(err)
	}
	st, err = r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 1 || st.Staged[0].Path != p || st.Staged[0].Kind != vcs.Added || !st.Staged[0].Staged {
		t.Fatalf("staged = %+v", st.Staged)
	}
	if len(st.Unstaged) != 0 {
		t.Fatalf("unstaged = %+v", st.Unstaged)
	}
}

func TestStatusNoCommits(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !st.NoCommits || st.Branch != "main" || st.Detached {
		t.Errorf("status = %+v", st)
	}
	if st.Staged == nil || st.Unstaged == nil {
		t.Error("slices must be non-nil")
	}
}

func TestUnstageNoCommits(t *testing.T) {
	dir, _ := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "sub/b.txt", "b\n")
	r := openTest(t, dir)
	if err := r.Stage(bg, []string{"a.txt", "sub"}); err != nil {
		t.Fatal(err)
	}
	st, _ := r.Status(bg)
	if len(st.Staged) != 2 {
		t.Fatalf("staged = %+v", st.Staged)
	}
	if err := r.Unstage(bg, []string{"a.txt", "sub"}); err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 0 {
		t.Fatalf("staged after unstage = %+v", st.Staged)
	}
	assertChanges(t, "unstaged", st.Unstaged, []vcs.FileChange{
		{Path: "a.txt", Kind: vcs.Untracked},
		{Path: "sub/b.txt", Kind: vcs.Untracked},
	})
}

func TestUnstageWithCommits(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "changed\n")
	r := openTest(t, dir)
	if err := r.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Unstage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 0 {
		t.Fatalf("staged = %+v", st.Staged)
	}
	assertChanges(t, "unstaged", st.Unstaged, []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}})
}

func TestStageChunksManyPaths(t *testing.T) {
	dir, _ := newTestRepo(t)
	var paths []string
	for i := 0; i < 250; i++ {
		p := filepath.ToSlash(filepath.Join("many", "f_"+strconv.Itoa(i)+".txt"))
		writeFile(t, dir, p, "x")
		paths = append(paths, p)
	}
	r := openTest(t, dir)
	if err := r.Stage(bg, paths); err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 250 {
		t.Fatalf("staged %d, want 250", len(st.Staged))
	}
}

func TestDiscard(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "mod.txt", "orig\n")
	writeFile(t, dir, "mm.txt", "base\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")

	writeFile(t, dir, "mod.txt", "changed\n")
	writeFile(t, dir, "mm.txt", "staged\n")
	run("add", "mm.txt")
	writeFile(t, dir, "mm.txt", "staged plus worktree\n")
	writeFile(t, dir, "new dir/untracked.txt", "u\n")

	r := openTest(t, dir)
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Unstaged) != 3 {
		t.Fatalf("unstaged before = %+v", st.Unstaged)
	}
	if err := r.Discard(bg, st.Unstaged); err != nil {
		t.Fatal(err)
	}

	if b, _ := os.ReadFile(filepath.Join(dir, "mod.txt")); string(b) != "orig\n" {
		t.Errorf("mod.txt = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "mm.txt")); string(b) != "staged\n" {
		t.Errorf("mm.txt = %q, want staged content kept", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "new dir", "untracked.txt")); !os.IsNotExist(err) {
		t.Errorf("untracked file still exists: %v", err)
	}

	st, err = r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Unstaged) != 0 {
		t.Errorf("unstaged after = %+v", st.Unstaged)
	}
	assertChanges(t, "staged", st.Staged, []vcs.FileChange{{Path: "mm.txt", Kind: vcs.Modified, Staged: true}})
}

func TestDiscardRejectsPathOutsideRoot(t *testing.T) {
	parent := t.TempDir()
	victim := filepath.Join(parent, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir)("init", "-q", "-b", "main")
	r := openTest(t, dir)

	for _, p := range []string{"../victim.txt", "sub/../../victim.txt", "", ".", ".git", ".git/config", victim} {
		err := r.Discard(bg, []vcs.FileChange{{Path: p, Kind: vcs.Untracked}})
		if err == nil {
			t.Errorf("Discard(%q) = nil, want error", p)
		}
	}
	if _, err := os.Stat(victim); err != nil {
		t.Errorf("victim removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Errorf(".git removed: %v", err)
	}
}

func TestDiscardRefusesNestedRepo(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	nested := filepath.Join(dir, "vendor", "lib")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	runN := gitIn(t, nested)
	runN("init", "-q", "-b", "main")
	runN("config", "user.name", "Test")
	runN("config", "user.email", "test@example.com")
	runN("config", "commit.gpgsign", "false")
	commitFile(t, nested, runN, "work.txt", "unpushed\n", "precious")

	r := openTest(t, dir)
	for _, p := range []string{"vendor/lib/", "vendor/lib", "vendor"} {
		err := r.Discard(bg, []vcs.FileChange{{Path: p, Kind: vcs.Untracked}})
		if err == nil || apperr.Code(err) != "discard_nested_repo" {
			t.Errorf("Discard(%q) err = %v, want nested-repo refusal", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(nested, ".git")); err != nil {
		t.Fatalf("nested repo deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(nested, "work.txt")); err != nil {
		t.Fatalf("nested work deleted: %v", err)
	}
}

func TestDiscardStaleUntrackedKindDoesNotDelete(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	writeFile(t, dir, "new.txt", "important\n")
	run("add", "new.txt")
	writeFile(t, dir, "a.txt", "edited\n")

	r := openTest(t, dir)
	// The client's cached status still says new.txt and a.txt are untracked.
	_ = r.Discard(bg, []vcs.FileChange{{Path: "new.txt", Kind: vcs.Untracked}})
	_ = r.Discard(bg, []vcs.FileChange{{Path: "a.txt", Kind: vcs.Untracked}})
	if b, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil || string(b) != "important\n" {
		t.Fatalf("new.txt = %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(b) != "edited\n" {
		t.Fatalf("a.txt = %q, %v", b, err)
	}
}

func TestUnstageRenameRestoresBoth(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "same content here\n", "init")
	run("mv", "a.txt", "b.txt")
	r := openTest(t, dir)
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	assertChanges(t, "staged before", st.Staged, []vcs.FileChange{{Path: "b.txt", OldPath: "a.txt", Kind: vcs.Renamed, Staged: true}})

	if err := r.Unstage(bg, []string{"b.txt"}); err != nil {
		t.Fatal(err)
	}
	st, err = r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	assertChanges(t, "staged", st.Staged, []vcs.FileChange{})
	assertChanges(t, "unstaged", st.Unstaged, []vcs.FileChange{
		{Path: "a.txt", Kind: vcs.Deleted},
		{Path: "b.txt", Kind: vcs.Untracked},
	})
}

// Many long paths (~60K chars total, beyond the Windows command-line limit) go
// through stdin in one call; a path with glob characters only stages itself.
func TestStageLiteralAndLongPaths(t *testing.T) {
	dir, _ := newTestRepo(t)
	writeFile(t, dir, "[ab].txt", "x")
	writeFile(t, dir, "a.txt", "x")
	long := strings.Repeat("d", 60)
	var paths []string
	for i := 0; i < 400; i++ {
		p := long + "/" + strings.Repeat("f", 80) + strconv.Itoa(i) + ".txt"
		writeFile(t, dir, p, "x")
		paths = append(paths, p)
	}
	r := openTest(t, dir)
	if err := r.Stage(bg, append(paths, "[ab].txt")); err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 401 {
		t.Fatalf("staged %d, want 401", len(st.Staged))
	}
	for _, c := range st.Staged {
		if c.Path == "a.txt" {
			t.Fatal("glob pathspec staged a.txt")
		}
	}
}
