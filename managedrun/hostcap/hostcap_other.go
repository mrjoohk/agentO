//go:build !windows && !linux

package hostcap

import "errors"

func measure() (Snapshot, error) {
	return Snapshot{}, errors.New("memory probe not supported on this system")
}
