// Package manifest keeps the integration result of a run as a versioned
// manifest: a base commit plus an ordered list of adopted items. The
// integration ref is only a projection of the manifest tip (draft 8.2-8.3,
// REQ-033/034/037).
//
// Each item becomes one squash commit with AO-* trailers on top of the
// previous tip. Commits are computed without a work tree (merge-tree) and
// with a fixed author time, so rebuilding the same base and items gives the
// same commits; removing, replacing or rebasing items is a rebuild.
package manifest

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
)

// Item is one adopted task result.
type Item struct {
	TaskID       string    `json:"task_id"`
	AttemptID    string    `json:"attempt_id"`
	Snapshot     string    `json:"snapshot"`
	SnapshotBase string    `json:"snapshot_base"`
	PatchID      string    `json:"patch_id,omitempty"`
	Goal         string    `json:"goal"`
	Reqs         []string  `json:"reqs,omitempty"`
	AdoptedAt    time.Time `json:"adopted_at"`
	// Effective/EffectiveBase, when set, are what is applied instead of
	// Snapshot/SnapshotBase: Replace sets them when a reopened attempt
	// started from a later tip than the item's position.
	Effective     string `json:"effective,omitempty"`
	EffectiveBase string `json:"effective_base,omitempty"`
	Commit        string `json:"commit,omitempty"`
	Tree          string `json:"tree,omitempty"`
}

// Manifest is one version of the run's integration.
type Manifest struct {
	RunID   string `json:"run_id"`
	Version int    `json:"version"`
	Base    string `json:"base"`
	Items   []Item `json:"items"`
	Tip     string `json:"tip"`
	Tree    string `json:"tree"`
}

// TaskIDs lists the items' tasks in order.
func (m Manifest) TaskIDs() []string {
	out := make([]string, 0, len(m.Items))
	for _, it := range m.Items {
		out = append(out, it.TaskID)
	}
	return out
}

// Has reports whether the task has an item.
func (m Manifest) Has(task string) bool { return m.index(task) >= 0 }

func (m Manifest) index(task string) int {
	for i, it := range m.Items {
		if it.TaskID == task {
			return i
		}
	}
	return -1
}

// Last returns the last item.
func (m Manifest) Last() (Item, bool) {
	if len(m.Items) == 0 {
		return Item{}, false
	}
	return m.Items[len(m.Items)-1], true
}

// CurrentTip is the tip, or the base before anything is integrated.
func (m Manifest) CurrentTip() string {
	if m.Tip != "" {
		return m.Tip
	}
	return m.Base
}

// ConflictError is a conflict while applying an item.
type ConflictError struct {
	TaskID string
	Paths  []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("manifest: item %s conflicts in %s", e.TaskID, strings.Join(e.Paths, ", "))
}

// Is lets errors.Is(err, gitx.ErrConflict) match.
func (e *ConflictError) Is(target error) bool { return target == gitx.ErrConflict }

// ErrNoItem means the task has no item in the manifest.
var ErrNoItem = errors.New("manifest: task has no item")

// Integrator builds manifests.
type Integrator struct {
	Git   gitx.Runner
	Repo  string
	Name  string // commit identity, default "AO managed run"
	Email string // default "managed-run@ao.local"
}

func (g Integrator) ident(at time.Time) gitx.Ident {
	n, e := g.Name, g.Email
	if n == "" {
		n = "AO managed run"
	}
	if e == "" {
		e = "managed-run@ao.local"
	}
	return gitx.Ident{Name: n, Email: e, When: at}
}

// Message is the squash commit message: the goal, a blank line and the
// AO-* trailers.
func Message(runID string, it Item) string {
	var b strings.Builder
	goal := strings.TrimSpace(strings.SplitN(it.Goal, "\n", 2)[0])
	if goal == "" {
		goal = it.TaskID
	}
	fmt.Fprintf(&b, "%s: %s\n\n", it.TaskID, goal)
	fmt.Fprintf(&b, "AO-Run: %s\nAO-Task: %s\nAO-Attempt: %s\nAO-Snapshot: %s\n", runID, it.TaskID, it.AttemptID, it.Snapshot)
	if len(it.Reqs) > 0 {
		reqs := append([]string{}, it.Reqs...)
		sort.Strings(reqs)
		fmt.Fprintf(&b, "AO-Req: %s\n", strings.Join(reqs, ", "))
	}
	return b.String()
}

func (g Integrator) apply(ctx context.Context, run, tip string, it Item) (Item, error) {
	src, srcBase := it.Snapshot, it.SnapshotBase
	if it.Effective != "" {
		src, srcBase = it.Effective, it.EffectiveBase
	}
	var tree string
	var err error
	if srcBase == tip {
		tree, err = gitx.TreeOf(ctx, g.Git, g.Repo, src)
	} else {
		tree, err = gitx.MergeOnto(ctx, g.Git, g.Repo, srcBase, tip, src)
		var ce *gitx.ConflictError
		if errors.As(err, &ce) {
			return it, &ConflictError{TaskID: it.TaskID, Paths: ce.Paths}
		}
	}
	if err != nil {
		return it, err
	}
	commit, err := gitx.CommitTree(ctx, g.Git, g.Repo, tree, []string{tip}, Message(run, it), g.ident(it.AdoptedAt))
	if err != nil {
		return it, err
	}
	it.Commit, it.Tree = commit, tree
	return it, nil
}

// Append applies one item on top of the current tip and returns the next
// version. On conflict the manifest is unchanged and *ConflictError is
// returned.
func (g Integrator) Append(ctx context.Context, m Manifest, it Item) (Manifest, error) {
	if m.Has(it.TaskID) {
		return m, fmt.Errorf("manifest: task %s already has an item; use Replace", it.TaskID)
	}
	applied, err := g.apply(ctx, m.RunID, m.CurrentTip(), it)
	if err != nil {
		return m, err
	}
	next := Manifest{RunID: m.RunID, Version: m.Version + 1, Base: m.Base,
		Items: append(append([]Item{}, m.Items...), applied), Tip: applied.Commit, Tree: applied.Tree}
	return next, nil
}

// Rebuild re-applies items in order on base and returns the next version.
func (g Integrator) Rebuild(ctx context.Context, m Manifest, base string, items []Item) (Manifest, error) {
	next := Manifest{RunID: m.RunID, Version: m.Version + 1, Base: base, Items: []Item{}}
	tip := base
	tree, err := gitx.TreeOf(ctx, g.Git, g.Repo, base)
	if err != nil {
		return m, err
	}
	for _, it := range items {
		applied, err := g.apply(ctx, m.RunID, tip, it)
		if err != nil {
			return m, err
		}
		next.Items = append(next.Items, applied)
		tip, tree = applied.Commit, applied.Tree
	}
	if len(next.Items) > 0 {
		next.Tip = tip
	}
	next.Tree = tree
	return next, nil
}

// Remove rebuilds without the task's item (failure attribution, plan
// migration).
func (g Integrator) Remove(ctx context.Context, m Manifest, task string) (Manifest, error) {
	i := m.index(task)
	if i < 0 {
		return m, ErrNoItem
	}
	items := append(append([]Item{}, m.Items[:i]...), m.Items[i+1:]...)
	return g.Rebuild(ctx, m, m.Base, items)
}

// Replace rebuilds with the task's item replaced in place (re-adoption
// after a reopen). A reopened attempt usually starts from the current tip,
// which already contains the old item and the items after it; its change is
// first carried onto the old item's commit, so the replacement holds the
// task's whole result at the item's position.
func (g Integrator) Replace(ctx context.Context, m Manifest, it Item) (Manifest, error) {
	i := m.index(it.TaskID)
	if i < 0 {
		return m, ErrNoItem
	}
	old := m.Items[i]
	parent := m.Base
	if i > 0 {
		parent = m.Items[i-1].Commit
	}
	it.Effective, it.EffectiveBase = "", ""
	if it.SnapshotBase != parent {
		tree, err := gitx.MergeOnto(ctx, g.Git, g.Repo, it.SnapshotBase, old.Commit, it.Snapshot)
		var ce *gitx.ConflictError
		if errors.As(err, &ce) {
			return m, &ConflictError{TaskID: it.TaskID, Paths: ce.Paths}
		}
		if err != nil {
			return m, err
		}
		eff, err := gitx.CommitTree(ctx, g.Git, g.Repo, tree, []string{parent}, "effective "+it.TaskID+"\n", g.ident(it.AdoptedAt))
		if err != nil {
			return m, err
		}
		it.Effective, it.EffectiveBase = eff, parent
	}
	items := append([]Item{}, m.Items...)
	items[i] = it
	return g.Rebuild(ctx, m, m.Base, items)
}

// Rebase rebuilds all items on a new base.
func (g Integrator) Rebase(ctx context.Context, m Manifest, base string) (Manifest, error) {
	return g.Rebuild(ctx, m, base, m.Items)
}

// ContractDigest is the digest of the (path, mode, blob) entries of commit
// that match the artifact patterns. Re-adopting a producer with the same
// contract digest leaves its contract consumers valid.
func ContractDigest(ctx context.Context, r gitx.Runner, repo, commit string, patterns []string, fold bool) (digest.Digest, error) {
	ents, err := gitx.ListTree(ctx, r, repo, commit)
	if err != nil {
		return "", err
	}
	var sel []gitx.TreeEntry
	for _, e := range ents {
		if pathglob.MatchAny(patterns, e.Path, fold) {
			sel = append(sel, e)
		}
	}
	sort.Slice(sel, func(i, j int) bool { return sel[i].Path < sel[j].Path })
	if sel == nil {
		sel = []gitx.TreeEntry{}
	}
	return digest.Of(sel)
}
