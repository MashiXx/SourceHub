//go:build windows

package app

import (
	"os/exec"
	"syscall"
)

const createNewConsole = 0x00000010

func launchExplorer(dir string) error {
	cmd := exec.Command("explorer.exe", dir)
	// explorer.exe returns exit code 1 even on success; only Start errors matter.
	return cmd.Start()
}

func launchTerminal(dir string) error {
	if wt, err := exec.LookPath("wt.exe"); err == nil {
		return exec.Command(wt, "-d", dir).Start()
	}
	cmd := exec.Command("cmd.exe")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
	return cmd.Start()
}
