//go:build !windows

package focus

import "os/exec"

// HideWindow matters on Windows only.
func HideWindow(*exec.Cmd) {}
