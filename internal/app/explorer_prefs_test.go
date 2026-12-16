package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
		if apperr.Code(err) != "invalid_request" {
			t.Errorf("%s: err = %v, want invalid_request", name, err)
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
	want := filepath.Join(root, "a.txt")
	if len(revealed) != 1 || revealed[0] != want || len(opened) != 1 || opened[0] != want {
		t.Fatalf("revealed %v opened %v, want %s", revealed, opened, want)
	}
	for _, bad := range []string{"../x", "/etc/passwd", "", `..\x`} {
		if err := a.RevealPath(info.ID, bad); apperr.Code(err) != "invalid_path" {
			t.Errorf("reveal %q: err = %v", bad, err)
		}
		if err := a.OpenPath(info.ID, bad); apperr.Code(err) != "invalid_path" {
			t.Errorf("open %q: err = %v", bad, err)
		}
	}
	// Programs and scripts are never started by "open with the default app".
	for _, exe := range []string{"setup.exe", "run.BAT", "x.cmd", "s.ps1", "a.vbs", "l.lnk", "i.msi", "t.sh", "App.app", "j.jar"} {
		if err := a.OpenPath(info.ID, exe); apperr.Code(err) != "open_refused" {
			t.Errorf("open %q: err = %v, want open_refused", exe, err)
		}
	}
	if len(opened) != 1 {
		t.Fatalf("refused files were opened: %v", opened)
	}
	if err := a.RevealPath("nope", "a.txt"); apperr.Code(err) != "repo_not_open" {
		t.Errorf("unknown repo: %v", err)
	}
}
