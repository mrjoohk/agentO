package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// maxNamed bounds the paths an issue names.
const maxNamed = 5

// checkRepo looks at what of the plan's base managed work trees treat in
// their own way (draft 2.1 and F06, AT77) and says so in the plan's report,
// where the owner approves and the planning agent reads it:
//
//   - submodules: "git worktree add" does not check them out, so workers
//     and validations see their folders empty and a change inside one is
//     not carried. A warning names them; a write scope at or inside one is
//     an error, because the task could not deliver it.
//   - Git LFS: work trees get LFS files, and commit them as pointers, only
//     through the lfs filter. It needs git-lfs, the filter's configuration
//     and the base's objects on this PC (a work tree must not download
//     them). Without one of them the plan is not approvable.
//
// Long paths need nothing here: the orchestrator's git runs with
// core.longpaths on Windows, and Go's file calls take long paths.
func (c *Controller) checkRepo(ctx context.Context, p *plan.Plan, rep *plan.Report) error {
	base := p.Base.ExpectedTargetSHA
	subs, err := gitx.Submodules(ctx, c.d.Git, c.d.Repo, base)
	if err != nil {
		return err
	}
	if len(subs) > 0 {
		rep.Warnings = append(rep.Warnings, plan.Issue{Code: plan.CodeSubmodules, Severity: "warning", Where: "repository",
			Msg: fmt.Sprintf("submodules %s are not checked out in managed work trees: workers and validations see their folders empty, and a change inside one is not carried", named(subs))})
		for _, t := range p.Tasks {
			for _, s := range t.WriteScope {
				if sub, ok := inSubmodule(s, subs, c.d.IgnoreCase); ok {
					rep.Errors = append(rep.Errors, plan.Issue{Code: plan.CodeSubmoduleScope, Severity: "error", Where: "task " + t.ID + " write_scope",
						Msg: fmt.Sprintf("%q is in submodule %s: managed work trees do not check out submodules, so a change there cannot be carried", s, sub)})
				}
			}
		}
	}
	lfs, err := gitx.LFSStatus(ctx, c.d.Git, c.d.Repo, base)
	if err != nil && !lfs.Used {
		return err
	}
	if why := lfsProblem(lfs, err); why != "" {
		rep.Errors = append(rep.Errors, plan.Issue{Code: plan.CodeLFS, Severity: "error", Where: "repository",
			Msg: "the base stores files with Git LFS, but " + why})
	}
	return nil
}

// lfsProblem says why the base's LFS files cannot come into work trees.
func lfsProblem(l gitx.LFS, err error) string {
	switch {
	case !l.Used:
		return ""
	case !l.Tool:
		return "git-lfs is not installed on this PC: install it, so work trees get the files"
	case !l.Filter:
		return "the lfs filter is not configured for the repository (git lfs install): work trees would hold the pointer files, and a changed LFS file would be committed as a plain file"
	case err != nil:
		return "its LFS files could not be checked: " + err.Error()
	case len(l.Missing) > 0:
		return fmt.Sprintf("%d of its %d LFS files are not on this PC (%s): fetch them first (git lfs fetch); a managed work tree does not download them",
			len(l.Missing), l.Files, named(l.Missing))
	}
	return ""
}

// inSubmodule reports the submodule a write scope pattern is at or in: its
// first segments are the submodule's path ("vendor/sub", "vendor/sub/**").
// A pattern that only may reach into a submodule ("vendor/**", "**") is
// not: the warning covers it.
func inSubmodule(pattern string, subs []string, fold bool) (string, bool) {
	if pathglob.Validate(pattern) != nil {
		return "", false
	}
	for _, s := range subs {
		p, sub := pattern, s
		if fold {
			p, sub = strings.ToLower(p), strings.ToLower(sub)
		}
		if p == sub || strings.HasPrefix(p, sub+"/") {
			return s, true
		}
	}
	return "", false
}

// named lists paths for a message, the first few of them.
func named(paths []string) string {
	if len(paths) <= maxNamed {
		return strings.Join(paths, ", ")
	}
	return strings.Join(paths[:maxNamed], ", ") + fmt.Sprintf(" and %d more", len(paths)-maxNamed)
}
