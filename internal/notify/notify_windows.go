package notify

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/focus"
)

// Post shows a toast under Agent Notifier's registered identity; a click arrives through the
// agent-notifier:// protocol handler.
func Post(n Note) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, focus.PowerShell(), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden",
		"-EncodedCommand", focus.EncodePS(ToastScript(n, true)))
	focus.HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("toast: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
