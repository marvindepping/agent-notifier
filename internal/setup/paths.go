package setup

import (
	"os"
	"os/exec"
	"path/filepath"
)

// ClaudeSettings is Claude Code's user settings file.
func ClaudeSettings() string {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, "settings.json")
}

// CodexHooksFile is Codex's hook registration file.
func CodexHooksFile() string {
	dir := os.Getenv("CODEX_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".codex")
	}
	return filepath.Join(dir, "hooks.json")
}

// ManualCodexCommand starts Codex for manual hook review using the user's platform shell.
func ManualCodexCommand(bin string, bundled bool) string {
	if bin == "" {
		return "codex"
	}
	command := QuoteBin(bin)
	if goos == "windows" {
		command = "& '" + powerShellQuote.Replace(bin) + "'"
	}
	if bundled {
		command += " --no-daemon"
	}
	return command
}

// HookBinary returns the installed executable's absolute path, preserving the user's
// invocation symlink when it points at the same file. Hooks can run from any project.
func HookBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if invoked, err := exec.LookPath(os.Args[0]); err == nil {
		if abs, err := filepath.Abs(invoked); err == nil && SameFile(abs, exe) {
			exe = abs
		}
	}
	if goos == "windows" && !portableProgramPath.MatchString(filepath.ToSlash(exe)) && encodedShellError != nil {
		return "", encodedShellError
	}
	return filepath.Abs(exe)
}

// SameFile reports whether two paths name the same existing file.
func SameFile(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}
