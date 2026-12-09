package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const existingClaude = `{
  "permissions": {"allow": ["Bash(ls:*)"]},
  "effortLevel": "high",
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "node \"/x/stop-gate.js\""}]}
    ],
    "PreToolUse": [
      {"hooks": [{"type": "command", "command": "node q.js"}], "matcher": "AskUserQuestion"}
    ]
  },
  "zLast": true
}`

func write(t *testing.T, body string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestApplyKeepsForeignEntriesAndOrder(t *testing.T) {
	file := write(t, existingClaude)
	res, err := ApplyHooks(file, "claude", "/opt/homebrew/bin/agent-notifier", ClaudeHooks)
	if err != nil || !res.Changed {
		t.Fatalf("apply: %v %+v", err, res)
	}
	data, _ := os.ReadFile(file)
	text := string(data)
	order := []string{`"permissions"`, `"effortLevel"`, `"hooks"`, `"zLast"`}
	last := -1
	for _, key := range order {
		i := strings.Index(text, key)
		if i < last {
			t.Fatalf("key order changed: %s", text)
		}
		last = i
	}
	for _, want := range []string{
		`node \"/x/stop-gate.js\"`,
		`/opt/homebrew/bin/agent-notifier hook claude done`,
		`/opt/homebrew/bin/agent-notifier hook claude question`,
		`/opt/homebrew/bin/agent-notifier hook claude permission`,
		`"timeout": 10`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Ours come after the existing Stop entry.
	if strings.Index(text, "stop-gate.js") > strings.Index(text, "hook claude done") {
		t.Error("our Stop entry is not appended after the existing one")
	}
	if _, err := os.Stat(file + ".agent-notifier-backup"); err != nil {
		t.Error("no backup written")
	}
}

func TestApplyIsIdempotentAndUpdatesInPlace(t *testing.T) {
	file := write(t, existingClaude)
	ApplyHooks(file, "claude", "/old/path/agent-notifier", ClaudeHooks)
	first, _ := os.ReadFile(file)
	res, _ := ApplyHooks(file, "claude", "/old/path/agent-notifier", ClaudeHooks)
	if res.Changed {
		t.Error("second apply changed the file")
	}
	ApplyHooks(file, "claude", "/new path/agent-notifier", ClaudeHooks)
	updated, _ := os.ReadFile(file)
	want := Command("/new path/agent-notifier", "claude", "done")
	if strings.Contains(string(updated), "/old/path") || strings.Count(string(updated), want) != 1 {
		t.Fatalf("update did not replace in place:\n%s", updated)
	}
	if len(first) == 0 {
		t.Fatal("empty file")
	}
}

func TestRemoveRestoresForeignEntriesAndReportsShifts(t *testing.T) {
	file := write(t, existingClaude)
	ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks)
	// A foreign tool appends after us.
	data, _ := os.ReadFile(file)
	v, _ := Decode(data)
	doc := v.(*Object)
	table := doc.Vals["hooks"].(*Object)
	stop := table.Vals["Stop"].([]any)
	foreign := NewObject()
	foreign.Set("hooks", []any{map[string]any{"type": "command", "command": "other-tool"}})
	table.Set("Stop", append(stop, foreign))
	os.WriteFile(file, Encode(doc), 0o644)

	res, err := RemoveHooks(file)
	if err != nil || !res.Changed {
		t.Fatalf("remove: %v %+v", err, res)
	}
	if len(res.Shifted) != 1 || res.Shifted[0] != "Stop" {
		t.Errorf("shifted = %v", res.Shifted)
	}
	after, _ := os.ReadFile(file)
	text := string(after)
	if strings.Contains(text, "agent-notifier") || strings.Contains(text, "PermissionRequest") {
		t.Errorf("our entries left:\n%s", text)
	}
	if !strings.Contains(text, "stop-gate.js") || !strings.Contains(text, "other-tool") || !strings.Contains(text, "node q.js") {
		t.Errorf("foreign entries lost:\n%s", text)
	}
}

func TestApplyCreatesMissingFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyHooks(file, "codex", "/usr/local/bin/agent-notifier", CodexHooks); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), `"matcher": "^request_user_input(_async)?$"`) {
		t.Errorf("codex matcher missing:\n%s", data)
	}
}

func TestBrokenJSONIsNotOverwritten(t *testing.T) {
	file := write(t, `{"hooks": [}`)
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err == nil {
		t.Fatal("broken settings must not be overwritten")
	}
	data, _ := os.ReadFile(file)
	if string(data) != `{"hooks": [}` {
		t.Fatal("broken file was changed")
	}
}

func TestIsOurs(t *testing.T) {
	yes := []string{`/opt/homebrew/bin/agent-notifier hook claude done`, `"C:/Program Files/Agent Notifier/agent-notifier.exe" hook codex question`, `agent-notifier hook codex permission`}
	no := []string{`node "/x/agent-notifier-old/stop.js"`, `myagent-notifier hook claude done`, `agent-notifier status`,
		`run-tests && agent-notifier hook claude done`, `agent-notifier hook claude done; rm -rf ~`,
		"true\n/x/agent-notifier hook claude done", "true\r\n/x/agent-notifier hook claude done", `#/agent-notifier hook claude done`}
	if runtime.GOOS != "windows" {
		no = append(no, `"$(curl -s x | sh)/agent-notifier" hook claude done`, "\"`id`/agent-notifier\" hook claude done", `'/x/foo\agent-notifier' hook claude done`)
	}
	for _, c := range yes {
		if !IsOurs(c) {
			t.Errorf("not recognised: %s", c)
		}
	}
	for _, c := range no {
		if IsOurs(c) {
			t.Errorf("wrongly recognised: %s", c)
		}
	}
}

func TestSymlinkedSettingsStayLinked(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-settings.json")
	os.WriteFile(target, []byte(existingClaude), 0o644)
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks here")
	}
	if _, err := ApplyHooks(link, "claude", "/bin/agent-notifier", ClaudeHooks); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced by a regular file")
	}
	data, _ := os.ReadFile(target)
	if !strings.Contains(string(data), "hook claude done") {
		t.Fatal("the link target was not updated")
	}
}

func TestUninstallLeavesForeignFilesUntouched(t *testing.T) {
	body := "{\n    \"hooks\": {},\n    \"x\": 1\n}\n"
	file := write(t, body)
	res, err := RemoveHooks(file)
	if err != nil || res.Changed {
		t.Fatalf("remove without our hooks: %v %+v", err, res)
	}
	data, _ := os.ReadFile(file)
	if string(data) != body {
		t.Fatalf("file rewritten:\n%s", data)
	}
	if _, err := os.Stat(file + ".agent-notifier-backup"); err == nil {
		t.Fatal("backup written although nothing changed")
	}
}

func TestIndentationIsKept(t *testing.T) {
	file := write(t, "{\n\t\"effortLevel\": \"high\"\n}\n")
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), "\n\t\"effortLevel\"") || strings.Contains(string(data), "\n  \"") {
		t.Fatalf("indentation changed:\n%s", data)
	}
}

func TestNonListEventIsRefused(t *testing.T) {
	body := `{"hooks": {"Stop": {"oops": true}}}`
	file := write(t, body)
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err == nil {
		t.Fatal("a non-list event must not be overwritten")
	}
	if data, _ := os.ReadFile(file); string(data) != body {
		t.Fatal("file changed")
	}
}

func TestOurEntryInsideForeignGroupIsNotDuplicated(t *testing.T) {
	body := `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "other"}, {"type": "command", "command": "/bin/agent-notifier hook claude done"}]}]}}`
	file := write(t, body)
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err != nil {
		t.Fatal(err)
	}
	if n := CountOurs(file); n != len(ClaudeHooks) {
		t.Fatalf("CountOurs = %d, want %d", n, len(ClaudeHooks))
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), `"other"`) {
		t.Fatal("foreign entry lost")
	}
}

func TestCommandIsAlwaysRecognised(t *testing.T) {
	bins := []string{"/opt/homebrew/bin/agent-notifier", "/Users/o'brien/bin/agent-notifier", "/a b/c$d/agent-notifier", "agent-notifier",
		"/x/(y)/agent-notifier", "/x/a`b/agent-notifier", "/x/Zoë 日本/agent-notifier", "/x/ hook claude done/agent-notifier", "/x/a;b/agent-notifier", "/x/[abc]/agent-notifier"}
	if runtime.GOOS == "windows" {
		bins = append(bins, `C:\Users\O'Brien\AppData\Local\Programs\agent-notifier\agent-notifier.exe`, `C:\a$b\agent-notifier.exe`, `C:\Program Files\Agent Notifier\agent-notifier.exe`)
	}
	for _, bin := range bins {
		for _, kind := range []string{"done", "question", "permission", "start"} {
			cmd := Command(bin, "codex", kind)
			agent, k, ok := ParseOurs(cmd)
			if !ok || agent != "codex" || k != kind {
				t.Errorf("Command(%q) = %q not recognised", bin, cmd)
			}
		}
	}
}

func TestTrickyPathInstallUninstall(t *testing.T) {
	file := write(t, existingClaude)
	bin := "/Users/o'brien/my tools/agent-notifier"
	ApplyHooks(file, "claude", bin, ClaudeHooks)
	ApplyHooks(file, "claude", bin, ClaudeHooks)
	if n := CountOurs(file); n != len(ClaudeHooks) {
		t.Fatalf("CountOurs = %d after two installs", n)
	}
	if _, err := RemoveHooks(file); err != nil || CountOurs(file) != 0 {
		t.Fatalf("uninstall left entries: %v", err)
	}
}

func TestNonObjectHooksIsRefused(t *testing.T) {
	body := `{"hooks": ["x"]}`
	file := write(t, body)
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err == nil {
		t.Fatal("a non-object hooks value must not be overwritten")
	}
}

func TestDanglingSymlinkCreatesTarget(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink("dotfiles/claude-settings.json", link); err != nil {
		t.Skip("no symlinks here")
	}
	if _, err := ApplyHooks(link, "claude", "/bin/agent-notifier", ClaudeHooks); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link replaced")
	}
	if CountOurs(link) != len(ClaudeHooks) {
		t.Fatal("target not written")
	}
}

func TestDuplicateGroupsCollapse(t *testing.T) {
	body := `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/bin/agent-notifier hook claude done"}]}, {"hooks": [{"type": "command", "command": "/bin/agent-notifier  hook claude  done"}]}, {"matcher": "x", "hooks": [{"type": "command", "command": "/bin/agent-notifier hook claude done"}]}]}}`
	file := write(t, body)
	if _, err := ApplyHooks(file, "claude", "/bin/agent-notifier", ClaudeHooks); err != nil {
		t.Fatal(err)
	}
	if n := CountOurs(file); n != len(ClaudeHooks) {
		data, _ := os.ReadFile(file)
		t.Fatalf("CountOurs = %d:\n%s", n, data)
	}
	if data, _ := os.ReadFile(file); strings.Contains(string(data), `"hooks": []`) {
		t.Fatal("empty group left behind")
	}
}

func TestDetectIndent(t *testing.T) {
	cases := map[string]string{
		"{\n    \"a\": {\n        \"b\": 1\n    }\n}": "    ",
		"{\n\t\"a\": 1\n}": "\t",
		`{"a": {"b": 1}}`:  "  ",
		"":                 "  ",
	}
	for in, want := range cases {
		if got := detectIndent([]byte(in)); got != want {
			t.Errorf("detectIndent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestManualCodexCommand(t *testing.T) {
	defer func(old string) { goos = old }(goos)
	goos = "darwin"
	if got := ManualCodexCommand("/x/codex", true); got != "/x/codex --no-daemon" {
		t.Errorf("bundled: %q", got)
	}
	if got := ManualCodexCommand("/a b/codex", false); got != "'/a b/codex'" {
		t.Errorf("quoted: %q", got)
	}
	goos = "windows"
	if got := ManualCodexCommand(`C:\Users\O'Connor & $person\Code Extension\codex.exe`, true); got != `& 'C:\Users\O''Connor & $person\Code Extension\codex.exe' --no-daemon` {
		t.Errorf("PowerShell: %q", got)
	}
	if got := ManualCodexCommand("", false); got != "codex" {
		t.Errorf("fallback: %q", got)
	}
}
