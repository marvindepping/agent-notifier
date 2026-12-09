package setup

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestWindowsCleanupPreservesForeignData(t *testing.T) {
	testKey := `Software\Agent Notifier-test-` + rand.Text()
	root, _, err := registry.CreateKey(registry.CURRENT_USER, testKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, path := range []string{protocolKey + `\shell\open\command`, protocolKey + `\shell\open`, protocolKey + `\shell`, protocolKey, aumidKey, `Software\Classes\AppUserModelId`, `Software\Classes`, `Software`} {
			if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Error(err)
			}
		}
		root.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, testKey); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("LOCALAPPDATA", t.TempDir())
	values := registrations(`C:\Users\Me\Agent Notifier\agent-notifier.exe`)
	write := func(keyPath, name, value string) {
		t.Helper()
		k, _, err := registry.CreateKey(root, keyPath, registry.ALL_ACCESS)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		if err := k.SetStringValue(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range values {
		write(v.key, v.name, v.value)
	}
	leaf := protocolKey + `\shell\open\command`
	write(leaf, "", `"C:\another.exe" click "%1"`)
	if err := removeRegistrations(root, values); err == nil {
		t.Fatal("foreign handler should stop removal")
	}
	write(leaf, "", values[len(values)-1].value)
	write(aumidKey, "KeepMe", "user preference")
	if err := removeRegistrations(root, values); err != nil {
		t.Fatal(err)
	}
	k, err := registry.OpenKey(root, aumidKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if got, _, err := k.GetStringValue("KeepMe"); err != nil || got != "user preference" {
		t.Errorf("foreign value lost: %q, %v", got, err)
	}
	if _, _, err := k.GetStringValue("DisplayName"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Agent Notifier value still registered", err)
	}
	if err := os.MkdirAll(filepath.Dir(iconPath()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iconPath(), []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := installedIcon(); err == nil {
		t.Fatal("foreign icon claimed")
	}
}
