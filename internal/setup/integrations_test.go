package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectAntigravitySurfaces(t *testing.T) {
	for _, name := range []string{"antigravity", "antigravity-ide", "antigravity-cli"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			if err := os.MkdirAll(filepath.Join(home, ".gemini", name), 0o700); err != nil {
				t.Fatal(err)
			}
			if yes, err := AntigravityIntegration().Detected(); !yes || err != nil {
				t.Fatalf("missed %s: %v", name, err)
			}
		})
	}
}

func TestSharedCursorDirectoryRequiresGrokSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	g := GrokIntegrations()[1]
	// Simulate a host where only the shared Cursor configuration directory exists.
	g.DetectDirs = []string{filepath.Join(home, "Applications", "Grok Build.app")}
	if err := os.MkdirAll(filepath.Dir(g.File), 0o700); err != nil {
		t.Fatal(err)
	}
	if yes, err := g.Detected(); yes || err != nil {
		t.Fatalf("selected unrelated Cursor install: %v", err)
	}
	if _, err := g.Apply(g.File, "agent-notifier"); err != nil {
		t.Fatal(err)
	}
	if yes, err := g.Detected(); !yes || err != nil {
		t.Fatalf("missed a previously selected installation: %v", err)
	}
}
