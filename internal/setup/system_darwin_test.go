//go:build darwin && cgo

package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/macbundle"
)

func TestSystemStatusWithForeignBundle(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Dir(macbundle.Binary()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(macbundle.Binary(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if status := SystemStatus(); !strings.Contains(status, "not a recognized Agent Notifier installation") {
		t.Fatal(status)
	}
}
