//go:build darwin

package origin

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func processName(pid int) string {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	return unix.ByteSliceToString(kp.Proc.P_comm[:])
}

func processArgs(pid int) []string {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(buf) < 4 {
		return nil
	}
	// argc, executable path, padding, argv, then environment. Read only argc strings.
	argc := binary.NativeEndian.Uint32(buf)
	_, buf, ok := bytes.Cut(buf[4:], []byte{0})
	if !ok {
		return nil
	}
	buf = bytes.TrimLeft(buf, "\x00")
	var args []string
	for range argc {
		arg, rest, ok := bytes.Cut(buf, []byte{0})
		if !ok {
			break
		}
		args = append(args, string(arg))
		buf = rest
	}
	return args
}

// ttyOf is the controlling terminal of a process, such as /dev/ttys003, or "".
func ttyOf(pid int) string {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp.Eproc.Tdev == -1 {
		return ""
	}
	dev := uint32(kp.Eproc.Tdev)
	name := fmt.Sprintf("/dev/ttys%03d", dev&0xffffff)
	// The pseudo-terminal name follows from the minor number; the device check confirms it.
	if info, err := os.Stat(name); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok && uint32(st.Rdev) == dev {
			return name
		}
	}
	return ""
}

// ancestors lists pid and its parents, nearest first, up to limit entries.
func ancestors(pid, limit int) []int {
	var out []int
	for pid > 1 && len(out) < limit {
		out = append(out, pid)
		kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil || int(kp.Eproc.Ppid) == pid {
			break
		}
		pid = int(kp.Eproc.Ppid)
	}
	return out
}
