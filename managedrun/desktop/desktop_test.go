package desktop

import (
	"slices"
	"strings"
	"testing"
)

func TestTool(t *testing.T) {
	for _, tt := range []struct {
		mcp  bool
		text string
		want string
	}{
		{true, "Called cua_repl/js", "cua_repl"},
		{true, "mcp__claude-in-chrome__navigate", "claude-in-chrome"},
		{true, "Called node_repl/js", ""},
		{true, "Skill ego-browser", ""},
		{false, `pwsh -Command '$url=1; ego-browser nodejs -e "x"'`, BrowserCommand},
		{false, `if(Get-Command ego-browser -ErrorAction SilentlyContinue){ego-browser skill}`, ""},
		{false, `if(Get-Command ego-browser){ego-browser skill}; ego-browser.exe open x`, BrowserCommand},
		{false, `Get-Content "$HOME/.agents/skills/ego-browser/SKILL.md" -TotalCount 65`, ""},
		{false, `Select-String pipelines.json -Pattern 'ego-browser'`, ""},
		{false, "node --test", ""},
	} {
		if got := Tool(tt.mcp, tt.text); got != tt.want {
			t.Errorf("Tool(%v, %q) = %q, want %q", tt.mcp, tt.text, got, tt.want)
		}
		if tt.want != "" && !slices.ContainsFunc(Words(), func(w string) bool { return strings.Contains(tt.text, w) }) {
			t.Errorf("no word of Words is in %q", tt.text)
		}
	}
}

func TestCodexOff(t *testing.T) {
	got := CodexOff()
	for _, p := range CodexPlugins {
		if !strings.Contains(got, "'"+p+"'={enabled=false}") {
			t.Errorf("%s is not switched off in %s", p, got)
		}
	}
	if !strings.HasPrefix(got, "plugins={") || !strings.HasSuffix(got, "}}") {
		t.Errorf("not one inline table: %s", got)
	}
}
