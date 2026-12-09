package origin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func envOf(m map[string]string) Env { return func(k string) string { return m[k] } }

func TestDetectEditor(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want Editor
	}{
		{map[string]string{"__CFBundleIdentifier": "com.microsoft.VSCode"}, VSCode},
		{map[string]string{"__CFBundleIdentifier": "com.todesktop.230313mzl4w4u92"}, Cursor},
		{map[string]string{"VSCODE_CODE_CACHE_PATH": "/Users/m/Library/Application Support/Code/CachedData/abc"}, VSCode},
		{map[string]string{"VSCODE_CODE_CACHE_PATH": `C:\Users\m\AppData\Roaming\Cursor\CachedData\abc`}, Cursor},
		{map[string]string{"VSCODE_IPC_HOOK": "/home/m/.config/Code - Insiders/1.10-main.sock"}, Insiders},
		{map[string]string{"VSCODE_GIT_ASKPASS_MAIN": "/usr/share/codium/resources/app/extensions/git/dist/askpass-main.js"}, VSCodium},
		{map[string]string{"VSCODE_GIT_ASKPASS_NODE": "/Applications/Windsurf.app/Contents/Frameworks/x"}, Windsurf},
		{map[string]string{"TERM_PROGRAM": "vscode"}, VSCode},
		{map[string]string{"__CFBundleIdentifier": "com.apple.Terminal", "TERM_PROGRAM": "Apple_Terminal"}, ""},
		{map[string]string{"VSCODE_IPC_HOOK": "/Users/m/projects/encode/x.sock"}, ""},
	}
	for _, c := range cases {
		if got := DetectEditor(envOf(c.env)); got != c.want {
			t.Errorf("DetectEditor(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestWindowFolderFrom(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	sub := filepath.Join(app, "packages", "web")
	other := filepath.Join(root, "other")
	for _, d := range []string{sub, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ws := filepath.Join(root, "multi.code-workspace")
	wsBody := "{\n  // comment\n  \"folders\": [{\"path\": \"other\"}]\n}"
	if err := os.WriteFile(ws, []byte(wsBody), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := func(p string) string {
		if runtime.GOOS == "windows" {
			return "file:///" + filepath.ToSlash(p)
		}
		return "file://" + p
	}
	storage := `{"windowsState":{"lastActiveWindow":{"folder":"` + uri(root) + `"},"openedWindows":[` +
		`{"folder":"` + uri(app) + `"},{"folder":"vscode-remote://ssh-remote+box/srv"},` +
		`{"workspaceIdentifier":{"id":"1","configURIPath":"` + uri(ws) + `"}}]}}`

	if got := windowFolderFrom([]byte(storage), sub); got != app {
		t.Errorf("deepest folder: got %q want %q", got, app)
	}
	if got := windowFolderFrom([]byte(storage), filepath.Join(other, "x")); got != ws {
		t.Errorf("workspace window: got %q want %q", got, ws)
	}
	if got := windowFolderFrom([]byte(storage), "/elsewhere"); got != "" {
		t.Errorf("no window: got %q", got)
	}
	if got := windowFolderFrom([]byte(`{broken`), sub); got != "" {
		t.Errorf("broken storage: got %q", got)
	}
}

func TestGrokBuildUsesCursorWindowStorage(t *testing.T) {
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	dir := UserDataDir(GrokBuild)
	if dir == "" || dir != UserDataDir(Cursor) {
		t.Fatalf("Grok window storage %q, Cursor %q", dir, UserDataDir(Cursor))
	}
}

func TestContainsNeedsSeparator(t *testing.T) {
	if contains("/a/app", "/a/app-two") {
		t.Error("sibling with shared prefix must not match")
	}
	if !contains("/a/app", "/a/app") || !contains("/a/app/", "/a/app/x") {
		t.Error("folder itself and children must match")
	}
}

func TestDetectTerminalAndTmux(t *testing.T) {
	env := envOf(map[string]string{
		"__CFBundleIdentifier": "com.googlecode.iterm2",
		"TMUX":                 "/private/tmp/tmux-501/default,123,0",
		"TMUX_PANE":            "%7",
	})
	o := Detect(env, "", nil, "claude", "s1", "/w", false)
	if o.Editor != "" || o.TmuxPane != "%7" || o.TmuxSocket != "/private/tmp/tmux-501/default" {
		t.Errorf("terminal origin: %+v", o)
	}
	if runtime.GOOS == "darwin" && o.TermApp != "com.googlecode.iterm2" {
		t.Errorf("terminal app: %q", o.TermApp)
	}
}

func TestProbeFindsAncestors(t *testing.T) {
	_, list := Probe(os.Getpid())
	if len(list) == 0 || list[0] != os.Getpid() {
		t.Fatalf("Probe ancestors = %v", list)
	}
}

func TestAncestorsOfThisProcess(t *testing.T) {
	list := ancestors(os.Getpid(), 12)
	if len(list) == 0 || list[0] != os.Getpid() {
		t.Fatalf("ancestors = %v", list)
	}
}
