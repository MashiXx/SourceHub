package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LayoutMaxBytes bounds one layout document (the dock's JSON, written by the UI).
const LayoutMaxBytes = 256 * 1024

// LayoutNameMax is the longest layout name, in characters (after trimming).
const LayoutNameMax = 60

// Layouts is the dock layout store, kept in its own file (layouts.json next to
// settings.json) because the current layout is rewritten after every drag: the
// layout in use (Current, nil when none was saved yet) and the user's named
// layouts. The layout JSON is owned by the UI; Go only checks that each one is
// a JSON object of at most LayoutMaxBytes.
type Layouts struct {
	Current json.RawMessage            `json:"current,omitempty"`
	Saved   map[string]json.RawMessage `json:"saved"`
}

// LayoutsPath is layouts.json in the directory of the settings file.
func LayoutsPath(settingsPath string) string {
	return filepath.Join(filepath.Dir(settingsPath), "layouts.json")
}

// ValidLayoutJSON reports whether s is a JSON object.
func ValidLayoutJSON(s string) bool {
	var obj map[string]json.RawMessage
	return json.Unmarshal([]byte(s), &obj) == nil && obj != nil
}

// LayoutName trims a layout name and checks it: 1..LayoutNameMax characters,
// no control characters.
func LayoutName(name string) (string, bool) {
	n := strings.TrimSpace(name)
	if n == "" || utf8.RuneCountInString(n) > LayoutNameMax || strings.IndexFunc(n, unicode.IsControl) >= 0 {
		return "", false
	}
	return n, true
}

// LoadLayouts reads the layout store. A missing file gives an empty store. A
// file that is not valid JSON is moved to a backup (like a corrupt settings
// file, see LoadReport) and an empty store is returned with the backup path;
// entries that are not JSON objects (or too large) are dropped. Other read
// errors are returned.
func LoadLayouts(path string) (l *Layouts, backup string, err error) {
	empty := &Layouts{Saved: map[string]json.RawMessage{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var st Layouts
	if jerr := json.Unmarshal(b, &st); jerr != nil {
		bak, rerr := moveAside(path, now())
		if rerr != nil {
			return nil, "", fmt.Errorf("layouts file is corrupt (%v) and could not be backed up: %w", jerr, rerr)
		}
		pruneBackups(path, MaxCorruptBackups)
		return empty, bak, nil
	}
	st.normalize()
	return &st, "", nil
}

func okLayout(raw json.RawMessage) bool {
	return len(raw) <= LayoutMaxBytes && ValidLayoutJSON(string(raw))
}

func (l *Layouts) normalize() {
	if l.Current != nil && !okLayout(l.Current) {
		l.Current = nil
	}
	saved := make(map[string]json.RawMessage, len(l.Saved))
	for name, raw := range l.Saved {
		if n, ok := LayoutName(name); ok && okLayout(raw) {
			saved[n] = raw
		}
	}
	l.Saved = saved
}

// Save writes the store atomically (temp file + rename).
func (l *Layouts) Save(path string) error {
	b, err := json.Marshal(l) // compact: raw layouts are stored as the UI wrote them
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}
