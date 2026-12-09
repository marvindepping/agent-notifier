//go:build linux

package origin

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func processName(pid int) string {
	name, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	return strings.TrimSuffix(string(name), "\n")
}

func processArgs(pid int) []string {
	buf, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || len(buf) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(buf), "\x00"), "\x00")
}

// stat returns the parent pid and tty_nr of a process from /proc/<pid>/stat.
func stat(pid int) (ppid, ttyNr int, ok bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, 0, false
	}
	// The command name may contain spaces and parentheses; fields follow the last ')'.
	s := string(data)
	end := strings.LastIndexByte(s, ')')
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(s[end+1:])
	if len(fields) < 5 {
		return 0, 0, false
	}
	ppid, err1 := strconv.Atoi(fields[1])
	ttyNr, err2 := strconv.Atoi(fields[4])
	return ppid, ttyNr, err1 == nil && err2 == nil
}

// ttyOf is the controlling terminal of a process, such as /dev/pts/3, or "".
func ttyOf(pid int) string {
	_, nr, ok := stat(pid)
	if !ok || nr == 0 {
		return ""
	}
	major := (nr >> 8) & 0xfff
	minor := (nr & 0xff) | ((nr >> 12) & 0xfff00)
	if major < 136 || major > 143 {
		return ""
	}
	name := fmt.Sprintf("/dev/pts/%d", minor+(major-136)*256)
	if info, err := os.Stat(name); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Rdev) == nr {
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
		ppid, _, ok := stat(pid)
		if !ok || ppid == pid {
			break
		}
		pid = ppid
	}
	return out
}
