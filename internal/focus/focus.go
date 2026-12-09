// Package focus carries out a banner click: it brings the session's editor window or terminal
// forward and, for an editor chat, opens the chat itself. Programs are resolved from fixed,
// known locations; nothing in the click data names a program.
package focus

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

// Log receives one line per step; the worker points it at Agent Notifier's log.
var Log = func(string, ...any) {}

// Run returns to where the session lives.
func Run(o origin.Origin) {
	if o.Editor != "" {
		editor(o)
	} else {
		terminal(o)
	}
	if o.TmuxPane != "" && o.TmuxSocket != "" {
		tmux(o)
	}
}

func editor(o origin.Origin) {
	info, ok := origin.Info(o.Editor)
	if !ok {
		return
	}
	if cli := editorCLI(o.Editor, info); o.Window != "" && cli != "" {
		// The editor's launcher focuses the window that has this folder open.
		run(cli, o.Window)
	} else if o.Editor == origin.GrokBuild && runtime.GOOS != "darwin" {
		// The native window's parent processes identify the existing UI even
		// when there is no workspace file or editor launcher.
		terminal(o)
	} else {
		activateEditor(info)
	}
	if uri := ChatURI(o, info); uri != "" {
		// A link goes to the frontmost window, so it waits until the right one is in front.
		time.Sleep(500 * time.Millisecond)
		openURI(uri)
	}
}

// ChatURI is the agent extension's link to the session's chat, or "" for a CLI session.
func ChatURI(o origin.Origin, info origin.EditorInfo) string {
	if !o.Chat || o.Session == "" {
		return ""
	}
	switch o.Agent {
	case "claude":
		return info.Scheme + "://anthropic.claude-code/open?session=" + o.Session
	case "codex":
		return info.Scheme + "://openai.chatgpt/local/" + o.Session
	}
	return ""
}

func tmux(o origin.Origin) {
	bin := firstExisting(append(knownDirs("tmux"), lookPath("tmux"))...)
	if bin == "" {
		return
	}
	// A client showing another tmux session switches to the pane's session first.
	run(bin, "-S", o.TmuxSocket, "switch-client", "-t", o.TmuxPane)
	run(bin, "-S", o.TmuxSocket, "select-window", "-t", o.TmuxPane)
	run(bin, "-S", o.TmuxSocket, "select-pane", "-t", o.TmuxPane)
}

// run executes a program without a shell and waits at most ten seconds.
func run(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	HideWindow(cmd)
	err := cmd.Run()
	Log("focus: %s %q: %v", filepath.Base(name), args, err)
	return err
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func lookPath(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

// knownDirs lists the usual install locations of a command-line tool; a process started
// by a notification click has a minimal PATH.
func knownDirs(name string) []string {
	return []string{
		filepath.Join("/opt/homebrew/bin", name),
		filepath.Join("/usr/local/bin", name),
		filepath.Join("/usr/bin", name),
		filepath.Join("/bin", name),
		filepath.Join("/snap/bin", name),
	}
}
