// Package detach starts a process that outlives its parent and holds none of its parent's
// streams: an agent waits for a hook until its output pipes close, so the worker must not
// keep them open.
package detach

import (
	"os/exec"
)

// Start runs name with args in a new session, with standard streams on the null device.
func Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
