package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test program stand in for ao.exe: called as "ao daemon",
// it serves the answers of the copy's answers.json and writes down what it was
// told.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "daemon" {
		data := os.Getenv("AO_DATA_DIR")
		_ = os.WriteFile(filepath.Join(data, "env.txt"), []byte(strings.Join(os.Environ(), "\n")), 0o600)
		raw, err := os.ReadFile(filepath.Join(data, "managedrun", "answers.json"))
		if err != nil {
			println("no answers:", err.Error())
			os.Exit(3)
		}
		var said map[string]json.RawMessage
		_ = json.Unmarshal(raw, &said)
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/healthz":
			case r.URL.Path == "/shutdown" && r.Method == "POST":
				time.AfterFunc(20*time.Millisecond, func() { os.Exit(0) })
			default:
				v, ok := said[strings.TrimPrefix(r.URL.Path, "/api/v1")]
				if !ok {
					w.WriteHeader(404)
				}
				_, _ = w.Write(v)
			}
		})
		println(http.ListenAndServe("127.0.0.1:"+os.Getenv("AO_PORT"), nil).Error())
		os.Exit(4)
	}
	os.Exit(m.Run())
}

func quiet(t *testing.T) (*app, *strings.Builder) {
	var log strings.Builder
	return &app{log: &log, out: t.TempDir()}, &log
}

func TestDBArgs(t *testing.T) {
	if o, err := parseDBArgs([]string{"KEEP", `C:\a b`}); err != nil || !o.keep || o.source != `C:\a b` {
		t.Fatal(o, err)
	}
	for _, bad := range [][]string{{"a", "b"}, {"--keep"}} {
		if _, err := parseDBArgs(bad); err == nil {
			t.Error(bad, "was taken")
		}
	}
}

// What the daemon must not have is neither in the copy nor in what it is told.
func TestDBCopyLeavesKeysAndThisUserOut(t *testing.T) {
	from, work := filepath.Join(t.TempDir(), "src"), filepath.Join(t.TempDir(), "work")
	for _, name := range []string{"data/ao.db", "data/ao.db-wal", "data/ao.db-shm", "data/browser-runtime.key", "data/mobile/token", "data/harnesses/bin/codex.cmd",
		"data/worktrees/p/s/f", "data/managedrun/p/evidence.json", "repo/p/a.txt", "repo/p/node_modules/x/i.js", "owner/checks/c.py", "running.json"} {
		write(t, filepath.Join(from, filepath.FromSlash(name)), "x")
	}
	write(t, filepath.Join(from, "data", "managedrun", "answers.json"), `{"/projects":{"projects":[]},"/sessions":{},"/managed-runs":{"runs":[{"id":"r1"}]},"/managed-run-plans":{},"/managed-runs/r1":{"a":1},"/managed-runs/r1/plan":{}}`)
	t.Setenv("OPENAI_API_KEY", "secret-of-this-user")
	before, err := listing(from)
	if err != nil {
		t.Fatal(err)
	}
	me, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := quiet(t)
	got, err := a.ask(me, from, work, "fake", []string{"r1"})
	if err != nil {
		t.Fatal(err)
	}
	if brief(got.said["/managed-runs/r1"]) != `{"a":1}` || !strings.Contains(brief(got.said["/managed-runs/r1/evidence"]), `"http":404`) {
		t.Errorf("answers: %v", got.said)
	}
	if a.looks != 0 {
		t.Error("the daemon did not stop when asked")
	}
	have, err := listing(work)
	if err != nil {
		t.Fatal(err)
	}
	for name := range have {
		s := filepath.ToSlash(name)
		if strings.Contains(s, "key") || strings.Contains(s, "mobile") || strings.Contains(s, "harnesses") || strings.Contains(s, "worktrees") || strings.Contains(s, "node_modules") || strings.HasSuffix(s, "-shm") {
			t.Error("copied:", s)
		}
	}
	for _, name := range []string{"data/ao.db", "data/ao.db-wal", "data/managedrun/p/evidence.json", "repo/p/a.txt", "owner/checks/c.py"} {
		if have[filepath.FromSlash(name)] == "" {
			t.Error("not copied:", name)
		}
	}
	env, err := os.ReadFile(filepath.Join(work, "data", "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(env), "secret-of-this-user") || strings.Contains(string(env), from) {
		t.Errorf("told the daemon:\n%s", env)
	}
	for _, line := range strings.Split(string(env), "\n") {
		if name, v, _ := strings.Cut(line, "="); strings.EqualFold(name, "PATH") && runtime.GOOS != "windows" && v != filepath.Join(work, "nothing") {
			t.Error("PATH", v)
		}
	}
	if after, err := listing(from); err != nil || len(changedFiles(before, after)) > 0 {
		t.Error("the source changed:", changedFiles(before, after), err)
	}
	// A daemon that ends at once is told with its last words.
	if err := os.Remove(filepath.Join(from, "data", "managedrun", "answers.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ask(me, from, work, "fake", nil); err == nil || !strings.Contains(err.Error(), "no answers") {
		t.Error("a daemon that ended:", err)
	}
}

func TestDBSeesAChangedSource(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a"), "1")
	write(t, filepath.Join(dir, "b"), "1")
	write(t, filepath.Join(dir, "data", "ao.db"), "1")
	before, _ := listing(dir)
	info, _ := os.Stat(filepath.Join(dir, "data", "ao.db"))
	write(t, filepath.Join(dir, "a"), "22")
	write(t, filepath.Join(dir, "c"), "1")
	_ = os.Remove(filepath.Join(dir, "b"))
	write(t, filepath.Join(dir, "data", "ao.db"), "2") // same size and time
	_ = os.Chtimes(filepath.Join(dir, "data", "ao.db"), info.ModTime(), info.ModTime())
	after, _ := listing(dir)
	if got := strings.Join(changedFiles(before, after), ","); got != "a,b (gone),c (new),"+filepath.Join("data", "ao.db") {
		t.Error(got)
	}
}

func TestDBConfigNamesTheCopy(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	write(t, p, `{"a":"C:\\Users\\u\\.ao-t27\\owner","b":"C:/Users/u/.ao-t27/x","c":"D:\\else"}`)
	if runtime.GOOS != "windows" {
		write(t, p, `{"a":"/h/u/.ao-t27/owner","c":"/else"}`)
	}
	from, to := `C:\Users\u\.ao-t27`, `C:\T\work`
	if runtime.GOOS != "windows" {
		from, to = "/h/u/.ao-t27", "/t/work"
	}
	if err := moveConfig(p, from, to); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if strings.Contains(string(got), ".ao-t27") || !strings.Contains(string(got), "work") || !strings.Contains(string(got), "else") {
		t.Errorf("%s", got)
	}
	write(t, p, strings.ToUpper(string(mustJSON(from+"x"))))
	if err := moveConfig(p, from, to); err == nil {
		t.Error("another spelling of the folder was let through")
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func parse(t *testing.T, s string) any {
	var v any
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDBCompareAnswers(t *testing.T) {
	for _, c := range []struct {
		old, now     string
		wrong, added int
	}{
		{`{"a":1,"b":[{"c":"x"}],"memory":{"free":1}}`, `{"a":1,"b":[{"c":"x","new":2}],"memory":{"free":2}}`, 0, 1},
		{`{"a":1}`, `{"a":2}`, 1, 0},
		{`{"a":"x"}`, `{}`, 1, 0},
		{`{"a":null,"b":[],"c":""}`, `{}`, 0, 0},
		{`{"a":[1,2]}`, `{"a":[1]}`, 1, 0},
		{`{"a":[1,2]}`, `{"a":[2,1]}`, 2, 0},
		{`{"a":{"b":1}}`, `{"a":"b"}`, 1, 0},
		{`{"a":12345678901234567}`, `{"a":12345678901234568}`, 1, 0},
	} {
		var d diff
		d.compare("x", parse(t, c.old), parse(t, c.now))
		if len(d.wrong) != c.wrong || len(d.added) != c.added {
			t.Errorf("%s against %s: %v", c.old, c.now, d)
		}
	}
}

func TestDBVerdicts(t *testing.T) {
	said := func(runs, detail, sessions string) *answers {
		return &answers{said: map[string]any{"/projects": parse(t, `{"projects":[{"id":"p"}]}`), "/sessions": parse(t, sessions),
			"/managed-runs": parse(t, runs), "/managed-runs/r1": parse(t, detail)}}
	}
	const runs, detail, sessions = `{"runs":[{"id":"r1"}]}`, `{"phase":"completed"}`, `{"sessions":[{"id":"s1","status":"done"}]}`
	old := said(runs, detail, sessions)
	for name, c := range map[string]struct {
		now          *answers
		fails, looks int
	}{
		"same":           {said(runs, detail, sessions), 0, 0},
		"run gone":       {said(`{"runs":[]}`, detail, sessions), 2, 0},
		"other phase":    {said(runs, `{"phase":"held"}`, sessions), 1, 0},
		"error answer":   {said(runs, `{"http":500,"said":"x"}`, sessions), 2, 0},
		"session gone":   {said(runs, detail, `{"sessions":[]}`), 1, 0},
		"session status": {said(runs, detail, `{"sessions":[{"id":"s1","status":"x"}]}`), 0, 1},
	} {
		a, log := quiet(t)
		a.judgeAnswers(old, c.now, []string{"r1"})
		if a.fails != c.fails || a.looks != c.looks {
			t.Errorf("%s: %d failed, %d to look at\n%s", name, a.fails, a.looks, log)
		}
	}
	// Both refuse alike, each with a number of its own for the call.
	both := func(id string) *answers {
		return said(runs, `{"http":409,"said":{"code":"X","requestId":"`+id+`"}}`, sessions)
	}
	if a, log := quiet(t); true {
		if a.judgeAnswers(both("1"), both("2"), []string{"r1"}); a.fails != 0 || a.looks != 1 {
			t.Errorf("both refuse: %d failed, %d to look at\n%s", a.fails, a.looks, log)
		}
	}
	ledger := func(d tableDiff) comparison {
		d.Ledger = true
		return comparison{Integrity: "ok", Tables: []tableDiff{d}}
	}
	for name, c := range map[string]struct {
		c            comparison
		fails, looks int
	}{
		"same":            {ledger(tableDiff{Table: "managedrun_facts", Before: 3, After: 3}), 0, 0},
		"a run went on":   {ledger(tableDiff{Table: "managedrun_facts", Before: 3, After: 4}), 0, 1},
		"fact changed":    {ledger(tableDiff{Table: "managedrun_facts", Before: 3, After: 3, Changed: map[string]int64{"payload": 1}}), 1, 0},
		"fact lost":       {ledger(tableDiff{Table: "managedrun_facts", Before: 3, After: 3, Lost: 1}), 1, 0},
		"ledger gone":     {ledger(tableDiff{Table: "managedrun_facts", Gone: true}), 1, 0},
		"torn":            {comparison{Integrity: "row 1 missing"}, 1, 0},
		"dangling":        {comparison{Integrity: "ok", BrokenAfter: 1}, 1, 0},
		"dangling before": {comparison{Integrity: "ok", BrokenBefore: 1, BrokenAfter: 1}, 0, 0},
		"session lost":    {comparison{Integrity: "ok", Tables: []tableDiff{{Table: "sessions", Before: 2, After: 1, Lost: 1}}}, 1, 0},
		"other changed":   {comparison{Integrity: "ok", Tables: []tableDiff{{Table: "cues", Before: 2, After: 2, Changed: map[string]int64{"x": 1}}}}, 0, 1},
	} {
		a, log := quiet(t)
		a.judgeTables(c.c)
		if a.fails != c.fails || a.looks != c.looks {
			t.Errorf("%s: %d failed, %d to look at\n%s", name, a.fails, a.looks, log)
		}
	}
}

func TestDBKnowsARunningDaemon(t *testing.T) {
	dir := t.TempDir()
	if inUse(dir) {
		t.Error("no run file, yet in use")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "running.json"), fmt.Sprintf(`{"pid":1,"port":%d}`, l.Addr().(*net.TCPAddr).Port))
	if !inUse(dir) {
		t.Error("a daemon that answers was missed")
	}
	_ = l.Close()
	if inUse(dir) {
		t.Error("a run file left behind counts as a running daemon")
	}
}
