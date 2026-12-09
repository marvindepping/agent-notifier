// Package copilot reads the native camelCase command-hook payloads of GitHub Copilot CLI.
package copilot

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func Build(kind event.Kind, data []byte, cfg config.Config) (event.Event, string, error) {
	var p struct {
		SessionID        string `json:"sessionId"`
		AgentID          string `json:"agentId"`
		Cwd              string `json:"cwd"`
		StopReason       string `json:"stopReason"`
		Transcript       string `json:"transcriptPath"`
		Response         string `json:"response"` // subagentStop
		NotificationType string `json:"notification_type"`
		Message          string `json:"message"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return event.Event{}, "", err
	}
	ev := event.Event{Agent: event.Copilot, Kind: kind, Cwd: p.Cwd, SessionID: p.SessionID}
	if p.SessionID == "" {
		return ev, "missing session ID", nil
	}
	if p.AgentID != "" && !cfg.Subagents {
		return ev, "subagent", nil
	}
	switch kind {
	case "start":
		return ev, "", nil
	case event.Done:
		if p.StopReason != "end_turn" {
			return ev, "turn did not finish normally", nil
		}
		if p.AgentID != "" {
			ev.Message = event.Prose(p.Response)
		} else if validTranscript(p.Transcript, p.SessionID) {
			ev.Chat, ev.Message = transcript(p.Transcript)
		}
	case event.Question, event.Permission:
		if (kind == event.Question && p.NotificationType != "elicitation_dialog") ||
			(kind == event.Permission && p.NotificationType != "permission_prompt") {
			return ev, "unrelated notification", nil
		}
		ev.Message = event.Prose(p.Message)
	default:
		return ev, "unsupported event", nil
	}
	if ev.Chat == "" {
		ev.Chat = workspaceName(p.Transcript, p.SessionID)
	}
	return ev, "", nil
}

func validTranscript(path, session string) bool {
	return filepath.Base(path) == "events.jsonl" && filepath.Base(filepath.Dir(path)) == session
}

// Copilot persists its display name in the session's workspace.yaml. Read only the
// top-level name scalar. For unsupported YAML forms the banner uses its folder.
func workspaceName(path, session string) string {
	if !filepath.IsLocal(session) || filepath.Base(session) != session || session == "." {
		return ""
	}
	dir := filepath.Dir(path)
	if !filepath.IsAbs(path) || !validTranscript(path, session) {
		home := os.Getenv("COPILOT_HOME")
		if home == "" {
			user, err := os.UserHomeDir()
			if err != nil {
				return ""
			}
			home = filepath.Join(user, ".copilot")
		}
		dir = filepath.Join(home, "session-state", session)
	}
	nameFile := filepath.Join(dir, "workspace.yaml")
	info, err := os.Stat(nameFile)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(nameFile)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for s.Scan() {
		v, ok := strings.CutPrefix(s.Text(), "name: ")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(v, `"`):
			var decoded string
			if json.Unmarshal([]byte(v), &decoded) != nil {
				return ""
			}
			v = decoded
		case strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'") && len(v) >= 2:
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		case v == "" || strings.ContainsAny(v[:1], "|>&*!{[#"):
			return ""
		default:
			v, _, _ = strings.Cut(v, " #")
		}
		return event.Truncate(strings.Join(strings.Fields(v), " "), 80)
	}
	return ""
}

func transcript(path string) (title, message string) {
	agents.TranscriptTail(path, func(line []byte) {
		var record struct {
			Type    string `json:"type"`
			AgentID string `json:"agentId"`
			Data    struct {
				Content      string            `json:"content"`
				Title        string            `json:"title"`
				ToolRequests []json.RawMessage `json:"toolRequests"`
			} `json:"data"`
		}
		if json.Unmarshal(line, &record) != nil || record.AgentID != "" {
			return
		}
		switch record.Type {
		case "user.message", "assistant.turn_start":
			message = ""
		case "assistant.message":
			message = ""
			if len(record.Data.ToolRequests) == 0 {
				message = record.Data.Content
			}
		case "session.title_changed":
			title = record.Data.Title
		}
	})
	return event.Truncate(strings.Join(strings.Fields(title), " "), 80), event.Prose(message)
}
