//go:build !windows

package app

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func launchExplorer(dir string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", dir).Start()
	}
	return exec.Command("xdg-open", dir).Start()
}

func launchTerminal(dir string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-a", "Terminal", dir).Start()
	}
	cmd := exec.Command("x-terminal-emulator")
	cmd.Dir = dir
	return cmd.Start()
}

// revealInFileManager shows path in Finder (selected) or opens its folder.
func revealInFileManager(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-R", path).Start()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// openWithDefaultApp opens a file with the app registered for its type.
func openWithDefaultApp(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}
