package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests run the real binary: a hook must exit 0, print nothing and return at once,
// whatever the agent sends, because exit code 2 or stdout output would steer the agent.

var bin string

const testVersion = "test-version"

func TestCLIIdentity(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{"version", "agent-notifier " + testVersion + "\n"},
		{"help", usage},
	} {
		t.Run(tc.command, func(t *testing.T) {
			out, err := exec.Command(bin, tc.command).CombinedOutput()
			if err != nil || string(out) != tc.want {
				t.Fatalf("%s: %v, output %q, want %q", tc.command, err, out, tc.want)
			}
		})
	}
}

func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "agent-notifier-bin")
	bin = filepath.Join(dir, "agent-notifier")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	flags := "-X github.com/marvindepping/agent-notifier/internal/version.Version=" + testVersion
	if out, err := exec.Command("go", "build", "-ldflags", flags, "-o", bin, ".").CombinedOutput(); err != nil {
		os.Stderr.Write(out)
		os.Exit(1)
	}
	// macOS checks a new executable on its first launch, which can take seconds under load;
	// one run here keeps that out of the timed tests.
	_ = exec.Command(bin, "version").Run()
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func hookCmd(t *testing.T, extraEnv ...string) (*exec.Cmd, *bytes.Buffer, string) {
	t.Helper()
	state := t.TempDir()
	cmd := exec.Command(bin, "hook", "claude", "done")
	cmd.Env = append(os.Environ(), "AGENT_NOTIFIER_STATE_DIR="+state, "AGENT_NOTIFIER_CONFIG_DIR="+t.TempDir(),
		"AGENT_NOTIFIER_TEST_WORKER_SLEEP=6s")
	cmd.Env = append(cmd.Env, extraEnv...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	return cmd, &out, state
}

func TestHookReturnsAtOnceWhileWorkerRuns(t *testing.T) {
	cmd, out, state := hookCmd(t)
	cmd.Stdin = strings.NewReader(`{"session_id":"s","cwd":"/w"}`)
	start := time.Now()
	// Run waits until stdout closes: an inherited pipe in the worker would hold it for 6 s.
	if err := cmd.Run(); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("hook took %v; the worker holds its pipes", took)
	}
	if out.Len() != 0 {
		t.Fatalf("hook wrote %q to stdout", out.String())
	}
	// The worker finishes later on its own.
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if data, _ := os.ReadFile(filepath.Join(state, "agent-notifier.log")); bytes.Contains(data, []byte("test worker done claude done")) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("worker did not run")
}

func TestHookWithStdinHeldOpenExitsZero(t *testing.T) {
	cmd, out, _ := hookCmd(t)
	stdin, _ := cmd.StdinPipe()
	defer stdin.Close()
	start := time.Now()
	if err := cmd.Run(); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if took := time.Since(start); took < 2*time.Second || took > 6*time.Second {
		t.Fatalf("watchdog took %v", took)
	}
	if out.Len() != 0 {
		t.Fatal("stdout not empty")
	}
}

func TestHookOversizedPayloadExitsZero(t *testing.T) {
	cmd, out, _ := hookCmd(t)
	cmd.Stdin = bytes.NewReader(bytes.Repeat([]byte("x"), 9<<20))
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("exit %v, stdout %d bytes", err, out.Len())
	}
}

func TestHookPanicExitsZero(t *testing.T) {
	cmd, out, _ := hookCmd(t, "AGENT_NOTIFIER_TEST_HOOK_PANIC=1")
	cmd.Stdin = strings.NewReader(`{}`)
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("exit %v, stdout %q", err, out.String())
	}
}

func TestHookUnwritableStateExitsZero(t *testing.T) {
	cmd, out, _ := hookCmd(t)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o600)
	// A state dir below a regular file cannot be created on any system.
	cmd.Env = append(cmd.Env, "AGENT_NOTIFIER_STATE_DIR="+filepath.Join(blocker, "state"))
	cmd.Stdin = strings.NewReader(`{}`)
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("exit %v, stdout %q", err, out.String())
	}
}

func TestHookWithoutArgumentsExitsZero(t *testing.T) {
	cmd := exec.Command(bin, "hook")
	cmd.Stdin = strings.NewReader("")
	out, err := cmd.Output()
	if err != nil || len(out) != 0 {
		t.Fatalf("exit %v, stdout %q", err, out)
	}
}

func TestAntigravityPassiveReplies(t *testing.T) {
	for _, tc := range []struct{ command, reply string }{
		{"antigravity-stop", `{"decision":"stop"}`},
		{"antigravity-question", `{"decision":"allow"}`},
	} {
		for _, panicHook := range []string{"0", "1"} {
			cmd, out, _ := hookCmd(t, "AGENT_NOTIFIER_TEST_HOOK_PANIC="+panicHook)
			cmd.Args = []string{bin, tc.command}
			cmd.Stdin = strings.NewReader(`{}`)
			if err := cmd.Run(); err != nil || out.String() != tc.reply+"\n" {
				t.Fatalf("%s: %q, %v", tc.command, out.String(), err)
			}
		}
	}
}
