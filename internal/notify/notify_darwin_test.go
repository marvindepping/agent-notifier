//go:build darwin && cgo

package notify

import (
	"os"
	"strings"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/macbundle"
)

func TestPostStopsAtForeignBundle(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
	state := t.TempDir()
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", state)
	if err := os.Mkdir(macbundle.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Post(Note{}); err == nil || !strings.Contains(err.Error(), "not a recognized Agent Notifier installation") {
		t.Fatalf("delivery to foreign bundle: %v", err)
	}
	if entries, err := os.ReadDir(state); err != nil || len(entries) != 0 {
		t.Fatal("delivery staged a note despite the conflict", entries, err)
	}
}
