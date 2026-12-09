package focus

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

func editorCLI(e origin.Editor, info origin.EditorInfo) string {
	return firstExisting(append(knownDirs(info.CLI), "/usr/share/code/bin/"+info.CLI, lookPath(info.CLI))...)
}

// Linux has no general way to raise an application without a window id.
func activateEditor(origin.EditorInfo) {}

func openURI(uri string) {
	if bin := firstExisting(append(knownDirs("xdg-open"), lookPath("xdg-open"))...); bin != "" {
		run(bin, uri)
	}
}

// terminal raises the agent's terminal window on X11 through xdotool when it is installed.
// Wayland compositors do not let other programs raise windows.
func terminal(o origin.Origin) {
	if os.Getenv("DISPLAY") == "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		return
	}
	xdotool := firstExisting(append(knownDirs("xdotool"), lookPath("xdotool"))...)
	if xdotool == "" {
		return
	}
	for _, pid := range o.Ancestors {
		out, err := output(xdotool, "search", "--pid", strconv.Itoa(pid))
		if err != nil {
			continue
		}
		if fields := strings.Fields(out); len(fields) > 0 {
			run(xdotool, "windowactivate", fields[0])
			return
		}
	}
}

func output(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	HideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}
