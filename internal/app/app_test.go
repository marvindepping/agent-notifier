package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/marvindepping/agent-notifier/internal/click"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/notify"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("AGENT_NOTIFIER_CONFIG_DIR", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", filepath.Join(t.TempDir(), "state"))
}

func prepareDesktop(env spool.Envelope, getenv func(string) string, now time.Time) (notify.Note, string, error) {
	cfg := config.Load()
	ev, chat, skip, err := prepare(env, getenv, now, cfg)
	if err != nil || skip != "" {
		return notify.Note{}, skip, err
	}
	note, err := desktopNote(ev, eventOrigin(env, getenv, ev, chat), cfg.SoundFor(string(ev.Kind)), env.Agent+":"+ev.SessionID)
	return note, "", err
}

func TestAdditionalAgentsThroughPrepare(t *testing.T) {
	tests := []struct{ agent, kind, payload, title, body string }{
		{"copilot", "question", `{"sessionId":"aaaaaaaa-bbbb","cwd":"/work/app","notification_type":"elicitation_dialog","message":"Choose a **port**."}`, "[GitHub Copilot CLI] ❓ app", "Choose a port."},
		{"opencode", "done", `{"session_id":"ses_123456","title":"Update config","message":"**Done**."}`, "[OpenCode] ✅ Update config", "Done."},
		{"antigravity", "done", `{"conversationId":"aaaaaaaa-bbbb","cwd":"/work/app","hookEventName":"Stop","fullyIdle":true,"terminationReason":"NO_TOOL_CALL"}`, "[Antigravity] ✅ app", "Antigravity has finished the task."},
		{"grok", "permission", `{"hookEventName":"notification","sessionId":"aaaaaaaa-bbbb","workspaceRoot":"/work/app","notificationType":"permission_prompt","message":"Allow this?"}`, "[Grok Build] ❗ app", "Allow this?"},
		{"grok", "window-done", `{"hook_event_name":"stop","status":"completed","conversation_id":"aaaaaaaa-bbbb","workspace_roots":["/work/app"]}`, "[Grok Build] ✅ app", "Grok Build has finished the task."},
	}
	for _, tc := range tests {
		t.Run(tc.agent+tc.kind, func(t *testing.T) {
			isolate(t)
			t.Setenv("CURSOR_CODE_REMOTE", "")
			env := spool.Envelope{Agent: tc.agent, Kind: tc.kind, Payload: []byte(tc.payload), TTY: "/dev/ttys003"}
			note, skip, err := prepareDesktop(env, func(string) string { return "" }, time.Now())
			if err != nil || skip != "" || note.Title != tc.title || note.Body != tc.body {
				t.Fatalf("got %q / %q, skip %q, err %v", note.Title, note.Body, skip, err)
			}
			key, err := config.Key()
			if err != nil {
				t.Fatal(err)
			}
			o, err := click.Decode(note.Click, key)
			if err != nil || o.Agent != tc.agent || o.Session == "" || o.TTY != env.TTY || o.Chat {
				t.Fatalf("wrong click target: %+v, %v", o, err)
			}
			if tc.kind == "window-done" && o.Editor != "grok-build" {
				t.Fatalf("window click targeted %q", o.Editor)
			}
			env.Scripted = true
			if _, skip, _ := prepareDesktop(env, claudeEnv, time.Now()); skip != "scripted run" {
				t.Fatalf("scripted event: skip %q", skip)
			}
			env.Scripted = false
			if err := config.Set("agents."+tc.agent, "false"); err != nil {
				t.Fatal(err)
			}
			if _, skip, _ := prepareDesktop(env, claudeEnv, time.Now()); skip != "turned off in settings" {
				t.Fatalf("disabled event: skip %q", skip)
			}
		})
	}
}

func TestImportedGrokHookCannotRaiseClaudeBanner(t *testing.T) {
	isolate(t)
	for _, data := range []string{
		`{"session_id":"aaaaaaaa-bbbb","conversation_id":"aaaaaaaa-bbbb","cursor_version":"2.0","status":"completed"}`,
		`{"session_id":"aaaaaaaa-bbbb","sessionId":"aaaaaaaa-bbbb","hookEventName":"stop","reason":"end_turn"}`,
	} {
		for _, kind := range []string{"start", "done"} {
			env := spool.Envelope{Agent: "claude", Kind: kind, Payload: []byte(data)}
			if _, skip, err := prepareDesktop(env, claudeEnv, time.Now()); err != nil || skip != "not a Claude Code session" {
				t.Fatalf("imported %s: skip %q, err %v", kind, skip, err)
			}
		}
	}
}

func TestGrokWindowUsesNativeSessionForMinDuration(t *testing.T) {
	isolate(t)
	t.Setenv("CURSOR_CODE_REMOTE", "")
	if err := config.Set("min_duration", "1m"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	start := spool.Envelope{Agent: "grok", Kind: "window-start", Payload: []byte(`{"conversation_id":"abcdefgh","hook_event_name":"beforeSubmitPrompt"}`)}
	if _, skip, err := prepareDesktop(start, claudeEnv, now); err != nil || skip != "turn started" {
		t.Fatalf("start: %q, %v", skip, err)
	}
	done := spool.Envelope{Agent: "grok", Kind: "window-done", Payload: []byte(`{"conversation_id":"abcdefgh","hook_event_name":"stop","status":"completed"}`)}
	if _, skip, err := prepareDesktop(done, claudeEnv, now.Add(time.Second)); err != nil || skip == "" {
		t.Fatalf("short turn: %q, %v", skip, err)
	}
}

func claudeEnv(k string) string {
	if k == "CLAUDE_CODE_ENTRYPOINT" {
		return "cli"
	}
	return ""
}

func envelope(kind string, payload map[string]any) spool.Envelope {
	data, _ := json.Marshal(payload)
	return spool.Envelope{V: spool.Version, Agent: "claude", Kind: kind, Payload: data}
}

const session = "11111111-2222-4333-8444-555555555555"

func done(message string) spool.Envelope {
	return envelope("done", map[string]any{"session_id": session, "cwd": "/w/app", "last_assistant_message": message})
}

func TestStartNeverShowsABanner(t *testing.T) {
	isolate(t)
	note, skip, err := prepareDesktop(envelope(KindStart, map[string]any{"session_id": session}), claudeEnv, time.Now())
	if err != nil || skip == "" || note.Title != "" {
		t.Fatalf("start: note=%+v skip=%q err=%v", note, skip, err)
	}
}

func TestMinDurationSkipsShortTurns(t *testing.T) {
	isolate(t)
	if err := config.Set("min_duration", "30s"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	prepareDesktop(envelope(KindStart, map[string]any{"session_id": session}), claudeEnv, start)

	if _, skip, _ := prepareDesktop(done("Quick answer."), claudeEnv, start.Add(10*time.Second)); skip == "" {
		t.Fatal("a 10 s turn should be skipped with a 30 s minimum")
	}
	note, skip, err := prepareDesktop(done("Long task done."), claudeEnv, start.Add(45*time.Second))
	if err != nil || skip != "" || note.Body != "Long task done." {
		t.Fatalf("a 45 s turn should notify: note=%+v skip=%q err=%v", note, skip, err)
	}
	// A session without a recorded start still notifies.
	other := envelope("done", map[string]any{"session_id": "aaaaaaaa-0000-0000-0000-000000000000", "cwd": "/w", "last_assistant_message": "x"})
	if _, skip, _ := prepareDesktop(other, claudeEnv, time.Now()); skip != "" {
		t.Fatalf("no start record should notify, got skip %q", skip)
	}
}

func TestShowMessageOffKeepsTitleOnly(t *testing.T) {
	isolate(t)
	if err := config.Set("show_message", "false"); err != nil {
		t.Fatal(err)
	}
	note, _, err := prepareDesktop(done("Secret customer data in the summary."), claudeEnv, time.Now())
	if err != nil || note.Body != "Claude has finished the task." || note.Title != "[Claude] ✅ app" {
		t.Fatalf("note = %+v, err %v", note, err)
	}
}

func TestSoundPerEvent(t *testing.T) {
	isolate(t)
	config.Save(config.Config{Sound: true, Events: config.Default().Events, Agents: config.Default().Agents,
		ShowMessage: true, MinDuration: "0s", Sounds: config.Sounds{Done: "Hero", Question: "Funk", Permission: ""}})
	note, _, _ := prepareDesktop(done("ok"), claudeEnv, time.Now())
	if note.Sound != "Hero" {
		t.Fatalf("done sound = %q", note.Sound)
	}
	perm := envelope("permission", map[string]any{"session_id": session, "cwd": "/w", "tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}})
	note, _, _ = prepareDesktop(perm, claudeEnv, time.Now())
	if note.Sound != "" {
		t.Fatalf("silenced permission sound = %q", note.Sound)
	}
}
