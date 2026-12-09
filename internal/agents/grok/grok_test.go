package grok

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

func TestTerminalEvents(t *testing.T) {
	t.Setenv("GROK_HOME", t.TempDir())
	tests := []struct {
		kind event.Kind
		data string
		show bool
		body string
	}{
		{"start", `{"hookEventName":"user_prompt_submit","sessionId":"abc"}`, true, ""},
		{event.Done, `{"hookEventName":"stop","reason":"end_turn","sessionId":"abc","lastAssistantMessage":"**Done**."}`, true, "Done."},
		{event.Permission, `{"hookEventName":"notification","notificationType":"permission_prompt","sessionId":"abc","message":"Approve **read**?"}`, true, "Approve read?"},
		{event.Question, `{"hookEventName":"notification","notificationType":"elicitation_dialog","sessionId":"abc","message":"Choose one."}`, true, "Choose one."},
		{event.Done, `{"hookEventName":"stop","reason":"shutdown","sessionId":"abc"}`, false, ""},
		{event.Done, `{"hookEventName":"stop_cancelled","sessionId":"abc"}`, false, ""},
		{event.Permission, `{"hookEventName":"notification","notificationType":"idle_prompt","sessionId":"abc"}`, false, ""},
		{event.Question, `{"hookEventName":"notification","notificationType":"permission_prompt","sessionId":"abc"}`, false, ""},
		{"window-done", `{"hookEventName":"stop","hook_event_name":"Stop","sessionId":"abc","reason":"end_turn"}`, false, ""},
	}
	for _, tt := range tests {
		ev, skip, err := Build(tt.kind, []byte(tt.data), config.Default())
		if err != nil || (skip == "") != tt.show || ev.Message != tt.body {
			t.Errorf("%s %s: got %+v, %q, %v", tt.kind, tt.data, ev, skip, err)
		}
		if tt.show && (ev.Agent != "grok" || ev.SessionID != "abc" || ev.Kind != tt.kind) {
			t.Errorf("unexpected event identity: %+v", ev)
		}
	}
}

func TestUnifiedHostTitleAndSubagent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GROK_HOME", home)
	dir := filepath.Join(home, "agent-host", "sessions", "abc")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(dir, "meta.json")
	if err := os.WriteFile(meta, []byte(`{"schemaVersion":1,"sessionId":"abc","origin":"host-native","title":"Review tests"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := terminalPayload{SessionID: "abc", HookEventName: "user_prompt_submit"}
	data, _ := json.Marshal(p)
	ev, skip, err := Build("start", data, config.Default())
	if skip != "" || err != nil || ev.Chat != "Review tests" {
		t.Fatalf("main session without transcript: %+v, %q, %v", ev, skip, err)
	}
	p.SubagentType = "explore"
	data, _ = json.Marshal(p)
	if _, skip, err := Build("start", data, config.Default()); skip != "subagent" || err != nil {
		t.Fatalf("child session: %q, %v", skip, err)
	}
	for _, id := range []string{"abc/../abc", ".", "../sessions/abc", `..\sessions\abc`} {
		if got := readSummary(terminalPayload{SessionID: id}); got.Title != "" {
			t.Errorf("unsafe session ID %q exposed %q", id, got.Title)
		}
	}
	if err := os.WriteFile(meta, []byte(`{"sessionId":"other","title":"Another chat"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readSummary(p); got.Title != "" {
		t.Errorf("mismatched metadata exposed %q", got.Title)
	}
}

func TestTerminalTitleAndChild(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GROK_HOME", dir)
	session := filepath.Join(dir, "sessions", "project", "abc")
	if err := os.MkdirAll(session, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(session, "summary.json"), []byte(`{"generated_title":"Fix tests","session_kind":"subagent_fork"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(terminalPayload{
		SessionID: "abc", HookEventName: "notification", NotificationType: "permission_prompt",
		WorkspaceRoot: "/project", Transcript: filepath.Join(session, "updates.jsonl"),
	})
	cfg := config.Default()
	if _, skip, err := Build(event.Permission, payload, cfg); skip == "" || err != nil {
		t.Fatalf("child notification: skip=%q, err=%v", skip, err)
	}
	cfg.Subagents = true
	ev, skip, err := Build(event.Permission, payload, cfg)
	if skip != "" || err != nil || ev.Chat != "Fix tests" || ev.Cwd != "/project" {
		t.Errorf("enabled child: ev=%+v skip=%q err=%v", ev, skip, err)
	}
}

func TestWindowCompletionAndPrivacy(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", t.TempDir())
	t.Setenv("CURSOR_CODE_REMOTE", "")
	cfg := config.Default()
	run := func(kind, name, generation, status, message string) (event.Event, string) {
		t.Helper()
		data, _ := json.Marshal(windowPayload{HookEventName: name, Generation: generation,
			Conversation: "my-chat", Workspace: []string{"/my/project"}, Status: status, Text: message})
		ev, skip, err := Build(event.Kind(kind), data, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return ev, skip
	}
	ev, skip := run("window-start", "beforeSubmitPrompt", "a", "", "")
	if skip != "" || ev.Kind != "start" || ev.SessionID != "my-chat" {
		t.Fatalf("start: %+v (%q)", ev, skip)
	}
	if _, skip := run("window-done", "afterAgentResponse", "a", "", "**Ready**."); skip == "" {
		t.Fatal("response created an extra banner")
	}
	ev, skip = run("window-done", "stop", "b", "completed", "")
	if ev.Message != "" || skip != "" {
		t.Fatal("mixed generations or dropped completion")
	}
	ev, skip = run("window-done", "stop", "a", "completed", "")
	if skip != "" || ev.Kind != event.Done || ev.Message != "Ready." || event.Folder(ev.Cwd) != "project" {
		t.Fatalf("completion: %+v (%q)", ev, skip)
	}
	run("window-done", "afterAgentResponse", "a", "", "Interrupted.")
	if _, skip := run("window-done", "stop", "a", "aborted", ""); skip == "" {
		t.Fatal("aborted turn produced a banner")
	}
	cfg.ShowMessage = false
	run("window-done", "afterAgentResponse", "c", "", "Private.")
	files, err := os.ReadDir(spool.Dir())
	if err != nil || len(files) != 0 {
		t.Fatalf("retained a private response: %v, %v", files, err)
	}
	t.Setenv("CURSOR_CODE_REMOTE", "true")
	if _, skip := run("window-done", "stop", "d", "completed", ""); skip == "" {
		t.Fatal("remote session produced a local banner")
	}
}
