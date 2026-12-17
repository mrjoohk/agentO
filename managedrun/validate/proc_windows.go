//go:build windows

package validate

import (
	"context"
	"errors"
	"fmt"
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
// with the job handle open. The check is created suspended and runs its
// first instruction only once it is in the job, so nothing it starts is
// outside the job (CL-140).
var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procThread32First            = kernel32.NewProc("Thread32First")
	procThread32Next             = kernel32.NewProc("Thread32Next")
	procOpenThread               = kernel32.NewProc("OpenThread")
	procResumeThread             = kernel32.NewProc("ResumeThread")
	procNtResumeProcess          = syscall.NewLazyDLL("ntdll.dll").NewProc("NtResumeProcess")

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
	createSuspended                   = 0x00000004
	threadSuspendResume               = 0x0002
	processSuspendResume              = 0x0800
)

// threadEntry32 is THREADENTRY32.
type threadEntry32 struct {
	Size           uint32
	Usage          uint32
	ThreadID       uint32
	OwnerProcessID uint32
	BasePri        int32
	DeltaPri       int32
	Flags          uint32
}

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
// afterStart. The check is created suspended; afterStart lets it run. A
// cancel waits until afterStart or killTree is through, so one of the two
// has to follow, whether the start worked or not.
func prepareCheck(cmd *exec.Cmd) {
	// A copy: the command factory may hand the same attributes to other
	// processes (taskkill among them), which must not start suspended.
	var attr syscall.SysProcAttr
	if cmd.SysProcAttr != nil {
		attr = *cmd.SysProcAttr
	}
	attr.CreationFlags |= createSuspended
	cmd.SysProcAttr = &attr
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

// afterStart puts the started check, still suspended, into a job object and
// then lets it run: every process the check starts is in the job. When the
// job cannot be made (a call fails), the check runs without one, as before:
// the timeout path still ends its live tree. A check that cannot be let run
// is ended and the error returned: suspended, it would only wait for its
// timeout.
func afterStart(cmd *exec.Cmd) error {
	defer settle(cmd)
	if cmd.Process == nil {
		return nil
	}
	if job, ok := newJob(cmd.Process.Pid); ok {
		jobs.Store(cmd, job)
	}
	if err := resume(cmd.Process.Pid); err != nil {
		endJob(cmd)
		_ = cmd.Process.Kill()
		return fmt.Errorf("the check's process could not be let run: %w", err)
	}
	return nil
}

// newJob makes a kill-on-close job and puts the process pid into it.
func newJob(pid int) (syscall.Handle, bool) {
	job, _, _ := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return 0, false
	}
	var info jobObjectExtendedLimit
	info.Basic.LimitFlags = jobObjectLimitKillOnJobClose
	if ok, _, _ := procSetInformationJobObject.Call(job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0, false
	}
	ph, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0, false
	}
	ok, _, _ := procAssignProcessToJobObject.Call(job, uintptr(ph))
	_ = syscall.CloseHandle(ph)
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0, false
	}
	return syscall.Handle(job), true
}

// resume lets a process created suspended run. A variable, for tests.
var resume = resumeProcess

// resumeProcess lets process pid run with NtResumeProcess: one call on the
// process. The documented way, a snapshot of every thread of the system,
// took 43 ms a check on a PC with 4,600 threads; it is the fallback where
// ntdll has no NtResumeProcess.
func resumeProcess(pid int) error {
	if procNtResumeProcess.Find() != nil {
		return resumeThreadOf(pid)
	}
	ph, err := syscall.OpenProcess(processSuspendResume, false, uint32(pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(ph)
	if status, _, _ := procNtResumeProcess.Call(uintptr(ph)); status != 0 {
		return fmt.Errorf("NtResumeProcess: status 0x%08x", uint32(status))
	}
	return nil
}

// resumeThreadOf resumes the suspended thread of process pid. A process
// created suspended has one thread and has run nothing yet; a thread that
// something else put into the process and that runs is passed over.
func resumeThreadOf(pid int) error {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(snap)
	var e threadEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	ok, _, lastErr := procThread32First.Call(uintptr(snap), uintptr(unsafe.Pointer(&e)))
	for ; ok != 0; ok, _, lastErr = procThread32Next.Call(uintptr(snap), uintptr(unsafe.Pointer(&e))) {
		if e.OwnerProcessID != uint32(pid) {
			continue
		}
		th, _, err := procOpenThread.Call(threadSuspendResume, 0, uintptr(e.ThreadID))
		if th == 0 {
			return fmt.Errorf("open thread %d: %w", e.ThreadID, err)
		}
		prev, _, err := procResumeThread.Call(th)
		_ = syscall.CloseHandle(syscall.Handle(th))
		if uint32(prev) == 0xFFFFFFFF {
			return fmt.Errorf("resume thread %d: %w", e.ThreadID, err)
		}
		if prev > 0 {
			return nil
		}
	}
	if errors.Is(lastErr, syscall.ERROR_NO_MORE_FILES) {
		return errors.New("no suspended thread of the process was found")
	}
	return lastErr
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
