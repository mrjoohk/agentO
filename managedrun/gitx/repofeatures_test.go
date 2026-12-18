package gitx_test

import (
	"context"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

// TestSubmodulesNamesOnlyGitlinks: the submodules of a revision are the
// paths its .gitmodules names that are gitlinks in its tree; a name without
// a gitlink is not one, and a revision without .gitmodules has none.
func TestSubmodulesNamesOnlyGitlinks(t *testing.T) {
	ctx := context.Background()
	sub := gittest.New(t)
	r := gittest.New(t)
	none, err := gitx.Submodules(ctx, r.Runner, r.Dir, "HEAD")
	if err != nil || len(none) != 0 {
		t.Fatalf("no .gitmodules: %v %v", none, err)
	}
	r.Git("-c", "protocol.file.allow=always", "submodule", "add", "-q", sub.Dir, "libs/one")
	r.Git("-c", "protocol.file.allow=always", "submodule", "add", "-q", sub.Dir, "a b/two")
	r.Write("plain/file.txt", "x\n")
	r.Git("config", "-f", ".gitmodules", "submodule.ghost.path", "plain")
	r.Git("config", "-f", ".gitmodules", "submodule.ghost.url", sub.Dir)
	r.Git("add", "-A")
	rev := r.Commit("submodules")
	got, err := gitx.Submodules(ctx, r.Runner, r.Dir, rev)
	if err != nil || strings.Join(got, "|") != "a b/two|libs/one" {
		t.Fatalf("submodules %q %v", got, err)
	}
}
