package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/vcs"
)

// MaxRecent is the number of recent repositories kept by Touch.
const MaxRecent = 20

// DefaultPath is %APPDATA%\SourceHub\settings.json (os.UserConfigDir elsewhere).
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "SourceHub", "settings.json")
}

func defaults() *Settings {
	s := &Settings{}
	s.normalize()
	return s
}

func (s *Settings) normalize() {
	if s.Recent == nil {
		s.Recent = []RecentRepo{}
	}
	if s.OpenTabs == nil {
		s.OpenTabs = []string{}
	}
	if s.KindChoice == nil {
		s.KindChoice = map[string]vcs.Kind{}
	}
	if s.Language != "en" {
		s.Language = "vi"
	}
	if s.Theme == "" {
		s.Theme = "system"
	}
}

// Load reads settings from path. A missing file yields defaults. A corrupt
// file is renamed to path+".bak" and defaults are returned with a nil error;
// if that rename fails, an error is returned (and the file is left in place).
// Any other read error (e.g. the file is locked by antivirus or OneDrive) is
// returned as is: callers must not save defaults over a file they could not read.
func Load(path string) (*Settings, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return defaults(), nil
	}
	if err != nil {
		return nil, err
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		// Keep the broken file for the user. If it can't be moved aside, fail:
		// the caller then runs read-only instead of overwriting the only copy.
		bak := path + ".bak"
		_ = os.Remove(bak)
		if rerr := os.Rename(path, bak); rerr != nil {
			return nil, fmt.Errorf("settings file is corrupt (%v) and could not be backed up: %w", err, rerr)
		}
		return defaults(), nil
	}
	s.normalize()
	return &s, nil
}

// Save writes settings atomically: indented JSON to a temp file in the same
// directory, then renamed over path.
func (s *Settings) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// Touch moves r to the front of Recent, removing any entry with the same path
// (case-insensitive), and caps the list at MaxRecent.
func (s *Settings) Touch(r RecentRepo) {
	out := make([]RecentRepo, 0, len(s.Recent)+1)
	out = append(out, r)
	for _, e := range s.Recent {
		if !samePath(e.Path, r.Path) {
			out = append(out, e)
		}
	}
	if len(out) > MaxRecent {
		out = out[:MaxRecent]
	}
	s.Recent = out
}
