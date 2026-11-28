//go:build windows

package validate_test

import "syscall"

// stillActive is STILL_ACTIVE, the exit code of a running process.
const stillActive = 259

// alive reports whether pid is a running process.
func alive(pid int) bool {
	h, err := syscall.OpenProcess(syscall.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
