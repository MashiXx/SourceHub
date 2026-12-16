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

// revealInFileManager opens Explorer with path selected. The command line is
// written by hand: explorer only understands /select,"<path>" with the quotes
// after the comma (Windows paths cannot contain '"').
func revealInFileManager(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return cmd.Start()
}

// openWithDefaultApp opens a file with the app registered for its type.
func openWithDefaultApp(path string) error {
	return exec.Command("explorer.exe", path).Start()
}
