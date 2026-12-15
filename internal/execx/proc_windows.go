//go:build windows

package execx

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

func applyProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// procTree ties a process and all its descendants to a Windows Job Object.
// C:\Program Files\Git\cmd\git.exe is a launcher that spawns mingw64 git,
// which spawns git-remote-https, ssh, hooks...; killing only the direct
// child would leave those running and holding our stdout/stderr pipes.
//
// The process is assigned to the job right after Start (os/exec does not
// expose the primary thread handle, so CREATE_SUSPENDED + ResumeThread is not
// an option). That leaves a tiny race: a grandchild spawned before the
// assignment (microseconds after CreateProcess returns) would escape the job.
// In practice the launcher needs far longer than that to spawn anything.
// WaitDelay still bounds how long Wait blocks on pipes in that case.
type procTree struct {
	mu  sync.Mutex
	job windows.Handle // 0 once closed or if job creation failed
}

func newProcTree(cmd *exec.Cmd) *procTree {
	applyProcAttr(cmd)
	t := &procTree{}
	if job, err := windows.CreateJobObject(nil, nil); err == nil {
		// KILL_ON_JOB_CLOSE: if SourceHub itself dies, the OS closes the
		// handle and kills the tree. BREAKAWAY_OK: children that explicitly
		// ask to break away (CREATE_BREAKAWAY_FROM_JOB) are not refused.
		if setJobLimits(job, windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE|windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK) == nil {
			t.job = job
		} else {
			windows.CloseHandle(job)
		}
	}
	cmd.Cancel = func() error {
		t.terminate()
		_ = cmd.Process.Kill() // in case the job could not be used; may already be dead
		return nil
	}
	cmd.WaitDelay = waitDelay
	return t
}

func setJobLimits(job windows.Handle, flags uint32) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = flags
	_, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return err
}

// started assigns the freshly started process to the job.
func (t *procTree) started(cmd *exec.Cmd) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job == 0 {
		return
	}
	// os.Process holds a handle to the process, so its PID cannot be reused here.
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(t.job, h)
		windows.CloseHandle(h)
	}
	if err != nil { // fall back to killing the direct child only
		windows.CloseHandle(t.job)
		t.job = 0
	}
}

// terminate kills every process in the job and closes it.
func (t *procTree) terminate() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job == 0 {
		return
	}
	_ = windows.TerminateJobObject(t.job, 1)
	windows.CloseHandle(t.job)
	t.job = 0
}

// release closes the job after a normal exit without killing anything that
// deliberately outlives the command (e.g. a git daemon).
func (t *procTree) release() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job == 0 {
		return
	}
	_ = setJobLimits(t.job, windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
	windows.CloseHandle(t.job)
	t.job = 0
}
