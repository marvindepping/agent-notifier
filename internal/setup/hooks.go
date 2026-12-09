// Package setup installs and removes agent hooks and the system notification integration.
package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/config"
)

// Hook is one entry Agent Notifier owns in an agent's hook settings.
type Hook struct {
	Event   string
	Matcher string
	Kind    string // done, question or permission
}

// ClaudeHooks and CodexHooks are the entries per agent. They are appended after existing
// entries and never change between releases: Codex trusts each hook by its position and content.
var (
	ClaudeHooks = []Hook{
		{Event: "Stop", Kind: "done"},
		{Event: "PreToolUse", Matcher: "AskUserQuestion", Kind: "question"},
		{Event: "PermissionRequest", Kind: "permission"},
		{Event: "UserPromptSubmit", Kind: "start"},
	}
	CodexHooks = []Hook{
		{Event: "Stop", Kind: "done"},
		{Event: "PreToolUse", Matcher: "^request_user_input(_async)?$", Kind: "question"},
		{Event: "PermissionRequest", Kind: "permission"},
		{Event: "UserPromptSubmit", Kind: "start"},
	}
)

// goos is runtime.GOOS; tests set it to check another system's quoting.
var goos = runtime.GOOS

var hookTail = regexp.MustCompile(`\shook\s+(claude|codex|grok)\s+(done|question|permission|start|window-done|window-start)\s*$`)

// ParseOurs reports whether command is Agent Notifier's hook command "<binary> hook <agent> <kind>"
// and returns its agent and kind. The binary must be one shell word, quoted or not, whose
// file name is agent-notifier, so a foreign command that merely mentions agent-notifier never counts.
func ParseOurs(command string) (agent, kind string, ok bool) {
	if goos == "windows" {
		if args, valid := parseEncodedPowerShellHook(command); valid {
			parts := strings.Split(args, " ")
			if len(parts) == 3 && parts[0] == "hook" && (parts[1] == "claude" || parts[1] == "codex" || parts[1] == "grok") {
				switch parts[2] {
				case "done", "start", "permission", "question":
					return parts[1], parts[2], true
				}
			}
			return "", "", false
		}
	}
	m := hookTail.FindStringSubmatchIndex(command)
	if m == nil {
		return "", "", false
	}
	word, ok := shellWord(strings.TrimSpace(command[:m[0]]))
	if !ok {
		return "", "", false
	}
	name := baseName(word)
	if name != "agent-notifier" && !strings.EqualFold(name, "agent-notifier.exe") {
		return "", "", false
	}
	agent, kind = command[m[2]:m[3]], command[m[4]:m[5]]
	if strings.HasPrefix(kind, "window-") && agent != "grok" {
		return "", "", false
	}
	return agent, kind, true
}

// IsOurs reports whether a hook command belongs to Agent Notifier.
func IsOurs(command string) bool {
	_, _, ok := ParseOurs(command)
	return ok
}

// shellWord unquotes s if it is exactly one shell word as the agent's shell reads it, and
// reports false for anything else (unquoted spaces, operators, substitutions, comments).
// Unix shells: '...' is literal, "..." may not contain $ ` or \, a backslash escapes one
// character. Windows (cmd, PowerShell): only "..." quotes, and ' $ ` are ordinary characters.
func shellWord(s string) (string, bool) {
	if s == "" || s[0] == '#' {
		return "", false
	}
	windows := goos == "windows"
	operators := " \t\r\n;&|<>()`$"
	if windows {
		operators = " \t\r\n&|<>^"
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' && !windows:
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return "", false
			}
			b.WriteString(s[i+1 : i+1+j])
			i += j + 1
		case c == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				return "", false
			}
			inner := s[i+1 : i+1+j]
			if !windows && strings.ContainsAny(inner, "$`\\") {
				return "", false
			}
			if strings.ContainsAny(inner, "\r\n") {
				return "", false
			}
			b.WriteString(inner)
			i += j + 1
		case c == '\\' && !windows:
			if i+1 >= len(s) || s[i+1] == '\n' || s[i+1] == '\r' {
				return "", false
			}
			b.WriteByte(s[i+1])
			i++
		case strings.IndexByte(operators, c) >= 0:
			return "", false
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

// baseName is the last element of a path in this system's separators.
func baseName(path string) string {
	seps := "/"
	if goos == "windows" {
		seps = `/\`
	}
	return path[strings.LastIndexAny(path, seps)+1:]
}

// Command is the hook command for an agent and kind.
func Command(bin, agent, kind string) string {
	if goos == "windows" {
		return windowsCommand(bin, "hook "+agent+" "+kind)
	}
	if agent == "grok" && !strings.HasPrefix(kind, "window-") {
		return grokTerminalCommand(bin, kind)
	}
	return QuoteBin(bin) + " hook " + agent + " " + kind
}

// QuoteBin quotes the binary path exactly when the agent's shell would not read it back as
// that one word: single quotes on macOS and Linux (every character literal), double quotes
// with forward slashes on Windows.
func QuoteBin(bin string) string {
	if goos == "windows" {
		bin = filepath.ToSlash(bin)
		if word, ok := shellWord(bin); ok && word == bin {
			return bin
		}
		return `"` + bin + `"`
	}
	if word, ok := shellWord(bin); ok && word == bin && !strings.ContainsAny(bin, "*?[]{}") {
		return bin
	}
	return "'" + strings.ReplaceAll(bin, "'", `'\''`) + "'"
}

// Result describes what ApplyHooks or RemoveHooks changed in one file.
type Result struct {
	File    string
	Changed bool
	// Shifted lists events where foreign entries followed ours: removing ours moves them,
	// and Codex then asks to trust them again.
	Shifted []string
}

// ApplyHooks adds or updates Agent Notifier's entries under "hooks" in Claude Code's settings.json
// or Codex's hooks.json.
func ApplyHooks(file, agent, bin string, hooks []Hook) (Result, error) {
	doc, err := load(file)
	if err != nil {
		return Result{File: file}, err
	}
	if v, ok := doc.Vals["hooks"]; ok {
		if _, isObject := v.(*Object); !isObject {
			return Result{File: file}, fmt.Errorf("%s: hooks is not an object; fix it by hand first", file)
		}
	}
	table := hooksTable(doc)
	for _, h := range hooks {
		if v, ok := table.Vals[h.Event]; ok {
			if _, isList := v.([]any); !isList {
				return Result{File: file}, fmt.Errorf("%s: hooks.%s is not a list; fix it by hand first", file, h.Event)
			}
		}
		list, _ := table.Vals[h.Event].([]any)
		// An entry of ours inside someone else's group (a hand edit) would be duplicated, and
		// a second group of ours for the same kind is dropped.
		var cleaned []any
		seen := false
		for _, item := range list {
			g, ok := item.(*Object)
			if !ok {
				cleaned = append(cleaned, item)
				continue
			}
			if groupIsOurs(g, agent, h.Kind) {
				if seen {
					continue
				}
				seen = true
			} else if before := len(entries(g)); before > 0 {
				stripKind(g, agent, h.Kind)
				if len(entries(g)) == 0 {
					continue
				}
			}
			cleaned = append(cleaned, g)
		}
		list = cleaned
		cmd := Command(bin, agent, h.Kind)
		entry := NewObject()
		entry.Set("type", "command")
		entry.Set("command", cmd)
		entry.Set("timeout", 10)
		group := NewObject()
		if h.Matcher != "" {
			group.Set("matcher", h.Matcher)
		}
		group.Set("hooks", []any{entry})

		replaced := false
		for i, item := range list {
			if g, ok := item.(*Object); ok && groupIsOurs(g, agent, h.Kind) {
				list[i] = group // in place: the position, and with it Codex's trust key, stays
				replaced = true
				break
			}
		}
		if !replaced {
			list = append(list, group)
		}
		table.Set(h.Event, list)
	}
	return save(file, doc)
}

// RemoveHooks deletes every Agent Notifier entry from a hooks file.
func RemoveHooks(file string) (Result, error) {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return Result{File: file}, nil
	}
	doc, err := load(file)
	if err != nil {
		return Result{File: file}, err
	}
	table, ok := doc.Vals["hooks"].(*Object)
	if !ok {
		return Result{File: file}, nil
	}
	var shifted []string
	removed := false
	for _, event := range append([]string(nil), table.Keys...) {
		list, ok := table.Vals[event].([]any)
		if !ok {
			continue
		}
		var kept []any
		sawOurs := false
		for _, item := range list {
			g, ok := item.(*Object)
			if !ok {
				kept = append(kept, item)
				continue
			}
			before := len(entries(g))
			if stripOurs(g) {
				sawOurs, removed = true, true
				continue
			}
			if len(entries(g)) != before {
				removed, sawOurs = true, true
			}
			if sawOurs {
				shifted = appendOnce(shifted, event)
			}
			kept = append(kept, g)
		}
		if !sawOurs {
			continue
		}
		if len(kept) == 0 {
			table.Delete(event)
		} else {
			table.Set(event, kept)
		}
	}
	if !removed {
		return Result{File: file}, nil
	}
	if len(table.Keys) == 0 {
		doc.Delete("hooks")
	}
	res, err := save(file, doc)
	res.Shifted = shifted
	return res, err
}

func entries(g *Object) []any {
	hs, _ := g.Vals["hooks"].([]any)
	return hs
}

// stripKind removes Agent Notifier's entry for one agent and kind from a group.
func stripKind(g *Object, agent, kind string) {
	hs, ok := g.Vals["hooks"].([]any)
	if !ok {
		return
	}
	var kept []any
	for _, item := range hs {
		if h, ok := item.(*Object); ok {
			cmd, _ := h.Vals["command"].(string)
			if a, k, ok := ParseOurs(cmd); ok && a == agent && k == kind {
				continue
			}
		}
		kept = append(kept, item)
	}
	if len(kept) != len(hs) {
		g.Set("hooks", kept)
	}
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// groupIsOurs reports a group made only of Agent Notifier's entry for this agent and kind.
func groupIsOurs(g *Object, agent, kind string) bool {
	hs, _ := g.Vals["hooks"].([]any)
	if len(hs) != 1 {
		return false
	}
	h, ok := hs[0].(*Object)
	if !ok {
		return false
	}
	cmd, _ := h.Vals["command"].(string)
	a, k, ok := ParseOurs(cmd)
	return ok && a == agent && k == kind
}

// stripOurs removes Agent Notifier entries from a group and reports whether nothing else is left.
func stripOurs(g *Object) bool {
	hs, ok := g.Vals["hooks"].([]any)
	if !ok {
		return false
	}
	var kept []any
	for _, item := range hs {
		h, ok := item.(*Object)
		if ok {
			if cmd, _ := h.Vals["command"].(string); IsOurs(cmd) {
				continue
			}
		}
		kept = append(kept, item)
	}
	if len(kept) == len(hs) {
		return false
	}
	if len(kept) == 0 {
		return true
	}
	g.Set("hooks", kept)
	return false
}

func load(file string) (*Object, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return NewObject(), nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return NewObject(), nil
	}
	v, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", file, err)
	}
	obj, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("%s does not hold a JSON object", file)
	}
	return obj, nil
}

func hooksTable(doc *Object) *Object {
	if t, ok := doc.Vals["hooks"].(*Object); ok {
		return t
	}
	t := NewObject()
	doc.Set("hooks", t)
	return t
}

// save writes the document when it changed, keeping one backup of the previous version.
// A symlinked settings file (dotfiles) is written through to its target, in the file's own
// indentation.
func save(file string, doc *Object) (Result, error) {
	res := Result{File: file}
	if target, err := filepath.EvalSymlinks(file); err == nil {
		file = target
	} else if info, lerr := os.Lstat(file); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		// A dangling link (dotfiles not yet created): write the file it points to.
		if dest, rerr := os.Readlink(file); rerr == nil {
			if !filepath.IsAbs(dest) {
				dest = filepath.Join(filepath.Dir(file), dest)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return res, err
			}
			file = dest
		}
	}
	old, err := os.ReadFile(file)
	data := EncodeIndent(doc, detectIndent(old))
	if err == nil && string(old) == string(data) {
		return res, nil
	}
	if err == nil {
		if err := config.WriteFileAtomic(file+".agent-notifier-backup", old, 0o600); err != nil {
			return res, err
		}
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		mode = info.Mode().Perm()
	}
	if err := config.WriteFileAtomic(file, data, mode); err != nil {
		return res, err
	}
	res.Changed = true
	return res, nil
}

// CountOurs counts Agent Notifier's hook entries in a file.
func CountOurs(file string) int {
	doc, err := load(file)
	if err != nil {
		return 0
	}
	table, ok := doc.Vals["hooks"].(*Object)
	if !ok {
		return 0
	}
	n := 0
	for _, event := range table.Keys {
		list, _ := table.Vals[event].([]any)
		for _, item := range list {
			g, ok := item.(*Object)
			if !ok {
				continue
			}
			hs, _ := g.Vals["hooks"].([]any)
			for _, h := range hs {
				if ho, ok := h.(*Object); ok {
					if cmd, _ := ho.Vals["command"].(string); IsOurs(cmd) {
						n++
					}
				}
			}
		}
	}
	return n
}
