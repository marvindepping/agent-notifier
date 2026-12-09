package focus

import (
	"encoding/base64"
	"testing"
	"unicode/utf16"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

func TestChatURI(t *testing.T) {
	vs, _ := origin.Info(origin.VSCode)
	cur, _ := origin.Info(origin.Cursor)
	cases := []struct {
		o    origin.Origin
		info origin.EditorInfo
		want string
	}{
		{origin.Origin{Agent: "claude", Session: "11111111-2222", Chat: true}, vs, "vscode://anthropic.claude-code/open?session=11111111-2222"},
		{origin.Origin{Agent: "codex", Session: "22222222-2222", Chat: true}, cur, "cursor://openai.chatgpt/local/22222222-2222"},
		{origin.Origin{Agent: "claude", Session: "11111111-2222"}, vs, ""},
		{origin.Origin{Agent: "other", Session: "x", Chat: true}, vs, ""},
	}
	for _, c := range cases {
		if got := ChatURI(c.o, c.info); got != c.want {
			t.Errorf("ChatURI(%+v) = %q, want %q", c.o, got, c.want)
		}
	}
}

func TestEncodePS(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(EncodePS("Größe ✅"))
	if err != nil || len(raw)%2 != 0 {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	if got := string(utf16.Decode(units)); got != "Größe ✅" {
		t.Fatalf("round trip: %q", got)
	}
}
