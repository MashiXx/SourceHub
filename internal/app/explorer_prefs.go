package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"sourcehub/internal/apperr"
)

// ExplorerPrefsMax is the largest per-repo explorer preferences document.
const ExplorerPrefsMax = 8 * 1024

// ExplorerPrefs returns the stored explorer preferences of a repo (a JSON
// object written by the UI), or "" when there are none.
func (a *App) ExplorerPrefs(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return string(a.set.ExplorerPrefs[id])
}

// SetExplorerPrefs stores the explorer preferences of a repo; "" removes
// them. The value must be a JSON object of at most ExplorerPrefsMax bytes
// (else over_limit); an empty id or a non-object is invalid_request. Nothing
// is stored on error.
func (a *App) SetExplorerPrefs(id, prefs string) error {
	if id == "" {
		return apperr.New("invalid_request")
	}
	if prefs != "" {
		if len(prefs) > ExplorerPrefsMax {
			return apperr.New("over_limit", "max", "8 KB")
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(prefs), &obj); err != nil || obj == nil {
			return apperr.New("invalid_request")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if prefs == "" {
		if _, ok := a.set.ExplorerPrefs[id]; !ok {
			return nil
		}
		delete(a.set.ExplorerPrefs, id)
	} else {
		if bytes.Equal(a.set.ExplorerPrefs[id], []byte(prefs)) {
			return nil
		}
		if a.set.ExplorerPrefs == nil {
			a.set.ExplorerPrefs = map[string]json.RawMessage{}
		}
		a.set.ExplorerPrefs[id] = json.RawMessage(prefs)
	}
	return a.saveLocked()
}

// revealCmdLine is the raw command line of Explorer's "select this item":
// `explorer.exe /select,"<path>"`. Explorer splits its arguments on commas
// and reads "/x" tokens as switches, so the path is always quoted (Windows
// paths cannot contain '"'); a comma inside the quotes is part of the name.
func revealCmdLine(path string) string {
	return `explorer.exe /select,"` + strings.ReplaceAll(path, `"`, "") + `"`
}

// explorerCmdLine is the raw command line that opens Explorer on dir. Go
// leaves a path without spaces unquoted, and Explorer would split
// D:\src\a,b at the comma, so the path is always quoted ('"' cannot occur in
// a Windows path and is dropped).
func explorerCmdLine(dir string) string {
	return `explorer.exe "` + strings.ReplaceAll(dir, `"`, "") + `"`
}

// Test hooks: resolve symlinks, start the file manager / the default app.
var (
	resolvePath  = filepath.EvalSymlinks
	launchReveal = revealInFileManager
	launchOpen   = openWithDefaultApp
)

// SafeOpenExts is the allowlist of "open with the default app": extensions
// whose usual handler shows the file (viewer, editor) instead of running it.
// Every other file (no extension, scripts, programs, html, js, py, sh, …) is
// refused with open_refused and the UI reveals it in the file manager
// instead. The dev mock keeps the same list (TestDevMockOpenListInStep).
var SafeOpenExts = []string{
	// images
	"png", "jpg", "jpeg", "gif", "bmp", "webp", "svg", "ico", "tif", "tiff",
	// documents. Not the legacy Office formats (doc, xls, ppt): they carry
	// macros, and a clone has no Mark-of-the-Web, so Protected View would not
	// stop them.
	"pdf", "txt", "md", "markdown", "log", "csv", "tsv", "rtf", "docx", "xlsx", "pptx", "odt", "ods", "odp",
	// data
	"json", "xml", "yml", "yaml", "toml", "ini", "cfg", "conf", "properties",
	// source text with no executable association
	"ts", "tsx", "java", "c", "h", "cpp", "hpp", "cc", "cs", "go", "rs", "kt", "swift", "css", "scss", "less", "sass", "svelte", "vue", "sql", "gradle", "proto",
}

var safeOpen = func() map[string]bool {
	m := make(map[string]bool, len(SafeOpenExts))
	for _, x := range SafeOpenExts {
		m[x] = true
	}
	return m
}()

// openTarget resolves rel for OpenPath: symlinks are followed and the target
// must still be inside the (resolved) repo root, be a regular file, carry no
// exec bit (Unix) and have an allowed extension; else open_refused.
func openTarget(root, rel string) (string, error) {
	abs, err := insideRoot(root, rel)
	if err != nil {
		return "", err
	}
	refused := apperr.New("open_refused", "path", rel)
	// Fail closed: a path that can't be resolved (EvalSymlinks fails through
	// Windows junctions) is never launched; open_refused lets the UI reveal it.
	realRoot, err := resolvePath(root)
	if err != nil {
		return "", refused
	}
	target, err := resolvePath(abs)
	if err != nil {
		return "", refused
	}
	r, err := filepath.Rel(realRoot, target)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", refused
	}
	fi, err := os.Stat(target)
	if err != nil {
		return "", apperr.Wrap("open_file_failed", err, "path", rel)
	}
	if !fi.Mode().IsRegular() {
		return "", refused
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 != 0 {
		return "", refused
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(target)), ".")
	if !safeOpen[ext] {
		return "", refused
	}
	return target, nil
}

// RevealPath shows a file or folder of the repo in the file manager (selected
// where the platform supports it).
func (a *App) RevealPath(id, rel string) error {
	root, err := a.rootOf(id)
	if err != nil {
		return err
	}
	abs, err := insideRoot(root, rel)
	if err != nil {
		return err
	}
	if err := launchReveal(abs); err != nil {
		return apperr.Wrap("open_explorer_failed", err)
	}
	return nil
}

// OpenPath opens a file of the repo with its default app, only for the
// allowlisted types (see openTarget); anything else fails with open_refused so
// that nothing is ever run by "opening" it.
func (a *App) OpenPath(id, rel string) error {
	root, err := a.rootOf(id)
	if err != nil {
		return err
	}
	target, err := openTarget(root, rel)
	if err != nil {
		return err
	}
	if err := launchOpen(target); err != nil {
		return apperr.Wrap("open_file_failed", err, "path", rel)
	}
	return nil
}
