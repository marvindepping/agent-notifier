package notify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/macapp"
	"github.com/marvindepping/agent-notifier/internal/macbundle"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

// Post hands the banner to Agent Notifier.app, refreshing the app first when this binary is
// newer. Builds without cgo fall back to a plain AppleScript banner without click.
func Post(n Note) error {
	if !macapp.Supported {
		return osascript(n)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := macbundle.Ensure(exe); err != nil {
		return fmt.Errorf("prepare Agent Notifier.app: %w", err)
	}
	file, err := spool.Write("note", macapp.Note{ID: n.ID, Title: n.Title, Body: n.Body, Sound: soundFile(n.Sound), Click: n.Click})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, macbundle.Binary(), "deliver", file).CombinedOutput()
	if err != nil {
		os.Remove(file)
		return fmt.Errorf("deliver: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func osascript(n Note) error {
	q := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	script := "display notification " + q(n.Body) + " with title " + q(n.Title)
	if n.Sound != "" {
		name := n.Sound
		if strings.EqualFold(name, "default") {
			name = "Glass"
		}
		script += " sound name " + q(name)
	}
	return exec.Command("/usr/bin/osascript", "-e", script).Run()
}

// soundFile is the file name UserNotifications plays for a settings sound name: the system
// sounds are copied into Agent Notifier.app, sounds in ~/Library/Sounds are found there.
func soundFile(name string) string {
	if name == "" || strings.EqualFold(name, "default") {
		return name
	}
	if path := config.SoundFile(name); path != "" {
		return filepath.Base(path)
	}
	return "default"
}
