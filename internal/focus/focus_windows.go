package focus

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

// editorCLI is the editor's own executable. The .cmd launchers are avoided: cmd.exe would
// interpret characters in the folder argument.
func editorCLI(e origin.Editor, info origin.EditorInfo) string {
	var paths []string
	for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base == "" {
			continue
		}
		for _, dir := range info.WinDirs {
			paths = append(paths, filepath.Join(base, dir, info.WinExe))
		}
	}
	return firstExisting(paths...)
}

// Starting the editor without a folder could open an empty window, so nothing happens.
func activateEditor(origin.EditorInfo) {}

func openURI(uri string) {
	run(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", uri)
}

// terminal brings forward the first ancestor of the agent that owns a window, such as
// Windows Terminal or a console host.
func terminal(o origin.Origin) {
	if len(o.Ancestors) == 0 {
		return
	}
	ids := make([]string, 0, len(o.Ancestors))
	for _, pid := range o.Ancestors {
		ids = append(ids, strconv.Itoa(pid))
	}
	script := "$ws = New-Object -ComObject WScript.Shell; foreach ($id in @(" + strings.Join(ids, ",") + ")) { " +
		"$p = Get-Process -Id $id -ErrorAction SilentlyContinue; " +
		"if ($p -and $p.MainWindowHandle -ne 0) { $null = $ws.AppActivate($id); break } }"
	run(PowerShell(), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", EncodePS(script))
}
