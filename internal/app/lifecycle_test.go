package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// statusRepo is a fakeRepo with a settable unstaged list that records discards
// and credentials.
type statusRepo struct {
	fakeRepo
	mu        sync.Mutex
	unstaged  []vcs.FileChange
	discarded [][]vcs.FileChange
	user      string
	viaStdin  *bool
}

func (s *statusRepo) Status(context.Context) (vcs.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return vcs.Status{Branch: "main", Unstaged: append([]vcs.FileChange(nil), s.unstaged...)}, nil
}

func (s *statusRepo) Discard(_ context.Context, cs []vcs.FileChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discarded = append(s.discarded, cs)
	return nil
}

func (s *statusRepo) DiscardChecked(ctx context.Context, cs []vcs.FileChange, verify func(context.Context) error) error {
	if err := verify(ctx); err != nil {
		return err
	}
	return s.Discard(ctx, cs)
}

func (s *statusRepo) SetCredentials(user, _ string) { s.user = user }

func newStatusApp(t *testing.T) (*App, func(root string) *statusRepo) {
	t.Helper()
	a, _, _, _ := newTestApp(t)
	var mu sync.Mutex
	fakes := map[string]*statusRepo{}
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) {
		mu.Lock()
		defer mu.Unlock()
		f := &statusRepo{fakeRepo: fakeRepo{root: root}}
		fakes[root] = f
		return f, nil
	}
	return a, func(root string) *statusRepo {
		mu.Lock()
		defer mu.Unlock()
		return fakes[root]
	}
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerationIncreasesOnReopen(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	dir := makeRepoDir(t, ".git")
	i1, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := a.OpenRepo(dir)
	if i1.Generation == 0 || again.Generation != i1.Generation {
		t.Fatalf("open twice: %d then %d", i1.Generation, again.Generation)
	}
	a.CloseRepo(i1.ID)
	i2, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if i2.ID != i1.ID || i2.Generation <= i1.Generation {
		t.Fatalf("reopen generation %d, first %d", i2.Generation, i1.Generation)
	}
	other, _ := a.OpenRepo(makeRepoDir(t, ".git"))
	if other.Generation <= i2.Generation {
		t.Fatalf("generations must increase app-wide: %d after %d", other.Generation, i2.Generation)
	}
}

func TestFingerprints(t *testing.T) {
	a, _ := newStatusApp(t)
	dir := makeRepoDir(t, ".git")
	writeFile(t, filepath.Join(dir, "a.txt"), "one")
	writeFile(t, filepath.Join(dir, "d", "x.txt"), "x")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp, err := a.Fingerprints(info.ID, []string{"a.txt", "d", "gone.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fp["a.txt"], "file:3:") || !strings.HasPrefix(fp["d"], "dir:") || fp["gone.txt"] != "absent" {
		t.Fatalf("fingerprints = %v", fp)
	}
	// Same size, different content: still a different fingerprint.
	writeFile(t, filepath.Join(dir, "a.txt"), "two")
	writeFile(t, filepath.Join(dir, "d", "y.txt"), "new file in dir")
	fp2, _ := a.Fingerprints(info.ID, []string{"a.txt", "d"})
	if fp2["a.txt"] == fp["a.txt"] || fp2["d"] == fp["d"] {
		t.Fatalf("change not detected: %v vs %v", fp, fp2)
	}
	bads := []string{"../outside", "/abs", ""}
	if runtime.GOOS == "windows" { // a legal relative file name elsewhere
		bads = append(bads, `C:\x`)
	}
	for _, bad := range bads {
		if _, err := a.Fingerprints(info.ID, []string{bad}); apperr.Code(err) != "invalid_path" {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestDiscardCheckedDetectsChange(t *testing.T) {
	a, fake := newStatusApp(t)
	dir := makeRepoDir(t, ".git")
	writeFile(t, filepath.Join(dir, "a.txt"), "edit 1")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := fake(dir)
	ch := []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}}
	f.unstaged = ch
	fps, err := a.Fingerprints(info.ID, []string{"a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	// The user keeps editing while the dialog is open.
	writeFile(t, filepath.Join(dir, "a.txt"), "edit 2")
	err = a.DiscardChecked(info.ID, info.Generation, ch, fps)
	if apperr.Code(err) != "changed_since_confirm" {
		t.Fatalf("err = %v", err)
	}
	if ps := wireParams(t, err.Error())["paths"]; ps == nil || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("params = %v", ps)
	}
	if len(f.discarded) != 0 {
		t.Fatal("nothing may be discarded")
	}
	// Reviewed again: fresh fingerprints go through.
	fps, _ = a.Fingerprints(info.ID, []string{"a.txt"})
	if err := a.DiscardChecked(info.ID, info.Generation, ch, fps); err != nil {
		t.Fatal(err)
	}
	if len(f.discarded) != 1 {
		t.Fatalf("discards = %v", f.discarded)
	}
}

func TestDiscardCheckedStatusAndFingerprintGaps(t *testing.T) {
	a, fake := newStatusApp(t)
	dir := makeRepoDir(t, ".git")
	writeFile(t, filepath.Join(dir, "a.txt"), "x")
	info, _ := a.OpenRepo(dir)
	f := fake(dir)
	ch := []vcs.FileChange{{Path: "a.txt", Kind: vcs.Untracked}}
	fps, _ := a.Fingerprints(info.ID, []string{"a.txt"})

	f.unstaged = []vcs.FileChange{{Path: "a.txt", Kind: vcs.Added}} // added externally
	if err := a.DiscardChecked(info.ID, info.Generation, ch, fps); apperr.Code(err) != "changed_since_confirm" {
		t.Fatalf("kind change: err = %v", err)
	}
	f.unstaged = ch
	if err := a.DiscardChecked(info.ID, info.Generation, ch, map[string]string{}); apperr.Code(err) != "changed_since_confirm" {
		t.Fatalf("missing fingerprint: err = %v", err)
	}
	if len(f.discarded) != 0 {
		t.Fatal("nothing may be discarded")
	}
}

func TestDiscardCheckedStaleGeneration(t *testing.T) {
	a, fake := newStatusApp(t)
	dir := makeRepoDir(t, ".git")
	writeFile(t, filepath.Join(dir, "a.txt"), "x")
	info, _ := a.OpenRepo(dir)
	ch := []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}}
	fps, _ := a.Fingerprints(info.ID, []string{"a.txt"})
	a.CloseRepo(info.ID)
	if err := a.DiscardChecked(info.ID, info.Generation, ch, fps); apperr.Code(err) != "repo_not_open" {
		t.Fatalf("closed: err = %v", err)
	}
	info2, _ := a.OpenRepo(dir)
	fake(dir).unstaged = ch
	if err := a.DiscardChecked(info.ID, info.Generation, ch, fps); apperr.Code(err) != "stale_repo" {
		t.Fatalf("reopened: err = %v", err)
	}
	if len(fake(dir).discarded) != 0 {
		t.Fatal("stale call must not discard")
	}
	if err := a.DiscardChecked(info2.ID, info2.Generation, ch, fps); err != nil {
		t.Fatal(err)
	}
}

// End to end with real git: a tracked file edited while the confirmation is
// open keeps its newer content.
func TestDiscardCheckedRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	a := NewApp(filepath.Join(t.TempDir(), "settings.json"), nil)
	a.watch = nil
	t.Cleanup(func() { shutdownApp(a) })
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	p := filepath.Join(dir, "f.txt")
	writeFile(t, p, "base\n")
	run("add", "f.txt")
	run("commit", "-q", "-m", "init")
	writeFile(t, p, "edit seen in dialog\n")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := a.Status(info.ID)
	if err != nil || len(st.Unstaged) != 1 {
		t.Fatalf("status %+v %v", st, err)
	}
	fps, err := a.Fingerprints(info.ID, []string{"f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, "newer edit made while confirming\n")
	if err := a.DiscardChecked(info.ID, info.Generation, st.Unstaged, fps); apperr.Code(err) != "changed_since_confirm" {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "newer edit made while confirming\n" {
		t.Fatalf("content lost: %q", b)
	}
	fps, _ = a.Fingerprints(info.ID, []string{"f.txt"})
	if err := a.DiscardChecked(info.ID, info.Generation, st.Unstaged, fps); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.ReplaceAll(string(b), "\r\n", "\n") != "base\n" {
		t.Fatalf("not discarded: %q", b)
	}
}

func TestSetCredentialsStaleGeneration(t *testing.T) {
	a, fake := newStatusApp(t)
	dir := makeRepoDir(t, ".git")
	info, _ := a.OpenRepo(dir)
	a.CloseRepo(info.ID)
	info2, _ := a.OpenRepo(dir)
	// A sign-in submitted for the first instance must not sign in the new one.
	if err := a.SetCredentials(info.ID, info.Generation, "old", "pw"); apperr.Code(err) != "stale_repo" {
		t.Fatalf("err = %v", err)
	}
	if fake(dir).user != "" {
		t.Fatal("stale credentials applied")
	}
	if err := a.SetCredentials(info2.ID, info2.Generation, "new", "pw"); err != nil {
		t.Fatal(err)
	}
	if fake(dir).user != "new" {
		t.Fatal("credentials not applied")
	}
	a.CloseRepo(info2.ID)
	if err := a.SetCredentials(info2.ID, info2.Generation, "x", "pw"); apperr.Code(err) != "repo_not_open" {
		t.Fatalf("closed: err = %v", err)
	}
}

type stdinRepo struct {
	statusRepo
	stdin bool
}

func (s *stdinRepo) PasswordViaStdin() bool { return s.stdin }

func TestCredentialInfo(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	stdin := false
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) {
		return &stdinRepo{statusRepo: statusRepo{fakeRepo: fakeRepo{root: root}}, stdin: stdin}, nil
	}
	info, _ := a.OpenRepo(makeRepoDir(t, ".git"))
	if ci, err := a.CredentialInfo(info.ID); err != nil || ci.ViaStdin {
		t.Fatalf("old svn: %+v %v", ci, err)
	}
	stdin = true
	info2, _ := a.OpenRepo(makeRepoDir(t, ".git"))
	if ci, _ := a.CredentialInfo(info2.ID); !ci.ViaStdin {
		t.Fatal("new svn must report stdin")
	}
	for v, want := range map[string]bool{"1.9.7": false, "1.10.0": true, "1.14.3": true, "2.0": true, "": false, "x": false} {
		if got := svnVersionAtLeast(v, 1, 10); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

// A linked git dir that cannot be watched marks the repo degraded (persistent
// in WatchStatus, emitted once), without stopping auto-refresh; a full failure
// overrides it; a reopen starts healthy.
func TestWatchDegraded(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	degrade := make(chan struct{})
	a.watch = func(ctx context.Context, root string, onChange func(bool), onDegraded func(error)) error {
		select {
		case <-degrade:
			onDegraded(apperr.Wrap("watch_degraded", errors.New("Access is denied."), "dir", "C:/x/.git/worktrees/w", "reason", "inaccessible"))
		default:
		}
		<-ctx.Done()
		return nil
	}
	close(degrade)
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := rec.next(t)
	we, ok := e.data.(WatchError)
	if e.name != EventWatchError || !ok || wireCode(t, we.Error) != "watch_degraded" {
		t.Fatalf("event = %+v", e)
	}
	ws := a.WatchStatus(info.ID)
	if wireCode(t, ws) != "watch_degraded" || wireParams(t, ws)["reason"] != "inaccessible" {
		t.Fatalf("WatchStatus = %q", ws)
	}
	a.CloseRepo(info.ID)
	if a.WatchStatus(info.ID) != "" {
		t.Fatal("closed repo must report nothing")
	}
	a.watch = func(ctx context.Context, root string, onChange func(bool), onDegraded func(error)) error {
		onDegraded(errors.New("plain error"))
		return errors.New("root failed")
	}
	info2, _ := a.OpenRepo(dir)
	for i := 0; i < 2; i++ {
		rec.next(t)
	}
	if ws := a.WatchStatus(info2.ID); wireCode(t, ws) != "watch_failed" {
		t.Fatalf("full failure must win: %q", ws)
	}
}

func TestSettingsNoticeCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, "{oops")
	a := NewApp(path, nil)
	a.watch = nil
	t.Cleanup(func() { shutdownApp(a) })
	n := a.SettingsNotice()
	if n.BackupPath == "" || n.ReadOnly || !strings.Contains(n.BackupPath, ".corrupt-") {
		t.Fatalf("notice = %+v", n)
	}
	if b, err := os.ReadFile(n.BackupPath); err != nil || string(b) != "{oops" {
		t.Fatalf("backup %q %v", b, err)
	}
	if again := a.SettingsNotice(); again != (SettingsNotice{}) {
		t.Fatalf("second notice = %+v", again)
	}
	healthy := NewApp(filepath.Join(t.TempDir(), "settings.json"), nil)
	healthy.watch = nil
	t.Cleanup(func() { shutdownApp(healthy) })
	if n := healthy.SettingsNotice(); n != (SettingsNotice{}) {
		t.Fatalf("healthy notice = %+v", n)
	}
}

// A settings save that fails while opening a tab (no error return) is
// reported as settings:error.
func TestBackgroundSettingsSaveFailureEmitted(t *testing.T) {
	a, rec, settingsPath, _ := newTestApp(t)
	// A directory where the settings file should be makes every save fail.
	if err := os.MkdirAll(filepath.Join(settingsPath, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenRepo(makeRepoDir(t, ".git")); err != nil {
		t.Fatal(err)
	}
	e := rec.next(t)
	se, ok := e.data.(SettingsError)
	if e.name != EventSettingsError || !ok || wireCode(t, se.Error) != "settings_save_failed" {
		t.Fatalf("event = %+v", e)
	}
	if err := a.SetTheme("dark"); apperr.Code(err) != "settings_save_failed" {
		t.Fatalf("SetTheme err = %v", err)
	}
}

func TestFingerprintDetectsSameSizeEditWithRestoredMtime(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.bin")
	writeFile(t, p, strings.Repeat("a", 9<<20))
	fi, _ := os.Stat(p)
	before, err := fingerprint(context.Background(), dir, "big.bin")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	b[len(b)-5] = 'Z'
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, _ := fingerprint(context.Background(), dir, "big.bin")
	if before == after {
		t.Fatal("same-size edit with restored mtime not detected on a >8MB file")
	}
	// Same for a file inside a directory.
	writeFile(t, filepath.Join(dir, "d", "x.txt"), "one")
	d1, _ := fingerprint(context.Background(), dir, "d")
	st, _ := os.Stat(filepath.Join(dir, "d", "x.txt"))
	writeFile(t, filepath.Join(dir, "d", "x.txt"), "two")
	os.Chtimes(filepath.Join(dir, "d", "x.txt"), st.ModTime(), st.ModTime())
	if d2, _ := fingerprint(context.Background(), dir, "d"); d1 == d2 {
		t.Fatal("directory content change not detected")
	}
}

func TestFingerprintFailsClosedBeyondDirLimit(t *testing.T) {
	old := fingerprintDirMax
	fingerprintDirMax = 5
	t.Cleanup(func() { fingerprintDirMax = old })
	dir := t.TempDir()
	for i := 0; i < 10; i++ {
		writeFile(t, filepath.Join(dir, "d", string(rune('a'+i))+".txt"), "x")
	}
	if _, err := fingerprint(context.Background(), dir, "d"); apperr.Code(err) != "fingerprint_limit" {
		t.Fatalf("err = %v", err)
	}
	fingerprintDirMax = 100
	fp1, err := fingerprint(context.Background(), dir, "d")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "d", "j.txt"), "changed beyond the old limit")
	if fp2, _ := fingerprint(context.Background(), dir, "d"); fp1 == fp2 {
		t.Fatal("change not detected")
	}
}

func TestFingerprintCanceled(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "d", "a.txt"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fingerprint(ctx, dir, "d"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

// checkedRepo records that the app hands its verification to the repository
// (so it runs inside the repository's write queue).
type checkedRepo struct {
	statusRepo
	verifyInside bool
}

func (c *checkedRepo) DiscardChecked(ctx context.Context, cs []vcs.FileChange, verify func(context.Context) error) error {
	if err := verify(ctx); err != nil {
		return err
	}
	c.verifyInside = true
	return c.Discard(ctx, cs)
}

func TestDiscardCheckedUsesRepositoryQueueHook(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	var c *checkedRepo
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) {
		c = &checkedRepo{statusRepo: statusRepo{fakeRepo: fakeRepo{root: root}}}
		return c, nil
	}
	dir := makeRepoDir(t, ".git")
	writeFile(t, filepath.Join(dir, "a.txt"), "x")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	ch := []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}}
	c.unstaged = ch
	fps, _ := a.Fingerprints(info.ID, []string{"a.txt"})
	if err := a.DiscardChecked(info.ID, info.Generation, ch, fps); err != nil {
		t.Fatal(err)
	}
	if !c.verifyInside {
		t.Fatal("verification did not go through the repository hook")
	}
}

func TestFingerprintDeadlineIsClearError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "d", "a.txt"), "x")
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(5 * time.Millisecond)
	_, err := fingerprint(ctx, dir, "d")
	if apperr.Code(fpErr(err)) != "fingerprint_timeout" {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscardCheckedRefusesRepoWithoutCheckedHook(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) { return &fakeRepo{root: root}, nil }
	dir := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.DiscardChecked(info.ID, info.Generation, nil, map[string]string{}); apperr.Code(err) != "unsupported" {
		t.Fatalf("err = %v", err)
	}
}

// A submodule row is fingerprinted by gitlink/HEAD/status, not by hashing its worktree.
func TestFingerprintGitlinkIgnoresWorktreeSize(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	old := fingerprintDirMax
	fingerprintDirMax = 3 // a tree walk of the submodule would fail with fingerprint_limit
	t.Cleanup(func() { fingerprintDirMax = old })
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	sub, parent := t.TempDir(), t.TempDir()
	git(sub, "init", "-q")
	for i := 0; i < 8; i++ {
		writeFile(t, filepath.Join(sub, string(rune('a'+i))+".txt"), "x")
	}
	git(sub, "add", "-A")
	git(sub, "commit", "-q", "-m", "init")
	git(parent, "init", "-q")
	git(parent, "submodule", "add", "-q", sub, "mod")
	fp1, err := fingerprint(context.Background(), parent, "mod")
	if err != nil || !strings.HasPrefix(fp1, "gitlink:") {
		t.Fatalf("fp = %q err = %v", fp1, err)
	}
	writeFile(t, filepath.Join(parent, "mod", "a.txt"), "changed")
	fp2, _ := fingerprint(context.Background(), parent, "mod")
	if fp1 == fp2 {
		t.Fatal("submodule change not detected")
	}
}
