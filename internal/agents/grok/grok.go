// Package grok translates Grok Build's terminal and Agents Window hook formats.
package grok

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

type terminalPayload struct {
	HookEventName        string `json:"hookEventName"`
	SessionID            string `json:"sessionId"`
	Cwd                  string `json:"cwd"`
	WorkspaceRoot        string `json:"workspaceRoot"`
	Transcript           string `json:"transcriptPath"`
	SubagentType         string `json:"subagentType"`
	Reason               string `json:"reason"`
	NotificationType     string `json:"notificationType"`
	Message              string `json:"message"`
	LastAssistantMessage string `json:"lastAssistantMessage"`
}

// Build returns either an event with its canonical kind or a reason to skip it.
func Build(kind event.Kind, data []byte, cfg config.Config) (event.Event, string, error) {
	if strings.HasPrefix(string(kind), "window-") {
		return buildWindow(kind, data, cfg)
	}
	var p terminalPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return event.Event{}, "", err
	}
	if p.SessionID == "" || p.HookEventName == "" {
		return event.Event{}, "not a Grok terminal session", nil
	}
	// The camelCase key carries snake_case values in Grok's native JSON.
	ev := event.Event{Agent: "grok", Kind: kind, SessionID: p.SessionID, Cwd: p.Cwd}
	if ev.Cwd == "" {
		ev.Cwd = p.WorkspaceRoot
	}
	switch {
	case kind == event.Done && p.HookEventName == "stop" && p.Reason == "end_turn":
		ev.Message = event.Prose(p.LastAssistantMessage)
	case kind == "start" && p.HookEventName == "user_prompt_submit":
	case kind == event.Permission && p.HookEventName == "notification" && p.NotificationType == "permission_prompt",
		kind == event.Question && p.HookEventName == "notification" && p.NotificationType == "elicitation_dialog":
		ev.Message = event.Prose(p.Message)
	default:
		return event.Event{}, "unrelated Grok terminal event", nil
	}
	s := readSummary(p)
	if !cfg.Subagents && (p.SubagentType != "" || s.Kind == "subagent" || s.Kind == "subagent_fork") {
		return event.Event{}, "subagent", nil
	}
	ev.Chat = s.Title
	if strings.TrimSpace(ev.Chat) == "" {
		ev.Chat = s.Summary
	}
	ev.Chat = event.Truncate(strings.Join(strings.Fields(ev.Chat), " "), 80)
	return ev, "", nil
}

type summary struct {
	Title   string `json:"generated_title"`
	Summary string `json:"session_summary"`
	Kind    string `json:"session_kind"`
}

// The unified host writes session metadata before it provides a transcript path.
// Older terminal releases keep summary.json beside updates.jsonl instead.
func readSummary(p terminalPayload) summary {
	if !filepath.IsLocal(p.SessionID) || p.SessionID == "." || strings.ContainsAny(p.SessionID, `/\`) {
		return summary{}
	}
	dir := os.Getenv("GROK_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return summary{}
		}
		dir = filepath.Join(home, ".grok")
	}
	var meta struct {
		SessionID string `json:"sessionId"`
		Title     string `json:"title"`
	}
	if readSessionJSON(filepath.Join(dir, "agent-host", "sessions"), filepath.Join(p.SessionID, "meta.json"), &meta) && meta.SessionID == p.SessionID {
		return summary{Title: meta.Title}
	}
	if filepath.Base(p.Transcript) != "updates.jsonl" || filepath.Base(filepath.Dir(p.Transcript)) != p.SessionID {
		return summary{}
	}
	base := filepath.Join(dir, "sessions")
	rel, err := filepath.Rel(base, filepath.Join(filepath.Dir(p.Transcript), "summary.json"))
	if err != nil || !filepath.IsLocal(rel) {
		return summary{}
	}
	var s summary
	if !readSessionJSON(base, rel, &s) {
		return summary{}
	}
	return s
}

func readSessionJSON(base, rel string, dest any) bool {
	root, err := os.OpenRoot(base)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := root.Open(rel)
	if err != nil {
		return false
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(dest) == nil
}

type windowPayload struct {
	HookEventName string   `json:"hook_event_name"`
	Conversation  string   `json:"conversation_id"`
	Generation    string   `json:"generation_id"`
	Workspace     []string `json:"workspace_roots"`
	Parent        string   `json:"parent_conversation_id"`
	Background    bool     `json:"is_background_agent"`
	Status        string   `json:"status"`
	Text          string   `json:"text"`
}

func buildWindow(kind event.Kind, data []byte, cfg config.Config) (event.Event, string, error) {
	var p windowPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return event.Event{}, "", err
	}
	if p.Conversation == "" || os.Getenv("CURSOR_CODE_REMOTE") == "true" {
		return event.Event{}, "not a local Grok Agents Window session", nil
	}
	if p.Parent != "" && !cfg.Subagents {
		return event.Event{}, "subagent", nil
	}
	if p.Background && !cfg.Scripted {
		return event.Event{}, "background agent", nil
	}
	ev := event.Event{Agent: "grok", SessionID: p.Conversation}
	if len(p.Workspace) > 0 {
		ev.Cwd = filepath.FromSlash(p.Workspace[0])
		if runtime.GOOS == "windows" && len(ev.Cwd) > 3 && ev.Cwd[0] == '\\' && ev.Cwd[2] == ':' {
			ev.Cwd = ev.Cwd[1:] // the editor sends the path part of a file URI
		}
	}
	switch {
	case kind == "window-start" && p.HookEventName == "beforeSubmitPrompt":
		ev.Kind = "start"
	case kind == "window-done" && p.HookEventName == "afterAgentResponse":
		if cfg.ShowMessage && p.Generation != "" {
			body := event.Prose(p.Text)
			if err := os.MkdirAll(spool.Dir(), 0o700); err != nil {
				return event.Event{}, "", err
			}
			encoded, err := json.Marshal(body)
			if err != nil {
				return event.Event{}, "", err
			}
			if err := config.WriteFileAtomic(responsePath(p), encoded, 0o600); err != nil {
				return event.Event{}, "", err
			}
		}
		return event.Event{}, "response captured", nil
	case kind == "window-done" && p.HookEventName == "stop":
		ev.Kind = event.Done
		if p.Generation != "" {
			path := responsePath(p)
			if cfg.ShowMessage && p.Status == "completed" {
				data, _ := os.ReadFile(path)
				_ = json.Unmarshal(data, &ev.Message)
			}
			os.Remove(path)
		}
		if p.Status != "completed" {
			return event.Event{}, "turn did not complete", nil
		}
	default:
		return event.Event{}, "unrelated Grok Agents Window event", nil
	}
	return ev, "", nil
}

// Messages are private, bounded per generation and pruned with stale spool files.
// A Stop arriving before its response falls back to the standard completion text.
func responsePath(p windowPayload) string {
	ids, _ := json.Marshal([2]string{p.Conversation, p.Generation})
	return filepath.Join(spool.Dir(), fmt.Sprintf("grok-response-%x.json", sha256.Sum256(ids)))
}
