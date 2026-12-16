//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

// platformOptions: on macOS the window is NOT frameless. Wails' Frameless
// removes the Titled/Closable style bits, which also removes the traffic
// lights. TitleBarHiddenInset keeps them and lets the web view draw under the
// title bar; the frontend (TitleBar.svelte, data-os=darwin) reserves ~78px for
// them and hides its own min/max/close buttons. With Menu == nil Wails builds
// the default App/Edit/Window menu (⌘Q, ⌘C/⌘V, ⌘M, ...) for non-frameless windows.
func platformOptions(o *options.App) {
	o.Frameless = false
	o.Mac = &mac.Options{
		TitleBar: mac.TitleBarHiddenInset(),
		About: &mac.AboutInfo{
			Title:   "SourceHub",
			Message: "Git + SVN client",
		},
	}
}

// A Finder-launched app inherits a minimal PATH (/usr/bin:/bin:/usr/sbin:/sbin).
// Homebrew's git/svn (and git-lfs, credential helpers) live elsewhere, so add
// the usual folders after the existing entries (system tools keep priority).
func init() {
	path := os.Getenv("PATH")
	for _, d := range []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", "/opt/local/bin"} {
		if !slices.Contains(filepath.SplitList(path), d) {
			path += string(os.PathListSeparator) + d
		}
	}
	_ = os.Setenv("PATH", path)
}
