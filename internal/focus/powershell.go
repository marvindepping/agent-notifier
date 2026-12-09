package focus

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// EncodePS encodes a script for powershell.exe -EncodedCommand (UTF-16LE, base64), which
// avoids both quoting and Windows PowerShell's code-page handling of piped input.
func EncodePS(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, 0, len(units)*2)
	for _, u := range units {
		buf = append(buf, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// PowerShell is Windows PowerShell 5.1, which has the WinRT notification classes that
// PowerShell 7 lacks. From WSL it is reached through the Windows mount.
func PowerShell() string {
	if root := os.Getenv("SystemRoot"); root != "" {
		return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	}
	for _, p := range []string{"/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "powershell.exe"
}
