package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var grokTerminalHooks = []Hook{
	{Event: "Stop", Kind: "done"},
	{Event: "UserPromptSubmit", Kind: "start"},
	{Event: "Notification", Matcher: "^permission_prompt$", Kind: "permission"},
	{Event: "Notification", Matcher: "^elicitation_dialog$", Kind: "question"},
}

// The terminal also imports Cursor's hooks. Distinct arguments let the worker
// reject an imported window hook before it produces a second banner.
var grokWindow = flatHooks{
	specs: []Hook{
		{Event: "stop", Kind: "window-done"},
		{Event: "afterAgentResponse", Kind: "window-done"},
		{Event: "beforeSubmitPrompt", Kind: "window-start"},
	},
	owns: func(item *Object, h Hook) bool {
		if typ, exists := item.Get("type"); exists && typ != "command" {
			return false
		}
		command, _ := item.Vals["command"].(string)
		if goos == "windows" {
			args, ok := parsePowerShellHook(command)
			return ok && args == "hook grok "+h.Kind
		}
		agent, kind, ok := ParseOurs(command)
		return ok && agent == "grok" && kind == h.Kind
	},
	update: func(item *Object, bin string, h Hook) {
		if goos == "windows" {
			// A quoted program name in PowerShell needs its call operator.
			item.Set("command", powerShellHook(bin, "hook grok "+h.Kind))
		} else {
			item.Set("command", Command(bin, "grok", h.Kind))
		}
	},
}

func grokTerminalCommand(bin, kind string) string {
	if strings.Contains(bin, "$") {
		// Grok expands $NAME and ${NAME} before invoking sh, even in quotes.
		// Split the quoted word after each dollar to protect the literal path.
		return "'" + strings.NewReplacer("'", `'\''`, "$", "$''").Replace(bin) + "' hook grok " + kind
	}
	return QuoteBin(bin) + " hook grok " + kind
}

// GrokIntegrations returns the native user hooks for both Grok Build surfaces.
func GrokIntegrations() []Integration {
	home, _ := os.UserHomeDir()
	dir := os.Getenv("GROK_HOME")
	if dir == "" {
		dir = filepath.Join(home, ".grok")
	}
	cursor := filepath.Join(home, ".cursor")
	// Older Cursor versions use this same file. Its mere existence does not
	// identify a Grok installation. Migrated installations can use --grok-window.
	var windowDirs []string
	if runtime.GOOS == "darwin" {
		windowDirs = []string{"/Applications/Grok Build.app", filepath.Join(home, "Applications", "Grok Build.app")}
	}
	return []Integration{
		{Agent: "grok", File: filepath.Join(dir, "hooks", "agent-notifier.json"), DetectDirs: []string{dir},
			Apply: func(file, bin string) (Result, error) {
				return ApplyHooks(file, "grok", bin, grokTerminalHooks)
			}, Remove: RemoveHooks, Count: CountOurs},
		{Agent: "grok", Flag: "--grok-window", File: filepath.Join(cursor, "hooks.json"), DetectDirs: windowDirs,
			Apply: grokWindow.edit, Remove: grokWindow.remove, Count: grokWindow.count},
	}
}
