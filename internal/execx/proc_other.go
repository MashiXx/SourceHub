//go:build !windows

package execx

import "os/exec"

func applyProcAttr(cmd *exec.Cmd) {}
