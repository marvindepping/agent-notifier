package setup

import (
	"os"
	"path/filepath"
	"strings"
)

var copilotHooks = flatHooks{
	specs: []Hook{
		{Event: "userPromptSubmitted", Kind: "start"},
		{Event: "agentStop", Kind: "done"},
		{Event: "subagentStop", Kind: "done"},
		{Event: "notification", Kind: "question", Matcher: "elicitation_dialog"},
		{Event: "notification", Kind: "permission", Matcher: "permission_prompt"},
	},
	owns: func(item *Object, h Hook) bool {
		bin, _ := item.Vals["exec"].(string)
		name := baseName(bin)
		args, _ := item.Vals["args"].([]any)
		return (name == "agent-notifier" || strings.EqualFold(name, "agent-notifier.exe")) &&
			len(args) == 3 && args[0] == "hook" && args[1] == "copilot" && args[2] == h.Kind
	},
	update: func(item *Object, bin string, h Hook) {
		item.Set("type", "command")
		item.Set("exec", bin)
		item.Set("args", []any{"hook", "copilot", h.Kind})
		if h.Matcher != "" {
			item.Set("matcher", h.Matcher)
		}
	},
}

func CopilotIntegration() Integration {
	dir := os.Getenv("COPILOT_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".copilot")
	}
	return Integration{Agent: "copilot", File: filepath.Join(dir, "hooks", "agent-notifier.json"), DetectDirs: []string{dir},
		Apply: copilotHooks.edit, Remove: copilotHooks.remove, Count: copilotHooks.count}
}
