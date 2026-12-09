package setup

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A copy of the test binary stands in for Agent Notifier and captures exactly what
// the invoking shell passed to the hook, without notifying or touching user state.
func TestMain(m *testing.M) {
	if file := os.Getenv("AGENT_NOTIFIER_FIXTURE_CAPTURE"); file != "" {
		if len(os.Args) != 4 || os.Args[1] != "hook" || os.Args[2] != "codex" || os.Args[3] != "done" {
			fmt.Fprintln(os.Stderr, "unexpected hook arguments", os.Args)
			os.Exit(1)
		}
		data, err := io.ReadAll(os.Stdin)
		if err == nil {
			err = os.WriteFile(file, data, 0600)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestWindowsHookExecutableAndInput(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("Path", filepath.Dir(exe)+";"+os.Getenv("Path"))
	path, err := HookBinary()
	if err != nil || !filepath.IsAbs(path) || !SameFile(path, exe) {
		t.Fatalf("installed executable: %q, %v", path, err)
	}
	dir := filepath.Join(t.TempDir(), "O'Brien & 工具")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "agent-notifier.exe")
	source, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, source, 0700); err != nil {
		t.Fatal(err)
	}
	command := Command(bin, "codex", "done")
	data := []byte("{\r\n  \"message\": \"Grüße 東京 🔔\"\r\n}")
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	type shell struct {
		name string
		path string
		args []string
	}
	shells := []shell{
		{"cmd", filepath.Join(system, "cmd.exe"), []string{"/d", "/s", "/c", command}},
		{"powershell", filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), []string{"-NoProfile", "-NonInteractive", "-Command", command}},
	}
	bash := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
	if _, err := os.Stat(bash); err == nil {
		shells = append(shells, shell{"git-bash", bash, []string{"-c", command}})
	}
	for _, shell := range shells {
		t.Run(shell.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "payload.json")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, shell.path, shell.args...)
			cmd.Env = append(os.Environ(), "AGENT_NOTIFIER_FIXTURE_CAPTURE="+file)
			cmd.Stdin = bytes.NewReader(data)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if out, err := cmd.Output(); err != nil || len(out) != 0 {
				t.Fatalf("hook: %v, stdout %q, stderr %q", err, out, stderr.String())
			}
			got, err := os.ReadFile(file)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("payload: %q, %v", got, err)
			}
		})
	}
}
