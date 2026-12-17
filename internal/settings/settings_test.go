package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"sourcehub/internal/fsx"
	"strconv"
	"testing"
	"time"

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
	if s.Language != "en" {
		t.Fatalf("default language = %q, want en", s.Language)
	}
}

func TestLanguageNormalize(t *testing.T) {
	for in, want := range map[string]string{"": "en", "en": "en", "vi": "vi", "fr": "en"} {
		s := &Settings{Language: in}
		s.normalize()
		if s.Language != want {
			t.Errorf("normalize(%q) = %q, want %q", in, s.Language, want)
		}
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
	baks, _ := filepath.Glob(path + ".corrupt-*.bak")
	if len(baks) != 1 {
		t.Fatalf("backups %v", baks)
	}
	b, err := os.ReadFile(baks[0])
	if err != nil || string(b) != "{not json" {
		t.Fatalf("backup: %q %v", b, err)
	}
}

// Review round 3 item 13: recovery never deletes an earlier backup (the
// legacy .bak or an earlier corrupt-*.bak) and keeps the newest 5.
func TestCorruptBackupsAreUniqueAndCapped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path+".bak", []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldNow := now
	t.Cleanup(func() { now = oldNow })
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	same := base
	now = func() time.Time { return same } // same instant twice: names must still differ
	var made []string
	for i := range 8 {
		if i >= 2 {
			same = base.Add(time.Duration(i) * time.Second)
		}
		if err := os.WriteFile(path, []byte("{broken "+strconv.Itoa(i)), 0o644); err != nil {
			t.Fatal(err)
		}
		s, bak, err := LoadReport(path)
		if err != nil || s == nil || bak == "" {
			t.Fatalf("LoadReport %d = %v %q %v", i, s, bak, err)
		}
		if b, _ := os.ReadFile(bak); string(b) != "{broken "+strconv.Itoa(i) {
			t.Fatalf("backup %d holds %q", i, b)
		}
		made = append(made, bak)
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != "legacy" {
		t.Fatalf("legacy backup changed: %q", b)
	}
	baks, _ := filepath.Glob(path + ".corrupt-*.bak")
	if len(baks) != MaxCorruptBackups {
		t.Fatalf("backups kept: %v", baks)
	}
	for _, want := range made[len(made)-MaxCorruptBackups:] {
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("newest backup %s removed", want)
		}
	}
}

// Save reports failures (the app surfaces them as settings_save_failed).
func TestSaveFailureIsError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o755); err != nil { // a non-empty dir in the way
		t.Fatal(err)
	}
	if err := defaults().Save(path); err == nil {
		t.Fatal("Save over a directory returned nil")
	}
	if tmps, _ := filepath.Glob(filepath.Join(dir, "settings.json.tmp*")); len(tmps) != 0 {
		t.Fatalf("temp files left: %v", tmps)
	}
	blocker := filepath.Join(dir, "file")
	os.WriteFile(blocker, nil, 0o644)
	if err := defaults().Save(filepath.Join(blocker, "settings.json")); err == nil {
		t.Fatal("Save under a file returned nil")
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
	oldRename := rename
	t.Cleanup(func() { rename = oldRename })
	rename = func(string, string) error { return os.ErrPermission }
	s, err := Load(path)
	if err == nil || s != nil {
		t.Fatalf("Load = %+v, %v; want error", s, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{broken" {
		t.Fatalf("original changed: %q", b)
	}
}

func TestTouchKeepsCaseDistinctPathsOnCaseSensitiveVolume(t *testing.T) {
	old := fsx.CaseInsensitive
	t.Cleanup(func() { fsx.CaseInsensitive = old })
	fsx.CaseInsensitive = func(string) bool { return false }
	s := &Settings{}
	s.Touch(RecentRepo{Path: "/r/Foo", Name: "Foo"})
	s.Touch(RecentRepo{Path: "/r/foo", Name: "foo"})
	if len(s.Recent) != 2 {
		t.Fatalf("recent = %+v", s.Recent)
	}
	fsx.CaseInsensitive = func(string) bool { return true }
	s.Touch(RecentRepo{Path: "/r/FOO", Name: "FOO"})
	if len(s.Recent) != 1 || s.Recent[0].Name != "FOO" {
		t.Fatalf("recent = %+v", s.Recent)
	}
}
