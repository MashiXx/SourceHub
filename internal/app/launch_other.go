//go:build !windows

package app

import (
	"os/exec"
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
