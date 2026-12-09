//go:build darwin

package focus

import (
	"path/filepath"
	"testing"

	"github.com/marvindepping/agent-notifier/internal/origin"
)

func TestMacCursorAndGrokAppPreference(t *testing.T) {
	for _, tc := range []struct {
		editor          origin.Editor
		first, fallback string
	}{{origin.Cursor, "Cursor.app", "Grok Build.app"}, {origin.GrokBuild, "Grok Build.app", "Cursor.app"}} {
		info, _ := origin.Info(tc.editor)
		apps := macEditorApps(tc.editor, info)
		if len(apps) != 4 || filepath.Base(apps[0]) != tc.first || filepath.Base(apps[2]) != tc.fallback {
			t.Errorf("%s bundle order %v", tc.editor, apps)
		}
	}
}
