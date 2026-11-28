package validate

import (
	"context"
	"os/exec"
	"sync"
)

// PrepareTree sets cmd up so that cancelling its context ends the whole
// process tree, as for checks (POSIX: process group; Windows: taskkill /T).
// Other agent processes of the managed run (the review CLI) use it too.
func PrepareTree(cmd *exec.Cmd) { prepareTree(cmd) }

// KillTree ends what is left of cmd's process tree after it exited (POSIX
// only; see killTree for why Windows does not).
func KillTree(cmd *exec.Cmd) { killTree(cmd) }

// CommandFunc creates a child process.
type CommandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

var (
	commandMu  sync.RWMutex
	newCommand CommandFunc = exec.CommandContext
)

// SetCommandFactory replaces how the managed run creates check and agent
// processes. A host that must create them its own way sets it once at
// startup: AO's daemon uses process.CommandContext, which keeps Windows
// from opening a console window per process. nil restores the default.
func SetCommandFactory(f CommandFunc) {
	commandMu.Lock()
	defer commandMu.Unlock()
	if f == nil {
		f = exec.CommandContext
	}
	newCommand = f
}

// Command creates a process the way checks are created.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	commandMu.RLock()
	f := newCommand
	commandMu.RUnlock()
	return f(ctx, name, args...)
}
