package app

import (
	"encoding/json"
	"log"

	"sourcehub/internal/apperr"
	"sourcehub/internal/settings"
)

// Layouts is the dock layout store as the frontend sees it: raw JSON strings
// ("" when no current layout was saved yet).
type Layouts struct {
	Current string            `json:"current"`
	Saved   map[string]string `json:"saved"`
	// Backup is where a corrupt layouts.json was moved at startup (its named
	// layouts are in it); reported by the first LayoutsLoad only, "" after.
	Backup string `json:"backup"`
}

// saveLayoutsFile writes the store; a test hook (write failures).
var saveLayoutsFile = func(l *settings.Layouts, path string) error { return l.Save(path) }

// layoutsLocked returns the layout store, reading layouts.json on first use
// (a corrupt file is moved to a backup and an empty store is used). a.mu must
// be held.
func (a *App) layoutsLocked() *settings.Layouts {
	if a.layouts != nil {
		return a.layouts
	}
	empty := &settings.Layouts{Saved: map[string]json.RawMessage{}}
	if a.settingsPath == "" {
		a.layouts = empty
		return a.layouts
	}
	l, bak, err := settings.LoadLayouts(settings.LayoutsPath(a.settingsPath))
	if err != nil {
		// Unreadable (locked…): run on an empty store and never overwrite the file.
		log.Printf("layouts: %v; using the default layout and not saving this session", err)
		a.layoutsReadOnly = true
		l = empty
	}
	if bak != "" {
		log.Printf("layouts: file was corrupt; moved to %s", bak)
		a.layoutsBackup = bak
	}
	a.layouts = l
	return a.layouts
}

// commitLayoutsLocked makes next the layout store: it is written first
// (atomically, under a.mu — the lock that serializes the settings saves) and
// only kept in memory when the write succeeded, so memory and disk never
// diverge and a failed save can be retried. a.mu must be held.
func (a *App) commitLayoutsLocked(next *settings.Layouts) error {
	if a.settingsPath != "" && !a.settingsReadOnly && !a.layoutsReadOnly {
		if err := saveLayoutsFile(next, settings.LayoutsPath(a.settingsPath)); err != nil {
			return apperr.Wrap("settings_save_failed", err)
		}
	}
	a.layouts = next
	return nil
}

// cloneLayouts copies the store's map (the raw layouts are never mutated in place).
func cloneLayouts(l *settings.Layouts) *settings.Layouts {
	c := &settings.Layouts{Current: l.Current, Saved: make(map[string]json.RawMessage, len(l.Saved))}
	for n, raw := range l.Saved {
		c.Saved[n] = raw
	}
	return c
}

func checkLayout(js string) error {
	if len(js) > settings.LayoutMaxBytes {
		return apperr.New("layout_too_large", "max", "256 KB")
	}
	if !settings.ValidLayoutJSON(js) {
		return errInvalidRequest
	}
	return nil
}

// LayoutsLoad returns the current layout and the saved layouts.
func (a *App) LayoutsLoad() (Layouts, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.layoutsLocked()
	out := Layouts{Current: string(l.Current), Saved: make(map[string]string, len(l.Saved)), Backup: a.layoutsBackup}
	for n, raw := range l.Saved {
		out.Saved[n] = string(raw)
	}
	a.layoutsBackup = ""
	return out, nil
}

// LayoutSaveCurrent stores the layout in use (the UI debounces it, 500 ms).
// It must be a JSON object of at most 256 KB.
func (a *App) LayoutSaveCurrent(js string) error {
	if err := checkLayout(js); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.layoutsLocked()
	if string(l.Current) == js {
		return nil
	}
	next := cloneLayouts(l)
	next.Current = json.RawMessage(js)
	return a.commitLayoutsLocked(next)
}

// LayoutSaveAs stores a named layout. The name is trimmed and must be 1–60
// characters (layout_name_invalid); an existing name is replaced only with
// overwrite (else layout_exists).
func (a *App) LayoutSaveAs(name, js string, overwrite bool) error {
	n, ok := settings.LayoutName(name)
	if !ok {
		return apperr.New("layout_name_invalid", "max", settings.LayoutNameMax)
	}
	if err := checkLayout(js); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.layoutsLocked()
	if _, exists := l.Saved[n]; exists && !overwrite {
		return apperr.New("layout_exists", "name", n)
	}
	next := cloneLayouts(l)
	next.Saved[n] = json.RawMessage(js)
	return a.commitLayoutsLocked(next)
}

// LayoutDelete removes a saved layout (a missing name is a no-op).
func (a *App) LayoutDelete(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.layoutsLocked()
	if _, ok := l.Saved[name]; !ok {
		return nil
	}
	next := cloneLayouts(l)
	delete(next.Saved, name)
	return a.commitLayoutsLocked(next)
}

// LayoutRename renames a saved layout: old must exist (invalid_request), the
// new name is checked like LayoutSaveAs and must not be taken by another
// layout (layout_exists).
func (a *App) LayoutRename(oldName, newName string) error {
	n, ok := settings.LayoutName(newName)
	if !ok {
		return apperr.New("layout_name_invalid", "max", settings.LayoutNameMax)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.layoutsLocked()
	raw, ok := l.Saved[oldName]
	if !ok {
		return errInvalidRequest
	}
	if n == oldName {
		return nil
	}
	if _, exists := l.Saved[n]; exists {
		return apperr.New("layout_exists", "name", n)
	}
	next := cloneLayouts(l)
	delete(next.Saved, oldName)
	next.Saved[n] = raw
	return a.commitLayoutsLocked(next)
}
