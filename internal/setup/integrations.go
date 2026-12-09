package setup

import (
	"os"
	"path/filepath"

	"github.com/marvindepping/agent-notifier/internal/event"
)

// Integration describes a single user-level registration location. Some agents have
// separate configuration files for their terminal and desktop interfaces.
type Integration struct {
	Agent event.Agent
	// Flag overrides the agent name for a separately selectable surface.
	Flag       string
	File       string
	DetectDirs []string
	Apply      func(file, bin string) (Result, error)
	Remove     func(file string) (Result, error)
	Count      func(file string) int
}

func (i Integration) InstallFlag() string {
	if i.Flag != "" {
		return i.Flag
	}
	return "--" + string(i.Agent)
}

// Detected also recognizes installations previously selected explicitly, such as a
// Grok Agents Window sharing Cursor's settings directory.
func (i Integration) Detected() (bool, error) {
	for _, path := range i.DetectDirs {
		dir, err := os.Stat(path)
		if err == nil && dir.IsDir() {
			return true, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
	}
	return i.Count(i.File) > 0, nil
}

func Integrations() []Integration {
	grouped := func(agent event.Agent, file string, hooks []Hook) Integration {
		return Integration{
			Agent: agent, File: file, DetectDirs: []string{filepath.Dir(file)},
			Apply: func(file, bin string) (Result, error) {
				return ApplyHooks(file, string(agent), bin, hooks)
			},
			Remove: RemoveHooks, Count: CountOurs,
		}
	}
	return append([]Integration{
		grouped(event.Claude, ClaudeSettings(), ClaudeHooks),
		grouped(event.Codex, CodexHooksFile(), CodexHooks),
		CopilotIntegration(), OpenCodeIntegration(), AntigravityIntegration(),
	}, GrokIntegrations()...)
}
