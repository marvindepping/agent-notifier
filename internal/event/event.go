// Package event holds the agent-neutral notification model: which agent, what happened,
// in which session, and the text the banner shows.
package event

import "strings"

// Agent identifies the coding agent a hook came from.
type Agent string

const (
	Claude      Agent = "claude"
	Codex       Agent = "codex"
	Copilot     Agent = "copilot"
	OpenCode    Agent = "opencode"
	Antigravity Agent = "antigravity"
	Grok        Agent = "grok"
)

// Label is the agent's name as shown in the banner title.
func (a Agent) Label() string {
	switch a {
	case Claude:
		return "Claude"
	case Codex:
		return "Codex"
	case Copilot:
		return "GitHub Copilot CLI"
	case OpenCode:
		return "OpenCode"
	case Antigravity:
		return "Antigravity"
	case Grok:
		return "Grok Build"
	}
	return string(a)
}

// Valid reports whether a is a supported agent.
func (a Agent) Valid() bool {
	switch a {
	case Claude, Codex, Copilot, OpenCode, Antigravity, Grok:
		return true
	}
	return false
}

// Kind is what the agent needs from the user.
type Kind string

const (
	Done       Kind = "done"
	Question   Kind = "question"
	Permission Kind = "permission"
)

// Valid reports whether k is a supported event kind.
func (k Kind) Valid() bool { return k == Done || k == Question || k == Permission }

// Emoji marks the kind at the start of the banner title. Single code points only:
// variation-selector emoji render inconsistently across notification centers.
func (k Kind) Emoji() string {
	switch k {
	case Done:
		return "✅"
	case Question:
		return "❓"
	case Permission:
		return "❗"
	}
	return "🔔"
}

// Fallback is the banner text when the agent supplied nothing usable.
func (k Kind) Fallback(a Agent) string {
	switch k {
	case Done:
		return a.Label() + " has finished the task."
	case Question:
		return a.Label() + " is asking you a question."
	case Permission:
		return a.Label() + " needs your permission."
	}
	return a.Label() + " needs your attention."
}

// Event is one notification-worthy moment of an agent session.
type Event struct {
	Agent     Agent  `json:"agent"`
	Kind      Kind   `json:"kind"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	// Chat is the session's title in the agent; empty until the agent has named it.
	Chat string `json:"chat,omitempty"`
	// Message is the banner text, already plain prose.
	Message string `json:"message,omitempty"`
}

// SummaryTitle identifies the agent and event without revealing the session name.
func (e Event) SummaryTitle() string {
	return "[" + e.Agent.Label() + "] " + e.Kind.Emoji()
}

// Title is "[<Agent>] <emoji> <chat title>", with the project folder until the chat has a title.
func (e Event) Title() string {
	name := strings.TrimSpace(e.Chat)
	if name == "" {
		name = Folder(e.Cwd)
	}
	if name == "" {
		name = "Agent Notifier"
	}
	return e.SummaryTitle() + " " + name
}

// Body is the banner text, or the kind's fallback sentence.
func (e Event) Body() string {
	if text := strings.TrimSpace(e.Message); text != "" {
		return text
	}
	return e.Kind.Fallback(e.Agent)
}
