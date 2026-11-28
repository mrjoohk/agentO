package gitx

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrRefMismatch means a compare-and-swap ref update found an unexpected
// current value.
var ErrRefMismatch = errors.New("gitx: ref compare-and-swap failed")

// ZeroOID returns the all-zero object ID for the repository's object format
// (40 hex digits for sha1, 64 for sha256).
func ZeroOID(ctx context.Context, r Runner, dir string) (string, error) {
	format, err := Out(ctx, r, dir, "rev-parse", "--show-object-format")
	if err != nil {
		return "", err
	}
	if format == "sha256" {
		return strings.Repeat("0", 64), nil
	}
	return strings.Repeat("0", 40), nil
}

// ResolveRef returns the object a ref points to, and whether it exists.
func ResolveRef(ctx context.Context, r Runner, dir, ref string) (string, bool, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"rev-parse", "--verify", "--quiet", ref}, OK: []int{1}})
	if err != nil {
		return "", false, err
	}
	if res.Code == 1 {
		return "", false, nil
	}
	return strings.TrimSpace(string(res.Stdout)), true, nil
}

// UpdateRef sets ref to newOID only if it currently equals oldOID. An empty
// oldOID means the ref must not exist yet. Any failure is reported as
// ErrRefMismatch together with git's message.
func UpdateRef(ctx context.Context, r Runner, dir, ref, newOID, oldOID string) error {
	if oldOID == "" {
		z, err := ZeroOID(ctx, r, dir)
		if err != nil {
			return err
		}
		oldOID = z
	}
	_, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"update-ref", "-m", "managedrun", ref, newOID, oldOID}})
	if err != nil {
		var ee *ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("%w: %s", ErrRefMismatch, strings.TrimSpace(ee.Stderr))
		}
		return err
	}
	return nil
}

// DeleteRef deletes ref only if it currently equals oldOID.
func DeleteRef(ctx context.Context, r Runner, dir, ref, oldOID string) error {
	_, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"update-ref", "-d", ref, oldOID}})
	if err != nil {
		var ee *ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("%w: %s", ErrRefMismatch, strings.TrimSpace(ee.Stderr))
		}
	}
	return err
}

// ForEachRef lists refs under prefix with their object IDs.
func ForEachRef(ctx context.Context, r Runner, dir, prefix string) (map[string]string, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"for-each-ref", "--format=%(refname)%00%(objectname)", prefix}})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		name, oid, ok := strings.Cut(line, "\x00")
		if ok {
			out[name] = oid
		}
	}
	return out, nil
}

// Mismatch is one ref whose actual value differs from the expected one.
// An empty Expected means the ref should not exist; an empty Actual means it
// is missing.
type Mismatch struct {
	Ref      string `json:"ref"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

// CheckRefs compares the refs under prefix (plus any expected ref outside
// it) with expected values and returns every difference, sorted by ref.
func CheckRefs(ctx context.Context, r Runner, dir, prefix string, expected map[string]string) ([]Mismatch, error) {
	actual, err := ForEachRef(ctx, r, dir, prefix)
	if err != nil {
		return nil, err
	}
	for ref := range expected {
		if strings.HasPrefix(ref, prefix) {
			continue
		}
		oid, ok, err := ResolveRef(ctx, r, dir, ref)
		if err != nil {
			return nil, err
		}
		if ok {
			actual[ref] = oid
		}
	}
	var out []Mismatch
	for ref, want := range expected {
		if got := actual[ref]; got != want {
			out = append(out, Mismatch{Ref: ref, Expected: want, Actual: got})
		}
	}
	for ref, got := range actual {
		if _, ok := expected[ref]; !ok {
			out = append(out, Mismatch{Ref: ref, Actual: got})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out, nil
}
