package opencode

import (
	"testing"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func TestBuild(t *testing.T) {
	raw := []byte(`{"session_id":"ses_123","cwd":"/work/app","message":"**Ready**","subagent":true}`)
	cfg := config.Default()
	if _, skip, err := Build(event.Done, raw, cfg); err != nil || skip == "" {
		t.Fatal("expected subagent to be filtered", skip, err)
	}
	cfg.Subagents = true
	ev, skip, err := Build(event.Done, raw, cfg)
	if err != nil || skip != "" || ev.Body() != "Ready" || ev.Cwd != "/work/app" || ev.SessionID != "ses_123" {
		t.Fatalf("got %+v, %q, %v", ev, skip, err)
	}
	if _, _, err := Build(event.Done, []byte(`{}`), cfg); err == nil {
		t.Fatal("missing session ID accepted")
	}
}
