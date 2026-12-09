// Package antigravity reads Antigravity's Stop and ask_question hook payloads.
package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func Build(kind event.Kind, data []byte, cfg config.Config) (event.Event, string, error) {
	var p struct {
		ConversationID string   `json:"conversationId"`
		Cwd            string   `json:"cwd"`
		Workspaces     []string `json:"workspacePaths"`
		Hook           string   `json:"hookEventName"`
		FullyIdle      bool     `json:"fullyIdle"`
		Reason         string   `json:"terminationReason"`
		Error          string   `json:"error"`
		Transcript     string   `json:"transcriptPath"`
		Tool           struct {
			Name string `json:"name"`
			Args struct {
				Questions []struct {
					Question string `json:"question"`
				} `json:"questions"`
			} `json:"args"`
		} `json:"toolCall"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return event.Event{}, "", err
	}
	ev := event.Event{Agent: event.Antigravity, Kind: kind, Cwd: p.Cwd, SessionID: p.ConversationID}
	if ev.SessionID == "" {
		return ev, "missing conversation ID", nil
	}
	if ev.Cwd == "" && len(p.Workspaces) > 0 {
		ev.Cwd = p.Workspaces[0]
	}
	switch kind {
	case event.Done:
		if p.Hook != "Stop" || !p.FullyIdle || p.Error != "" {
			return ev, "execution unfinished", nil
		}
		switch p.Reason {
		case "NO_TOOL_CALL", "TERMINAL_STEP_TYPE":
		default:
			return ev, "execution did not finish normally", nil
		}
		if cfg.ShowMessage {
			ev.Message = lastReply(p.Transcript, ev.SessionID)
		}
	case event.Question:
		if p.Hook != "PreToolUse" || p.Tool.Name != "ask_question" {
			return ev, "unrelated tool", nil
		}
		var questions []string
		for _, q := range p.Tool.Args.Questions {
			questions = append(questions, q.Question)
		}
		ev.Message = event.Prose(strings.Join(questions, "\n"))
	default:
		return ev, "unsupported event", nil
	}
	return ev, "", nil
}

func lastReply(path, session string) string {
	if filepath.Base(session) != session || session == "." || session == ".." {
		return ""
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(home, path[2:])
	}
	want := filepath.Join("brain", session, ".system_generated", "logs", "transcript.jsonl")
	if !strings.HasSuffix(filepath.Clean(path), string(filepath.Separator)+want) {
		return ""
	}
	var message string
	agents.TranscriptTail(path, func(line []byte) {
		var step struct {
			Type    string `json:"type"`
			Status  string `json:"status"`
			Source  string `json:"source"`
			Content string `json:"content"`
		}
		if json.Unmarshal(line, &step) != nil {
			return
		}
		switch step.Type {
		case "USER_INPUT":
			message = ""
		case "PLANNER_RESPONSE":
			if step.Source == "MODEL" && step.Status == "DONE" {
				message = step.Content
			}
		}
	})
	return event.Prose(message)
}
