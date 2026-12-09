package notify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/marvindepping/agent-notifier/internal/click"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/focus"
)

// ClickWait is how long a Linux banner stays clickable; later clicks do nothing.
const ClickWait = 30 * time.Minute

// Post shows a freedesktop notification and, in this detached worker, waits for its click.
// Under WSL the banner goes to Windows through powershell.exe instead, without a click.
func Post(n Note) error {
	if wsl() {
		return wslToast(n)
	}
	pruneState(7 * 24 * time.Hour)
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	// Subscribe before sending, so a quick click is not missed.
	if err := conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.Notifications"),
		dbus.WithMatchObjectPath("/org/freedesktop/Notifications")); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)

	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("agent-notifier")}
	if n.Sound != "" {
		name := n.Sound
		if strings.EqualFold(name, "default") {
			name = "message-new-instant"
		}
		hints["sound-name"] = dbus.MakeVariant(name)
	} else {
		hints["suppress-sound"] = dbus.MakeVariant(true)
	}
	obj := conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	var id uint32
	err = obj.Call("org.freedesktop.Notifications.Notify", 0, "Agent Notifier", previousID(n.ID), IconPath(),
		n.Title, n.Body, []string{"default", "Open"}, hints, int32(-1)).Store(&id)
	if err != nil {
		return err
	}
	// A newer banner of the same session reuses the id; the worker that posted it owns the
	// click from then on, and this one leaves.
	nonce := claim(n.ID, id)
	check := time.NewTicker(20 * time.Second)
	defer check.Stop()

	timeout := time.After(ClickWait)
	for {
		select {
		case <-check.C:
			if !owner(n.ID, nonce) {
				return nil
			}
		case sig := <-signals:
			if sig == nil || len(sig.Body) == 0 {
				continue
			}
			if got, _ := sig.Body[0].(uint32); got != id {
				continue
			}
			switch sig.Name {
			case "org.freedesktop.Notifications.ActionInvoked":
				if owner(n.ID, nonce) {
					o, err := click.Open(n.Click)
					if err != nil {
						return err
					}
					focus.Run(o)
				}
				return nil
			case "org.freedesktop.Notifications.NotificationClosed":
				return nil
			}
		case <-timeout:
			return nil
		}
	}
}

// IconPath is the icon installed by `agent-notifier install`, or "" when missing.
func IconPath() string {
	home, _ := os.UserHomeDir()
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(home, ".local", "share")
	}
	path := filepath.Join(base, "icons", "hicolor", "256x256", "apps", "agent-notifier.png")
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// Each session has one small state file "<notification id> <owner nonce>", written whole,
// so concurrent workers never lose each other's updates.
func stateFile(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(config.StateDir(), "linux", hex.EncodeToString(sum[:8]))
}

func readState(key string) (id uint32, nonce string) {
	data, err := os.ReadFile(stateFile(key))
	if err != nil {
		return 0, ""
	}
	fields := strings.Fields(string(data))
	if len(fields) != 2 {
		return 0, ""
	}
	n, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil {
		return 0, ""
	}
	return uint32(n), fields[1]
}

// pruneState removes state files of sessions not seen for a while.
func pruneState(maxAge time.Duration) {
	dir := filepath.Dir(stateFile("x"))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func previousID(key string) uint32 {
	id, _ := readState(key)
	return id
}

func claim(key string, id uint32) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	nonce := hex.EncodeToString(b)
	_ = config.WriteFileAtomic(stateFile(key), []byte(fmt.Sprintf("%d %s", id, nonce)), 0o600)
	return nonce
}

func owner(key, nonce string) bool {
	_, current := readState(key)
	return current == nonce
}

func wsl() bool {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func wslToast(n Note) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, focus.PowerShell(), "-NoProfile", "-NonInteractive", "-EncodedCommand",
		focus.EncodePS(ToastScript(n, false)))
	focus.HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("wsl toast: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
