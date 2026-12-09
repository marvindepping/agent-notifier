package focus

import (
	"os"
	"path/filepath"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

func macEditorApps(e origin.Editor, info origin.EditorInfo) []string {
	home, _ := os.UserHomeDir()
	var paths []string
	names := []string{info.MacApp}
	switch e {
	case origin.GrokBuild:
		names = append(names, "Cursor.app")
	case origin.Cursor:
		names = append(names, "Grok Build.app")
	}
	for _, name := range names {
		for _, apps := range []string{"/Applications", filepath.Join(home, "Applications")} {
			paths = append(paths, filepath.Join(apps, name))
		}
	}
	return paths
}

func editorCLI(e origin.Editor, info origin.EditorInfo) string {
	var paths []string
	for _, app := range macEditorApps(e, info) {
		paths = append(paths, filepath.Join(app, "Contents", "Resources", "app", "bin", info.CLI))
	}
	paths = append(paths, knownDirs(info.CLI)...)
	return firstExisting(paths...)
}

func activateEditor(info origin.EditorInfo) {
	// Cursor and Grok Build share a bundle ID. Select the requested installation
	// explicitly when both exist and there is no known project window to focus.
	cursor, _ := origin.Info(origin.Cursor)
	if info.BundleID == cursor.BundleID {
		e := origin.Cursor
		if info.MacApp != cursor.MacApp {
			e = origin.GrokBuild
		}
		for _, path := range macEditorApps(e, info) {
			if dir, err := os.Stat(path); err == nil && dir.IsDir() {
				run("/usr/bin/open", "-a", path)
				return
			}
		}
	}
	run("/usr/bin/open", "-b", info.BundleID)
}

func openURI(uri string) { run("/usr/bin/open", uri) }

// Terminal.app and iTerm2 can select the exact tab by its tty. The tty is passed as an
// argument, never spliced into the script.
const terminalScript = `on run argv
	set want to item 1 of argv
	tell application "Terminal"
		repeat with w in windows
			repeat with t in tabs of w
				if tty of t is want then
					set selected tab of w to t
					set index of w to 1
					activate
					return
				end if
			end repeat
		end repeat
		activate
	end tell
end run`

const itermScript = `on run argv
	set want to item 1 of argv
	tell application "iTerm2"
		repeat with w in windows
			repeat with t in tabs of w
				repeat with s in sessions of t
					if tty of s is want then
						select w
						tell t to select
						tell s to select
						activate
						return
					end if
				end repeat
			end repeat
		end repeat
		activate
	end tell
end run`

func terminal(o origin.Origin) {
	switch {
	case o.TermApp == "com.apple.Terminal" && o.TTY != "":
		run("/usr/bin/osascript", "-e", terminalScript, o.TTY)
	case o.TermApp == "com.googlecode.iterm2" && o.TTY != "":
		run("/usr/bin/osascript", "-e", itermScript, o.TTY)
	case o.TermApp != "":
		run("/usr/bin/open", "-b", o.TermApp)
	}
}
