package click

import (
	"strings"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/origin"
)

var key = []byte("0123456789abcdef0123456789abcdef")

func TestOpenUsesCurrentInstallation(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_CONFIG_DIR", t.TempDir())
	installedKey, err := config.Key()
	if err != nil {
		t.Fatal(err)
	}
	token, err := Encode(origin.Origin{Agent: "claude", Session: "test-session"}, installedKey)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Open(token); err != nil || got.Session != "test-session" {
		t.Fatalf("opening local click: %+v, %v", got, err)
	}
	t.Setenv("AGENT_NOTIFIER_CONFIG_DIR", t.TempDir())
	if _, err := Open(token); err != ErrInvalid {
		t.Fatal("click was accepted by a different installation", err)
	}
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := origin.Origin{Agent: "claude", Session: "11111111-2222-4333-8444-555555555555", Cwd: dir,
		Editor: origin.VSCode, Chat: true, Window: dir, Ancestors: []int{123, 45}}
	token, err := Encode(in, key)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(token, key)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session != in.Session || out.Editor != in.Editor || !out.Chat || out.Window != dir || len(out.Ancestors) != 2 {
		t.Fatalf("round trip lost data: %+v", out)
	}
}

func TestRejectsTamperingAndOtherKeys(t *testing.T) {
	token, _ := Encode(origin.Origin{Agent: "codex", Session: "22222222-2222-7222-8222-222222222222"}, key)
	payload, signature, _ := strings.Cut(token, ".")
	other, _ := Encode(origin.Origin{Agent: "claude", Session: "aaaaaaaa-bbbb"}, key)
	otherPayload, _, _ := strings.Cut(other, ".")
	for _, bad := range []string{
		otherPayload + "." + signature,
		payload + "." + signature + "x",
		payload,
		"",
		strings.Repeat("a", 20000) + "." + signature,
	} {
		if _, err := Decode(bad, key); err == nil {
			t.Errorf("accepted %q", bad[:min(len(bad), 40)])
		}
	}
	if _, err := Decode(token, []byte("another-key-another-key-another-k")); err == nil {
		t.Error("accepted data signed with another key")
	}
}

func TestSanitizeDropsBadFields(t *testing.T) {
	o := sanitize(origin.Origin{
		Agent: "claude", Session: "x; rm -rf /", Editor: "notepad", Chat: true, Window: "relative/dir",
		TermApp: "bad id with spaces", TTY: "/etc/passwd", TmuxPane: "%1;kill", TmuxSocket: "/tmp",
		Cwd: "/does/not/exist", Ancestors: []int{1, 4, 99},
	})
	if o.Session != "" || o.Editor != "" || o.Chat || o.Window != "" || o.TermApp != "" || o.TTY != "" ||
		o.TmuxPane != "" || o.TmuxSocket != "" || o.Cwd != "" || len(o.Ancestors) != 1 {
		t.Fatalf("bad fields survived: %+v", o)
	}
}

func TestNewAgentsKeepTerminalFocusOnly(t *testing.T) {
	for _, agent := range []string{"copilot", "opencode", "antigravity", "grok"} {
		session := "aaaaaaaa-bbbb"
		if agent == "opencode" {
			session = "ses_123abc"
		}
		out := sanitize(origin.Origin{Agent: agent, Session: session, Editor: origin.VSCode, Chat: true, TTY: "/dev/ttys003"})
		if out.Chat || out.Agent != agent || out.Session != session || out.Editor != origin.VSCode || out.TTY == "" {
			t.Fatalf("%s click target: %+v", agent, out)
		}
	}
}
