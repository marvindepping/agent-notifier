package origin

import (
	"path/filepath"
	"strings"
)

// Scripted checks the nearest matching CLI while its hook is still running. Only
// the resulting flag enters the spool; prompts and other arguments stay private.
func Scripted(agent string, parents []int) bool {
	if agent != "copilot" && agent != "antigravity" && agent != "grok" {
		return false
	}
	for _, pid := range parents {
		if !agentProcess(agent, processName(pid)) {
			continue
		}
		args := processArgs(pid)
		if len(args) > 0 {
			return scriptedArgs(agent, args[1:])
		}
	}
	return false
}

func agentProcess(agent, name string) bool {
	name = strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
	switch agent {
	case "copilot":
		return name == "copilot"
	case "antigravity":
		return name == "agy" || name == "antigravity"
	case "grok":
		return name == "grok" || name == "grok-pager" || name == "agent-host" || strings.HasPrefix(name, "agent-host-") || name == "cursor-agent"
	}
	return false
}

func scriptedArgs(agent string, args []string) bool {
	for _, arg := range args {
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "--":
			return false
		case "-p":
			return true
		case "--prompt":
			return agent == "copilot" || agent == "antigravity"
		case "--print":
			return agent == "antigravity" || agent == "grok"
		case "--single", "--prompt-json", "--prompt-file":
			return agent == "grok"
		}
	}
	return false
}
