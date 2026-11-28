package hostcap

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
)

// parseMeminfo reads Linux /proc/meminfo: MemAvailable, MemTotal,
// CommitLimit and Committed_AS (kB). Linux overcommits by default, so the
// commit headroom is informative there; the check is meant for Windows.
func parseMeminfo(text string) (Snapshot, error) {
	kb := map[string]int64{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		v, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil {
			continue
		}
		kb[name] = v
	}
	for _, k := range []string{"MemAvailable", "MemTotal", "CommitLimit", "Committed_AS"} {
		if _, ok := kb[k]; !ok {
			return Snapshot{}, fmt.Errorf("meminfo: %s missing", k)
		}
	}
	free := kb["CommitLimit"] - kb["Committed_AS"]
	if free < 0 {
		free = 0
	}
	return Snapshot{
		AvailableMB:   kb["MemAvailable"] / 1024,
		TotalMB:       kb["MemTotal"] / 1024,
		CommitLimitMB: kb["CommitLimit"] / 1024,
		CommitFreeMB:  free / 1024,
	}, nil
}
