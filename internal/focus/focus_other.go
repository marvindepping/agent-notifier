//go:build !darwin && !linux && !windows

package focus

import "github.com/marvindepping/agent-notifier/internal/origin"

func editorCLI(e origin.Editor, info origin.EditorInfo) string {
	return firstExisting(append(knownDirs(info.CLI), lookPath(info.CLI))...)
}

func activateEditor(origin.EditorInfo) {}

func openURI(uri string) {
	if bin := firstExisting(append(knownDirs("xdg-open"), lookPath("xdg-open"))...); bin != "" {
		run(bin, uri)
	}
}

func terminal(origin.Origin) {}
