package notify

import (
	"strings"
	"testing"
)

func TestToastXMLEscapesAndLinks(t *testing.T) {
	n := Note{ID: "claude:s1", Title: `[Claude] ✅ a <b> & "c"`, Body: "x < y", Sound: "default", Click: "abc.def"}
	got := ToastXML(n, true)
	for _, want := range []string{
		`launch="agent-notifier://click?d=abc.def"`,
		`<text>[Claude] ✅ a &lt;b&gt; &amp; &#34;c&#34;</text>`,
		`<text>x &lt; y</text>`,
		`ms-winsoundevent:Notification.Default`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if plain := ToastXML(n, false); strings.Contains(plain, "launch=") {
		t.Error("toast without click has a launch link")
	}
	if silent := ToastXML(Note{Title: "t", Body: "b"}, false); !strings.Contains(silent, `silent="true"`) {
		t.Error("sound off should be silent")
	}
	if r := ToastXML(Note{Title: "t", Body: "b", Sound: "Reminder"}, false); !strings.Contains(r, "Notification.Reminder") {
		t.Error("named Windows sound missing")
	}
	if bad := ToastXML(Note{Title: "t", Body: "b", Sound: `x"/><evil`}, false); !strings.Contains(bad, "Notification.Default") {
		t.Error("an invalid sound name must fall back to Default")
	}
}

func TestToastTagIsShortAndStable(t *testing.T) {
	a, b := toastTag("claude:11111111-2222-4333-8444-555555555555"), toastTag("claude:11111111-2222-4333-8444-555555555555")
	if a != b || len(a) != 16 || toastTag("codex:x") == a {
		t.Fatalf("tags: %q %q", a, b)
	}
}

func TestToastScriptCarriesNoRawText(t *testing.T) {
	script := ToastScript(Note{ID: "x", Title: "it's", Body: "'; Remove-Item C:\\ -Recurse; '"}, true)
	if !strings.Contains(script, "CreateToastNotifier('agent-notifier')") || !strings.Contains(script, "$toast.Group = 'agent-notifier'") {
		t.Fatal("toast sender does not match the registered Agent Notifier identity")
	}
	if strings.Contains(script, "Remove-Item") || strings.Contains(script, "it's") {
		t.Fatal("notification text must only travel base64-encoded")
	}
}
