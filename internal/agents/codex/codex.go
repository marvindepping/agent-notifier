// Package codex turns Codex hook payloads into Agent Notifier events.
package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

// Home is Codex's state directory: CODEX_HOME, or ~/.codex.
func Home() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}

// Session is what the session header (first line of the rollout file) says about a thread.
type Session struct {
	// Source is "vscode", "cli", "exec", … for a user thread; subagent threads carry an object.
	Source     string
	Subagent   bool
	Originator string
}

// Scripted reports a run without a person at the keyboard: `codex exec`, or Codex driven
// by another program over MCP.
func (s Session) Scripted() bool {
	return s.Source == "exec" || s.Source == "mcp" || s.Originator == "codex_exec"
}

// Editor reports a thread of the Codex editor extension, whose chat a click can reopen.
func (s Session) Editor() bool { return s.Source == "vscode" || s.Originator == "codex_vscode" }

// ReadSession reads the session header from the transcript, or finds the rollout file by id.
func ReadSession(transcriptPath, sessionID string) Session {
	path := transcriptPath
	if path == "" && sessionID != "" && !strings.ContainsAny(sessionID, `/\*?[`) {
		matches, _ := filepath.Glob(filepath.Join(Home(), "sessions", "*", "*", "*", "rollout-*-"+sessionID+".jsonl"))
		if len(matches) > 0 {
			path = matches[len(matches)-1]
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return Session{}
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64<<10)
	line, err := r.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return Session{}
	}
	var header struct {
		Type    string `json:"type"`
		Payload struct {
			Source     json.RawMessage `json:"source"`
			Originator string          `json:"originator"`
		} `json:"payload"`
	}
	if json.Unmarshal(bytes.TrimSpace(line), &header) != nil || header.Type != "session_meta" {
		return Session{}
	}
	s := Session{Originator: header.Payload.Originator}
	if json.Unmarshal(header.Payload.Source, &s.Source) != nil {
		var obj map[string]json.RawMessage
		if json.Unmarshal(header.Payload.Source, &obj) == nil {
			_, s.Subagent = obj["subagent"]
		}
	}
	return s
}

// ThreadName is the chat's name from Codex's session index; the last entry for a thread is current.
func ThreadName(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(Home(), "session_index.jsonl"))
	if err != nil {
		return ""
	}
	ls := bytes.Split(data, []byte("\n"))
	for i := len(ls) - 1; i >= 0; i-- {
		if !bytes.Contains(ls[i], []byte(sessionID)) {
			continue
		}
		var entry struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if json.Unmarshal(ls[i], &entry) == nil && entry.ID == sessionID {
			return event.Truncate(strings.Join(strings.Fields(entry.ThreadName), " "), 80)
		}
	}
	return ""
}

// Result is the event to show, or the reason nothing is shown.
type Result struct {
	Event   event.Event
	Skip    string
	Session Session
}

// Build maps a payload for the given hook kind to an event.
func Build(kind event.Kind, p agents.Payload, cfg config.Config) Result {
	session := ReadSession(p.TranscriptPath, p.SessionID)
	if (p.AgentID != "" || session.Subagent) && !cfg.Subagents {
		return Result{Skip: "subagent", Session: session}
	}
	if session.Scripted() && !cfg.Scripted {
		return Result{Skip: "scripted run", Session: session}
	}
	ev := event.Event{Agent: event.Codex, Kind: kind, SessionID: p.SessionID, Cwd: p.Cwd}
	switch kind {
	case event.Done:
		if p.StopHookActive {
			return Result{Skip: "stop hook already active", Session: session}
		}
		ev.Message = event.Prose(p.LastAssistantMessage)
	case event.Question:
		ev.Message = p.QuestionText()
	case event.Permission:
		ev.Message = p.PermissionText()
	}
	ev.Chat = ThreadName(p.SessionID)
	return Result{Event: ev, Session: session}
}
