package plan

import (
	"errors"
	"fmt"
	"sort"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// ErrMigrationScope means a new plan version changes something a plan
// migration may not change (draft 7.5, CL-98).
var ErrMigrationScope = errors.New("plan: change outside a plan migration")

// Diff is how a new plan version differs from the plan in force, task by
// task (draft 7.5 plan migration, IF-14). Lists are in the new plan's order
// (Removed: the old plan's order).
type Diff struct {
	// Carried are tasks whose definition is the same in both versions.
	Carried []string `json:"carried"`
	// Changed are tasks in both versions whose definition differs.
	Changed []string `json:"changed"`
	// Removed are tasks only the old version has.
	Removed []string `json:"removed"`
	// New are tasks only the new version has.
	New []string `json:"new"`
}

// TaskDigest is the digest of what a task is: the task without its limits
// (a budget, not the work) and the reason for its workers (a remark), with the artifacts it produces and consumes.
// Two versions of a task with the same digest are the same work.
func TaskDigest(p *Plan, t *Task) (digest.Digest, error) {
	def := *t
	def.Limits, def.Role.Reason = TaskLimits{}, ""
	arts := map[string]any{}
	for _, id := range t.Produces {
		if a, ok := p.Artifact(id); ok {
			arts[id] = *a
		} else {
			arts[id] = nil
		}
	}
	for _, d := range t.DependsOn {
		if d.Artifact == "" {
			continue
		}
		if a, ok := p.Artifact(d.Artifact); ok {
			arts[d.Artifact] = *a
		} else {
			arts[d.Artifact] = nil
		}
	}
	return digest.Of(map[string]any{"task": def, "artifacts": arts})
}

// DiffPlans compares a new plan version with the plan in force. A migration
// may change the tasks, the artifacts, the limits and the request revision;
// any other difference is ErrMigrationScope (a new run is the way to change
// the base, the policy, the providers, validation, integration or apply).
func DiffPlans(old, next *Plan) (Diff, error) {
	if err := sameRunSettings(old, next); err != nil {
		return Diff{}, err
	}
	d := Diff{Carried: []string{}, Changed: []string{}, Removed: []string{}, New: []string{}}
	for i := range next.Tasks {
		nt := &next.Tasks[i]
		ot, ok := old.Task(nt.ID)
		if !ok {
			d.New = append(d.New, nt.ID)
			continue
		}
		a, err := TaskDigest(old, ot)
		if err != nil {
			return Diff{}, err
		}
		b, err := TaskDigest(next, nt)
		if err != nil {
			return Diff{}, err
		}
		if a == b {
			d.Carried = append(d.Carried, nt.ID)
		} else {
			d.Changed = append(d.Changed, nt.ID)
		}
	}
	for _, ot := range old.Tasks {
		if _, ok := next.Task(ot.ID); !ok {
			d.Removed = append(d.Removed, ot.ID)
		}
	}
	return d, nil
}

// sameRunSettings checks that only tasks, artifacts, limits and the request
// revision differ.
func sameRunSettings(old, next *Plan) error {
	fields := func(p *Plan) map[string]any {
		return map[string]any{
			"schema_version": p.SchemaVersion, "project_id": p.ProjectID, "host_id": p.HostID,
			"request.package_id": p.Request.PackageID, "policy": p.Policy, "base": p.Base,
			"publication": p.Publication, "providers": p.Providers, "validation": p.Validation,
			"integration": p.Integration, "apply": p.Apply, "resources": p.Resources,
		}
	}
	a, b := fields(old), fields(next)
	var differ []string
	for k := range a {
		da, err := digest.Of(map[string]any{"v": a[k]})
		if err != nil {
			return err
		}
		db, err := digest.Of(map[string]any{"v": b[k]})
		if err != nil {
			return err
		}
		if da != db {
			differ = append(differ, k)
		}
	}
	if len(differ) == 0 {
		return nil
	}
	sort.Strings(differ)
	return fmt.Errorf("%w: %v differ; a plan migration changes tasks, artifacts and limits only (start a new run for the rest)", ErrMigrationScope, differ)
}

// Affects reports whether a task with code or contract dependencies reaches
// one of the tasks in set: transitively, through the new plan's edges. Order
// dependencies do not carry content and are not followed.
func Affects(p *Plan, set map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k, v := range set {
		out[k] = v
	}
	for changed := true; changed; {
		changed = false
		for _, t := range p.Tasks {
			if out[t.ID] {
				continue
			}
			for _, d := range t.DependsOn {
				if d.Kind != DepOrder && out[d.Task] {
					out[t.ID], changed = true, true
					break
				}
			}
		}
	}
	return out
}
