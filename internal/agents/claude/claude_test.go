package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

type oracleCase struct {
	Command   string `json:"command"`
	LongLived bool   `json:"long_lived"`
}

// The expected values come from the original JavaScript rules this gate was ported from.
// AGENT_NOTIFIER_GATE_ORACLE may point to a further local file of the same shape.
func TestLongLivedMatchesOracle(t *testing.T) {
	files := []string{filepath.Join("testdata", "long_lived.json")}
	if extra := os.Getenv("AGENT_NOTIFIER_GATE_ORACLE"); extra != "" {
		files = append(files, extra)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var cases []oracleCase
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if got := longLivedShell(c.Command); got != c.LongLived {
				t.Errorf("%s: longLivedShell(%q) = %v, want %v", filepath.Base(file), c.Command, got, c.LongLived)
			}
		}
	}
}

func TestHoldDone(t *testing.T) {
	task := func(typ, status, command, description, server string) agents.BackgroundTask {
		return agents.BackgroundTask{Type: typ, Status: status, Command: command, Description: description, Server: server}
	}
	cases := []struct {
		name string
		task agents.BackgroundTask
		hold bool
	}{
		{"running subagent", task("subagent", "running", "", "review", ""), true},
		{"finished subagent", task("subagent", "completed", "", "", ""), false},
		{"cancelled workflow", task("workflow", "Cancelled", "", "", ""), false},
		{"mcp task", task("MCP task", "running", "", "", ""), true},
		{"monitor", task("monitor", "running", "", "wait for CI", ""), true},
		{"mcp server monitor", task("monitor", "running", "", "", "github"), false},
		{"artifact watch", task("monitor", "running", "", "live updates for artifact abc", ""), false},
		{"test shell", task("shell", "running", "go test ./...", "", ""), true},
		{"dev server", task("shell", "running", "npm run dev", "", ""), false},
		{"shell without command", task("shell", "running", "", "", ""), false},
		{"teammate", task("teammate", "running", "", "", ""), false},
		{"memory save", task("memory", "running", "", "", ""), false},
	}
	for _, c := range cases {
		if got := HoldDone([]agents.BackgroundTask{c.task}); got != c.hold {
			t.Errorf("%s: HoldDone = %v, want %v", c.name, got, c.hold)
		}
	}
}

func writeTranscript(t *testing.T, records ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(records, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	userPrompt = `{"type":"user","message":{"role":"user","content":"Fix the login redirect"}}`
	reminder   = `{"type":"user","message":{"role":"user","content":"<system-reminder>x</system-reminder>"}}`
	toolResult = `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}`
	toolUses   = `{"type":"assistant","message":{"role":"assistant","content":[` +
		`{"type":"tool_use","name":"Edit","input":{"file_path":"/a.go"}},` +
		`{"type":"tool_use","name":"Edit","input":{"file_path":"/a.go"}},` +
		`{"type":"tool_use","name":"Write","input":{"file_path":"/b.go"}},` +
		`{"type":"tool_use","name":"Bash","input":{"command":"go test"}}]}}`
)

func vscodeEnv(k string) string {
	if k == "CLAUDE_CODE_ENTRYPOINT" {
		return "claude-vscode"
	}
	return ""
}

func TestBuild(t *testing.T) {
	cfg := config.Default()
	transcript := writeTranscript(t, userPrompt, `{"type":"ai-title","aiTitle":"Login redirect fix"}`, toolUses, toolResult)
	base := agents.Payload{SessionID: "11111111-2222-4333-8444-555555555555", Cwd: "/w/app", TranscriptPath: transcript}

	done := base
	done.LastAssistantMessage = "## Done\n- **Fixed** the redirect"
	r := Build(event.Done, done, cfg, vscodeEnv)
	if r.Skip != "" || r.Event.Title() != "[Claude] ✅ Login redirect fix" || r.Event.Body() != "Done. Fixed the redirect" {
		t.Fatalf("done: %+v title=%q body=%q", r, r.Event.Title(), r.Event.Body())
	}

	silent := base
	if r := Build(event.Done, silent, cfg, vscodeEnv); r.Event.Body() != "Claude has finished the task." {
		t.Errorf("done without text: %q", r.Event.Body())
	}

	held := base
	held.BackgroundTasks = []agents.BackgroundTask{{Type: "subagent", Status: "running"}}
	if r := Build(event.Done, held, cfg, vscodeEnv); !r.Held || r.Skip == "" {
		t.Errorf("background subagent should hold done: %+v", r)
	}

	repeat := base
	repeat.StopHookActive = true
	if r := Build(event.Done, repeat, cfg, vscodeEnv); r.Skip == "" {
		t.Error("stop_hook_active should skip")
	}

	sub := base
	sub.AgentID = "agent-1"
	if r := Build(event.Question, sub, cfg, vscodeEnv); r.Skip != "subagent" {
		t.Error("subagent question should skip")
	}

	ask := base
	ask.ToolName = "AskUserQuestion"
	if r := Build(event.Permission, ask, cfg, vscodeEnv); r.Skip == "" {
		t.Error("permission for AskUserQuestion should skip")
	}

	q := base
	q.ToolInput = json.RawMessage(`{"questions":[{"header":"Format","question":"Keep the **old** format?"}]}`)
	if r := Build(event.Question, q, cfg, vscodeEnv); r.Event.Body() != "Keep the old format?" {
		t.Errorf("question body: %q", r.Event.Body())
	}

	perm := base
	perm.ToolName = "Bash"
	perm.ToolInput = json.RawMessage(`{"command":"npm   run test"}`)
	if r := Build(event.Permission, perm, cfg, vscodeEnv); r.Event.Body() != "Bash: npm run test" {
		t.Errorf("permission body: %q", r.Event.Body())
	}
}

func TestBuildFiltersOtherToolsAndScriptedRuns(t *testing.T) {
	cfg := config.Default()
	home := t.TempDir()
	noEntry := func(k string) string {
		if k == "CLAUDE_CONFIG_DIR" {
			return home
		}
		return ""
	}
	// Cursor's own agent: no Claude entry point, transcript outside Claude's projects.
	cursor := agents.Payload{SessionID: "abc12345-0000", Cwd: "/w", TranscriptPath: "/Users/m/.cursor/chats/x.jsonl"}
	if r := Build(event.Done, cursor, cfg, noEntry); r.Skip != "not a Claude Code session" {
		t.Errorf("cursor event: %+v", r)
	}
	// A Claude transcript proves the source even without the variable.
	claude := agents.Payload{SessionID: "abc12345-0000", Cwd: "/w", TranscriptPath: filepath.Join(home, "projects", "-w", "s.jsonl")}
	if r := Build(event.Done, claude, cfg, noEntry); r.Skip != "" {
		t.Errorf("claude transcript event skipped: %+v", r)
	}
	sdk := func(k string) string {
		if k == "CLAUDE_CODE_ENTRYPOINT" {
			return "sdk-cli"
		}
		return ""
	}
	if r := Build(event.Done, claude, cfg, sdk); r.Skip != "scripted run" {
		t.Errorf("sdk run: %+v", r)
	}
	cfg.Scripted = true
	if r := Build(event.Done, claude, cfg, sdk); r.Skip != "" {
		t.Errorf("sdk run with scripted on: %+v", r)
	}
}

func TestChatLink(t *testing.T) {
	env := func(v string) func(string) string {
		return func(string) string { return v }
	}
	if !ChatLink(env("claude-vscode")) || ChatLink(env("cli")) || ChatLink(env("")) {
		t.Error("ChatLink should only hold for the editor extension")
	}
}
