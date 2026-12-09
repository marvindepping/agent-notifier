package setup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/macapp"
	"github.com/marvindepping/agent-notifier/internal/macbundle"
)

// InstallSystem creates Agent Notifier.app and asks macOS for the notification permission once.
func InstallSystem() (string, error) {
	if !macapp.Supported {
		return "This build has no native notifications (built without cgo); banners use AppleScript without click.", nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := macbundle.Ensure(exe); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, macbundle.Binary(), "permission", "--ask").Output()
	if err != nil {
		return "", err
	}
	status := strings.TrimSpace(string(out))
	note := "Created " + macbundle.Path() + ". Notification permission: " + status + "."
	if status != "authorized" {
		note += " Allow Agent Notifier in System Settings → Notifications."
	}
	return note, nil
}

// RemoveSystem deletes Agent Notifier.app.
func RemoveSystem() error { return macbundle.Remove() }

// SystemStatus reports the app and its permission.
func SystemStatus() string {
	if !macapp.Supported {
		return "native notifications: not in this build"
	}
	if err := macbundle.CheckOwnership(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "Agent Notifier.app: missing (run agent-notifier install)"
		}
		return "Agent Notifier.app: " + err.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, macbundle.Binary(), "permission").Output()
	if err != nil {
		return "Agent Notifier.app: " + macbundle.Path() + ", permission unknown"
	}
	return "Agent Notifier.app: " + macbundle.Path() + ", notifications " + strings.TrimSpace(string(out))
}
