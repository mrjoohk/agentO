// Command regress checks AgentO's patches for AO v0.16.2 on this PC. Run it
// through managedrun\scripts\v0162_verify_windows.cmd.
//
// It makes two work trees of the AO checkout under the temp folder: "here",
// the release with every patch of upstream/patches-v0.16.2 and the engine, and
// "base", the untouched release. AO's own suite has tests that fail on Windows
// before any change, and which ones is not written down anywhere: every test
// that fails here is run again in both trees, and it counts against the
// patches unless it fails at the release too (evaluation_plan.md 6.149).
//
// The AO checkout's files are not touched, only its list of work trees and,
// when it lacks the release, its objects. Nothing is pushed, no daemon is
// started and no agent runs. The db part, a check of its own, is in db.go.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	release    = "v0.16.2"
	releaseSHA = "d3eb90a81d179d9814e5ad280face59c8a16aed4"
	patchesDir = "patches-v0.16.2"
	marker     = ".agento-regress"
)

const usage = `usage: v0162_verify_windows.cmd [full] [go] [screen] [engine] [clean]

  (nothing)  the AO packages the patches touch, the desktop app, the engine
  full       every AO backend package instead of the touched ones
  go, screen, engine
             only the named parts
  clean      remove the two work trees and end

AO=<folder> names another AO checkout than upstream\agent-orchestrator.
REGRESS_DIR=<folder> names another place for the work trees than the temp
folder; it needs about 4 GB and a drive with links (NTFS, not exFAT).`

type options struct {
	full, goPart, screen, engine, clean bool
}

func parseArgs(args []string) (options, error) {
	var o options
	for _, a := range args {
		switch strings.ToLower(a) {
		case "full":
			o.full = true
		case "go":
			o.goPart = true
		case "screen":
			o.screen = true
		case "engine":
			o.engine = true
		case "clean":
			o.clean = true
		default:
			return o, fmt.Errorf("unknown word %q", a)
		}
	}
	if o.clean && len(args) > 1 {
		return o, errors.New("clean stands alone")
	}
	if o.full && (o.screen || o.engine) {
		o.goPart = true
	}
	if !o.goPart && !o.screen && !o.engine {
		o.goPart, o.screen, o.engine = true, true, true
	}
	return o, nil
}

// app is one run of the check.
type app struct {
	agento string // this repository
	ao     string // the AO checkout the work trees belong to
	root   string // holds the two trees and the raw output
	out    string
	here   string
	base   string
	mu     sync.Mutex
	log    io.Writer // through a.Write

	fails, unsteady, known, looks int
}

// Write adds to the log. A command's output and the timer lines share it.
func (a *app) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.log.Write(p)
}

func (a *app) say(format string, args ...any) {
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	fmt.Println(line)
	fmt.Fprintln(a, line)
}

// alive says every few minutes that a long command still runs, until the
// returned function is called.
func (a *app) alive(what string) func() {
	done, gone := make(chan struct{}), make(chan struct{})
	start, tick := time.Now(), time.NewTicker(5*time.Minute)
	go func() {
		defer close(gone)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				a.say("  still running %s, %s", what, time.Since(start).Round(time.Minute))
			case <-done:
				return
			}
		}
	}()
	return func() { close(done); <-gone }
}

// note goes to the log only.
func (a *app) note(format string, args ...any) { fmt.Fprintf(a, format+"\n", args...) }

func (a *app) ok(format string, args ...any) { a.say("[OK] "+format, args...) }

func (a *app) fail(format string, args ...any) {
	a.fails++
	a.say("[FAIL] "+format, args...)
}

func (a *app) step(err error, label string) bool {
	if err != nil {
		a.fail("%s: %v", label, err)
		return false
	}
	a.ok("%s", label)
	return true
}

func main() { os.Exit(run()) }

func logName(clean bool) string {
	if clean {
		return ""
	}
	return "v0162_verify_windows.log"
}

func run() int {
	if len(os.Args) > 1 && os.Args[1] == "db" {
		return runDB(os.Args[2:])
	}
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n\n%s\n", err, usage)
		return 2
	}
	a, closeLog, err := setup(logName(opts.clean))
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL -", err)
		return 1
	}
	defer closeLog()
	if opts.clean {
		if err := a.clean(); err != nil {
			a.say("FAIL - %v", err)
			return 1
		}
		a.say("removed %s", a.root)
		return 0
	}
	a.say("AgentO on AO %s, %s/%s, trees and raw output in %s", release, runtime.GOOS, runtime.GOARCH, a.root)
	if err := a.prepare(); err != nil {
		a.fail("preparing the work trees: %v", err)
	} else {
		if opts.goPart {
			a.goPart(opts.full)
		}
		if opts.screen {
			a.screenPart()
		}
		if opts.engine {
			a.enginePart()
		}
	}
	a.say("--- %d failed, %d fail at %s too, %d failed once and then passed", a.fails, a.known, release, a.unsteady)
	if a.fails > 0 {
		a.say("FAIL")
		return 1
	}
	a.say("PASS")
	return 0
}

// setup finds the folders. Without the name of a log nothing is written to one:
// the last run's log stays.
func setup(log string) (*app, func(), error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, nil, err
	}
	// The wrapper starts this in managedrun/scripts/regress.
	agento := filepath.Join(wd, "..", "..", "..")
	if _, err := os.Stat(filepath.Join(agento, "upstream", patchesDir)); err != nil {
		return nil, nil, fmt.Errorf("start this through managedrun/scripts/v0162_verify_windows.cmd: %w", err)
	}
	ao := os.Getenv("AO")
	if ao == "" {
		ao = filepath.Join(agento, "upstream", "agent-orchestrator")
	}
	if ao, err = filepath.Abs(ao); err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(filepath.Join(ao, ".git")); err != nil {
		return nil, nil, fmt.Errorf("no AO checkout in %s (AO=<folder> names another)", ao)
	}
	parent := os.Getenv("REGRESS_DIR")
	if parent == "" {
		parent = os.TempDir()
	}
	// The long spelling: test runners report their files by it.
	if parent, err = filepath.EvalSymlinks(parent); err != nil {
		return nil, nil, err
	}
	if parent, err = filepath.Abs(parent); err != nil {
		return nil, nil, err
	}
	root := filepath.Join(parent, "ao-regress-v0162")
	if entries, err := os.ReadDir(root); err == nil && len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(root, marker)); err != nil {
			return nil, nil, fmt.Errorf("%s exists and is not from this script; move it away", root)
		}
	}
	done, err := alone(root)
	if err != nil {
		return nil, nil, err
	}
	a := &app{agento: agento, ao: ao, root: root, out: filepath.Join(root, "out"), here: filepath.Join(root, "here"), base: filepath.Join(root, "base")}
	if err := os.MkdirAll(a.out, 0o755); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(root, marker), []byte("made by managedrun/scripts/regress; safe to remove with: v0162_verify_windows.cmd clean\n"), 0o644); err != nil {
		return nil, nil, err
	}
	if log == "" {
		a.log = io.Discard
		return a, done, nil
	}
	f, err := os.Create(filepath.Join(wd, "..", log))
	if err != nil {
		return nil, nil, err
	}
	a.log = f
	return a, func() { f.Close(); done() }, nil
}
