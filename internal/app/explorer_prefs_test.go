package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/settings"
)

func TestExplorerPrefsRoundTrip(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	if got := a.ExplorerPrefs("d:/r"); got != "" {
		t.Fatalf("unset prefs = %q, want empty", got)
	}
	in := `{"query":"x","widths":{"name":200}}`
	if err := a.SetExplorerPrefs("d:/r", in); err != nil {
		t.Fatal(err)
	}
	if got := a.ExplorerPrefs("d:/r"); got != in {
		t.Fatalf("prefs = %q, want %q", got, in)
	}
	s, err := settings.Load(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved bytes.Buffer
	if err := json.Compact(&saved, s.ExplorerPrefs["d:/r"]); err != nil || saved.String() != in {
		t.Fatalf("saved prefs = %q (%v)", s.ExplorerPrefs["d:/r"], err)
	}
	// GetSettings hands out a copy: changing it does not change the app's settings.
	g := a.GetSettings()
	g.ExplorerPrefs["d:/r"] = json.RawMessage(`{}`)
	if got := a.ExplorerPrefs("d:/r"); got != in {
		t.Fatalf("GetSettings shares the map: %q", got)
	}
	// "" removes the entry.
	if err := a.SetExplorerPrefs("d:/r", ""); err != nil {
		t.Fatal(err)
	}
	if got := a.ExplorerPrefs("d:/r"); got != "" {
		t.Fatalf("after clear = %q", got)
	}
}

func TestExplorerPrefsRejects(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	for name, v := range map[string]string{
		"too large":  `{"q":"` + strings.Repeat("a", 8*1024) + `"}`,
		"not json":   `{oops`,
		"not object": `[1,2]`,
	} {
		err := a.SetExplorerPrefs("d:/r", v)
		want := "invalid_request"
		if name == "too large" {
			want = "over_limit"
		}
		if apperr.Code(err) != want {
			t.Errorf("%s: err = %v, want %s", name, err, want)
		}
	}
	if err := a.SetExplorerPrefs("", `{}`); apperr.Code(err) != "invalid_request" {
		t.Errorf("empty id: err = %v", err)
	}
	if got := a.ExplorerPrefs("d:/r"); got != "" {
		t.Fatalf("rejected prefs stored: %q", got)
	}
}

func TestRevealAndOpenPath(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	root := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var revealed, opened []string
	oldReveal, oldOpen := launchReveal, launchOpen
	launchReveal = func(p string) error { revealed = append(revealed, p); return nil }
	launchOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { launchReveal, launchOpen = oldReveal, oldOpen })

	if err := a.RevealPath(info.ID, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(info.ID, "a.txt"); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(root, "a.txt"))
	if len(revealed) != 1 || revealed[0] != filepath.Join(root, "a.txt") || len(opened) != 1 || opened[0] != want {
		t.Fatalf("revealed %v opened %v, want %s", revealed, opened, want)
	}
	bads := []string{"../x", "/etc/passwd", ""}
	if runtime.GOOS == "windows" {
		bads = append(bads, `..\x`) // a separator only on Windows; elsewhere `..\x` is a legal file name
	}
	for _, bad := range bads {
		if err := a.RevealPath(info.ID, bad); apperr.Code(err) != "invalid_path" {
			t.Errorf("reveal %q: err = %v", bad, err)
		}
		if err := a.OpenPath(info.ID, bad); apperr.Code(err) != "invalid_path" {
			t.Errorf("open %q: err = %v", bad, err)
		}
	}
	if err := a.RevealPath("nope", "a.txt"); apperr.Code(err) != "repo_not_open" {
		t.Errorf("unknown repo: %v", err)
	}
}

// OpenPath only opens allowlisted, confined, regular, non-executable files.
func TestOpenPathAllowlist(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	root := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(root)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
	}
	var opened []string
	old := launchOpen
	launchOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { launchOpen = old })

	for _, ok := range []string{"logo.png", "README.md", "Doc.PDF", "src/main.go"} {
		write(ok, 0o644)
		if err := a.OpenPath(info.ID, ok); err != nil {
			t.Errorf("open %q: %v", ok, err)
		}
	}
	for _, bad := range []string{"gradlew", "configure", "tool.msc", "run.py", "app.js", "page.html", "setup.exe", "x.sh", "a.AppImage", "b.iqy", "macro.doc", "macro.XLS", "macro.ppt", "dir"} {
		if bad == "dir" {
			if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			write(bad, 0o644)
		}
		if err := a.OpenPath(info.ID, bad); apperr.Code(err) != "open_refused" {
			t.Errorf("open %q: err = %v, want open_refused", bad, err)
		}
	}
	if runtime.GOOS != "windows" {
		write("notes.txt", 0o755) // +x
		if err := a.OpenPath(info.ID, "notes.txt"); apperr.Code(err) != "open_refused" {
			t.Errorf("+x file: err = %v", err)
		}
	}
	// Symlinks: to a file outside the root, and a .txt name whose target is an .exe.
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("evil.exe", 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "link-out.txt")); err != nil {
		t.Logf("symlinks unavailable (%v): skipping the symlink cases", err)
	} else {
		if err := a.OpenPath(info.ID, "link-out.txt"); apperr.Code(err) != "open_refused" {
			t.Errorf("symlink outside: err = %v", err)
		}
		if err := os.Symlink(filepath.Join(root, "evil.exe"), filepath.Join(root, "innocent.txt")); err != nil {
			t.Fatal(err)
		}
		if err := a.OpenPath(info.ID, "innocent.txt"); apperr.Code(err) != "open_refused" {
			t.Errorf("symlink .txt -> .exe: err = %v", err)
		}
	}
	if len(opened) != 4 {
		t.Fatalf("opened %v, want only the 4 allowed files", opened)
	}
}

// Explorer's /select argument keeps a comma inside the quoted path.
func TestRevealCmdLine(t *testing.T) {
	got := revealCmdLine(`C:\repo\a,b.txt`)
	if got != `explorer.exe /select,"C:\repo\a,b.txt"` {
		t.Fatalf("cmdline = %s", got)
	}
	if got := revealCmdLine(`C:\r\/x`); !strings.HasSuffix(got, `"C:\r\/x"`) {
		t.Fatalf("cmdline = %s", got)
	}
}

// Opening a folder quotes it too: unquoted, Explorer splits D:\src\a,b at the comma.
func TestExplorerCmdLine(t *testing.T) {
	if got := explorerCmdLine(`D:\src\a,b`); got != `explorer.exe "D:\src\a,b"` {
		t.Fatalf("cmdline = %s", got)
	}
	if got := explorerCmdLine(`D:\x"y\/s`); got != `explorer.exe "D:\xy\/s"` {
		t.Fatalf("cmdline = %s", got)
	}
}

// The dev mock's OpenPath refusal uses the same allowlist as the backend.
func TestDevMockOpenListInStep(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "dev-mock.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const OPEN_SAFE_EXTS = '([^']*)'`).FindSubmatch(b)
	if m == nil {
		t.Fatal("OPEN_SAFE_EXTS not found in dev-mock.ts")
	}
	mock := strings.Fields(string(m[1]))
	want := append([]string(nil), SafeOpenExts...)
	sort.Strings(mock)
	sort.Strings(want)
	if strings.Join(mock, " ") != strings.Join(want, " ") {
		t.Fatalf("dev-mock OPEN_SAFE_EXTS = %v\nbackend SafeOpenExts = %v", mock, want)
	}
}

// A path that can't be resolved (EvalSymlinks fails through Windows junctions)
// is refused, never launched, so the UI reveals it instead.
func TestOpenPathUnresolvableIsRefused(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	root := makeRepoDir(t, ".git")
	info, err := a.OpenRepo(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var opened []string
	oldOpen, oldResolve := launchOpen, resolvePath
	launchOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { launchOpen, resolvePath = oldOpen, oldResolve })

	failOn := ""
	resolvePath = func(p string) (string, error) {
		if p == failOn {
			return "", errors.New("The system cannot find the path specified.")
		}
		return filepath.EvalSymlinks(p)
	}
	for _, f := range []string{root, filepath.Join(root, "a.png")} {
		failOn = f
		if err := a.OpenPath(info.ID, "a.png"); apperr.Code(err) != "open_refused" {
			t.Errorf("resolve fails on %s: err = %v, want open_refused", f, err)
		}
	}
	if len(opened) != 0 {
		t.Fatalf("launched without a resolved path: %v", opened)
	}
}

// A repo reached through a real junction (Windows) opens or is refused, but
// never fails with open_file_failed.
func TestOpenPathThroughJunction(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions are Windows only")
	}
	a, _, _, _ := newTestApp(t)
	real := makeRepoDir(t, ".git")
	if err := os.WriteFile(filepath.Join(real, "a.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); err != nil {
		t.Skipf("mklink /J: %v %s", err, out)
	}
	info, err := a.OpenRepo(link)
	if err != nil {
		t.Fatal(err)
	}
	var opened []string
	old := launchOpen
	launchOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { launchOpen = old })
	err = a.OpenPath(info.ID, "a.png")
	if err != nil && apperr.Code(err) != "open_refused" {
		t.Fatalf("through a junction: err = %v, want nil or open_refused", err)
	}
	t.Logf("through a junction: err = %v, opened %v", err, opened)
}
