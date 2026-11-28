//go:build linux

package hostcap

import (
	"os"
)

func measure() (Snapshot, error) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return Snapshot{}, err
	}
	return parseMeminfo(string(raw))
}
