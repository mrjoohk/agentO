package effect

import (
	"context"
	"os"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// RefProber probes ref updates and applies: the ref (Target) equals New →
// done; equals Old (or is absent when Old is empty) → not_done; otherwise
// unknown.
type RefProber struct {
	Git gitx.Runner
}

// Probe implements Prober.
func (p RefProber) Probe(ctx context.Context, rec Record) (Status, string, error) {
	cur, ok, err := gitx.ResolveRef(ctx, p.Git, rec.Repo, rec.Target)
	if err != nil {
		return Unknown, "", err
	}
	switch {
	case ok && cur == rec.New:
		return Done, "ref at new value", nil
	case !ok && rec.Old == "":
		return NotDone, "ref absent", nil
	case ok && cur == rec.Old:
		return NotDone, "ref at old value", nil
	case !ok:
		return Unknown, "ref missing, expected " + rec.Old, nil
	}
	return Unknown, "ref at unexpected " + cur, nil
}

// WorkspaceProber probes work tree creation: no directory → not_done; a
// work tree whose HEAD is New → done; anything else → unknown.
type WorkspaceProber struct {
	Git gitx.Runner
}

// Probe implements Prober.
func (p WorkspaceProber) Probe(ctx context.Context, rec Record) (Status, string, error) {
	if rec.Target == "" {
		// A session adapter learns the path only on creation; creating
		// again with the same idempotency key returns the same work tree.
		return NotDone, "work tree path not recorded; create again", nil
	}
	if _, err := os.Stat(rec.Target); os.IsNotExist(err) {
		return NotDone, "work tree absent", nil
	}
	head, err := gitx.Out(ctx, p.Git, rec.Target, "rev-parse", "HEAD")
	if err != nil {
		return Unknown, "directory exists but is not a work tree", nil
	}
	if head == rec.New {
		return Done, "work tree at base", nil
	}
	return Unknown, "work tree at unexpected " + head, nil
}
