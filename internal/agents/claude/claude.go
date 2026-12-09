// Package claude turns Claude Code hook payloads into Agent Notifier events.
package claude

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

// Result is the event to show, or the reason nothing is shown.
type Result struct {
	Event event.Event
	Skip  string
	// Held is set when "done" waits for background work; Log describes the tasks.
	Held bool
	Log  string
}

// Build maps a payload for the given hook kind to an event. env is the hook's environment.
func Build(kind event.Kind, p agents.Payload, cfg config.Config, env func(string) string) Result {
	entry := env("CLAUDE_CODE_ENTRYPOINT")
	// Other tools run ~/.claude/settings.json hooks too (Cursor's own agent does); only
	// events from Claude Code itself are Claude's.
	if entry == "" && !underProjects(p.TranscriptPath, env) {
		return Result{Skip: "not a Claude Code session"}
	}
	if strings.HasPrefix(entry, "sdk") && !cfg.Scripted {
		return Result{Skip: "scripted run"}
	}
	if p.AgentID != "" && !cfg.Subagents {
		return Result{Skip: "subagent"}
	}
	ev := event.Event{Agent: event.Claude, Kind: kind, SessionID: p.SessionID, Cwd: p.Cwd}
	switch kind {
	case event.Done:
		if p.StopHookActive {
			return Result{Skip: "stop hook already active"}
		}
		if HoldDone(p.BackgroundTasks) {
			return Result{Skip: "background work will wake the session", Held: true, Log: DescribeTasks(p.BackgroundTasks)}
		}
		ev.Message = event.Prose(p.LastAssistantMessage)
	case event.Question:
		ev.Message = p.QuestionText()
	case event.Permission:
		// Claude Code asks AskUserQuestion through the question hook; a permission banner
		// for it would show the same question twice.
		if p.ToolName == "AskUserQuestion" {
			return Result{Skip: "question tool"}
		}
		ev.Message = p.PermissionText()
	}
	ev.Chat = SessionTitle(p.TranscriptPath)
	return Result{Event: ev, Log: DescribeTasks(p.BackgroundTasks)}
}

// ConfigDir is Claude Code's settings folder: CLAUDE_CONFIG_DIR, or ~/.claude.
func ConfigDir(env func(string) string) string {
	if dir := env("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

func underProjects(transcript string, env func(string) string) bool {
	if transcript == "" {
		return false
	}
	projects := filepath.Join(ConfigDir(env), "projects") + string(filepath.Separator)
	return strings.HasPrefix(filepath.Clean(transcript), projects)
}

// ChatLink reports whether the session lives in the Claude Code editor extension, whose
// chat a click can reopen. A CLI session, even in an editor's terminal, has no chat tab.
func ChatLink(env func(string) string) bool {
	return strings.EqualFold(env("CLAUDE_CODE_ENTRYPOINT"), "claude-vscode")
}
