package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This part opens a copy of a data folder of the v0.14.7 daemon with the
// v0.16.2 one and says whether anything of it is gone or different
// (evaluation_plan.md 6.149). Run it through v0162_db_check_windows.cmd.
//
// The folder itself is only read. What the copy says about places on this PC
// is changed to the copy before a daemon sees it, and the daemon gets an empty
// home folder, no git, no agent program and no way out to the network.

const dbUsage = `usage: v0162_db_check_windows.cmd [folder] [keep]

  folder  what holds data\ao.db; without it %USERPROFILE%\.ao-t27
  keep    leave the opened copy in the temp folder

AO_OLD=<ao.exe> names the v0.14.7 program to compare with. Without it ao.exe in
that folder is used, then b12\bin\ao.exe beside the AO checkout; without any,
only the database is compared.
AO=<folder> names another AO checkout than upstream\agent-orchestrator.`

type dbOptions struct {
	source string
	keep   bool
}

func parseDBArgs(args []string) (dbOptions, error) {
	var o dbOptions
	for _, a := range args {
		switch {
		case strings.EqualFold(a, "keep"):
			o.keep = true
		case strings.HasPrefix(a, "-"), strings.HasPrefix(a, "/") && runtime.GOOS == "windows":
			return o, fmt.Errorf("unknown word %q", a)
		case o.source != "":
			return o, fmt.Errorf("two folders: %q and %q", o.source, a)
		default:
			o.source = a
		}
	}
	return o, nil
}

func runDB(args []string) int {
	opts, err := parseDBArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n\n%s\n", err, dbUsage)
		return 2
	}
	a, closeLog, err := setup("v0162_db_check_windows.log")
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL -", err)
		return 1
	}
	defer closeLog()
	a.say("a copy of the data of AO v0.14.7 opened with AO %s, %s/%s", release, runtime.GOOS, runtime.GOARCH)
	if err := a.dbPart(opts); err != nil {
		a.fail("%v", err)
	}
	a.say("--- %d failed, %d to look at", a.fails, a.looks)
	if a.fails > 0 {
		a.say("FAIL")
		return 1
	}
	a.say("PASS")
	return 0
}

// look is a difference that a person has to judge.
func (a *app) look(format string, args ...any) {
	a.looks++
	a.say("[LOOK] "+format, args...)
}

func (a *app) dbPart(opts dbOptions) error {
	from, err := sourceFolder(opts.source)
	if err != nil {
		return err
	}
	if inUse(from) {
		return fmt.Errorf("an AO daemon runs on %s; stop it first", from)
	}
	a.say("reading %s; nothing is written there", from)
	before, err := listing(from)
	if err != nil {
		return err
	}
	if err := a.prepare(); err != nil {
		return fmt.Errorf("preparing the work trees: %w", err)
	}
	dir := filepath.Join(a.root, "db")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !opts.keep {
		defer func() {
			if err := removeAll(dir); err != nil {
				a.look("the copy could not be removed: %v", err)
			}
		}()
	}
	newAO, tool := filepath.Join(dir, "ao-new"+exe()), filepath.Join(dir, "dbtool"+exe())
	source := filepath.Join(a.agento, "managedrun", "scripts", "regress", "dbtool.go")
	backend := filepath.Join(a.here, "backend")
	a.say("building AO %s", release)
	if !a.step(a.command(backend, nil, "go", "build", "-o", newAO, "./cmd/ao"), "ao daemon built") ||
		!a.step(a.command(backend, nil, "go", "build", "-o", tool, source), "database tool built") {
		return nil
	}

	clean, work := filepath.Join(dir, "clean"), filepath.Join(dir, "work")
	size, err := copyData(from, clean)
	if err != nil {
		return fmt.Errorf("copying: %w", err)
	}
	var moved struct {
		Moved, Elsewhere, Ledger, Sessions, Live int64
		Left, Runs                               []string
	}
	if err := a.tool(tool, &moved, "rewrite", filepath.Join(clean, "data", "ao.db"), from, work); err != nil {
		return fmt.Errorf("moving the copied database: %w", err)
	}
	if err := moveConfig(filepath.Join(clean, "data", "managedrun", "config.json"), from, work); err != nil {
		return err
	}
	a.ok("copied %d MB; the copy names itself where it named the folder (%d values, %d more of other folders)", size>>20, moved.Moved, moved.Elsewhere)
	if len(moved.Left) > 0 {
		return fmt.Errorf("the copy still names the folder in %s; no daemon was started on it", strings.Join(moved.Left, ", "))
	}
	a.say("  %d managed runs, %d sessions, %d of them not ended", len(moved.Runs), moved.Sessions, moved.Live)

	var old *answers
	if oldAO := a.oldProgram(from); oldAO == "" {
		a.say("  no v0.14.7 ao%s found: only the database is compared (AO_OLD=<file> names one)", exe())
	} else {
		// A copy of the program: a running file cannot be replaced on Windows.
		mine := filepath.Join(dir, "ao-old"+exe())
		if err := copyFile(oldAO, mine); err != nil {
			return err
		}
		a.say("asking the old daemon, %s", oldAO)
		if old, err = a.ask(mine, clean, work, "db-old", moved.Runs); err != nil {
			a.look("the old daemon did not answer, only the database is compared: %v", err)
			old = nil
		}
	}
	a.say("asking the new daemon")
	now, err := a.ask(newAO, clean, work, "db-new", moved.Runs)
	if err != nil {
		return fmt.Errorf("the new daemon: %w", err)
	}
	a.ok("the new daemon opened the copy in %s", now.ready.Round(100*time.Millisecond))
	a.judgeAnswers(old, now, moved.Runs)

	var c comparison
	if err := a.tool(tool, &c, "compare", filepath.Join(clean, "data", "ao.db"), filepath.Join(work, "data", "ao.db")); err != nil {
		return fmt.Errorf("comparing the databases: %w", err)
	}
	a.judgeTables(c)

	again, err := a.askOnce(newAO, work, "db-again", moved.Runs)
	if err != nil {
		a.fail("the new daemon does not open the copy a second time: %v", err)
	} else if d := now.managed(again); len(d.wrong) > 0 {
		a.differences("the managed runs after a second start", d.wrong)
	} else {
		a.ok("a second start of the new daemon gives the same managed runs")
	}

	after, err := listing(from)
	if err != nil {
		return err
	}
	if changed := changedFiles(before, after); len(changed) > 0 {
		a.fail("%s changed meanwhile: %s", from, strings.Join(first(changed, 5), ", "))
	} else {
		a.ok("%s is as it was, %d files", from, len(before))
	}
	if opts.keep {
		a.say("the copy stays in %s", work)
	}
	return nil
}

func exe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func sourceFolder(named string) (string, error) {
	if named == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		named = filepath.Join(home, ".ao-t27")
	}
	dir, err := filepath.Abs(named)
	if err != nil {
		return "", err
	}
	// The spelling the drive has.
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "ao.db")); err != nil {
		return "", fmt.Errorf("no data%cao.db in %s; name the folder that holds it", filepath.Separator, dir)
	}
	return dir, nil
}

// inUse says whether the daemon that wrote the folder's run file answers.
func inUse(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, "running.json"))
	if err != nil {
		return false
	}
	var run struct {
		Port int `json:"port"`
	}
	if json.Unmarshal(data, &run) != nil || run.Port == 0 {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(run.Port)), 2*time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// listing is every file below dir with its size and time, and the content of
// the database's own files.
func listing(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel] = "folder"
			return nil
		}
		out[rel] = fmt.Sprintf("%d %d", info.Size(), info.ModTime().UnixNano())
		if d.Type().IsRegular() && strings.HasPrefix(d.Name(), "ao.db") {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			h := sha256.New()
			if _, err := io.Copy(h, f); err != nil {
				return err
			}
			out[rel] += fmt.Sprintf(" %x", h.Sum(nil))
		}
		return nil
	})
	return out, err
}

func changedFiles(before, after map[string]string) []string {
	var out []string
	for name, was := range before {
		if is, ok := after[name]; !ok {
			out = append(out, name+" (gone)")
		} else if is != was {
			out = append(out, name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			out = append(out, name+" (new)")
		}
	}
	sort.Strings(out)
	return out
}

// copyData copies what the comparison needs and no more: the database, the
// managed runs' files, the project clones and the owner's checks. Keys, the
// phone connection's state and the agents' launchers stay behind.
func copyData(from, to string) (int64, error) {
	var size int64
	one := func(rel string) error {
		at := filepath.Join(from, rel)
		if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return filepath.WalkDir(at, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(from, path)
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return os.MkdirAll(filepath.Join(to, rel), 0o700)
			}
			if !d.Type().IsRegular() {
				return nil // a link leads out of the folder
			}
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
			return copyFile(path, filepath.Join(to, rel))
		})
	}
	if err := os.MkdirAll(filepath.Join(to, "data"), 0o700); err != nil {
		return 0, err
	}
	for _, rel := range []string{filepath.Join("data", "ao.db"), filepath.Join("data", "ao.db-wal"), filepath.Join("data", "managedrun"), "repo", "owner"} {
		if err := one(rel); err != nil {
			return size, err
		}
	}
	return size, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// moveConfig makes the owner's settings of the managed runs name the copy.
func moveConfig(path, from, to string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	in := func(p string) string {
		b, _ := json.Marshal(p)
		return string(b[1 : len(b)-1])
	}
	text := strings.ReplaceAll(string(data), in(from), in(to))
	text = strings.ReplaceAll(text, filepath.ToSlash(from), filepath.ToSlash(to))
	low := strings.ToLower(text)
	for _, old := range []string{in(from), filepath.ToSlash(from)} {
		if strings.Contains(low, strings.ToLower(old)) {
			return fmt.Errorf("the copied config.json still names %s", from)
		}
	}
	return os.WriteFile(path, []byte(text), 0o600)
}

func (a *app) oldProgram(from string) string {
	try := []string{os.Getenv("AO_OLD")}
	if try[0] == "" {
		try = []string{filepath.Join(from, "ao"+exe()), filepath.Join(from, "bin", "ao"+exe()),
			filepath.Join(a.agento, "b12", "bin", "ao"+exe()), filepath.Join(a.ao, "..", "..", "b12", "bin", "ao"+exe())}
	}
	for _, p := range try {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return filepath.Clean(p)
		}
	}
	return ""
}

func (a *app) tool(tool string, into any, args ...string) error {
	a.note("$ dbtool %s", strings.Join(args, " "))
	cmd := exec.Command(tool, args...)
	var out, errOut bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = environ(), &out, &errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(errOut.String()))
	}
	a.note("%s", strings.TrimSpace(out.String()))
	return json.Unmarshal(out.Bytes(), into)
}

// daemonEnv is all a daemon on the copy is told: nothing of this user's.
func daemonEnv(work string, port int) []string {
	home := filepath.Join(work, "home")
	none := filepath.Join(work, "nothing")
	env := []string{"AO_DATA_DIR=" + filepath.Join(work, "data"), "AO_RUN_FILE=" + filepath.Join(work, "running.json"), "AO_PORT=" + strconv.Itoa(port),
		"HOME=" + home, "USERPROFILE=" + home, "APPDATA=" + filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA=" + filepath.Join(home, "AppData", "Local"),
		"TEMP=" + filepath.Join(work, "temp"), "TMP=" + filepath.Join(work, "temp"), "TMPDIR=" + filepath.Join(work, "temp"),
		"ProgramFiles=" + none, "ProgramFiles(x86)=" + none, "ProgramW6432=" + none, "ProgramData=" + none,
		"NO_PROXY=127.0.0.1,localhost,::1"}
	// Port 9 of this PC: nothing listens there.
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		env = append(env, name+"=http://127.0.0.1:9")
	}
	for _, name := range []string{"AO_HARNESS_UPDATE_CHECKS", "AO_VERSION_REFRESH", "AO_TUI_VERSION_REFRESH", "AO_TRACKER_INTAKE",
		"AO_TELEMETRY_EVENTS", "AO_TELEMETRY_REMOTE", "AO_MANAGED_HARNESS_INSTALLS"} {
		env = append(env, name+"=off")
	}
	path := none
	if runtime.GOOS == "windows" {
		for _, name := range []string{"SystemRoot", "SystemDrive", "ComSpec", "PATHEXT", "OS", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE"} {
			if v := os.Getenv(name); v != "" {
				env = append(env, name+"="+v)
			}
		}
		path = filepath.Join(os.Getenv("SystemRoot"), "System32")
	}
	return append(env, "PATH="+path)
}

// answers is what a daemon said, by route.
type answers struct {
	ready time.Duration
	said  map[string]any
}

// ask gives the daemon a fresh copy and takes its answers.
func (a *app) ask(program, clean, work, tag string, runs []string) (*answers, error) {
	if err := removeAll(work); err != nil {
		return nil, err
	}
	if _, err := copyData(clean, work); err != nil {
		return nil, err
	}
	return a.askOnce(program, work, tag, runs)
}

func (a *app) askOnce(program, work, tag string, runs []string) (*answers, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	for _, d := range []string{"home/AppData/Roaming", "home/AppData/Local", "temp"} {
		if err := os.MkdirAll(filepath.Join(work, filepath.FromSlash(d)), 0o700); err != nil {
			return nil, err
		}
	}
	logPath := filepath.Join(a.out, tag+".log")
	f, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cmd := exec.Command(program, "daemon")
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = work, daemonEnv(work, port), f, f
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	gone := make(chan error, 1)
	go func() { gone <- cmd.Wait() }()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		if _, _, err := call("POST", base+"/shutdown", 10*time.Second); err == nil {
			select {
			case <-gone:
				return nil
			case <-time.After(60 * time.Second):
			}
		}
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		} else {
			_ = cmd.Process.Kill()
		}
		<-gone
		return errors.New("it did not stop when asked and was ended")
	}
	defer stop()
	limit := time.Now().Add(5 * time.Minute)
	for {
		if status, _, err := call("GET", base+"/healthz", 2*time.Second); err == nil && status == 200 {
			break
		}
		select {
		case err := <-gone:
			stopped = true
			return nil, fmt.Errorf("it ended at once (%v); its last words: %s", err, lastLine(logPath))
		case <-time.After(300 * time.Millisecond):
		}
		if time.Now().After(limit) {
			return nil, fmt.Errorf("no answer in 5 minutes; see %s", logPath)
		}
	}
	got := &answers{ready: time.Since(start), said: map[string]any{}}
	settle(base)
	for _, route := range routes(runs) {
		status, body, err := call("GET", base+"/api/v1"+route, 3*time.Minute)
		if err != nil {
			return nil, fmt.Errorf("GET %s: %w", route, err)
		}
		var v any
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if dec.Decode(&v) != nil {
			v = string(body)
		}
		if status != 200 {
			v = map[string]any{"http": status, "said": v}
		}
		got.said[route] = v
	}
	if err := stop(); err != nil {
		a.look("%s: %v", tag, err)
	}
	return got, nil
}

// settle waits until the managed runs stand still: a daemon goes on with a run
// that is not finished, here until it misses git or the agent.
func settle(base string) {
	last, same := "", 0
	for limit := time.Now().Add(time.Minute); same < 3 && time.Now().Before(limit); time.Sleep(time.Second) {
		_, body, err := call("GET", base+"/api/v1/managed-runs", time.Minute)
		if err == nil && string(body) == last {
			same++
		} else {
			last, same = string(body), 0
		}
	}
}

func routes(runs []string) []string {
	out := []string{"/projects", "/sessions", "/managed-runs", "/managed-run-plans"}
	for _, r := range runs {
		at := "/managed-runs/" + url.PathEscape(r)
		out = append(out, at, at+"/plan", at+"/evidence")
	}
	return out
}

func call(method, at string, wait time.Duration) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, at, nil)
	if err != nil {
		return 0, nil, err
	}
	// Not through this PC's proxy settings.
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

func lastLine(path string) string {
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// removeAll tries for a while: Windows keeps a file of a program that ended a
// moment ago.
func removeAll(dir string) (err error) {
	for range 20 {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func first(list []string, n int) []string {
	if len(list) > n {
		return append(append([]string{}, list[:n]...), fmt.Sprintf("and %d more", len(list)-n))
	}
	return list
}
