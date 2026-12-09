package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/setup"
)

func TestCodexUninstallCanBeRetried(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", home)
	t.Setenv("PATH", home) // A machine from which Codex has already been removed.
	if err := trustCodex("yes", "agent-notifier"); err == nil {
		t.Fatal("explicit --trust-codex must report an unavailable Codex")
	}
	file := setup.CodexHooksFile()
	if _, err := setup.ApplyHooks(file, "codex", "agent-notifier", setup.CodexHooks); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, "config.toml")
	if err := os.WriteFile(cfg, []byte("# user config\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := removeCodexHooks(file); err == nil {
		t.Fatal("expected unavailable Codex to prevent removal of the trust key references")
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("hook registrations changed on trust failure")
	}
	// If the config is also gone, there are no user trust entries left to clean.
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	result, err := removeCodexHooks(file)
	if err != nil || !result.Changed || setup.CountOurs(file) != 0 {
		t.Fatal("did not finish after retry:", result, err)
	}
}
