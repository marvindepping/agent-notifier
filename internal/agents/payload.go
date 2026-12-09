// Package agents holds what Claude Code and Codex hooks have in common: the payload shape
// and the text helpers for questions and permissions.
package agents

import (
	"encoding/json"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/event"
)

// Payload is the JSON a hook receives on stdin. Claude Code and Codex share these fields;
// each agent leaves out what does not apply.
type Payload struct {
	// Imported reports a different harness running a compatible Claude hook.
	Imported             bool             `json:"-"`
	SessionID            string           `json:"session_id"`
	TranscriptPath       string           `json:"transcript_path"`
	Cwd                  string           `json:"cwd"`
	HookEventName        string           `json:"hook_event_name"`
	StopHookActive       bool             `json:"stop_hook_active"`
	LastAssistantMessage string           `json:"last_assistant_message"`
	BackgroundTasks      []BackgroundTask `json:"background_tasks"`
	ToolName             string           `json:"tool_name"`
	ToolInput            json.RawMessage  `json:"tool_input"`
	PermissionSuggestion []struct {
		Rules []struct {
			RuleContent string `json:"ruleContent"`
		} `json:"rules"`
	} `json:"permission_suggestions"`
	// AgentID is set when a subagent, not the main agent, raised the event.
	AgentID string `json:"agent_id"`
}

// BackgroundTask is one entry of Claude Code's background_tasks list at Stop.
type BackgroundTask struct {
	Type        string `json:"type"`
	Status      string `json:"status"`
	Command     string `json:"command"`
	Description string `json:"description"`
	Server      string `json:"server"`
}

// Parse decodes a hook payload.
func Parse(data []byte) (Payload, error) {
	var p Payload
	err := json.Unmarshal(data, &p)
	return p, err
}

// Input is tool_input as an object. Codex may send it as a JSON-encoded string.
func (p Payload) Input() map[string]any {
	raw := p.ToolInput
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw = json.RawMessage(text)
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return map[string]any{}
	}
	return obj
}

// QuestionText is the text of the questions the agent asks, as plain prose. Each question
// may carry `question`, `header` or (Codex in VS Code) `title`.
func (p Payload) QuestionText() string {
	list, _ := p.Input()["questions"].([]any)
	var parts []string
	for _, item := range list {
		q, _ := item.(map[string]any)
		for _, key := range []string{"question", "title", "header"} {
			if s, _ := q[key].(string); strings.TrimSpace(s) != "" {
				parts = append(parts, s)
				break
			}
		}
	}
	return event.Prose(strings.Join(parts, "\n"))
}

// PermissionText names the tool the agent wants to use and what it wants to use it on, as in
// "Bash: npm run test". The target is the command; without one, the first file, path, URL,
// pattern or query in tool_input; failing those, the first allow rule the agent proposes. It
// is "Wants to use <tool>." when no target is known, and "" when neither tool nor target is.
func (p Payload) PermissionText() string {
	input := p.Input()
	var target string
	switch cmd := input["command"].(type) {
	case string:
		target = cmd
	case []any:
		var words []string
		for _, w := range cmd {
			if s, ok := w.(string); ok && s != "" {
				words = append(words, s)
			}
		}
		target = strings.Join(words, " ")
	}
	for _, key := range []string{"file_path", "path", "url", "pattern", "query"} {
		if strings.TrimSpace(target) != "" {
			break
		}
		target, _ = input[key].(string)
	}
	for _, suggestion := range p.PermissionSuggestion {
		for _, rule := range suggestion.Rules {
			if strings.TrimSpace(target) == "" {
				target = rule.RuleContent
			}
		}
	}
	target = event.Truncate(strings.Join(strings.Fields(target), " "), 120)

	tool := strings.TrimSpace(p.ToolName)
	switch {
	case tool != "" && target != "":
		return tool + ": " + target
	case tool != "":
		return "Wants to use " + tool + "."
	}
	return target
}
