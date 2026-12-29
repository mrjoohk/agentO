package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// screenRun is one vitest run: file (relative to frontend, forward slashes)
// to test name to result.
type screenRun struct {
	Files map[string]map[string]result
	Total int
	// Why holds what the failed ones said, by file and test (screenKey).
	Why map[string][]string
}

func screenKey(file, test string) string { return file + "\x00" + test }

// wholeFile stands for a test file that failed without a failed test: it did
// not load, or its setup failed.
const wholeFile = "(the file itself)"

func parseVitest(data []byte, frontend string) (screenRun, error) {
	var doc struct {
		NumTotalTests int
		TestResults   []struct {
			Name             string
			Status, Message  string
			AssertionResults []struct {
				FullName, Status string
				FailureMessages  []string
			}
		}
	}
	out := screenRun{Files: map[string]map[string]result{}, Why: map[string][]string{}}
	if err := json.Unmarshal(data, &doc); err != nil {
		return out, err
	}
	out.Total = doc.NumTotalTests
	root := strings.TrimSuffix(filepath.ToSlash(frontend), "/") + "/"
	for _, f := range doc.TestResults {
		name := filepath.ToSlash(f.Name)
		// Windows may spell the drive or a folder in another case.
		if len(name) > len(root) && strings.EqualFold(name[:len(root)], root) {
			name = name[len(root):]
		}
		tests, bad := map[string]result{}, false
		for _, a := range f.AssertionResults {
			r := skipped
			switch a.Status {
			case "passed":
				r = passed
			case "failed":
				r, bad = failed, true
				out.Why[screenKey(name, a.FullName)] = firstLines(a.FailureMessages...)
			}
			// Two tests of a file may share a name: a failure is kept.
			if tests[a.FullName] != failed {
				tests[a.FullName] = r
			}
		}
		if f.Status == "failed" && !bad {
			tests[wholeFile] = failed
			out.Why[screenKey(name, wholeFile)] = firstLines(f.Message)
		}
		out.Files[name] = tests
	}
	return out, nil
}

// firstLines keeps the start of each message: the rest is the stack.
func firstLines(messages ...string) []string {
	var out []string
	for _, m := range messages {
		lines := strings.Split(strings.TrimSpace(m), "\n")
		out = append(out, lines[:min(len(lines), 12)]...)
	}
	return out
}
