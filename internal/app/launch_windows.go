//go:build windows

package app

import (
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const createNewConsole = 0x00000010

// launchExplorer opens Explorer on dir (see explorerCmdLine: quoted, so a
// comma in the path is part of it).
func launchExplorer(dir string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: explorerCmdLine(dir)}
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

// revealInFileManager opens Explorer with path selected (see revealCmdLine).
func revealInFileManager(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: revealCmdLine(path)}
	return cmd.Start()
}

// openWithDefaultApp opens a file with the app registered for its type via
// ShellExecuteW (no command line is parsed, so commas or a leading "/" in the
// name are just part of the path).
func openWithDefaultApp(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, dir, windows.SW_SHOWNORMAL)
}
