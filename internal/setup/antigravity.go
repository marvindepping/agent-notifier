package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var antigravityHooks = []Hook{
	{Event: "Stop", Kind: "stop"},
	{Event: "PreToolUse", Kind: "question", Matcher: "^ask_question$"},
}

func antigravityCommand(bin, kind string) string {
	args := "antigravity-" + kind
	if goos == "windows" {
		return windowsCommand(bin, args)
	}
	return QuoteBin(bin) + " " + args
}

func AntigravityIntegration() Integration {
	home, _ := os.UserHomeDir()
	gemini := filepath.Join(home, ".gemini")
	return Integration{Agent: "antigravity", File: filepath.Join(gemini, "config", "hooks.json"),
		DetectDirs: []string{filepath.Join(gemini, "antigravity-cli"), filepath.Join(gemini, "antigravity"), filepath.Join(gemini, "antigravity-ide")}, Apply: editAntigravity,
		Remove: func(file string) (Result, error) { return editAntigravity(file, "") }, Count: countAntigravity}
}

// Antigravity groups hooks under names chosen by the user. We create separate
// named groups so each entry we own can be recognized and removed independently.
func antigravityGroup(h Hook, bin string) *Object {
	handler := NewObject()
	handler.Set("type", "command")
	handler.Set("command", antigravityCommand(bin, h.Kind))
	entry := handler
	if h.Matcher != "" {
		entry = NewObject()
		entry.Set("matcher", h.Matcher)
		entry.Set("hooks", []any{handler})
	}
	group := NewObject()
	group.Set(h.Event, []any{entry})
	return group
}

// antigravityHandler returns only an entry with our complete generated shape.
// The user's enabled flag and the order of the JSON keys may differ.
func antigravityHandler(v any, h Hook) *Object {
	group, ok := v.(*Object)
	if !ok {
		return nil
	}
	if _, hasEnabled := group.Get("enabled"); hasEnabled {
		if _, ok := group.Vals["enabled"].(bool); !ok || len(group.Keys) != 2 {
			return nil
		}
	} else if len(group.Keys) != 1 {
		return nil
	}
	list, _ := group.Vals[h.Event].([]any)
	if len(list) != 1 {
		return nil
	}
	entry, ok := list[0].(*Object)
	if !ok {
		return nil
	}
	if h.Matcher != "" {
		handlers, _ := entry.Vals["hooks"].([]any)
		if len(handlers) != 1 || entry.Vals["matcher"] != h.Matcher || len(entry.Keys) != 2 {
			return nil
		}
		if entry, ok = handlers[0].(*Object); !ok {
			return nil
		}
	}
	if entry.Vals["type"] != "command" || len(entry.Keys) != 2 {
		return nil
	}
	command, _ := entry.Vals["command"].(string)
	if goos == "windows" {
		if args, ok := parseEncodedPowerShellHook(command); ok {
			if args == "antigravity-"+h.Kind {
				return entry
			}
			return nil
		}
	}
	word, ok := strings.CutSuffix(command, " antigravity-"+h.Kind)
	if !ok {
		return nil
	}
	bin, ok := shellWord(word)
	if !ok || (baseName(bin) != "agent-notifier" && !strings.EqualFold(baseName(bin), "agent-notifier.exe")) {
		return nil
	}
	return entry
}

func countAntigravity(file string) int {
	doc, err := load(file)
	if err != nil {
		return 0
	}
	count := 0
	for _, h := range antigravityHooks {
		if antigravityHandler(doc.Vals["agent-notifier-"+h.Kind], h) != nil {
			count++
		}
	}
	return count
}

func editAntigravity(file, bin string) (Result, error) {
	res := Result{File: file}
	doc, err := load(file)
	if err != nil {
		return res, err
	}
	changed := false
	for _, h := range antigravityHooks {
		name := "agent-notifier-" + h.Kind
		old, exists := doc.Get(name)
		handler := antigravityHandler(old, h)
		if exists && handler == nil {
			if bin != "" {
				return res, fmt.Errorf("%s: group %q already exists and differs from Agent Notifier's hook", file, name)
			}
			continue
		}
		if bin != "" {
			if handler == nil {
				doc.Set(name, antigravityGroup(h, bin))
			} else {
				handler.Set("command", antigravityCommand(bin, h.Kind))
			}
			changed = true
		} else if exists {
			doc.Delete(name)
			changed = true
		}
	}
	if !changed {
		return res, nil
	}
	return save(file, doc)
}
