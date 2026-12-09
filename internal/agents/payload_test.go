package agents

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPermissionText(t *testing.T) {
	withRule := func(p Payload, rules ...string) Payload {
		p.PermissionSuggestion = make([]struct {
			Rules []struct {
				RuleContent string `json:"ruleContent"`
			} `json:"rules"`
		}, 1)
		for _, r := range rules {
			p.PermissionSuggestion[0].Rules = append(p.PermissionSuggestion[0].Rules, struct {
				RuleContent string `json:"ruleContent"`
			}{r})
		}
		return p
	}
	payload := func(tool, input string) Payload {
		return Payload{ToolName: tool, ToolInput: json.RawMessage(input)}
	}
	cases := []struct {
		name string
		p    Payload
		want string
	}{
		{"command string", payload("Bash", `{"command":"npm   run\ttest","description":"Run tests"}`), "Bash: npm run test"},
		{"command array", payload("shell", `{"command":["bash","-lc","go  test ./..."]}`), "shell: bash -lc go test ./..."},
		{"input as json string", payload("shell", `"{\"command\":[\"git\",\"status\"]}"`), "shell: git status"},
		{"file path", payload("Edit", `{"file_path":"/w/app/main.go","old_string":"a"}`), "Edit: /w/app/main.go"},
		{"blank command falls through", payload("Edit", `{"command":"  ","file_path":"/a.go"}`), "Edit: /a.go"},
		{"path", payload("Glob", `{"path":"/w/app","pattern":"**/*.go"}`), "Glob: /w/app"},
		{"url before pattern", payload("WebFetch", `{"pattern":"x","url":"https://example.com"}`), "WebFetch: https://example.com"},
		{"pattern", payload("Grep", `{"pattern":"func main"}`), "Grep: func main"},
		{"query", payload("WebSearch", `{"query":"go  bufio"}`), "WebSearch: go bufio"},
		{"non-string value ignored", payload("Read", `{"file_path":5,"path":"/x"}`), "Read: /x"},
		{"suggested rule", withRule(payload("mcp__db__query", `{}`), "", "db:read"), "mcp__db__query: db:read"},
		{"command beats rule", withRule(payload("Bash", `{"command":"ls"}`), "ls:*"), "Bash: ls"},
		{"no target", payload("WebSearch", `{}`), "Wants to use WebSearch."},
		{"no input", Payload{ToolName: "Task"}, "Wants to use Task."},
		{"neither", Payload{}, ""},
		{"blank tool, no target", payload("  ", `{}`), ""},
		{"target without tool", payload("", `{"command":"make"}`), "make"},
	}
	for _, c := range cases {
		if got := c.p.PermissionText(); got != c.want {
			t.Errorf("%s: PermissionText() = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPermissionTextCapsTarget(t *testing.T) {
	p := Payload{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"` + strings.Repeat("echo hello && ", 30) + `"}`)}
	got := p.PermissionText()
	target := strings.TrimPrefix(got, "Bash: ")
	if target == got || utf8.RuneCountInString(target) > 120 || !strings.HasSuffix(target, "…") {
		t.Errorf("target not capped at 120 runes: %d %q", utf8.RuneCountInString(target), got)
	}
}
