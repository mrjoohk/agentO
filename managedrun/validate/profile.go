// Package validate runs a validation profile against a frozen commit in its
// own work tree and judges the result against the baseline (draft 10.2,
// REQ-019/021/022/023/024).
//
// Checks run without a shell (argv), each with a timeout that ends the
// whole process tree. Results are tied to the commit tree, the profile
// digest and an environment fingerprint; a pass with the same reuse key is
// not run again.
package validate

import (
	"runtime"
	"sort"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// Validation kinds.
const (
	KindBaseline    = "baseline"
	KindCandidate   = "candidate"
	KindIntegration = "integration"
	KindFinal       = "final"
)

// Overall outcomes.
const (
	Pass    = "pass"
	Fail    = "fail"
	Blocked = "blocked"
)

// Reasons attached to fail and blocked outcomes.
const (
	ReasonInfra          = "infra"
	ReasonIntegrity      = "integrity"
	ReasonRegression     = "regression"
	ReasonFlaky          = "flaky"
	ReasonBaseline       = "baseline_failed_no_tests"
	ReasonRequiredFailed = "required_failed"
)

// Check statuses.
const (
	StatusPass    = "PASS"
	StatusFail    = "FAIL"
	StatusTimeout = "TIMEOUT"
	StatusError   = "ERROR"
)

// Workspace classes.
const (
	ClassClean  = "clean"
	ClassPooled = "pooled"
)

// Check is one command of a profile.
type Check struct {
	ID         string   `json:"id"`
	Argv       []string `json:"argv"`
	Required   bool     `json:"required"`
	TimeoutSec int      `json:"timeout_sec,omitempty"`
	// JUnit lists report paths or globs relative to the work tree.
	JUnit []string `json:"junit,omitempty"`
	Env   []string `json:"env,omitempty"`
}

// Profile is a validation profile. In AO it lives in the owner's settings,
// outside the repository, so a worker cannot change it (draft 10.2 trust
// root).
type Profile struct {
	ID     string   `json:"id"`
	Checks []Check  `json:"checks"`
	Env    []string `json:"env,omitempty"`
	// Reruns is how many times a failing check is re-run to detect flaky
	// tests (default 1; negative disables).
	Reruns int `json:"reruns,omitempty"`
}

// Digest is the profile digest.
func (p Profile) Digest() digest.Digest { return digest.MustOf(p) }

func (p Profile) reruns() int {
	switch {
	case p.Reruns < 0:
		return 0
	case p.Reruns == 0:
		return 1
	}
	return p.Reruns
}

// Fingerprint returns the environment fingerprint: OS, architecture,
// workspace class, the profile environment and any extra values (tool
// versions) the caller adds.
func Fingerprint(p Profile, class string, extra map[string]string) digest.Digest {
	env := append([]string{}, p.Env...)
	for _, c := range p.Checks {
		env = append(env, c.Env...)
	}
	sort.Strings(env)
	return digest.MustOf(map[string]any{
		"os": runtime.GOOS, "arch": runtime.GOARCH, "class": class, "env": env, "extra": extra,
	})
}

// ReuseKey identifies results that can be reused: same tree, profile,
// environment and workspace class.
func ReuseKey(tree string, profile digest.Digest, env digest.Digest, class string) digest.Digest {
	return digest.MustOf(map[string]string{"tree": tree, "profile": string(profile), "env": string(env), "class": class})
}
