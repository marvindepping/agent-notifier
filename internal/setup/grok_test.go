package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/focus"
)

func TestGrokHookLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GROK_HOME", filepath.Join(home, "grok-config"))
	for i, g := range GrokIntegrations() {
		t.Run(filepath.Base(filepath.Dir(g.File)), func(t *testing.T) {
			original := "{\n\t\"version\": 1,\n\t\"hooks\": {\n\t\t\"stop\": [{\"command\": \"other-hook\"}]\n\t}\n}\n"
			if err := os.MkdirAll(filepath.Dir(g.File), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(g.File, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(home, "has spaces", "agent-notifier")
			res, err := g.Apply(g.File, bin)
			if !res.Changed || err != nil {
				t.Fatalf("install: %+v %v", res, err)
			}
			data, _ := os.ReadFile(g.File)
			backup, _ := os.ReadFile(g.File + ".agent-notifier-backup")
			if string(backup) != original || !strings.Contains(string(data), "\n\t\"version\": 1") {
				t.Fatal("lost backup or original indentation")
			}
			if want := []int{4, 3}[i]; g.Count(g.File) != want {
				t.Fatalf("count: got %d want %d", g.Count(g.File), want)
			}
			if i == 0 && (!strings.Contains(string(data), `"matcher": "^elicitation_dialog$"`) ||
				!strings.Contains(string(data), `"matcher": "^permission_prompt$"`)) {
				t.Fatal("missing attention filters in terminal hooks")
			}
			if i == 1 && (!strings.Contains(string(data), `"afterAgentResponse"`) ||
				strings.Index(string(data), "other-hook") > strings.Index(string(data), "hook grok window-done")) {
				t.Fatal("incorrect window hook order or response capture")
			}
			res, err = g.Apply(g.File, bin)
			if res.Changed || err != nil {
				t.Fatalf("unstable reinstall: %+v %v", res, err)
			}
			res, err = g.Remove(g.File)
			if !res.Changed || err != nil || g.Count(g.File) != 0 {
				t.Fatalf("uninstall: %+v %v", res, err)
			}
			data, _ = os.ReadFile(g.File)
			if !strings.Contains(string(data), "other-hook") || strings.Contains(string(data), "hook grok") {
				t.Fatalf("incorrect remaining hooks: %s", data)
			}
		})
	}
}

func TestGrokWindowPowerShellPath(t *testing.T) {
	prev := goos
	goos = "windows"
	t.Cleanup(func() { goos = prev })
	const bin = `C:\Users\O'Connor & $person\O’Reilly\Program Files\agent-notifier.exe`
	file := filepath.Join(t.TempDir(), "hooks.json")
	foreign := `& 'C:/not-agent-notifier.exe' hook grok window-done`
	original := NewObject()
	original.Set("version", 1)
	item := NewObject()
	item.Set("command", foreign)
	table := hooksTable(original)
	table.Set("stop", []any{item})
	if err := os.WriteFile(file, Encode(original), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := grokWindow.edit(file, bin)
	if !res.Changed || err != nil || grokWindow.count(file) != len(grokWindow.specs) {
		t.Fatalf("install: %+v %v", res, err)
	}
	doc, err := load(file)
	if err != nil {
		t.Fatal(err)
	}
	stop := hooksTable(doc).Vals["stop"].([]any)
	const want = `& 'C:\Users\O''Connor & $person\O'’Reilly\Program Files\agent-notifier.exe' hook grok window-done`
	if got := stop[1].(*Object).Vals["command"]; got != want {
		t.Fatalf("PowerShell command: got %q want %q", got, want)
	}
	for _, forged := range []string{want + " | more", `& 'foo'; echo 'C:/agent-notifier.exe' hook grok window-done`, `& "$env:AGENT_NOTIFIER" hook grok window-done`} {
		v := NewObject()
		v.Set("command", forged)
		if grokWindow.owns(v, grokWindow.specs[0]) {
			t.Errorf("claimed foreign command %q", forged)
		}
	}
	res, err = grokWindow.edit(file, bin)
	if res.Changed || err != nil {
		t.Fatalf("reinstall: %+v %v", res, err)
	}
	res, err = grokWindow.remove(file)
	data, _ := os.ReadFile(file)
	if !res.Changed || err != nil || grokWindow.count(file) != 0 || !strings.Contains(string(data), foreign) {
		t.Fatalf("remove: %+v %v; %s", res, err, data)
	}
}

func TestGrokTerminalShellPaths(t *testing.T) {
	prev := goos
	t.Cleanup(func() { goos = prev })
	goos = "linux"
	const unixBin = "/home/O'Connor & $HOME/${user}/agent-notifier"
	command := Command(unixBin, "grok", "done")
	word, ok := shellWord(strings.TrimSuffix(command, " hook grok done"))
	if !ok || word != unixBin || strings.Contains(command, "$HOME") || strings.Contains(command, "${user}") {
		t.Fatalf("Grok or sh would expand a literal path: %q", command)
	}
	goos = "windows"
	for bin, want := range map[string]string{
		"agent-notifier":              "agent-notifier hook grok done",
		`C:\tools\agent-notifier.exe`: "C:/tools/agent-notifier.exe hook grok done",
	} {
		if got := Command(bin, "grok", "done"); got != want {
			t.Errorf("portable path %q: got %q want %q", bin, got, want)
		}
	}
	const winBin = `C:\Users\O'Connor & $person\O’Reilly\Program Files\agent-notifier.exe`
	const literal = `& 'C:\Users\O''Connor & $person\O'’Reilly\Program Files\agent-notifier.exe' hook grok done`
	if got := Command(winBin, "grok", "done"); got != encodedPowerShellPrefix+focus.EncodePS(literal) {
		t.Fatalf("incorrect encoded script: %q", got)
	}
	for _, forged := range []string{
		encodedPowerShellPrefix + "!!!",
		encodedPowerShellPrefix + "AA==",
		encodedPowerShellPrefix + focus.EncodePS(literal+"; Get-Date"),
		encodedPowerShellPrefix + focus.EncodePS(strings.Replace(literal, "agent-notifier.exe", "foreign.exe", 1)),
		encodedPowerShellPrefix + focus.EncodePS(strings.Replace(literal, "O'’Reilly", "O’Reilly", 1)),
	} {
		if IsOurs(forged) {
			t.Errorf("claimed foreign command %q", forged)
		}
	}
	file := filepath.Join(t.TempDir(), "hooks.json")
	res, err := ApplyHooks(file, "grok", winBin, grokTerminalHooks)
	if !res.Changed || err != nil || CountOurs(file) != len(grokTerminalHooks) {
		t.Fatalf("install: %+v %v", res, err)
	}
	res, err = ApplyHooks(file, "grok", winBin, grokTerminalHooks)
	if res.Changed || err != nil {
		t.Fatalf("reinstall: %+v %v", res, err)
	}
	res, err = RemoveHooks(file)
	if !res.Changed || err != nil || CountOurs(file) != 0 {
		t.Fatalf("remove: %+v %v", res, err)
	}
}
