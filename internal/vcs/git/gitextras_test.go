package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// allowFileSubmodules lets the test fixture clone local file:// submodules.
// Product code never enables the file transport for submodules (see
// submoduleAllowFile); only this test fixture does.
func allowFileSubmodules(t *testing.T) {
	t.Helper()
	old := submoduleAllowFile
	submoduleAllowFile = true
	t.Cleanup(func() { submoduleAllowFile = old })
}

// superWithSubmodule builds a super repo that has one committed submodule "libs/sub".
func superWithSubmodule(t *testing.T) (superDir, subSrc string, run func(...string) string) {
	t.Helper()
	subSrc, subRun := newTestRepo(t)
	commitFile(t, subSrc, subRun, "a.txt", "one\n", "c")
	superDir, run = newTestRepo(t)
	commitFile(t, superDir, run, "root.txt", "r\n", "c")
	run("-c", "protocol.file.allow=always", "submodule", "add", "-q", filepath.ToSlash(subSrc), "libs/sub")
	run("commit", "-q", "-m", "add submodule")
	return
}

func TestSubmoduleStatusAndUpdate(t *testing.T) {
	allowFileSubmodules(t)
	superDir, subSrc, run := superWithSubmodule(t)

	r := openTest(t, superDir)
	subs, err := r.Submodules(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Path != "libs/sub" || subs[0].State != "ok" || len(subs[0].Hash) != 40 {
		t.Fatalf("submodules = %+v", subs)
	}
	if !strings.EqualFold(filepath.ToSlash(subs[0].AbsPath), filepath.ToSlash(filepath.Join(superDir, "libs", "sub"))) {
		t.Errorf("AbsPath = %q", subs[0].AbsPath)
	}

	// New commit inside the submodule checkout -> modified.
	subWork := filepath.Join(superDir, "libs", "sub")
	subRun := gitIn(t, subWork)
	subRun("config", "user.name", "T")
	subRun("config", "user.email", "t@e.x")
	commitFile(t, subWork, subRun, "b.txt", "two\n", "c")
	subs, _ = r.Submodules(bg)
	if subs[0].State != "modified" {
		t.Errorf("state after commit in submodule = %q, want modified", subs[0].State)
	}
	// Update resets it to the recorded commit.
	var lines []string
	if err := r.SubmoduleUpdate(bg, []string{"libs/sub"}, false, func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatalf("update: %v", err)
	}
	subs, _ = r.Submodules(bg)
	if subs[0].State != "ok" {
		t.Errorf("state after update = %q, want ok", subs[0].State)
	}

	// Deinit -> uninitialized; update without init does nothing, with init clones it again.
	run("submodule", "deinit", "-q", "-f", "libs/sub")
	subs, _ = r.Submodules(bg)
	if subs[0].State != "uninitialized" {
		t.Fatalf("state after deinit = %q", subs[0].State)
	}
	if err := r.SubmoduleUpdate(bg, nil, true, nil); err != nil {
		t.Fatalf("update --init: %v", err)
	}
	subs, _ = r.Submodules(bg)
	if subs[0].State != "ok" {
		t.Errorf("state after init update = %q", subs[0].State)
	}

	// Unknown / option-looking paths are refused before git runs.
	for _, p := range []string{"nope", "--recursive", "../x"} {
		err := r.SubmoduleUpdate(bg, []string{p}, false, nil)
		if apperr.Code(err) != "submodule_unknown" {
			t.Errorf("update %q: code = %q (%v), want submodule_unknown", p, apperr.Code(err), err)
		}
	}
	_ = subSrc
}

func TestSubmoduleUpdateRefusesFileTransportByDefault(t *testing.T) {
	// Fixture clones with the file transport allowed...
	allowFileSubmodules(t)
	superDir, _, run := superWithSubmodule(t)
	run("submodule", "deinit", "-q", "-f", "libs/sub")
	if err := os.RemoveAll(filepath.Join(superDir, ".git", "modules")); err != nil { // force a real clone
		t.Fatal(err)
	}
	// ...but the product default must not allow it.
	submoduleAllowFile = false
	r := openTest(t, superDir)
	if err := r.SubmoduleUpdate(bg, nil, true, nil); err == nil {
		t.Fatal("update --init over file:// succeeded without allowing the file transport")
	}
}

// A user's own config (a common post-CVE workaround) must not re-enable the
// file transport for submodule update.
func TestSubmoduleUpdateIgnoresUserConfigAllowingFile(t *testing.T) {
	for _, mode := range []string{"global", "params"} {
		t.Run(mode, func(t *testing.T) {
			allowFileSubmodules(t)
			superDir, _, run := superWithSubmodule(t)
			run("submodule", "deinit", "-q", "-f", "libs/sub")
			if err := os.RemoveAll(filepath.Join(superDir, ".git", "modules")); err != nil {
				t.Fatal(err)
			}
			submoduleAllowFile = false
			if mode == "global" {
				cfg := filepath.Join(t.TempDir(), "gitconfig")
				if err := os.WriteFile(cfg, []byte("[protocol \"file\"]\n\tallow = always\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_CONFIG_GLOBAL", cfg)
			} else {
				t.Setenv("GIT_CONFIG_PARAMETERS", "'protocol.file.allow'='always'")
			}
			r := openTest(t, superDir)
			_ = r.SubmoduleUpdate(bg, nil, true, nil)
			if _, err := os.Stat(filepath.Join(superDir, "libs", "sub", "a.txt")); err == nil {
				t.Fatal("submodule populated over file: despite the allowlist")
			}
		})
	}
}

func TestParseSubmoduleStatus(t *testing.T) {
	out := " 1111111111111111111111111111111111111111 a/b (v1.0)\n" +
		"-2222222222222222222222222222222222222222 with space/x\n" +
		"+3333333333333333333333333333333333333333 c (heads/main)\n" +
		"U4444444444444444444444444444444444444444 d\n" +
		" 5555555555555555555555555555555555555555 e (a (b))\n"
	got := parseSubmoduleStatus(out)
	want := []struct{ path, state string }{{"a/b", "ok"}, {"with space/x", "uninitialized"}, {"c", "modified"}, {"d", "conflict"}, {"e", "ok"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Path != w.path || got[i].State != w.state {
			t.Errorf("[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestWorktreeAddListRemove(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "c")
	run("branch", "other")
	r := openTest(t, dir)

	wts, err := r.Worktrees(bg)
	if err != nil || len(wts) != 1 || !wts[0].Main || wts[0].Branch != "main" {
		t.Fatalf("worktrees = %+v, %v", wts, err)
	}

	base := t.TempDir()
	p1 := filepath.Join(base, "wt one") // space in the path
	if err := r.WorktreeAdd(bg, p1, "feat/x", true); err != nil {
		t.Fatalf("add new branch: %v", err)
	}
	p2 := filepath.Join(base, "wt2")
	if err := r.WorktreeAdd(bg, p2, "other", false); err != nil {
		t.Fatalf("add existing branch: %v", err)
	}
	wts, _ = r.Worktrees(bg)
	if len(wts) != 3 {
		t.Fatalf("worktrees = %+v", wts)
	}
	byBranch := map[string]vcs.Worktree{}
	for _, w := range wts {
		byBranch[w.Branch] = w
	}
	if w := byBranch["feat/x"]; w.Main || !samePath(w.Path, p1) {
		t.Errorf("feat/x = %+v", w)
	}

	// Branch already checked out in another worktree.
	if err := r.WorktreeAdd(bg, filepath.Join(base, "wt3"), "other", false); apperr.Code(err) != "worktree_branch_in_use" {
		t.Errorf("branch in use: code %q (%v)", apperr.Code(err), err)
	}
	// Validation: bad branch, non-empty dir, existing file, option-like branch.
	if err := r.WorktreeAdd(bg, filepath.Join(base, "wt4"), "bad name", true); apperr.Code(err) != "invalid_ref_name" {
		t.Errorf("bad branch: %q", apperr.Code(err))
	}
	if err := r.WorktreeAdd(bg, filepath.Join(base, "wt4"), "--detach", true); apperr.Code(err) != "invalid_ref_name" {
		t.Errorf("dash branch: %q", apperr.Code(err))
	}
	if err := r.WorktreeAdd(bg, p1, "feat/y", true); apperr.Code(err) != "dir_not_empty" {
		t.Errorf("non-empty dir: %q (%v)", apperr.Code(err), err)
	}
	// An existing empty directory is fine.
	empty := filepath.Join(base, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.WorktreeAdd(bg, empty, "feat/e", true); err != nil {
		t.Errorf("empty dir: %v", err)
	}
	_ = r.WorktreeRemove(bg, empty, false)

	// Refuse main and (when opened inside it) the repo's own worktree.
	if err := r.WorktreeRemove(bg, dir, true); apperr.Code(err) != "worktree_main" {
		t.Errorf("remove main: %q", apperr.Code(err))
	}
	rw := openTest(t, p2)
	if err := rw.WorktreeRemove(bg, p2, true); apperr.Code(err) != "worktree_current" {
		t.Errorf("remove current: %q (%v)", apperr.Code(err), err)
	}
	if err := r.WorktreeRemove(bg, filepath.Join(base, "nowhere"), false); apperr.Code(err) != "worktree_unknown" {
		t.Errorf("unknown: %q", apperr.Code(err))
	}

	// Dirty worktree needs force.
	writeFile(t, p1, "dirty.txt", "x")
	if err := r.WorktreeRemove(bg, p1, false); apperr.Code(err) != "worktree_dirty" {
		t.Errorf("dirty: %q (%v)", apperr.Code(err), err)
	}
	if err := r.WorktreeRemove(bg, p1, true); err != nil {
		t.Errorf("force remove: %v", err)
	}
	if err := r.WorktreeRemove(bg, p2, false); err != nil {
		t.Errorf("remove clean: %v", err)
	}
	wts, _ = r.Worktrees(bg)
	if len(wts) != 1 {
		t.Errorf("after removal: %+v", wts)
	}
}

func TestParseWorktrees(t *testing.T) {
	out := "worktree D:/r\nHEAD aaaa\nbranch refs/heads/main\n\n" +
		"worktree D:/w 1\nHEAD bbbb\ndetached\nlocked because\n\n" +
		"worktree D:/gone\nHEAD cccc\nbranch refs/heads/x\nprunable gitdir file points to non-existent location\n\n"
	got := parseWorktrees(out)
	if len(got) != 3 || !got[0].Main || got[0].Branch != "main" || got[1].Main || !got[1].Detached || !got[1].Locked || got[1].Path != "D:/w 1" || !got[2].Prunable {
		t.Fatalf("got %+v", got)
	}
}

func TestLFSInfoWhenMissing(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	old := lfsProbeArgs
	lfsProbeArgs = []string{"lfs-definitely-missing", "version"} // git: not a git command, like a machine without git-lfs
	t.Cleanup(func() { lfsProbeArgs = old })
	info, err := r.LFSInfo(bg)
	if err != nil || info.Installed || len(info.Tracked) != 0 || info.Files != 0 {
		t.Fatalf("info = %+v, %v", info, err)
	}
	if err := r.LFSTrack(bg, "*.psd", false); apperr.Code(err) != "lfs_not_installed" {
		t.Errorf("track without lfs: %q (%v)", apperr.Code(err), err)
	}
	if err := r.LFSPull(bg, nil); apperr.Code(err) != "lfs_not_installed" {
		t.Errorf("pull without lfs: %q (%v)", apperr.Code(err), err)
	}
}

func TestLFSTrackUntrack(t *testing.T) {
	dir, run := newTestRepo(t)
	r := openTest(t, dir)
	info, err := r.LFSInfo(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Installed {
		t.Skip("git-lfs not installed")
	}
	if err := r.LFSTrack(bg, "*.psd", false); err != nil {
		t.Fatalf("track: %v", err)
	}
	info, _ = r.LFSInfo(bg)
	if len(info.Tracked) != 1 || info.Tracked[0] != "*.psd" {
		t.Fatalf("tracked = %+v", info.Tracked)
	}
	if !strings.Contains(run("status", "--porcelain"), ".gitattributes") {
		t.Error(".gitattributes should show as a change")
	}
	for _, bad := range []string{"", "--all", "a\nb"} {
		if err := r.LFSTrack(bg, bad, false); apperr.Code(err) != "invalid_lfs_pattern" {
			t.Errorf("pattern %q: code %q", bad, apperr.Code(err))
		}
	}
	if err := r.LFSTrack(bg, "*.psd", true); err != nil {
		t.Fatalf("untrack: %v", err)
	}
	info, _ = r.LFSInfo(bg)
	if len(info.Tracked) != 0 {
		t.Errorf("tracked after untrack = %+v", info.Tracked)
	}
}

func TestRemoteCRUD(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	if got, err := r.Remotes(bg); err != nil || len(got) != 0 {
		t.Fatalf("empty: %+v %v", got, err)
	}
	if err := r.RemoteAdd(bg, "origin", "https://user:secret@example.com/a/b.git"); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Remotes(bg)
	if len(got) != 1 || got[0].Name != "origin" || got[0].FetchURL != "https://example.com/a/b.git" || got[0].PushURL != got[0].FetchURL {
		t.Fatalf("remotes = %+v", got)
	}
	if strings.Contains(got[0].FetchURL+got[0].PushURL, "secret") {
		t.Error("credentials leaked")
	}
	if err := r.RemoteAdd(bg, "origin", "https://example.com/c.git"); apperr.Code(err) != "remote_exists" {
		t.Errorf("duplicate: %q", apperr.Code(err))
	}
	for _, bad := range []string{"", "-x", "a b", "a\tb", "a..b", "x\x01"} {
		if err := r.RemoteAdd(bg, bad, "https://example.com/x.git"); apperr.Code(err) != "invalid_remote_name" {
			t.Errorf("name %q: %q", bad, apperr.Code(err))
		}
	}
	for _, bad := range []string{"", "-oProxyCommand=x", "ext::sh -c x", "https://e.com/a\nb"} {
		if err := r.RemoteAdd(bg, "evil", bad); apperr.Code(err) != "invalid_remote_url" {
			t.Errorf("url %q: %q", bad, apperr.Code(err))
		}
	}
	if err := r.RemoteSetURL(bg, "origin", "ssh://git@example.com/a/b.git", true); err != nil {
		t.Fatal(err)
	}
	got, _ = r.Remotes(bg)
	if got[0].FetchURL != "https://example.com/a/b.git" || got[0].PushURL != "ssh://git@example.com/a/b.git" {
		t.Errorf("after push url: %+v", got)
	}
	if err := r.RemoteSetURL(bg, "origin", "ssh://git:pw@example.com/a/b.git", true); err != nil {
		t.Fatal(err)
	}
	if got, _ = r.Remotes(bg); got[0].PushURL != "ssh://git@example.com/a/b.git" {
		t.Errorf("ssh user kept, password dropped: %+v", got)
	}
	if err := r.RemoteSetURL(bg, "origin", "https://example.com/new.git", false); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoteRename(bg, "origin", "up"); err != nil {
		t.Fatal(err)
	}
	got, _ = r.Remotes(bg)
	if len(got) != 1 || got[0].Name != "up" || got[0].FetchURL != "https://example.com/new.git" {
		t.Errorf("after rename: %+v", got)
	}
	if err := r.RemoteRename(bg, "nope", "z"); apperr.Code(err) != "remote_not_found" {
		t.Errorf("rename missing: %q", apperr.Code(err))
	}
	if err := r.RemoteRemove(bg, "nope"); apperr.Code(err) != "remote_not_found" {
		t.Errorf("remove missing: %q", apperr.Code(err))
	}
	if err := r.RemoteRemove(bg, "up"); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Remotes(bg); len(got) != 0 {
		t.Errorf("after remove: %+v", got)
	}
}
