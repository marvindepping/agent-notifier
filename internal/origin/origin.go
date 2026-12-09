// Package origin works out where an agent session lives (an editor chat, an editor's
// terminal, or a terminal app) so that a click on its banner can return there.
package origin

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Editor is a VS Code-family editor. Only these values are ever acted on.
type Editor string

const (
	VSCode    Editor = "vscode"
	Insiders  Editor = "vscode-insiders"
	Cursor    Editor = "cursor"
	GrokBuild Editor = "grok-build"
	Windsurf  Editor = "windsurf"
	VSCodium  Editor = "vscodium"
)

// EditorInfo is the fixed, local knowledge about an editor: never taken from click data.
type EditorInfo struct {
	// DataDir is the editor's user-data folder name.
	DataDir string
	// Scheme is its URL scheme for extension links.
	Scheme string
	// CLI is its command-line launcher.
	CLI string
	// BundleID and MacApp identify it on macOS; WinExe is its executable on Windows.
	BundleID string
	MacApp   string
	WinDirs  []string
	WinExe   string
}

var editors = map[Editor]EditorInfo{
	VSCode: {DataDir: "Code", Scheme: "vscode", CLI: "code", BundleID: "com.microsoft.VSCode",
		MacApp: "Visual Studio Code.app", WinDirs: []string{"Microsoft VS Code"}, WinExe: "Code.exe"},
	Insiders: {DataDir: "Code - Insiders", Scheme: "vscode-insiders", CLI: "code-insiders", BundleID: "com.microsoft.VSCodeInsiders",
		MacApp: "Visual Studio Code - Insiders.app", WinDirs: []string{"Microsoft VS Code Insiders"}, WinExe: "Code - Insiders.exe"},
	Cursor: {DataDir: "Cursor", Scheme: "cursor", CLI: "cursor", BundleID: "com.todesktop.230313mzl4w4u92",
		MacApp: "Cursor.app", WinDirs: []string{"cursor", "Cursor"}, WinExe: "Cursor.exe"},
	Windsurf: {DataDir: "Windsurf", Scheme: "windsurf", CLI: "windsurf", BundleID: "com.exafunction.windsurf",
		MacApp: "Windsurf.app", WinDirs: []string{"Windsurf"}, WinExe: "Windsurf.exe"},
	VSCodium: {DataDir: "VSCodium", Scheme: "vscodium", CLI: "codium", BundleID: "com.vscodium",
		MacApp: "VSCodium.app", WinDirs: []string{"VSCodium"}, WinExe: "VSCodium.exe"},
}

// Info returns the editor's fixed data; ok is false for anything not in the list.
func Info(e Editor) (EditorInfo, bool) {
	if e == GrokBuild {
		// The renamed Agents Window keeps Cursor's bundle ID, Windows binary,
		// launcher and data directory. New macOS installs use this bundle name.
		info := editors[Cursor]
		info.MacApp = "Grok Build.app"
		return info, true
	}
	info, ok := editors[e]
	return info, ok
}

// Origin is where a session lives. It travels inside signed click data, so every field is
// validated again before use (see package click).
type Origin struct {
	Agent   string `json:"a"`
	Session string `json:"s"`
	Cwd     string `json:"c,omitempty"`
	// Editor is set when the session runs inside an editor, as a chat or in its terminal.
	Editor Editor `json:"e,omitempty"`
	// Chat is set when the session is the editor extension's chat, which a link reopens.
	Chat bool `json:"h,omitempty"`
	// Window is the editor window's folder or workspace file that contains the session.
	Window string `json:"w,omitempty"`
	// TermApp is the macOS bundle id of the terminal app that runs a CLI session.
	TermApp string `json:"t,omitempty"`
	// TTY is the session's terminal device (macOS/Linux).
	TTY string `json:"y,omitempty"`
	// TmuxPane and TmuxSocket locate the session inside tmux.
	TmuxPane   string `json:"x,omitempty"`
	TmuxSocket string `json:"k,omitempty"`
	// Ancestors are the agent's ancestor process ids, for raising the terminal window
	// on Windows and Linux/X11.
	Ancestors []int `json:"p,omitempty"`
}

// Env reads an environment variable; tests pass a map.
type Env func(string) string

// Probe reads the terminal and the ancestor processes of pid. The hook calls it while the
// agent still runs; the worker that uses the result runs detached.
func Probe(pid int) (tty string, list []int) {
	list = ancestors(pid, 12)
	for _, p := range list {
		if t := ttyOf(p); t != "" {
			return t, list
		}
	}
	return "", list
}

// Detect builds the origin of a session from the hook's environment and what Probe found.
// chat tells whether the agent reports an editor chat session.
func Detect(env Env, tty string, ancestors []int, agent, session, cwd string, chat bool) Origin {
	o := Origin{Agent: agent, Session: session, Cwd: cwd, TTY: tty, Ancestors: ancestors}
	o.Editor = DetectEditor(env)
	if o.Editor != "" {
		o.Chat = chat
		o.Window = WindowFolder(o.Editor, cwd)
	} else if runtime.GOOS == "darwin" {
		o.TermApp = validBundleID(env("__CFBundleIdentifier"))
	}
	if tmux := env("TMUX"); tmux != "" && env("TMUX_PANE") != "" {
		o.TmuxSocket = strings.SplitN(tmux, ",", 2)[0]
		o.TmuxPane = env("TMUX_PANE")
	}
	return o
}

var bundleIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{2,200}$`)

// ValidBundleID reports whether id looks like a macOS bundle identifier.
func ValidBundleID(id string) bool { return bundleIDPattern.MatchString(id) }

func validBundleID(id string) string {
	if ValidBundleID(id) {
		return id
	}
	return ""
}

// DetectEditor recognises the VS Code-family editor a hook runs under. The editor's own
// variables are checked first; TERM_PROGRAM=vscode alone (shared by forks) means VS Code.
func DetectEditor(env Env) Editor {
	if id := env("__CFBundleIdentifier"); id != "" {
		for e, info := range editors {
			if info.BundleID == id {
				return e
			}
		}
	}
	for _, key := range []string{"VSCODE_CODE_CACHE_PATH", "VSCODE_IPC_HOOK", "VSCODE_IPC_HOOK_CLI", "VSCODE_GIT_ASKPASS_MAIN", "VSCODE_GIT_ASKPASS_NODE"} {
		if e := editorFromPath(env(key)); e != "" {
			return e
		}
	}
	if env("TERM_PROGRAM") == "vscode" {
		return VSCode
	}
	return ""
}

// editorFromPath finds an editor's data or install folder name among a path's elements.
func editorFromPath(path string) Editor {
	if path == "" {
		return ""
	}
	parts := strings.FieldsFunc(strings.ToLower(path), func(r rune) bool { return r == '/' || r == '\\' })
	has := func(names ...string) bool {
		for _, p := range parts {
			for _, n := range names {
				if p == n {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("code - insiders", "visual studio code - insiders.app", "microsoft vs code insiders", "code-insiders"):
		return Insiders
	case has("cursor", "cursor.app"):
		return Cursor
	case has("windsurf", "windsurf.app"):
		return Windsurf
	case has("vscodium", "vscodium.app", "codium"):
		return VSCodium
	case has("code", "visual studio code.app", "microsoft vs code"):
		return VSCode
	}
	return ""
}

// UserDataDir is the editor's user-data folder on this system.
func UserDataDir(e Editor) string {
	info, ok := Info(e)
	if !ok {
		return ""
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", info.DataDir)
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), info.DataDir)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, info.DataDir)
}

// WindowFolder is the open editor window that contains cwd: its folder, or the workspace
// file of a multi-root window. The deepest match wins; "" when no open window has it.
func WindowFolder(e Editor, cwd string) string {
	data, err := os.ReadFile(filepath.Join(UserDataDir(e), "User", "globalStorage", "storage.json"))
	if err != nil || cwd == "" {
		return ""
	}
	return windowFolderFrom(data, cwd)
}

type windowState struct {
	Folder    string `json:"folder"`
	Workspace *struct {
		ConfigURIPath string `json:"configURIPath"`
	} `json:"workspaceIdentifier"`
}

func windowFolderFrom(storage []byte, cwd string) string {
	var s struct {
		WindowsState struct {
			LastActive *windowState  `json:"lastActiveWindow"`
			Opened     []windowState `json:"openedWindows"`
		} `json:"windowsState"`
	}
	if json.Unmarshal(storage, &s) != nil {
		return ""
	}
	windows := s.WindowsState.Opened
	if s.WindowsState.LastActive != nil {
		windows = append(windows, *s.WindowsState.LastActive)
	}
	best, bestDepth := "", -1
	consider := func(target, folder string) {
		if folder != "" && contains(folder, cwd) && len(folder) > bestDepth {
			best, bestDepth = target, len(folder)
		}
	}
	for _, w := range windows {
		if path := fileURIPath(w.Folder); path != "" {
			consider(path, path)
		}
		if w.Workspace != nil {
			file := fileURIPath(w.Workspace.ConfigURIPath)
			for _, folder := range workspaceFolders(file) {
				consider(file, folder)
			}
		}
	}
	return best
}

// fileURIPath turns a file:// URI into a local path; other schemes (remote windows) yield "".
func fileURIPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	path := u.Path
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/")
	}
	return filepath.Clean(filepath.FromSlash(path))
}

var jsonComment = regexp.MustCompile(`(?m)^\s*//.*$`)

// workspaceFolders reads the folders of a .code-workspace file (JSON with comments).
func workspaceFolders(file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var ws struct {
		Folders []struct {
			Path string `json:"path"`
		} `json:"folders"`
	}
	if json.Unmarshal(jsonComment.ReplaceAll(data, nil), &ws) != nil {
		return nil
	}
	var out []string
	for _, f := range ws.Folders {
		path := filepath.FromSlash(f.Path)
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(file), path)
		}
		out = append(out, filepath.Clean(path))
	}
	return out
}

// contains reports whether path is folder or lies inside it.
func contains(folder, path string) bool {
	folder, path = filepath.Clean(folder), filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		folder, path = strings.ToLower(folder), strings.ToLower(path)
	}
	return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, string(filepath.Separator))+string(filepath.Separator))
}
