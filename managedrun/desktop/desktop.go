// Package desktop names the ways a coding CLI can reach the browser and the
// windows its user has open, so that an agent of a managed run gets none of
// them (B12 F71). Such an agent works in its own work tree with nobody at the
// screen; the user is at the same computer with their own accounts signed in.
//
// The names are what the CLIs of this machine's kind have today: a new way in
// needs a new name here. What runs a browser of its own without a window (a
// test tool of the repository) is not one of them.
package desktop

import (
	"regexp"
	"slices"
	"strings"
)

// CodexPlugins are the plugins Codex brings along that drive the desktop or a
// browser. Switched off for a thread or a run, their MCP server (cua_repl) and
// their skills are not there. Codex takes the name of one it does not have.
var CodexPlugins = []string{"unified-computer-use@openai-bundled", "computer-use@openai-bundled", "browser@openai-bundled", "chrome@openai-bundled"}

// CodexServers are MCP servers of the user's own configuration that the
// browser plugins work through. Unlike a plugin, one that is not configured
// must not be named: Codex then refuses the thread.
var CodexServers = []string{"node_repl"}

// BrowserCommand is a command, and a skill of the same name, that drives the
// user's signed-in browser.
const BrowserCommand = "ego-browser"

// ClaudeTools are permission rules that deny Claude Code its connections to
// the desktop and to Chrome, and the browser skill. A denied MCP server's
// tools are not offered to the model at all.
var ClaudeTools = []string{"mcp__computer-use", "mcp__claude-in-chrome",
	"Skill(" + BrowserCommand + ")", "Bash(" + BrowserCommand + ":*)", "PowerShell(" + BrowserCommand + ":*)"}

// CodexOff is the value of Codex's -c that switches CodexPlugins off for one
// run. It is one table for all of them because -c splits a key at its dots,
// and in single quotes because an installed codex may be a .cmd file, which
// does not hand on double ones.
func CodexOff() string {
	off := make([]string, 0, len(CodexPlugins))
	for _, p := range CodexPlugins {
		off = append(off, "'"+p+"'={enabled=false}")
	}
	return "plugins={" + strings.Join(off, ",") + "}"
}

// Words are texts one of which is in the record of every call Tools names, for
// a caller that looks for them in many.
func Words() []string { return append(slices.Clone(servers), BrowserCommand) }

// servers are the MCP servers that drive the desktop or a browser, as the
// CLIs name them.
var servers = []string{"cua_repl", "computer-use", "claude-in-chrome"}

// browserCall matches a command line that runs BrowserCommand, with its first
// argument: not one that names it, reads its files or asks whether it exists.
var browserCall = regexp.MustCompile(`(?:^|[\s;&|({"'])` + BrowserCommand + `(?:\.exe|\.cmd)?\s+([a-z]+)`)

// Tool is the server or command by which a tool call or a command line reaches
// for the user's desktop or browser; "" for any other. Printing the command's
// own guide ("skill", "help") is not reaching for it.
func Tool(mcp bool, text string) string {
	if mcp {
		for _, s := range servers {
			if strings.Contains(text, s) {
				return s
			}
		}
		return ""
	}
	for _, m := range browserCall.FindAllStringSubmatch(text, -1) {
		if m[1] != "skill" && m[1] != "help" {
			return BrowserCommand
		}
	}
	return ""
}
