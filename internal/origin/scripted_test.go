package origin

import (
	"os"
	"runtime"
	"slices"
	"testing"
)

func TestScriptedCLIFlags(t *testing.T) {
	for _, tc := range []struct {
		agent, program string
		args           []string
		want           bool
	}{
		{"copilot", "copilot", []string{"--prompt=hello"}, true},
		{"copilot", "copilot.exe", []string{"-i", "interactive"}, false},
		{"antigravity", "agy", []string{"--print", "one turn"}, true},
		{"antigravity", "antigravity", []string{"-p", "one turn"}, true},
		{"grok", "grok-pager", []string{"--prompt-file=task"}, true},
		{"grok", "agent-host-2.0.13", []string{"--single", "task"}, true},
		{"grok", "grok", []string{"--", "-p"}, false},
		{"copilot", "zsh", []string{"-p"}, false},
	} {
		if got := agentProcess(tc.agent, tc.program) && scriptedArgs(tc.agent, tc.args); got != tc.want {
			t.Errorf("%s %v: got %t", tc.program, tc.args, got)
		}
	}
}

func TestLocalProcessArguments(t *testing.T) {
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
	default:
		t.Skip()
	}
	if processName(os.Getpid()) == "" || !slices.Equal(processArgs(os.Getpid()), os.Args) {
		t.Fatal("could not identify this process and its arguments")
	}
}
