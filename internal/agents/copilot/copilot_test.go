package copilot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func TestCopilotHookPayloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	id := filepath.Base(dir)
	lines := `{"type":"session.title_changed","data":{"title":"Deploy settings"}}
{"type":"assistant.message","data":{"content":"Prior turn."}}
{"type":"user.message","data":{"content":"Summarize."}}
{"type":"assistant.message","data":{"content":"**Current** response."}}
{"type":"assistant.message","agentId":"subagent","data":{"content":"Private child response."}}`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	home := t.TempDir()
	t.Setenv("COPILOT_HOME", home)
	sessionDir := filepath.Join(home, "session-state", id)
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "workspace.yaml"), []byte("name: 'Alice''s release'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"sessionId": id, "transcriptPath": path, "stopReason": "end_turn", "cwd": "/work"}
	encode := func() []byte { data, _ := json.Marshal(payload); return data }
	ev, skip, err := Build(event.Done, encode(), cfg)
	if err != nil || skip != "" || ev.Message != "Current response." || ev.Chat != "Deploy settings" || ev.SessionID != id {
		t.Fatalf("stop: %+v, %q, %v", ev, skip, err)
	}
	for _, test := range []struct {
		kind event.Kind
		name string
	}{{event.Permission, "permission_prompt"}, {event.Question, "elicitation_dialog"}} {
		delete(payload, "transcriptPath")
		payload["notification_type"], payload["message"] = test.name, "Please **review**."
		ev, skip, err = Build(test.kind, encode(), cfg)
		if err != nil || skip != "" || ev.Message != "Please review." || ev.Chat != "Alice's release" {
			t.Fatalf("%s: %+v, %q, %v", test.name, ev, skip, err)
		}
	}
	payload["notification_type"] = "shell_completed"
	if _, skip, _ = Build(event.Permission, encode(), cfg); skip == "" {
		t.Fatal("shell completion was treated as a permission request")
	}
	payload["agentId"], payload["response"] = "child1", "Child result."
	if _, skip, _ = Build(event.Done, encode(), cfg); skip == "" {
		t.Fatal("child stop produced a banner by default")
	}
	cfg.Subagents = true
	if ev, skip, err = Build(event.Done, encode(), cfg); err != nil || skip != "" || ev.Message != "Child result." {
		t.Fatalf("child opt-in: %+v, %q, %v", ev, skip, err)
	}
}
