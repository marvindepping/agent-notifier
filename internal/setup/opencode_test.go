package setup

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCodePluginLifecycle(t *testing.T) {
	t.Setenv("OPENCODE_CONFIG_DIR", t.TempDir())
	i := OpenCodeIntegration()
	bin := "/tools/weird \" & ${path}/agent-notifier"
	for _, changed := range []bool{true, false} {
		result, err := i.Apply(i.File, bin)
		if err != nil || result.Changed != changed || i.Count(i.File) != 1 {
			t.Fatalf("apply: %+v, %v", result, err)
		}
	}
	script, err := os.ReadFile(filepath.Join(i.File, "tui.js"))
	if err != nil || !bytes.Equal(script, openCodeScript(bin)) {
		t.Fatal("unexpected installed script", err)
	}
	result, err := i.Apply(i.File, "/moved/agent-notifier")
	backup, readErr := os.ReadFile(i.File + ".agent-notifier-backup")
	if err != nil || !result.Changed || readErr != nil || !bytes.Equal(script, backup) {
		t.Fatal("upgrade didn't preserve the script", err, readErr)
	}
	for _, changed := range []bool{true, false} {
		result, err := i.Remove(i.File)
		if err != nil || result.Changed != changed || i.Count(i.File) != 0 {
			t.Fatalf("remove: %+v, %v", result, err)
		}
	}
}

func TestOpenCodePreservesModifiedPackage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agent-notifier")
	if _, err := installOpenCode(dir, "agent-notifier"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "tui.js")
	if err := os.WriteFile(file, []byte("custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := installOpenCode(dir, "agent-notifier"); err == nil {
		t.Fatal("replaced a modified plugin")
	}
	if _, err := removeOpenCode(dir); err == nil {
		t.Fatal("removed a modified plugin")
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "custom" {
		t.Fatal("foreign content changed", err)
	}
}

func TestRemoveOpenCodeForeignPackage(t *testing.T) {
	for _, name := range []string{"README.md", "server.js", "tui.js"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, name)
			if err := os.WriteFile(file, []byte("foreign"), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := removeOpenCode(dir)
			got, readErr := os.ReadFile(file)
			if err != nil || result.Changed || readErr != nil || string(got) != "foreign" {
				t.Fatal("foreign package changed", result, err, readErr)
			}
		})
	}
}

func TestRemoveOpenCodeSymlink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "target")
	if _, err := installOpenCode(target, "agent-notifier"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "agent-notifier")
	if err := os.Symlink(target, dir); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	result, err := removeOpenCode(dir)
	_, linkErr := os.Readlink(dir)
	if err != nil || result.Changed || linkErr != nil || countOpenCode(target) != 1 {
		t.Fatal("plugin symlink or target changed", result, err, linkErr)
	}
}

func TestRemoveOpenCodeOwnedFilesOnly(t *testing.T) {
	for _, missing := range []string{"", "tui.js", "server.js"} {
		dir := filepath.Join(t.TempDir(), "agent-notifier")
		if _, err := installOpenCode(dir, "agent-notifier"); err != nil {
			t.Fatal(err)
		}
		if missing != "" {
			if err := os.Remove(filepath.Join(dir, missing)); err != nil {
				t.Fatal(err)
			}
		}
		extra := filepath.Join(dir, "README.md")
		if err := os.WriteFile(extra, []byte("notes"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, changed := range []bool{true, false} {
			result, err := removeOpenCode(dir)
			if err != nil || result.Changed != changed {
				t.Fatalf("missing %q: %+v, %v", missing, result, err)
			}
		}
		for _, name := range []string{"server.js", "tui.js"} {
			if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("generated file remains", name, err)
			}
		}
		if got, err := os.ReadFile(extra); err != nil || string(got) != "notes" {
			t.Fatal("foreign sibling changed", err)
		}
	}
}

func TestRemoveOpenCodeWithEditedServer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agent-notifier")
	if _, err := installOpenCode(dir, "agent-notifier"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.js"), []byte("custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := removeOpenCode(dir)
	if err == nil || !strings.Contains(err.Error(), "server.js") || result.Changed {
		t.Fatal("expected an ownership error for server.js", result, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "tui.js"))
	if err != nil || !bytes.Equal(got, openCodeScript("agent-notifier")) {
		t.Fatal("partially removed an edited package", err)
	}
}

func TestOpenCodeTUIEvents(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is unavailable")
	}
	if out, err := exec.Command(node, "opencode_tui_test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
