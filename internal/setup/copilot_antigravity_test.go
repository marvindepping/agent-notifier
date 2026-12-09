package setup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopilotAndAntigravityHookLifecycle(t *testing.T) {
	for _, tc := range []struct {
		reg    Integration
		before string
		count  int
	}{
		{CopilotIntegration(), "{\n\t\"version\": 1,\n\t\"hooks\": {\"notification\": [{\"exec\":\"other\"}]}\n}\n", 5},
		{AntigravityIntegration(), "{\n\t\"my-formatter\": {\"PostToolUse\": []}\n}\n", 2},
	} {
		t.Run(string(tc.reg.Agent), func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "hooks.json")
			target := file
			if runtime.GOOS != "windows" {
				target = file + ".target"
				if err := os.Symlink(filepath.Base(target), file); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(target, []byte(tc.before), 0o600); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(t.TempDir(), "a dir", "agent-notifier")
			res, err := tc.reg.Apply(file, bin)
			if err != nil || !res.Changed || tc.reg.Count(file) != tc.count {
				t.Fatalf("install: %+v, %v; count %d", res, err, tc.reg.Count(file))
			}
			saved, err := os.ReadFile(target + ".agent-notifier-backup")
			if err != nil || string(saved) != tc.before {
				t.Fatalf("backup: %q, %v", saved, err)
			}
			got, _ := os.ReadFile(target)
			if !bytes.Contains(got, []byte("\n\t\"")) {
				t.Errorf("indentation lost: %s", got)
			}
			if res, err := tc.reg.Apply(file, bin); err != nil || res.Changed {
				t.Fatalf("reinstall: %+v, %v", res, err)
			}
			if res, err := tc.reg.Apply(file, filepath.Join(t.TempDir(), "agent-notifier")); err != nil || !res.Changed || tc.reg.Count(file) != tc.count {
				t.Fatalf("move: %+v, %v", res, err)
			}
			if res, err := tc.reg.Remove(file); err != nil || !res.Changed || tc.reg.Count(file) != 0 {
				t.Fatalf("remove: %+v, %v", res, err)
			}
			restored, _ := os.ReadFile(target)
			var beforeJSON, afterJSON bytes.Buffer
			if json.Compact(&beforeJSON, []byte(tc.before)) != nil || json.Compact(&afterJSON, restored) != nil || beforeJSON.String() != afterJSON.String() {
				t.Errorf("foreign registrations changed: %s", restored)
			}
			if res, err := tc.reg.Remove(file); err != nil || res.Changed {
				t.Fatalf("remove again: %+v, %v", res, err)
			}
		})
	}
}

func TestAntigravityGroupCollision(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hooks.json")
	initial := []byte(`{"agent-notifier-question":{"UserHook":[]}}`)
	if err := os.WriteFile(file, initial, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := editAntigravity(file, "agent-notifier"); err == nil {
		t.Fatal("accepted foreign group")
	}
	got, _ := os.ReadFile(file)
	if !bytes.Equal(got, initial) {
		t.Fatal("file changed on collision")
	}
	if res, err := AntigravityIntegration().Remove(file); res.Changed || err != nil {
		t.Fatalf("removing wholly foreign config: %+v, %v", res, err)
	}
}

func TestAntigravityWindowsLiteralCommand(t *testing.T) {
	defer func(old string) { goos = old }(goos)
	goos = "windows"
	for _, spec := range antigravityHooks {
		bin := `C:\Users\O'Brien %temp%\Agent Notifier $ tools\agent-notifier.exe`
		group := antigravityGroup(spec, bin)
		h := antigravityHandler(group, spec)
		if h == nil {
			t.Fatal("Windows registration not recognized")
		}
		cmd, _ := h.Vals["command"].(string)
		if args, ok := parseEncodedPowerShellHook(cmd); !ok || args != "antigravity-"+spec.Kind {
			t.Fatalf("wrong passive command for %s", spec.Kind)
		}
		h.Set("command", encodedPowerShellHook(bin, "uninstall"))
		if antigravityHandler(group, spec) != nil {
			t.Fatal("claimed a foreign command")
		}
	}
}

func TestAntigravityPreservesDisabledGroup(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hooks.json")
	if _, err := editAntigravity(file, "agent-notifier"); err != nil {
		t.Fatal(err)
	}
	doc, _ := load(file)
	doc.Vals["agent-notifier-stop"].(*Object).Set("enabled", false)
	if _, err := save(file, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := editAntigravity(file, filepath.Join(t.TempDir(), "agent-notifier")); err != nil {
		t.Fatal(err)
	}
	doc, _ = load(file)
	if doc.Vals["agent-notifier-stop"].(*Object).Vals["enabled"] != false {
		t.Fatal("reinstall enabled a hook the user disabled")
	}
	if _, err := editAntigravity(file, ""); err != nil || countAntigravity(file) != 0 {
		t.Fatalf("remove disabled hook: %v", err)
	}
}
