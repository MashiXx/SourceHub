package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sourcehub/internal/vcs"
)

func TestLoadMissingGivesDefaults(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "nope", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "system" {
		t.Fatalf("theme = %q", s.Theme)
	}
	if s.Recent == nil || len(s.Recent) != 0 {
		t.Fatalf("recent = %#v", s.Recent)
	}
	if s.OpenTabs == nil || s.KindChoice == nil {
		t.Fatal("nil OpenTabs or KindChoice")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	s, _ := Load(path)
	s.Theme = "dark"
	s.OpenTabs = []string{`D:\repo1`, `D:\repo2`}
	s.KindChoice[`D:\repo1`] = vcs.Kind("git")
	s.Touch(RecentRepo{Path: `D:\repo1`, Name: "repo1", Kind: vcs.Kind("git"), OpenedAt: 42})
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "dark" || len(got.OpenTabs) != 2 || got.OpenTabs[1] != `D:\repo2` {
		t.Fatalf("got %#v", got)
	}
	if got.KindChoice[`D:\repo1`] != vcs.Kind("git") {
		t.Fatalf("kindChoice %#v", got.KindChoice)
	}
	if len(got.Recent) != 1 || got.Recent[0].Name != "repo1" || got.Recent[0].OpenedAt != 42 {
		t.Fatalf("recent %#v", got.Recent)
	}
	// no temp files left behind
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("expected only settings.json, got %d entries", len(entries))
	}
}

func TestTouchDedupesAndCaps(t *testing.T) {
	s := &Settings{}
	s.Touch(RecentRepo{Path: `D:\a`, Name: "first"})
	s.Touch(RecentRepo{Path: `d:\A`, Name: "second"})
	if len(s.Recent) != 1 || s.Recent[0].Name != "second" {
		t.Fatalf("recent %#v", s.Recent)
	}
	s = &Settings{}
	for i := 0; i < 25; i++ {
		s.Touch(RecentRepo{Path: fmt.Sprintf(`D:\r%d`, i)})
	}
	if len(s.Recent) != 20 {
		t.Fatalf("len = %d", len(s.Recent))
	}
	if s.Recent[0].Path != `D:\r24` || s.Recent[19].Path != `D:\r5` {
		t.Fatalf("order: first %s last %s", s.Recent[0].Path, s.Recent[19].Path)
	}
	// re-touching an existing one moves it to front without growing
	s.Touch(RecentRepo{Path: `d:\R10`})
	if len(s.Recent) != 20 || s.Recent[0].Path != `d:\R10` {
		t.Fatalf("retouch: %#v", s.Recent[0])
	}
}

func TestCorruptFileGivesDefaultsAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "system" || s.Recent == nil {
		t.Fatalf("not defaults: %#v", s)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original should be moved, stat err = %v", err)
	}
	b, err := os.ReadFile(path + ".bak")
	if err != nil || string(b) != "{not json" {
		t.Fatalf("backup: %q %v", b, err)
	}
}

func TestLoadNormalizesNulls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"recent":null,"openTabs":null,"kindChoice":null,"theme":""}`), 0o644)
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "system" || s.Recent == nil || s.OpenTabs == nil || s.KindChoice == nil {
		t.Fatalf("not normalized: %#v", s)
	}
}

func TestLoadReadErrorIsReturned(t *testing.T) {
	// A path that exists but cannot be read as a file (here: a directory) must
	// not silently become defaults — the caller would then overwrite it.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err == nil {
		t.Fatalf("want error, got %#v", s)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("read error must not be treated as corruption")
	}
}

// If the corrupt file can't be moved aside, Load must fail (not return
// defaults) so the caller never saves over the only copy.
func TestCorruptFileBackupFailureIsError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A non-empty directory at the backup path makes both Remove and Rename fail.
	if err := os.MkdirAll(filepath.Join(path+".bak", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err == nil || s != nil {
		t.Fatalf("Load = %+v, %v; want error", s, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{broken" {
		t.Fatalf("original changed: %q", b)
	}
}
