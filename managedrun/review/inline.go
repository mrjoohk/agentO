package review

import (
	"context"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// MaxInlineDiff bounds the text of a change written into a brief, in bytes.
const MaxInlineDiff = 256 << 10

// Inline is the change under review as text, for a reviewer whose session
// cannot run git itself.
type Inline struct {
	// Diff is what git prints between the base and the commit, whole files
	// at a time.
	Diff string
	// LeftOut names the files whose part did not fit in MaxInlineDiff, as
	// git heads them ("a/x.go b/x.go").
	LeftOut []string
}

// InlineChange reads the change between base and commit in dir. Settings a
// worker may have left in the repository's configuration neither run a
// program (external diff, textconv) nor change how the text is written.
func InlineChange(ctx context.Context, r gitx.Runner, dir, base, commit string) (Inline, error) {
	res, err := r.Run(ctx, gitx.Cmd{Dir: dir, Args: []string{"--no-optional-locks", "-c", "core.quotePath=false", "diff",
		"--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "--unified=3", "--submodule=short",
		"--src-prefix=a/", "--dst-prefix=b/", base, commit, "--"}})
	if err != nil {
		return Inline{}, err
	}
	return inline(string(res.Stdout), MaxInlineDiff), nil
}

// inline keeps the parts of diff that fit in max, in order. A file is shown
// whole or named: half a file's change could read as all of it.
func inline(diff string, max int) Inline {
	// Source files need not be UTF-8, the brief is.
	diff = strings.ReplaceAll(strings.ToValidUTF8(diff, "\uFFFD"), "\x00", "\uFFFD")
	if len(diff) <= max {
		return Inline{Diff: diff}
	}
	const head = "diff --git "
	var in Inline
	var kept strings.Builder
	for _, part := range strings.SplitAfter(strings.TrimPrefix(diff, head), "\n"+head) {
		part = strings.TrimSuffix(part, head)
		if kept.Len()+len(head)+len(part) <= max {
			kept.WriteString(head + part)
			continue
		}
		name, _, _ := strings.Cut(part, "\n")
		in.LeftOut = append(in.LeftOut, strings.TrimSpace(name))
	}
	in.Diff = kept.String()
	return in
}

// fence is a Markdown code fence that nothing in s can close.
func fence(s string) string {
	longest, run := 0, 0
	for _, c := range s {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1))
}
