//go:build windows

package hostcap

import (
	"fmt"
	"syscall"
	"unsafe"
)

// memoryStatusEx is MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var procGlobalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// measure reads GlobalMemoryStatusEx: TotalPageFile is the system commit
// limit and AvailPageFile the commit limit minus the commit charge. With a
// system-managed page file the limit can still grow, so the headroom read
// here is a lower bound.
func measure() (Snapshot, error) {
	if err := procGlobalMemoryStatusEx.Find(); err != nil {
		return Snapshot{}, err
	}
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return Snapshot{}, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	return Snapshot{
		AvailableMB:   int64(m.AvailPhys / mib),
		TotalMB:       int64(m.TotalPhys / mib),
		CommitLimitMB: int64(m.TotalPageFile / mib),
		CommitFreeMB:  int64(m.AvailPageFile / mib),
	}, nil
}
