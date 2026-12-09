package event

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTitle(t *testing.T) {
	cases := []struct {
		e    Event
		want string
	}{
		{Event{Agent: Claude, Kind: Done, Chat: "Fix login", Cwd: "/x/app"}, "[Claude] ✅ Fix login"},
		{Event{Agent: Codex, Kind: Question, Cwd: "/home/ana/shop"}, "[Codex] ❓ shop"},
		{Event{Agent: Codex, Kind: Permission, Cwd: `C:\work\shop\`}, "[Codex] ❗ shop"},
		{Event{Agent: Claude, Kind: Done}, "[Claude] ✅ Agent Notifier"},
	}
	for _, c := range cases {
		if got := c.e.Title(); got != c.want {
			t.Errorf("Title() = %q, want %q", got, c.want)
		}
	}
}

func TestBodyFallback(t *testing.T) {
	e := Event{Agent: Codex, Kind: Done, Message: "  "}
	if got := e.Body(); got != "Codex has finished the task." {
		t.Errorf("Body() = %q", got)
	}
}

func TestProse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"## Result\n\n- **Invoices** for November are sorted.\n- Open: `receipt 14` is missing\n\nSee [overview](/tmp/x.md).",
			"Result. Invoices for November are sorted. Open: receipt 14 is missing. See overview."},
		{"1. first\n2) second", "first. second"},
		{"> quoted line\ntext", "quoted line. text"},
		{"| a | b |\n|---|:---:|\n| 1 | 2 |", "a b. 1 2"},
		{"```go\nfmt.Println()\n```\ndone", "fmt.Println(). done"},
		{"![img](x.png) and __bold__", "img and bold"},
		{"Issue #94 stays", "Issue #94 stays"},
		{"See [the docs][1].\n\n[1]: https://example.com/docs", "See the docs."},
		{"Open <https://example.com/x> now", "Open https://example.com/x now"},
		{"<details><summary>Log</summary>ok</details>", "Log ok"},
		{"line one<br/>line two", "line one line two"},
		{"Returns `Result<Config>`; run `git checkout <branch>`", "Returns Result<Config>; run git checkout <branch>"},
		{"if a <b and c> d", "if a <b and c> d"},
		{`see <a href="https://x.y">docs</a>`, "see docs"},
		{"Option<Span> and Vec<Summary>", "Option<Span> and Vec<Summary>"},
		{"fn map<U>() -> Option<U>", "fn map<U>() -> Option<U>"},
		{"run `agent-notifier pair <code>` now", "run agent-notifier pair <code> now"},
		{"use `<br/>` for breaks", "use <br/> for breaks"},
		{"<details open>x</details>", "x"},
		{`<p data-v2="x">y</p>`, "y"},
		{"a<!-- note -->b", "a b"},
		{"H<sub>2</sub>O", "H2O"},
		{`costs \$5`, "costs $5"},
		{"~~old~~ new", "old new"},
		{"- [ ] write tests\n- [x] build", "write tests. build"},
		{"Title\n=====\nBody", "Title. Body"},
		{"> > nested quote", "nested quote"},
		{`5 \* 3 is not \*bold\*`, "5 * 3 is not *bold*"},
		{"", ""},
	}
	for _, c := range cases {
		if got := Prose(c.in); got != c.want {
			t.Errorf("Prose(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTruncateIsRuneSafe(t *testing.T) {
	long := strings.Repeat("Größe äöü ", 80)
	got := Truncate(long, BodyMax)
	if utf8.RuneCountInString(got) > BodyMax || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("bad truncation: %d runes, valid=%v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
	if Truncate("short", BodyMax) != "short" {
		t.Fatal("short text changed")
	}
}
