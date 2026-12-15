//go:build !windows

package execx

import (
	"os/exec"
	"syscall"
)

// procTree puts the process in its own process group so cancel can kill the
// whole tree (git → git-remote-https, ssh, hooks).
type procTree struct{}

func newProcTree(cmd *exec.Cmd) *procTree {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
		return nil
	}
	cmd.WaitDelay = waitDelay
	return &procTree{}
}

func (t *procTree) started(cmd *exec.Cmd) {}
func (t *procTree) terminate()            {}
func (t *procTree) release()              {}
