package setup

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marvindepping/agent-notifier/assets"
)

func dataHome() string {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

func desktopFile() string { return filepath.Join(dataHome(), "applications", "agent-notifier.desktop") }

type desktopAsset struct {
	path string
	data []byte
}

func desktopAssets() []desktopAsset {
	const entry = "[Desktop Entry]\nType=Application\nName=Agent Notifier\nComment=Notifications from coding agents\nIcon=agent-notifier\nNoDisplay=true\n"
	return []desktopAsset{
		{desktopFile(), []byte(entry)},
		{filepath.Join(dataHome(), "icons", "hicolor", "256x256", "apps", "agent-notifier.png"), assets.PNG256},
		{filepath.Join(dataHome(), "icons", "hicolor", "512x512", "apps", "agent-notifier.png"), assets.PNG512},
	}
}

// A regular file with the exact shipped bytes is safe to keep or uninstall.
func (a desktopAsset) installed() (bool, error) {
	info, err := os.Lstat(a.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode().IsRegular() && info.Size() == int64(len(a.data)) {
		body, err := os.ReadFile(a.path)
		if err != nil {
			return false, err
		}
		if bytes.Equal(body, a.data) {
			return true, nil
		}
	}
	return false, fmt.Errorf("desktop integration path was edited or is already in use: %s", a.path)
}

func (a desktopAsset) create() error {
	dir := filepath.Dir(a.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".agent-notifier-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(a.data)
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return err
	}
	// Publish only complete files and never replace one created since inspection.
	err = os.Link(tmp.Name(), a.path)
	if errors.Is(err, os.ErrExist) {
		if installed, checkErr := a.installed(); installed || checkErr != nil {
			return checkErr
		}
	}
	return err
}

// InstallSystem installs the icon and a hidden desktop entry, which notification servers
// use for the app name and icon.
func InstallSystem() (string, error) {
	var missing []desktopAsset
	for _, file := range desktopAssets() {
		installed, err := file.installed()
		if err != nil {
			return "", err
		}
		if !installed {
			missing = append(missing, file)
		}
	}
	for _, file := range missing {
		if err := file.create(); err != nil {
			return "", err
		}
	}
	return "Installed the Agent Notifier icon and desktop entry.", nil
}

func RemoveSystem() error {
	var problems []error
	for _, file := range desktopAssets() {
		installed, err := file.installed()
		if installed {
			err = os.Remove(file.path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func SystemStatus() string {
	for _, file := range desktopAssets() {
		installed, err := file.installed()
		if err != nil {
			return "desktop integration: " + err.Error()
		}
		if !installed {
			return "desktop integration: missing " + file.path + " (run agent-notifier install)"
		}
	}
	return "desktop entry: " + desktopFile()
}
