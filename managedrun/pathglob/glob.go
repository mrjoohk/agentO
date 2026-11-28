// Package pathglob matches repository-relative paths against the glob
// patterns used in plan write scopes, resources and gate policies.
//
// Patterns are "/"-separated segments. A segment "**" matches zero or more
// whole segments; inside a segment "*" matches any run of characters and "?"
// matches one character. There are no character classes or escapes. Paths
// and patterns are always repository-relative with "/" separators.
package pathglob

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidPattern is wrapped by Validate errors.
var ErrInvalidPattern = errors.New("pathglob: invalid pattern")

// Validate checks that p is a repository-relative glob pattern: not empty,
// not absolute, no backslash or drive colon, no empty, "." or ".." segment,
// and "**" only as a whole segment.
func Validate(p string) error {
	bad := func(why string) error { return fmt.Errorf("%w %q: %s", ErrInvalidPattern, p, why) }
	switch {
	case p == "":
		return bad("empty")
	case strings.HasPrefix(p, "/"):
		return bad("absolute path")
	case strings.Contains(p, `\`):
		return bad(`backslash separator (use "/")`)
	case strings.Contains(p, ":"):
		return bad("drive or scheme colon")
	}
	for _, seg := range strings.Split(p, "/") {
		switch {
		case seg == "":
			return bad("empty segment")
		case seg == "." || seg == "..":
			return bad("dot segment")
		case seg != "**" && strings.Contains(seg, "**"):
			return bad(`"**" must be a whole segment`)
		}
	}
	return nil
}

// HasWildcard reports whether p contains a glob metacharacter.
func HasWildcard(p string) bool { return strings.ContainsAny(p, "*?") }

func split(p string, fold bool) []string {
	if fold {
		p = strings.ToLower(p)
	}
	return strings.Split(p, "/")
}

// Match reports whether path matches pattern. When fold is true the
// comparison ignores case (for repositories with core.ignorecase).
func Match(pattern, path string, fold bool) bool {
	ps, xs := split(pattern, fold), split(path, fold)
	n, m := len(ps), len(xs)
	dp := newTable(n+1, m+1)
	dp[n][m] = true
	for i := n - 1; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			if ps[i] == "**" {
				dp[i][j] = dp[i+1][j] || (j < m && dp[i][j+1])
			} else if j < m {
				dp[i][j] = segMatch([]rune(ps[i]), []rune(xs[j])) && dp[i+1][j+1]
			}
		}
	}
	return dp[0][0]
}

// MatchAny reports whether path matches any of the patterns.
func MatchAny(patterns []string, path string, fold bool) bool {
	for _, p := range patterns {
		if Match(p, path, fold) {
			return true
		}
	}
	return false
}

// Overlap reports whether some path is matched by both a and b. The answer is
// exact for this pattern language: it is computed over segments, treating
// "**" as zero or more segments, and over characters within a segment.
func Overlap(a, b string, fold bool) bool {
	as, bs := split(a, fold), split(b, fold)
	n, m := len(as), len(bs)
	dp := newTable(n+1, m+1)
	dp[n][m] = true
	for i := n; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			if i == n && j == m {
				continue
			}
			v := false
			aStar := i < n && as[i] == "**"
			bStar := j < m && bs[j] == "**"
			if aStar {
				v = v || dp[i+1][j] || (j < m && dp[i][j+1])
			}
			if bStar {
				v = v || dp[i][j+1] || (i < n && dp[i+1][j])
			}
			if !v && i < n && j < m && !aStar && !bStar {
				v = segOverlap([]rune(as[i]), []rune(bs[j])) && dp[i+1][j+1]
			}
			dp[i][j] = v
		}
	}
	return dp[0][0]
}

// OverlapAny reports whether any pattern of as overlaps any pattern of bs,
// and returns the first overlapping pair.
func OverlapAny(as, bs []string, fold bool) (string, string, bool) {
	for _, a := range as {
		for _, b := range bs {
			if Overlap(a, b, fold) {
				return a, b, true
			}
		}
	}
	return "", "", false
}

func newTable(n, m int) [][]bool {
	t := make([][]bool, n)
	for i := range t {
		t[i] = make([]bool, m)
	}
	return t
}

// segMatch matches one segment pattern (with * and ?) against a string.
func segMatch(p, s []rune) bool {
	n, m := len(p), len(s)
	dp := newTable(n+1, m+1)
	dp[n][m] = true
	for i := n - 1; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			switch {
			case p[i] == '*':
				dp[i][j] = dp[i+1][j] || (j < m && dp[i][j+1])
			case j < m && (p[i] == '?' || p[i] == s[j]):
				dp[i][j] = dp[i+1][j+1]
			}
		}
	}
	return dp[0][0]
}

// segOverlap reports whether two segment patterns match a common string.
func segOverlap(p, q []rune) bool {
	n, m := len(p), len(q)
	dp := newTable(n+1, m+1)
	dp[n][m] = true
	for i := n; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			if i == n && j == m {
				continue
			}
			v := false
			pStar := i < n && p[i] == '*'
			qStar := j < m && q[j] == '*'
			if pStar {
				v = v || dp[i+1][j] || (j < m && dp[i][j+1])
			}
			if qStar {
				v = v || dp[i][j+1] || (i < n && dp[i+1][j])
			}
			if !v && i < n && j < m && !pStar && !qStar {
				if p[i] == '?' || q[j] == '?' || p[i] == q[j] {
					v = dp[i+1][j+1]
				}
			}
			dp[i][j] = v
		}
	}
	return dp[0][0]
}
