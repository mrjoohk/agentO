package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

var errCrash = errors.New("simulated daemon crash")

// crashRunner runs git normally but panics right after the first command
// that matches and succeeded, simulating a daemon that died after the side
// effect and before recording it.
type crashRunner struct {
	gitx.Runner
	when func(args []string) bool
	once sync.Once
}

func (c *crashRunner) Run(ctx context.Context, cmd gitx.Cmd) (gitx.Result, error) {
	res, err := c.Runner.Run(ctx, cmd)
	if err == nil && c.when(cmd.Args) {
		c.once.Do(func() { panic(errCrash) })
	}
	return res, err
}

// afterUpdateRef matches "git update-ref ... <ref> ..." for a ref containing
// part.
func afterUpdateRef(part string) func([]string) bool {
	return func(args []string) bool {
		return len(args) > 0 && args[0] == "update-ref" && strings.Contains(strings.Join(args, " "), part)
	}
}

// afterWorktreeAdd matches "git worktree add" with a path containing part.
func afterWorktreeAdd(part string) func([]string) bool {
	return func(args []string) bool {
		return len(args) > 1 && args[0] == "worktree" && args[1] == "add" && strings.Contains(strings.Join(args, " "), part)
	}
}

// crashOnce runs f and reports whether it panicked with errCrash.
func crashOnce(f func()) (crashed bool) {
	defer func() {
		if r := recover(); r != nil {
			if r != errCrash {
				panic(r)
			}
			crashed = true
		}
	}()
	f()
	return false
}

func removeFile(root, rel string) error {
	return os.Remove(filepath.Join(root, filepath.FromSlash(rel)))
}

// nthUpdateRef matches the n-th update-ref of a ref containing part.
func nthUpdateRef(part string, n int) func([]string) bool {
	var mu sync.Mutex
	seen := 0
	return func(args []string) bool {
		if len(args) == 0 || args[0] != "update-ref" || !strings.Contains(strings.Join(args, " "), part) {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		seen++
		return seen == n
	}
}

// crashFacts panics instead of appending the first fact that matches: the
// daemon died between two facts.
type crashFacts struct {
	*fact.MemStore
	when func(fact.Fact) bool
	once sync.Once
}

func (s *crashFacts) Append(ctx context.Context, f fact.Fact) (fact.Fact, error) {
	if s.when(f) {
		s.once.Do(func() { panic(errCrash) })
	}
	return s.MemStore.Append(ctx, f)
}

// failFacts fails (without panicking) the first append that matches: a
// transient store error.
type failFacts struct {
	*fact.MemStore
	when func(fact.Fact) bool
	n    int
}

func (s *failFacts) Append(ctx context.Context, f fact.Fact) (fact.Fact, error) {
	if s.n == 0 && s.when(f) {
		s.n++
		return fact.Fact{}, errors.New("database is locked")
	}
	return s.MemStore.Append(ctx, f)
}
