//go:build windows

package execx

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func applyProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
