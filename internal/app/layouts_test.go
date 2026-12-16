package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/settings"
)

func TestLayoutsAtomicAndLimits(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	l, err := a.LayoutsLoad()
	if err != nil || l.Current != "" || l.Saved == nil || len(l.Saved) != 0 {
		t.Fatalf("fresh store = %+v, %v", l, err)
	}
	if err := a.LayoutSaveCurrent(`{"version":1}`); err != nil {
		t.Fatal(err)
	}
	// Written to layouts.json next to settings.json, not into settings.json.
	path := settings.LayoutsPath(settingsPath)
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `"current":{"version":1}`) {
		t.Fatalf("layouts.json = %s (%v)", b, err)
	}
	if s, _ := os.ReadFile(settingsPath); strings.Contains(string(s), "version") {
		t.Fatal("the layout must not be written into settings.json")
	}
	ents, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("temp file left: %s", e.Name())
		}
	}
	// Limits.
	big := `{"x":"` + strings.Repeat("a", settings.LayoutMaxBytes) + `"}`
	if err := a.LayoutSaveCurrent(big); apperr.Code(err) != "layout_too_large" {
		t.Fatalf("big current: %v", err)
	}
	if err := a.LayoutSaveAs("Big", big, false); apperr.Code(err) != "layout_too_large" {
		t.Fatalf("big saveAs: %v", err)
	}
	if err := a.LayoutSaveCurrent(`[1]`); apperr.Code(err) != "invalid_request" {
		t.Fatalf("non-object: %v", err)
	}
	for _, n := range []string{"", "   ", strings.Repeat("x", 61)} {
		if err := a.LayoutSaveAs(n, `{}`, false); apperr.Code(err) != "layout_name_invalid" {
			t.Fatalf("name %q: %v", n, err)
		}
	}
	// A fresh App reads what was saved.
	if err := a.LayoutSaveAs("  Review  ", `{"v":2}`, false); err != nil {
		t.Fatal(err)
	}
	b3 := NewApp(settingsPath, nil)
	t.Cleanup(func() { shutdownApp(b3) })
	l, err = b3.LayoutsLoad()
	if err != nil || l.Current != `{"version":1}` || l.Saved["Review"] != `{"v":2}` {
		t.Fatalf("reloaded = %+v, %v", l, err)
	}
	// Rename and delete.
	if err := a.LayoutRename("Review", "  Diff  "); err != nil {
		t.Fatal(err)
	}
	if err := a.LayoutRename("nope", "x"); apperr.Code(err) != "invalid_request" {
		t.Fatalf("rename missing: %v", err)
	}
	if err := a.LayoutRename("Diff", ""); apperr.Code(err) != "layout_name_invalid" {
		t.Fatalf("rename to empty: %v", err)
	}
	if err := a.LayoutDelete("Diff"); err != nil {
		t.Fatal(err)
	}
	if err := a.LayoutDelete("Diff"); err != nil {
		t.Fatalf("deleting a missing layout is a no-op: %v", err)
	}
	l, _ = a.LayoutsLoad()
	if len(l.Saved) != 0 {
		t.Fatalf("saved after delete = %v", l.Saved)
	}
}

func TestLayoutSaveAsOverwrite(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	if err := a.LayoutSaveAs("Mine", `{"v":1}`, false); err != nil {
		t.Fatal(err)
	}
	if err := a.LayoutSaveAs("Mine", `{"v":2}`, false); apperr.Code(err) != "layout_exists" {
		t.Fatalf("save over existing without overwrite: %v", err)
	}
	l, _ := a.LayoutsLoad()
	if l.Saved["Mine"] != `{"v":1}` {
		t.Fatalf("refused save changed the layout: %v", l.Saved)
	}
	if err := a.LayoutSaveAs("Mine", `{"v":2}`, true); err != nil {
		t.Fatal(err)
	}
	l, _ = a.LayoutsLoad()
	if l.Saved["Mine"] != `{"v":2}` {
		t.Fatalf("overwrite: %v", l.Saved)
	}
	if err := a.LayoutSaveAs("Other", `{"v":3}`, false); err != nil {
		t.Fatal(err)
	}
	if err := a.LayoutRename("Other", "Mine"); apperr.Code(err) != "layout_exists" {
		t.Fatalf("rename onto existing: %v", err)
	}
	// Renaming to the same name (only case/space changed) is allowed.
	if err := a.LayoutRename("Other", " Other "); err != nil {
		t.Fatal(err)
	}
}

func TestLayoutsCorruptFileIgnoredWithBackup(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settings.LayoutsPath(settingsPath), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewApp(settingsPath, nil)
	t.Cleanup(func() { shutdownApp(a) })
	l, err := a.LayoutsLoad()
	if err != nil || l.Current != "" || len(l.Saved) != 0 {
		t.Fatalf("corrupt layouts: %+v, %v", l, err)
	}
	m, _ := filepath.Glob(filepath.Join(dir, "layouts.json.corrupt-*.bak"))
	if len(m) != 1 {
		t.Fatalf("backups = %v", m)
	}
	// The first load reports the backup (the UI shows a notice), later loads don't.
	if l.Backup != m[0] {
		t.Fatalf("backup notice = %q, want %q", l.Backup, m[0])
	}
	if l, _ = a.LayoutsLoad(); l.Backup != "" {
		t.Fatalf("backup reported twice: %q", l.Backup)
	}
	// The store works again after the reset.
	if err := a.LayoutSaveCurrent(`{"version":1}`); err != nil {
		t.Fatal(err)
	}
}

func TestLayoutSaveFailureKeepsMemoryAndRetries(t *testing.T) {
	a, _, settingsPath, _ := newTestApp(t)
	if err := a.LayoutSaveCurrent(`{"v":1}`); err != nil {
		t.Fatal(err)
	}
	if err := a.LayoutSaveAs("Keep", `{"k":1}`, false); err != nil {
		t.Fatal(err)
	}
	orig := saveLayoutsFile
	fail := true
	saveLayoutsFile = func(l *settings.Layouts, path string) error {
		if fail {
			return errors.New("disk full")
		}
		return orig(l, path)
	}
	t.Cleanup(func() { saveLayoutsFile = orig })

	if err := a.LayoutSaveCurrent(`{"v":2}`); apperr.Code(err) != "settings_save_failed" {
		t.Fatalf("current: %v", err)
	}
	if err := a.LayoutSaveAs("New", `{"n":1}`, false); apperr.Code(err) != "settings_save_failed" {
		t.Fatalf("saveAs: %v", err)
	}
	if err := a.LayoutRename("Keep", "Moved"); apperr.Code(err) != "settings_save_failed" {
		t.Fatalf("rename: %v", err)
	}
	if err := a.LayoutDelete("Keep"); apperr.Code(err) != "settings_save_failed" {
		t.Fatalf("delete: %v", err)
	}
	l, _ := a.LayoutsLoad()
	if l.Current != `{"v":1}` || len(l.Saved) != 1 || l.Saved["Keep"] != `{"k":1}` {
		t.Fatalf("memory changed by failed saves: %+v", l)
	}
	// The same save is retried (not skipped as "unchanged") once the disk works.
	fail = false
	if err := a.LayoutSaveCurrent(`{"v":2}`); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(settings.LayoutsPath(settingsPath))
	if !strings.Contains(string(b), `"current":{"v":2}`) {
		t.Fatalf("retry not written: %s", b)
	}
}
