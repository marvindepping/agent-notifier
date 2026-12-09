//go:build windows

package origin

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func processName(pid int) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var name [1024]uint16
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:size])
}

func processArgs(pid int) []string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	var size uint32
	windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size < uint32(unsafe.Sizeof(windows.NTUnicodeString{})) || size > 1<<17 {
		return nil
	}
	buf := make([]byte, size)
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), size, nil) != nil {
		return nil
	}
	cmd := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
	args, _ := windows.DecomposeCommandLine(cmd.String())
	runtime.KeepAlive(buf)
	return args
}

// Windows consoles have no tty device.
func ttyOf(int) string { return "" }

// ancestors lists pid and its parents, nearest first, up to limit entries.
func ancestors(pid, limit int) []int {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		parent[entry.ProcessID] = entry.ParentProcessID
	}
	var out []int
	current := uint32(pid)
	for current > 4 && len(out) < limit {
		out = append(out, int(current))
		next, ok := parent[current]
		if !ok || next == current {
			break
		}
		current = next
	}
	return out
}
