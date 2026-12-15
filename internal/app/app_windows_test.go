//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// A settings file that is briefly unreadable (locked by AV/OneDrive) must not
// be overwritten with defaults later in the session.
func TestLockedSettingsAreNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	orig := []byte(`{"recent":[{"path":"D:\\keep","name":"keep","kind":"git","openedAt":1}],"openTabs":[],"kindChoice":{},"theme":"light"}`)
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	p, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp(path, nil)
	a.watch = nil
	windows.CloseHandle(h) // lock released; a save now would succeed

	if !a.settingsReadOnly {
		t.Fatal("settingsReadOnly not set after read error")
	}
	if err := a.SetTheme("dark"); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if got := a.GetSettings().Theme; got != "dark" {
		t.Fatalf("in-memory theme = %q", got)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != string(orig) {
		t.Fatalf("settings file was modified: %s (%v)", b, err)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("locked file must not be treated as corrupt")
	}
}
