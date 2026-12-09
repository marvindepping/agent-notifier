package setup

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/marvindepping/agent-notifier/assets"
	"github.com/marvindepping/agent-notifier/internal/notify"
)

const (
	aumidKey    = `Software\Classes\AppUserModelId\` + notify.AUMID
	protocolKey = `Software\Classes\agent-notifier`
)

func iconPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "agent-notifier", "agent-notifier.png")
}

type registration struct{ key, name, value string }

func registrations(exe string) []registration {
	return []registration{
		{aumidKey, "DisplayName", "Agent Notifier"},
		{aumidKey, "IconUri", iconPath()},
		{protocolKey, "", "URL:Agent Notifier"},
		{protocolKey, "URL Protocol", ""},
		{protocolKey + `\shell\open\command`, "", `"` + exe + `" click "%1"`},
	}
}

// Inspect the exact values we would edit before touching any shared registry key.
// An installation moved by the user can retain the handler for the previous path.
func checkRegistrations(root registry.Key, values []registration) error {
	for _, v := range values {
		key, err := registry.OpenKey(root, v.key, registry.QUERY_VALUE)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		got, _, err := key.GetStringValue(v.name)
		key.Close()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if got != v.value {
			old, ok := strings.CutPrefix(got, `"`)
			old, suffix := strings.CutSuffix(old, `" click "%1"`)
			if v.key == protocolKey+`\shell\open\command` && ok && suffix && !strings.Contains(old, `"`) && filepath.IsAbs(old) && strings.EqualFold(filepath.Base(old), "agent-notifier.exe") {
				continue
			}
			return fmt.Errorf("registry entry %s (%s) is in use by another application", v.key, v.name)
		}
	}
	return nil
}

func installedIcon() (bool, error) {
	info, err := os.Lstat(iconPath())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("icon path is already in use: %s", iconPath())
	}
	data, err := os.ReadFile(iconPath())
	if err != nil {
		return false, err
	}
	if !bytes.Equal(data, assets.PNG256) {
		return false, fmt.Errorf("icon path is already in use: %s", iconPath())
	}
	return true, nil
}

// InstallSystem registers Agent Notifier's toast identity (name, icon) and the agent-notifier://
// link that carries clicks back, both for the current user only.
func InstallSystem() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	values := registrations(exe)
	if err := checkRegistrations(registry.CURRENT_USER, values); err != nil {
		return "", err
	}
	present, err := installedIcon()
	if err != nil {
		return "", err
	}
	if !present {
		if err := os.MkdirAll(filepath.Dir(iconPath()), 0o755); err != nil {
			return "", err
		}
		icon, err := os.OpenFile(iconPath(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return "", err
		}
		_, err = icon.Write(assets.PNG256)
		if err = errors.Join(err, icon.Close()); err != nil {
			_ = os.Remove(iconPath())
			return "", err
		}
	}
	for _, v := range values {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, v.key, registry.SET_VALUE)
		if err != nil {
			return "", fmt.Errorf("register %s: %w", v.key, err)
		}
		err = key.SetStringValue(v.name, v.value)
		if err = errors.Join(err, key.Close()); err != nil {
			return "", fmt.Errorf("register %s: %w", v.key, err)
		}
	}
	return "Registered Agent Notifier for notifications and agent-notifier:// links.", nil
}

// RemoveSystem deletes the registrations and the icon.
func RemoveSystem() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := removeRegistrations(registry.CURRENT_USER, registrations(exe)); err != nil {
		return err
	}
	if present, err := installedIcon(); err != nil || !present {
		return err
	}
	return os.Remove(iconPath())
}

func removeRegistrations(root registry.Key, values []registration) error {
	if err := checkRegistrations(root, values); err != nil {
		return err
	}
	for _, v := range values {
		key, err := registry.OpenKey(root, v.key, registry.SET_VALUE)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		err = key.DeleteValue(v.name)
		key.Close()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, path := range []string{protocolKey + `\shell\open\command`, protocolKey + `\shell\open`, protocolKey + `\shell`, protocolKey, aumidKey} {
		key, err := registry.OpenKey(root, path, registry.READ)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		info, err := key.Stat()
		key.Close()
		if err != nil {
			return err
		}
		if info.SubKeyCount == 0 && info.ValueCount == 0 {
			if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func SystemStatus() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, aumidKey, registry.QUERY_VALUE)
	if err != nil {
		return "toast identity: missing (run agent-notifier install)"
	}
	k.Close()
	return "toast identity: registered as " + notify.AUMID
}
