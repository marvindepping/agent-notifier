// Package opencode handles events observed by Agent Notifier's OpenCode V2 terminal plugin.
package opencode

import (
	"encoding/json"
	"errors"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func Build(kind event.Kind, data []byte, cfg config.Config) (event.Event, string, error) {
	var p struct {
		SessionID string `json:"session_id"`
		Subagent  bool   `json:"subagent"`
		Cwd       string `json:"cwd"`
		Title     string `json:"title"`
		Message   string `json:"message"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return event.Event{}, "", err
	}
	if p.SessionID == "" {
		return event.Event{}, "", errors.New("missing OpenCode session ID")
	}
	if p.Subagent && !cfg.Subagents {
		return event.Event{}, "subagent", nil
	}
	return event.Event{Agent: "opencode", Kind: kind, SessionID: p.SessionID, Cwd: p.Cwd,
		Chat: p.Title, Message: event.Prose(p.Message)}, "", nil
}
