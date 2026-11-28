package pathglob

import (
	"errors"
	"testing"
)

func TestValidate(t *testing.T) {
	good := []string{"src/**", "src/*.go", "a/b/c.txt", "**", "**/*.md", "docs/?.md"}
	for _, p := range good {
		if err := Validate(p); err != nil {
			t.Errorf("%q: unexpected %v", p, err)
		}
	}
	bad := []string{"", "/abs", `a\b`, "C:/x", "a//b", "a/", "./a", "a/../b", "a**", "src/**x"}
	for _, p := range bad {
		if err := Validate(p); !errors.Is(err, ErrInvalidPattern) {
			t.Errorf("%q: want ErrInvalidPattern, got %v", p, err)
		}
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		p, path string
		fold    bool
		want    bool
	}{
		{"src/**", "src/a.go", false, true},
		{"src/**", "src/a/b/c.go", false, true},
		{"src/**", "src", false, true},
		{"src/**", "lib/a.go", false, false},
		{"src/*.go", "src/a.go", false, true},
		{"src/*.go", "src/a/b.go", false, false},
		{"**/*.go", "a.go", false, true},
		{"**/*.go", "x/y/a.go", false, true},
		{"**/test/**", "pkg/test/a_test.go", false, true},
		{"a?c", "abc", false, true},
		{"a?c", "ac", false, false},
		{"package-lock.json", "package-lock.json", false, true},
		{"SRC/**", "src/a.go", true, true},
		{"SRC/**", "src/a.go", false, false},
		{".claude/settings.local.json", ".claude/settings.local.json", false, true},
	}
	for _, c := range cases {
		if got := Match(c.p, c.path, c.fold); got != c.want {
			t.Errorf("Match(%q,%q,%v)=%v want %v", c.p, c.path, c.fold, got, c.want)
		}
	}
}

func TestOverlap(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"src/backend/**", "src/**/*.go", true},
		{"src/*.go", "src/*.ts", false},
		{"src/*.go", "src/a*", true},
		{"src/**", "lib/**", false},
		{"**", "x/y", true},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/x/y/c", false},
		{"**/*.json", "package-lock.json", true},
		{"src/contracts/**", "src/backend/**", false},
		{"a*b", "*c", false},
		{"a*b", "a*", true},
		{"?", "ab", false},
		{"**/x", "**/y", false},
		{"**/x", "a/**", true},
	}
	for _, c := range cases {
		if got := Overlap(c.a, c.b, false); got != c.want {
			t.Errorf("Overlap(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
		if got := Overlap(c.b, c.a, false); got != c.want {
			t.Errorf("Overlap(%q,%q) (swapped)=%v want %v", c.b, c.a, got, c.want)
		}
	}
	if !Overlap("Src/**", "src/a", true) || Overlap("Src/**", "src/a", false) {
		t.Error("fold handling")
	}
}

// TestOverlapAgreesWithMatch cross-checks Overlap against brute force over a
// small universe of paths.
func TestOverlapAgreesWithMatch(t *testing.T) {
	pats := []string{"**", "a/**", "**/b", "a/*", "*/b", "a/b", "a?/b", "a*", "*", "**/a*", "x/**/b", "a/**/b"}
	paths := []string{"a", "b", "ab", "a/b", "ab/b", "a/x/b", "x/b", "x/a/b", "x/y/b", "a/c", "aa", "x/q/r/b"}
	for _, p := range pats {
		for _, q := range pats {
			brute := false
			for _, x := range paths {
				if Match(p, x, false) && Match(q, x, false) {
					brute = true
					break
				}
			}
			// Brute force over a finite universe can only prove overlap.
			if brute && !Overlap(p, q, false) {
				t.Errorf("Overlap(%q,%q)=false but %v share a path", p, q, brute)
			}
		}
	}
}
