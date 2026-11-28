package gitx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrGitTooOld means the git binary is older than the managed run needs.
var ErrGitTooOld = errors.New("gitx: git is too old")

// MinVersion is the oldest git the managed run supports: it needs
// "merge-tree --write-tree --merge-base" (2.40) and GIT_CONFIG_COUNT (2.31).
const MinVersion = "2.40.0"

// Version is a parsed git version.
type Version struct {
	Major, Minor, Patch int
	Raw                 string
}

// Less reports whether v is older than o.
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

// ParseVersion reads "git version 2.45.1.windows.1", "git version 2.43.0" or
// a bare "2.40.0".
func ParseVersion(s string) (Version, error) {
	raw := strings.TrimSpace(s)
	f := strings.Fields(raw)
	num := raw
	if len(f) >= 3 && f[0] == "git" && f[1] == "version" {
		num = f[2]
	}
	parts := strings.SplitN(num, ".", 4)
	if len(parts) < 2 {
		return Version{}, fmt.Errorf("gitx: cannot parse version %q", s)
	}
	var nums [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		digits := parts[i]
		for j, c := range digits {
			if c < '0' || c > '9' {
				digits = digits[:j]
				break
			}
		}
		n, err := strconv.Atoi(digits)
		if err != nil {
			if i == 2 {
				break
			}
			return Version{}, fmt.Errorf("gitx: cannot parse version %q", s)
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2], Raw: raw}, nil
}

// CheckVersion runs "git version" and fails with ErrGitTooOld below min.
func CheckVersion(ctx context.Context, r Runner, min string) (Version, error) {
	out, err := Out(ctx, r, "", "version")
	if err != nil {
		return Version{}, err
	}
	v, err := ParseVersion(out)
	if err != nil {
		return Version{}, err
	}
	m, err := ParseVersion(min)
	if err != nil {
		return Version{}, err
	}
	if v.Less(m) {
		return v, fmt.Errorf("%w: have %d.%d.%d, need %s", ErrGitTooOld, v.Major, v.Minor, v.Patch, min)
	}
	return v, nil
}
