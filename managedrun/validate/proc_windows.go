//go:build windows

package validate

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

// openNoBlock opens a file for reading (Windows has no FIFOs in the file
// system).
func openNoBlock(path string) (*os.File, error) { return os.Open(path) }

// A check runs in a job object of its own (AT19). The job, not a PID,
// names the check's processes: what the check started is ended through the
// job after the check exited, and no process is ever killed by a PID that
// may have been given to an unrelated program in the meantime. The job is
// kill-on-close, so the check's processes also end when the daemon dies
// with the job handle open.
var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")

	// jobs holds the job handle of each running check.
	jobs sync.Map // *exec.Cmd -> syscall.Handle

	// pending holds, for each check that is being started, a channel that is
	// closed once it is settled whether the check has a job.
	pending sync.Map // *exec.Cmd -> chan struct{}
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
)

// jobObjectExtendedLimit is JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type jobObjectExtendedLimit struct {
	Basic struct {
		PerProcessUserTimeLimit int64
		PerJobUserTimeLimit     int64
		LimitFlags              uint32
		MinimumWorkingSetSize   uintptr
		MaximumWorkingSetSize   uintptr
		ActiveProcessLimit      uint32
		Affinity                uintptr
		PriorityClass           uint32
		SchedulingClass         uint32
	}
	IoInfo struct {
		ReadOperationCount, WriteOperationCount, OtherOperationCount uint64
		ReadTransferCount, WriteTransferCount, OtherTransferCount    uint64
	}
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// prepareTree ends the whole process tree on cancel: through the check's job
// when it has one, else with taskkill /T /F the way AO's chat provider host
// does (M0 finding 13). The process is alive when Cancel runs, so its PID is
// its own.
func prepareTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// A check gets its job right after its start. A cancel that comes
		// in between waits for that: creating the process can take longer
		// than the check's timeout on a loaded machine, the cancel then
		// comes the moment the start returns, and taskkill, a process of
		// its own, would be as slow to start while the check keeps running.
		if settled, ok := pending.Load(cmd); ok {
			<-settled.(chan struct{})
		}
		if endJob(cmd) {
			return nil
		}
		kill := Command(context.Background(), "taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// prepareCheck is prepareTree for a check: one that gets a job with
// afterStart. A cancel waits until afterStart or killTree is through, so one
// of the two has to follow, whether the start worked or not.
func prepareCheck(cmd *exec.Cmd) {
	pending.Store(cmd, make(chan struct{}))
	prepareTree(cmd)
}

// settle lets a waiting cancel go on: the check has its job, or will not
// get one.
func settle(cmd *exec.Cmd) {
	if settled, ok := pending.LoadAndDelete(cmd); ok {
		close(settled.(chan struct{}))
	}
}

// afterStart puts the started check into a job object. A child the check
// started in the instant before this is not in the job; everything it starts
// afterwards is. When the job cannot be made (the call fails), the check
// runs as before: the timeout path still ends its live tree.
func afterStart(cmd *exec.Cmd) {
	defer settle(cmd)
	if cmd.Process == nil {
		return
	}
	job, _, _ := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return
	}
	var info jobObjectExtendedLimit
	info.Basic.LimitFlags = jobObjectLimitKillOnJobClose
	if ok, _, _ := procSetInformationJobObject.Call(job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	ph, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	ok, _, _ := procAssignProcessToJobObject.Call(job, uintptr(ph))
	_ = syscall.CloseHandle(ph)
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	jobs.Store(cmd, syscall.Handle(job))
}

// endJob ends every process of the check's job and closes the job. It
// reports whether the check had one.
func endJob(cmd *exec.Cmd) bool {
	v, ok := jobs.LoadAndDelete(cmd)
	if !ok {
		return false
	}
	h := v.(syscall.Handle)
	_, _, _ = procTerminateJobObject.Call(uintptr(h), 1)
	_ = syscall.CloseHandle(h)
	return true
}

// killTree ends what the check left running after it exited (servers or
// watchers it started in the background), through its job. Without a job
// nothing is killed: the check's PID may belong to another program by now.
func killTree(cmd *exec.Cmd) {
	settle(cmd) // a check that did not start never reached afterStart
	endJob(cmd)
}
