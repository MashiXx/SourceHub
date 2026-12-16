package app

import (
	"bytes"
	"encoding/json"
	"path/filepath"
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
// them. The value must be a JSON object of at most ExplorerPrefsMax bytes,
// else invalid_request (nothing is stored).
func (a *App) SetExplorerPrefs(id, prefs string) error {
	if id == "" {
		return apperr.New("invalid_request", "max", "8 KB")
	}
	if prefs != "" {
		if len(prefs) > ExplorerPrefsMax {
			return apperr.New("invalid_request", "max", "8 KB")
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(prefs), &obj); err != nil || obj == nil {
			return apperr.New("invalid_request", "max", "8 KB")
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

// Test hooks: start the file manager / the default app.
var (
	launchReveal = revealInFileManager
	launchOpen   = openWithDefaultApp
)

// refusedOpen lists extensions "open with the default app" never starts:
// programs, scripts and shortcuts would run instead of being shown.
var refusedOpen = map[string]bool{
	".exe": true, ".com": true, ".bat": true, ".cmd": true, ".msi": true, ".msp": true, ".scr": true, ".pif": true,
	".ps1": true, ".psm1": true, ".vbs": true, ".vbe": true, ".js": true, ".jse": true, ".wsf": true, ".wsh": true,
	".hta": true, ".cpl": true, ".lnk": true, ".url": true, ".reg": true, ".jar": true, ".sh": true, ".command": true,
	".app": true, ".appref-ms": true, ".application": true, ".desktop": true, ".run": true, ".bin": true,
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

// OpenPath opens a file of the repo with its default app. Programs and
// scripts are refused (open_refused): opening them would run them.
func (a *App) OpenPath(id, rel string) error {
	root, err := a.rootOf(id)
	if err != nil {
		return err
	}
	abs, err := insideRoot(root, rel)
	if err != nil {
		return err
	}
	if refusedOpen[strings.ToLower(filepath.Ext(abs))] {
		return apperr.New("open_refused", "path", rel)
	}
	if err := launchOpen(abs); err != nil {
		return apperr.Wrap("open_file_failed", err, "path", rel)
	}
	return nil
}
