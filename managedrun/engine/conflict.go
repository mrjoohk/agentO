package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// Integration conflict resolution (CL-104, draft 8.3 and 10.5 F-MERGE).
//
// When an adopted change does not apply on the integration tip, the router
// sends the task back (resolve_conflict, integration budget). Its next
// attempt starts on the tip like any other, and before the worker's first
// turn the work tree gets the adopted change merged onto the tip, with git's
// conflict markers in the paths that conflict. The worker resolves them; the
// result is a candidate of the task on the tip and goes through the gate
// (which also refuses leftover markers), validation and the task's review
// again, then integrates as a plain change of the tip. Nothing extra has to
// be replayed when the manifest is rebuilt: the resolved change is the
// item.
//
// Only a first integration is resolved this way. A reworked item goes back
// to its place in the manifest and conflicts with the items after it, which
// a new attempt on the tip cannot see; that, and a conflict while the run is
// rebuilt on a moved target, stays with the owner.

// conflictSeed is what the work tree of a resolving attempt starts from.
type conflictSeed struct {
	// From is the attempt whose adopted change is resolved.
	From     string
	Snapshot string
	// Paths conflict on the attempt's base (empty: the change merges
	// cleanly there now, for the tip moved since the route).
	Paths []string
}

// resolvesConflict reports whether the current attempt of tv resolves an
// integration conflict: the task's last route before the attempt was
// reserved is resolve_conflict, the task was not reopened since, and the
// adopted change is still there to resolve.
func resolvesConflict(st *runState, tv *fact.TaskView) bool {
	if tv == nil || tv.Attempt == "" || tv.Adopted == nil {
		return false
	}
	res, ok := st.last(fact.DispatchReserved, func(f fact.Fact) bool { return f.TaskID == tv.ID && f.AttemptID == tv.Attempt })
	if !ok {
		return false
	}
	var route *fact.Route
	for i := range tv.Routes {
		if tv.Routes[i].Seq < res.Seq {
			route = &tv.Routes[i]
		}
	}
	if route == nil || route.Action != fact.ActResolveConflict {
		return false
	}
	_, reopened := st.last(fact.TaskReopened, func(f fact.Fact) bool {
		return f.TaskID == tv.ID && f.Seq > route.Seq && f.Seq < res.Seq
	})
	return !reopened
}

// seedConflict merges the adopted change of tv onto the attempt's base and
// writes the result into the new work tree at path, conflicts marked. It
// runs before the worker's first turn only (nobody has written there yet),
// so running it again after a crash writes the same content.
func (c *Controller) seedConflict(ctx context.Context, tv *fact.TaskView, path string, env []string) (*conflictSeed, error) {
	ad := tv.Adopted
	tree, paths, err := gitx.MergeTree(ctx, c.d.Git, c.d.Repo, ad.SnapshotBase, tv.BaseSHA, ad.Snapshot)
	if err != nil {
		return nil, fmt.Errorf("merge the adopted change of %s onto %s: %w", tv.ID, short(tv.BaseSHA), err)
	}
	if err := gitx.SeedWorktree(ctx, c.d.Git, path, tree, env); err != nil {
		return nil, fmt.Errorf("write the merged change into the work tree: %w", err)
	}
	return &conflictSeed{From: ad.Attempt, Snapshot: ad.Snapshot, Paths: paths}, nil
}

// conflictInstruction is the part of a resolving attempt's first
// instruction that says what is in the work tree and what to do.
func conflictInstruction(s *conflictSeed, base string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("\n## 통합 충돌 해결\n")
	w("이 시도는 이전 시도 %s에서 채택된 변경(snapshot %s)이 통합 결과에 그대로 합쳐지지 않아, 통합 결과(기준 commit %s) 위에서 다시 연 것이다. ",
		s.From, short(s.Snapshot), short(base))
	w("작업 트리에는 그 변경이 기준 commit 위에 이미 다시 적용되어 있다(index에 올라가 있음). 처음부터 다시 만들지 말고 이것을 고쳐라.\n")
	if len(s.Paths) == 0 {
		w("- 이번 기준에서는 충돌 없이 합쳐졌다. 합친 결과가 목표와 완료 조건을 채우는지 확인하고, 필요할 때만 고쳐라.\n")
		return b.String()
	}
	w("- 아래 경로에 git 충돌 표시(`<<<<<<<`, `=======`, `>>>>>>>`)가 있다. 기준 쪽 변경과 이 태스크의 변경을 모두 살리도록 풀고, 표시를 모두 지워라:\n")
	for _, p := range s.Paths {
		w("  - `%s`\n", p)
	}
	w("- 충돌을 푸는 데 필요하지 않은 변경은 하지 마라. 충돌 표시가 남은 후보는 받아들여지지 않는다.\n")
	return b.String()
}
