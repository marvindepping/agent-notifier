package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

const thread = "22222222-2222-7222-8222-222222222222"

func fakeHome(t *testing.T, source string, originator string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "sessions", "2026", "12", "05")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	header := `{"type":"session_meta","payload":{"id":"` + thread + `","source":` + source + `,"originator":"` + originator + `"}}` + "\n"
	rollout := filepath.Join(dir, "rollout-2026-12-05T10-00-00-"+thread+".jsonl")
	if err := os.WriteFile(rollout, []byte(header+`{"type":"event_msg"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	index := `{"id":"` + thread + `","thread_name":"Old name"}` + "\n" + `{"id":"other","thread_name":"Other"}` + "\n" +
		`{"id":"` + thread + `","thread_name":"November   bookkeeping"}` + "\n"
	if err := os.WriteFile(filepath.Join(home, "session_index.jsonl"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	return rollout
}

func TestReadSession(t *testing.T) {
	rollout := fakeHome(t, `"vscode"`, "codex_vscode")
	if s := ReadSession(rollout, ""); !s.Editor() || s.Subagent || s.Scripted() {
		t.Errorf("vscode session: %+v", s)
	}
	if s := ReadSession("", thread); !s.Editor() {
		t.Errorf("lookup by id: %+v", s)
	}
	fakeHome(t, `{"subagent":{"thread_spawn":{"parent_thread_id":"x"}}}`, "codex_vscode")
	if s := ReadSession("", thread); !s.Subagent {
		t.Errorf("subagent session: %+v", s)
	}
	fakeHome(t, `"exec"`, "codex_exec")
	if s := ReadSession("", thread); !s.Scripted() || s.Editor() {
		t.Errorf("exec session: %+v", s)
	}
	if s := ReadSession("", "../../etc"); s != (Session{}) {
		t.Errorf("path-like id must not be globbed: %+v", s)
	}
}

func TestThreadNameLastEntryWins(t *testing.T) {
	fakeHome(t, `"vscode"`, "codex_vscode")
	if got := ThreadName(thread); got != "November bookkeeping" {
		t.Errorf("ThreadName = %q", got)
	}
	if ThreadName("missing") != "" {
		t.Error("unknown thread should have no name")
	}
}

func TestBuild(t *testing.T) {
	cfg := config.Default()
	rollout := fakeHome(t, `"vscode"`, "codex_vscode")
	base := agents.Payload{SessionID: thread, Cwd: "/w/books", TranscriptPath: rollout}

	done := base
	done.LastAssistantMessage = "- Sorted **all** receipts\n- Missing: `#14`"
	r := Build(event.Done, done, cfg)
	if r.Skip != "" || r.Event.Title() != "[Codex] ✅ November bookkeeping" || r.Event.Body() != "Sorted all receipts. Missing: #14" {
		t.Fatalf("done: %+v title=%q body=%q", r, r.Event.Title(), r.Event.Body())
	}

	q := base
	q.ToolName = "request_user_input_async"
	q.ToolInput = json.RawMessage(`"{\"questions\":[{\"title\":\"Sort by date or supplier?\",\"options\":[\"date\",\"supplier\"]}]}"`)
	if r := Build(event.Question, q, cfg); r.Event.Body() != "Sort by date or supplier?" {
		t.Errorf("question from string tool_input: %q", r.Event.Body())
	}

	sub := base
	sub.AgentID = "helper"
	if r := Build(event.Done, sub, cfg); r.Skip != "subagent" {
		t.Error("subagent event should skip")
	}

	fakeHome(t, `{"subagent":{}}`, "codex_vscode")
	if r := Build(event.Done, agents.Payload{SessionID: thread}, cfg); r.Skip != "subagent" {
		t.Error("subagent thread should skip")
	}

	fakeHome(t, `"exec"`, "codex_exec")
	if r := Build(event.Done, agents.Payload{SessionID: thread}, cfg); r.Skip != "scripted run" {
		t.Error("exec run should skip by default")
	}
	fakeHome(t, `"mcp"`, "codex_mcp")
	if r := Build(event.Done, agents.Payload{SessionID: thread}, cfg); r.Skip != "scripted run" {
		t.Error("mcp-driven thread should skip by default")
	}
	fakeHome(t, `"exec"`, "codex_exec")
	cfg.Scripted = true
	if r := Build(event.Done, agents.Payload{SessionID: thread}, cfg); r.Skip != "" {
		t.Error("exec run should notify when enabled")
	}
}
