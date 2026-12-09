package setup

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func init() {
	var dir string
	dir, encodedShellError = windows.GetSystemDirectory()
	if encodedShellError != nil {
		return
	}
	path := filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
	if !portableProgramPath.MatchString(filepath.ToSlash(path)) {
		// A custom Windows directory can contain spaces. Use its short name
		// when available so every supported shell can invoke the same program.
		long, err := windows.UTF16PtrFromString(path)
		if err == nil {
			short := make([]uint16, 32768)
			if n, err := windows.GetShortPathName(long, &short[0], uint32(len(short))); err == nil && n < uint32(len(short)) {
				path = windows.UTF16ToString(short[:n])
			}
		}
		if !portableProgramPath.MatchString(filepath.ToSlash(path)) {
			encodedShellError = fmt.Errorf("cannot build a portable hook command using %s", path)
			return
		}
	}
	encodedPowerShellPrefix = filepath.ToSlash(path) + encodedPowerShellArgs
}
