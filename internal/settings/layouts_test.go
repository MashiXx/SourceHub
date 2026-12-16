package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutsPathNextToSettings(t *testing.T) {
	p := filepath.Join("x", "SourceHub", "settings.json")
	if got, want := LayoutsPath(p), filepath.Join("x", "SourceHub", "layouts.json"); got != want {
		t.Fatalf("LayoutsPath = %q, want %q", got, want)
	}
}

func TestLayoutsAtomicAndLimits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "layouts.json")
	l, bak, err := LoadLayouts(path)
	if err != nil || bak != "" {
		t.Fatalf("missing file: %v %q", err, bak)
	}
	if l.Current != nil || len(l.Saved) != 0 || l.Saved == nil {
		t.Fatalf("missing file must give an empty store, got %+v", l)
	}
	l.Current = json.RawMessage(`{"version":1}`)
	l.Saved["Mine"] = json.RawMessage(`{"version":1,"x":2}`)
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	// Atomic: no temp file is left behind.
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("temp file left: %s", e.Name())
		}
	}
	got, _, err := LoadLayouts(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Current) != `{"version":1}` || string(got.Saved["Mine"]) != `{"version":1,"x":2}` {
		t.Fatalf("round trip = %s / %s", got.Current, got.Saved["Mine"])
	}
	if !ValidLayoutJSON(`{"a":1}`) || ValidLayoutJSON(`[1]`) || ValidLayoutJSON(`{`) || ValidLayoutJSON(`null`) {
		t.Fatal("ValidLayoutJSON must accept JSON objects only")
	}
	if LayoutMaxBytes != 256*1024 {
		t.Fatalf("LayoutMaxBytes = %d", LayoutMaxBytes)
	}
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"  Review  ", "Review", true},
		{"", "", false},
		{"   ", "", false},
		{strings.Repeat("a", 60), strings.Repeat("a", 60), true},
		{strings.Repeat("a", 61), "", false},
		{strings.Repeat("ệ", 60), strings.Repeat("ệ", 60), true}, // runes, not bytes
		{"a\nb", "", false},
	} {
		got, ok := LayoutName(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("LayoutName(%q) = %q,%v; want %q,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestLayoutsCorruptFileIgnoredWithBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "layouts.json")
	if err := os.WriteFile(path, []byte(`{"current": {broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	l, bak, err := LoadLayouts(path)
	if err != nil {
		t.Fatal(err)
	}
	if bak == "" || l == nil || l.Current != nil || len(l.Saved) != 0 {
		t.Fatalf("corrupt file: bak=%q l=%+v", bak, l)
	}
	if b, err := os.ReadFile(bak); err != nil || !strings.Contains(string(b), "broken") {
		t.Fatalf("backup must keep the broken bytes: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt file must be moved aside, stat err = %v", err)
	}
	// Entries that are not JSON objects are dropped, the rest kept.
	if err := os.WriteFile(path, []byte(`{"current":[1],"saved":{"ok":{"v":1},"bad":"str"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	l, bak, err = LoadLayouts(path)
	if err != nil || bak != "" {
		t.Fatal(err, bak)
	}
	if l.Current != nil || len(l.Saved) != 1 || string(l.Saved["ok"]) != `{"v":1}` {
		t.Fatalf("normalize: %+v", l)
	}
}
