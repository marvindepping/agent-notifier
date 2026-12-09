package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxDesktopPreservesForeignFiles(t *testing.T) {
	for _, kind := range []string{"custom entry", "custom icon", "linked icon"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			files := desktopAssets()
			file := files[0]
			if kind != "custom entry" {
				file = files[2]
			}
			if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
				t.Fatal(err)
			}
			target := file.path
			if kind == "linked icon" {
				target = filepath.Join(t.TempDir(), "personal.png")
				if err := os.Symlink(target, file.path); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(target, []byte("custom"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := InstallSystem(); err == nil || !strings.Contains(err.Error(), file.path) {
				t.Fatalf("expected install conflict for %s, got %v", file.path, err)
			}
			if err := RemoveSystem(); err == nil || !strings.Contains(err.Error(), file.path) {
				t.Fatalf("expected uninstall conflict for %s, got %v", file.path, err)
			}
			for _, other := range files {
				if other.path != file.path {
					if _, err := os.Lstat(other.path); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("unexpected file %s: %v", other.path, err)
					}
				}
			}
			if b, err := os.ReadFile(file.path); err != nil || string(b) != "custom" {
				t.Fatalf("existing file changed: %q, %v", b, err)
			}
		})
	}
}

func TestLinuxDesktopReinstallAndRemoveWithEditedEntry(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if _, err := InstallSystem(); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(desktopFile())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSystem(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(desktopFile())
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("reinstall replaced the desktop entry: %v", err)
	}
	if err := os.WriteFile(desktopFile(), []byte("my entry"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveSystem(); err == nil {
		t.Fatal("expected a conflict")
	}
	if b, err := os.ReadFile(desktopFile()); err != nil || string(b) != "my entry" {
		t.Fatalf("edited entry changed: %q, %v", b, err)
	}
	for _, icon := range desktopAssets()[1:] {
		if _, err := os.Lstat(icon.path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected icon %s: %v", icon.path, err)
		}
	}
}
