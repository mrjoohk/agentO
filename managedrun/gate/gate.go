// Package gate decides what of an attempt's work tree goes into a
// candidate and whether the candidate may be adopted: scope, protected
// paths, skip markers, secrets, size and build-output exclusions (draft
// 10.1, REQ-018/019/020).
//
// The gate only looks at the changed paths it is given. It does not run
// git; gitx.FreezeCandidate collects the changes and calls back.
package gate

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
)

// Outcomes, most severe first.
const (
	OutcomeBlockedSecret = "blocked_secret"
	OutcomeFailIntegrity = "fail_integrity"
	// OutcomeFailConflict: a conflict resolution left conflict markers.
	OutcomeFailConflict = "fail_conflict"
	OutcomeFailScope    = "fail_scope"
	OutcomePass         = "pass"
)

// Change statuses (same letters as gitx).
const (
	StatusAdded     = "A"
	StatusModified  = "M"
	StatusDeleted   = "D"
	StatusUntracked = "U"
)

// Exclusion reasons.
const (
	ReasonAOManaged   = "ao_managed"
	ReasonSymlink     = "symlink"
	ReasonBuildOutput = "build_output"
	ReasonTooLarge    = "too_large"
	ReasonNestedRepo  = "nested_repository"
)

// Integrity flag kinds.
const (
	FlagProtectedPath    = "protected_path"
	FlagProtectedAllowed = "protected_allowed"
	FlagSkipMarker       = "skip_marker"
	// FlagUnscanned marks a file whose content could not be scanned for
	// secrets and skip markers (larger than the read limit).
	FlagUnscanned = "unscanned"
	// FlagConflictMarker marks an added line that is a merge conflict
	// marker, in a candidate that resolves an integration conflict.
	FlagConflictMarker = "conflict_marker"
)

// conflictMarker matches the lines git writes around a conflict ("<<<<<<<
// ours", "||||||| base", ">>>>>>> theirs"). The "=======" separator alone is
// also a Markdown heading underline, so it is not matched.
var conflictMarker = regexp.MustCompile(`^(<{7}|>{7}|\|{7})( |$)`)

// Change is one changed path with its old and new content.
type Change struct {
	Path      string
	Status    string
	IsSymlink bool
	IsDir     bool
	Size      int64
	Old       []byte
	New       []byte
	// Unread is true when the file exists but New was not read (too large).
	Unread bool
}

// Rule is a named pattern.
type Rule struct {
	Name string
	Re   *regexp.Regexp
}

// Policy is the owner-level gate configuration.
type Policy struct {
	// AlwaysExclude lists files AO writes into work trees (hooks, local
	// settings); they never go into a candidate.
	AlwaysExclude []string
	// BuildOutputs are excluded when untracked.
	BuildOutputs []string
	// MaxFileBytes excludes new files larger than this.
	MaxFileBytes int64
	// Protected paths: validation scripts, profiles, test registration, CI
	// configuration, thresholds, other tasks' contracts.
	Protected []string
	// SkipMarkers are checked against added lines.
	SkipMarkers []Rule
	// Secrets are checked against added lines.
	Secrets []Rule
	// SecretFiles are file name patterns that are secrets by themselves.
	SecretFiles []string
	// NotSecretFiles override SecretFiles (for example .env.example).
	NotSecretFiles []string
}

// Scope is the per-task part.
type Scope struct {
	WriteScope       []string
	Extensions       []string
	ProtectedAllowed []string
	// ConflictMarkers flags added conflict markers: the candidate resolves
	// an integration conflict (CL-104).
	ConflictMarkers bool
	// Fold compares paths case-insensitively (core.ignorecase).
	Fold bool
}

// Excluded is a path left out of the candidate.
type Excluded struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Flag is an integrity finding.
type Flag struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

// SecretHit is a secret found in a change.
type SecretHit struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
	Rule string `json:"rule"`
}

// Result is the gate verdict.
type Result struct {
	Outcome         string      `json:"outcome"`
	Included        []string    `json:"included"`
	Excluded        []Excluded  `json:"excluded"`
	ScopeViolations []string    `json:"scope_violations"`
	Integrity       []Flag      `json:"integrity"`
	Secrets         []SecretHit `json:"secrets"`
}

func rx(name, pattern string) Rule { return Rule{Name: name, Re: regexp.MustCompile(pattern)} }

// DefaultPolicy returns the built-in gate configuration. Owners extend
// Protected with their validation scripts and profile files.
func DefaultPolicy() Policy {
	return Policy{
		AlwaysExclude: []string{".claude/settings.local.json", ".claude/.gitignore", "**/.DS_Store", "**/Thumbs.db"},
		// bin/ is not here: npm and Rails keep sources in bin/. Owners add
		// it for .NET or Java layouts.
		BuildOutputs: []string{"**/node_modules/**", "**/obj/**", "**/__pycache__/**", "**/*.pyc",
			"**/.pytest_cache/**", "**/.gradle/**", "**/.vs/**", "**/*.tmp"},
		MaxFileBytes: 5 << 20,
		Protected:    []string{".github/workflows/**", ".gitlab-ci.yml", "azure-pipelines.yml", "Jenkinsfile"},
		SkipMarkers: []Rule{
			rx("go_skip", `\bt\.Skip(Now|f)?\(`),
			rx("js_skip", `\b(it|test|describe)\.skip\(`),
			rx("js_focus", `\b(it|test|describe)\.only\(`),
			rx("js_xit", `\bx(it|describe|test)\(`),
			rx("py_skip", `@pytest\.mark\.(skip|skipif|xfail)\b|\bpytest\.skip\(|@unittest\.skip|\.skipTest\(`),
			rx("java_ignore", `@(Ignore|Disabled)\b`),
			rx("dotnet_ignore", `\[(Ignore|Explicit)\b|\bSkip\s*=\s*"`),
			rx("gtest_disabled", `\bDISABLED_\w+|\bGTEST_SKIP\(`),
			rx("rust_ignore", `#\[ignore\]`),
		},
		Secrets: []Rule{
			rx("private_key", `-----BEGIN (RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY-----`),
			rx("aws_access_key", `\bAKIA[0-9A-Z]{16}\b`),
			rx("github_token", `\bgh[pousr]_[A-Za-z0-9]{36,}\b|\bgithub_pat_[A-Za-z0-9_]{60,}`),
			rx("anthropic_key", `\bsk-ant-[A-Za-z0-9_\-]{20,}`),
			rx("openai_key", `\bsk-(proj-)?[A-Za-z0-9]{20,}`),
			rx("slack_token", `\bxox[baprs]-[A-Za-z0-9-]{10,}`),
			rx("google_api_key", `\bAIza[0-9A-Za-z_\-]{35}\b`),
		},
		// Files that are credentials by their name: key files, and the
		// files CLIs and SDKs keep logins in. A worker that copies one into
		// its change (from its own environment, or because a tool wrote it
		// there) is stopped here whatever the file's content looks like.
		SecretFiles: []string{".env", "**/.env", "**/.env.*", "**/*.pem", "**/*.key", "**/*.pfx", "**/*.p12", "**/*.jks", "**/*.keystore",
			"**/id_rsa", "**/id_ed25519", "**/id_ecdsa", "**/id_dsa",
			".netrc", "**/.netrc", "_netrc", "**/_netrc", ".git-credentials", "**/.git-credentials", ".pypirc", "**/.pypirc",
			"**/.aws/credentials", "**/.azure/accessTokens.json", "**/.docker/config.json", "**/.kube/config",
			"**/.codex/auth.json", "**/.claude/.credentials.json", "**/.config/gcloud/**/credentials.db", "**/application_default_credentials.json"},
		NotSecretFiles: []string{"**/.env.example", "**/.env.sample", "**/.env.template"},
	}
}

// Evaluate applies the policy to every change.
func Evaluate(changes []Change, pol Policy, sc Scope) Result {
	res := Result{Included: []string{}, Excluded: []Excluded{}, ScopeViolations: []string{}, Integrity: []Flag{}, Secrets: []SecretHit{}}
	fold := sc.Fold
	for _, c := range changes {
		exclude := func(reason string) { res.Excluded = append(res.Excluded, Excluded{Path: c.Path, Reason: reason}) }
		newFile := c.Status == StatusAdded || c.Status == StatusUntracked
		switch {
		case c.IsDir:
			exclude(ReasonNestedRepo)
			continue
		case pathglob.MatchAny(pol.AlwaysExclude, c.Path, fold):
			exclude(ReasonAOManaged)
			continue
		case c.IsSymlink && c.Status != StatusDeleted:
			exclude(ReasonSymlink)
			continue
		case c.Status == StatusUntracked && pathglob.MatchAny(pol.BuildOutputs, c.Path, fold):
			exclude(ReasonBuildOutput)
			continue
		case newFile && pol.MaxFileBytes > 0 && c.Size > pol.MaxFileBytes:
			exclude(ReasonTooLarge)
			continue
		}
		added, isText := addedLines(c)
		if c.Status != StatusDeleted {
			if pathglob.MatchAny(pol.SecretFiles, c.Path, fold) && !pathglob.MatchAny(pol.NotSecretFiles, c.Path, fold) {
				res.Secrets = append(res.Secrets, SecretHit{Path: c.Path, Rule: "secret_file"})
			}
			for _, l := range added {
				for _, r := range pol.Secrets {
					if r.Re.MatchString(l.text) {
						res.Secrets = append(res.Secrets, SecretHit{Path: c.Path, Line: l.no, Rule: r.Name})
					}
				}
			}
			if !isText && c.New != nil {
				// Binary content: look for secrets in the raw bytes that were
				// not already in the base version.
				for _, r := range pol.Secrets {
					for _, m := range r.Re.FindAll(c.New, -1) {
						if c.Old == nil || !bytes.Contains(c.Old, m) {
							res.Secrets = append(res.Secrets, SecretHit{Path: c.Path, Rule: r.Name})
							break
						}
					}
				}
			}
			if c.Unread {
				res.Integrity = append(res.Integrity, Flag{Path: c.Path, Kind: FlagUnscanned, Detail: "content larger than the scan limit"})
			}
		}
		if !pathglob.MatchAny(sc.WriteScope, c.Path, fold) && !pathglob.MatchAny(sc.Extensions, c.Path, fold) {
			res.ScopeViolations = append(res.ScopeViolations, c.Path)
		}
		if pathglob.MatchAny(pol.Protected, c.Path, fold) {
			kind := FlagProtectedPath
			if pathglob.MatchAny(sc.ProtectedAllowed, c.Path, fold) {
				kind = FlagProtectedAllowed
			}
			res.Integrity = append(res.Integrity, Flag{Path: c.Path, Kind: kind, Detail: c.Status})
		}
		for _, l := range added {
			for _, r := range pol.SkipMarkers {
				if r.Re.MatchString(l.text) {
					res.Integrity = append(res.Integrity, Flag{Path: c.Path, Kind: FlagSkipMarker, Detail: r.Name + ": " + clip(strings.TrimSpace(l.text), 120)})
					break
				}
			}
		}
		if sc.ConflictMarkers {
			for _, l := range added {
				if conflictMarker.MatchString(l.text) {
					res.Integrity = append(res.Integrity, Flag{Path: c.Path, Kind: FlagConflictMarker, Detail: fmt.Sprintf("line %d: %s", l.no, clip(l.text, 60))})
					break
				}
			}
		}
		res.Included = append(res.Included, c.Path)
	}
	sort.Strings(res.Included)
	sort.Strings(res.ScopeViolations)
	switch {
	case len(res.Secrets) > 0:
		res.Outcome = OutcomeBlockedSecret
	case hasBlockingFlag(res.Integrity):
		res.Outcome = OutcomeFailIntegrity
	case hasFlag(res.Integrity, FlagConflictMarker):
		res.Outcome = OutcomeFailConflict
	case len(res.ScopeViolations) > 0:
		res.Outcome = OutcomeFailScope
	default:
		res.Outcome = OutcomePass
	}
	return res
}

func hasBlockingFlag(fs []Flag) bool {
	for _, f := range fs {
		if f.Kind == FlagProtectedPath || f.Kind == FlagSkipMarker || f.Kind == FlagUnscanned {
			return true
		}
	}
	return false
}

func hasFlag(fs []Flag, kind string) bool {
	for _, f := range fs {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

// ConflictMarkerPaths lists the paths flagged with leftover conflict markers.
func (r Result) ConflictMarkerPaths() []string {
	var out []string
	for _, f := range r.Integrity {
		if f.Kind == FlagConflictMarker {
			out = append(out, f.Path)
		}
	}
	return out
}

type line struct {
	no   int
	text string
}

func binary(b []byte) bool {
	n := len(b)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(b[:n], 0) >= 0
}

// decodeText returns b as text: UTF-8 (a BOM is dropped) or UTF-16 with a
// BOM (what Windows PowerShell 5.1 writes by default). Other content with a
// NUL byte is binary.
func decodeText(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:]), true
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		le := b[0] == 0xFF
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			if le {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
			}
		}
		return string(utf16.Decode(u)), true
	case binary(b):
		return "", false
	}
	return string(b), true
}

// lines splits text into lines without line terminators, so CRLF (Windows
// work trees with core.autocrlf) and LF (the stored blob) compare equal.
func lines(s string) []string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimSuffix(l, "\r")
	}
	return ls
}

// addedLines returns the lines of New that are not in Old (multiset
// difference), with their 1-based line numbers, and whether New is text.
func addedLines(c Change) ([]line, bool) {
	if c.New == nil {
		return nil, true
	}
	newText, ok := decodeText(c.New)
	if !ok {
		return nil, false
	}
	old := map[string]int{}
	if c.Old != nil {
		if oldText, ok := decodeText(c.Old); ok {
			for _, l := range lines(oldText) {
				old[l]++
			}
		}
	}
	var out []line
	for i, l := range lines(newText) {
		if old[l] > 0 {
			old[l]--
			continue
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		out = append(out, line{no: i + 1, text: l})
	}
	return out, true
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }
