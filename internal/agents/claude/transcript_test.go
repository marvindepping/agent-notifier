package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func aiTitle(s string) string { return `{"type":"ai-title","aiTitle":"` + s + `","sessionId":"s1"}` }
func customTitle(s string) string {
	return `{"type":"custom-title","customTitle":"` + s + `","sessionId":"s1"}`
}

// bigLine is a user record of about size bytes, as a pasted log or long tool output makes.
func bigLine(size int) string {
	return `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("log line ", size/9) + `"}}`
}

func TestSessionTitle(t *testing.T) {
	cases := []struct {
		name    string
		records []string
		want    string
	}{
		{"no title record", []string{userPrompt, toolUses, toolResult}, ""},
		{"ai title", []string{userPrompt, aiTitle("Login redirect fix"), toolUses}, "Login redirect fix"},
		{"newest ai title", []string{aiTitle("First"), userPrompt, aiTitle("Second")}, "Second"},
		{"rename after ai title", []string{aiTitle("Generated"), customTitle("My name")}, "My name"},
		{"rename before later ai title", []string{customTitle("My name"), userPrompt, aiTitle("Generated later")}, "My name"},
		{"newest rename", []string{customTitle("Old name"), aiTitle("Generated"), customTitle("New name")}, "New name"},
		{"blank rename ignored", []string{customTitle("Kept"), customTitle("   ")}, "Kept"},
		{"blank rename falls back to ai", []string{aiTitle("Generated"), customTitle("")}, "Generated"},
		{"whitespace collapsed", []string{aiTitle(`  Fix \t the\n  login  `)}, "Fix the login"},
		{"other record types with the word", []string{
			`{"type":"user","tag":"ai-title","aiTitle":"Not a title"}`,
			`{"type":"user","message":{"role":"user","content":"set \"type\":\"custom-title\" here"}}`,
		}, ""},
		{"broken json skipped", []string{aiTitle("Good"), `{"type":"ai-title","aiTitle":`}, "Good"},
		{"windows line endings", []string{aiTitle("Generated") + "\r", customTitle("Renamed") + "\r"}, "Renamed"},
	}
	for _, c := range cases {
		if got := SessionTitle(writeTranscript(t, c.records...)); got != c.want {
			t.Errorf("%s: SessionTitle = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSessionTitleCapsLength(t *testing.T) {
	got := SessionTitle(writeTranscript(t, customTitle(strings.Repeat("word ", 40))))
	if utf8.RuneCountInString(got) > titleMax || !strings.HasSuffix(got, "…") {
		t.Errorf("title not capped: %d runes %q", utf8.RuneCountInString(got), got)
	}
}

func TestSessionTitleMissingInput(t *testing.T) {
	if got := SessionTitle(""); got != "" {
		t.Errorf("empty path: %q", got)
	}
	if got := SessionTitle(filepath.Join(t.TempDir(), "missing.jsonl")); got != "" {
		t.Errorf("missing file: %q", got)
	}
	if got := SessionTitle(t.TempDir()); got != "" {
		t.Errorf("directory: %q", got)
	}
}

func TestSessionTitleLongLines(t *testing.T) {
	huge := bigLine(6 << 20)
	path := writeTranscript(t,
		customTitle("Before the big lines"),
		huge,
		aiTitle("Between"),
		huge,
		customTitle("After the big lines"),
		huge,
	)
	if got := SessionTitle(path); got != "After the big lines" {
		t.Errorf("SessionTitle = %q", got)
	}

	// A huge last line without a newline must not hide what came before.
	path = filepath.Join(t.TempDir(), "open-ended.jsonl")
	data := aiTitle("Still found") + "\n" + huge
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := SessionTitle(path); got != "Still found" {
		t.Errorf("open-ended huge line: %q", got)
	}

	// A title record on the last line without a newline is read too.
	path = filepath.Join(t.TempDir(), "no-newline.jsonl")
	if err := os.WriteFile(path, []byte(huge+"\n"+customTitle("Last line")), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := SessionTitle(path); got != "Last line" {
		t.Errorf("unterminated title line: %q", got)
	}
}

func TestSessionTitleLargeFileIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a 60 MB transcript")
	}
	var b strings.Builder
	b.WriteString(aiTitle("Early") + "\n")
	big := bigLine(3 << 20)
	small := userPrompt + "\n" + toolUses + "\n" + toolResult + "\n"
	for b.Len() < 60<<20 {
		b.WriteString(big + "\n")
		for i := 0; i < 200; i++ {
			b.WriteString(small)
		}
	}
	b.WriteString(aiTitle("Late") + "\n")
	path := filepath.Join(t.TempDir(), "large.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got := SessionTitle(path)
	elapsed := time.Since(start)
	if got != "Late" {
		t.Errorf("SessionTitle = %q", got)
	}
	t.Logf("%d MB in %v", b.Len()>>20, elapsed)
	if elapsed > 3*time.Second { // generous bound: the target is well under one second
		t.Errorf("too slow: %v", elapsed)
	}
}
