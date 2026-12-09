package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func TestAntigravityStopAndQuestion(t *testing.T) {
	session := "33333333-3333-4333-8333-333333333333"
	dir := filepath.Join(t.TempDir(), "brain", session, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "transcript.jsonl")
	lines := `{"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","content":"Previous turn."}
{"type":"USER_INPUT","source":"USER","content":"Next."}
{"type":"PLANNER_RESPONSE","source":"MODEL","status":"DONE","content":"**Finished** now."}`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	p := map[string]any{"conversationId": session, "workspacePaths": []string{"/w"}, "transcriptPath": path,
		"fullyIdle": true, "hookEventName": "Stop", "terminationReason": "NO_TOOL_CALL"}
	encode := func() []byte { b, _ := json.Marshal(p); return b }
	ev, skip, err := Build(event.Done, encode(), cfg)
	if err != nil || skip != "" || ev.Message != "Finished now." || ev.SessionID != session || ev.Cwd != "/w" {
		t.Fatalf("completed: %+v, %q, %v", ev, skip, err)
	}
	p["fullyIdle"] = false
	if _, skip, _ = Build(event.Done, encode(), cfg); skip == "" {
		t.Fatal("stop with active background tasks produced a banner")
	}
	p["fullyIdle"] = true
	for _, reason := range []string{"USER_CANCELED", "ERROR", "MAX_TOKEN_BUDGET_EXCEEDED"} {
		p["terminationReason"] = reason
		if _, skip, _ = Build(event.Done, encode(), cfg); skip == "" {
			t.Fatalf("stop reason %q produced a banner", reason)
		}
	}
	p["hookEventName"] = "PreToolUse"
	p["toolCall"] = map[string]any{"name": "ask_question", "args": map[string]any{"questions": []any{map[string]string{"question": "Which **branch**?"}}}}
	if ev, skip, err = Build(event.Question, encode(), cfg); err != nil || skip != "" || ev.Message != "Which branch?" {
		t.Fatalf("question: %+v, %q, %v", ev, skip, err)
	}
}
