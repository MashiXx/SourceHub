package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sourcehub/internal/fsx"
	"strconv"
	"strings"
	"time"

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
	if s.ExplorerPrefs == nil {
		s.ExplorerPrefs = map[string]json.RawMessage{}
	}
	if s.Language != "en" {
		s.Language = "vi"
	}
	if s.Theme == "" {
		s.Theme = "system"
	}
	s.EnsureProjects()
}

// MaxCorruptBackups is how many corrupt-settings backups Load keeps.
const MaxCorruptBackups = 5

// Load reads settings from path (see LoadReport).
func Load(path string) (*Settings, error) {
	s, _, err := LoadReport(path)
	return s, err
}

// LoadReport reads settings from path. A missing file yields defaults. A
// corrupt file is moved to a new, unique backup
// (path+".corrupt-<UTC timestamp>.bak", see backupName) — an earlier backup
// is never replaced — and defaults are returned with the backup's path and a
// nil error; only the newest MaxCorruptBackups such backups are kept (a
// legacy path+".bak" is left alone). If the file can't be moved aside, an
// error is returned and the file is left in place. Any other read error
// (e.g. the file is locked by antivirus or OneDrive) is returned as is:
// callers must not save defaults over a file they could not read.
func LoadReport(path string) (s *Settings, backup string, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return defaults(), "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var st Settings
	if jerr := json.Unmarshal(b, &st); jerr != nil {
		// Keep the broken file for the user. If it can't be moved aside, fail:
		// the caller then runs read-only instead of overwriting the only copy.
		bak, rerr := moveAside(path, now())
		if rerr != nil {
			return nil, "", fmt.Errorf("settings file is corrupt (%v) and could not be backed up: %w", jerr, rerr)
		}
		pruneBackups(path, MaxCorruptBackups)
		return defaults(), bak, nil
	}
	st.normalize()
	return &st, "", nil
}

// Test hooks.
var (
	now    = time.Now
	rename = os.Rename
)

const corruptInfix, corruptSuffix = ".corrupt-", ".bak"

// backupName is path+".corrupt-<UTC timestamp>[-n].bak"; timestamps sort
// lexicographically in time order.
func backupName(path string, t time.Time, n int) string {
	name := path + corruptInfix + t.UTC().Format("20060102T150405.000000000Z")
	if n > 0 {
		name += "-" + strconv.Itoa(n)
	}
	return name + corruptSuffix
}

// moveAside renames path to a backup name that doesn't exist yet (os.Rename
// would replace an existing file on Windows).
func moveAside(path string, t time.Time) (string, error) {
	for n := 0; n < 100; n++ {
		bak := backupName(path, t, n)
		if _, err := os.Lstat(bak); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err := rename(path, bak); err != nil {
			return "", err
		}
		return bak, nil
	}
	return "", fmt.Errorf("no free backup name for %s", path)
}

// pruneBackups deletes all but the newest keep corrupt backups of path
// (best effort).
func pruneBackups(path string, keep int) {
	dir, base := filepath.Dir(path), filepath.Base(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var baks []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, base+corruptInfix) && strings.HasSuffix(n, corruptSuffix) {
			baks = append(baks, n)
		}
	}
	if len(baks) <= keep {
		return
	}
	sort.Strings(baks)
	for _, n := range baks[:len(baks)-keep] {
		_ = os.Remove(filepath.Join(dir, n))
	}
}

// Save writes settings atomically: indented JSON to a temp file in the same
// directory, then renamed over path.
func (s *Settings) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// writeAtomic writes b to a temp file next to path, then renames it over path,
// so a crash never leaves a half-written file.
func writeAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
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
	return fsx.SamePath(a, b)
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
