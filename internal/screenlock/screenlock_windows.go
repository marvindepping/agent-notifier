package screenlock

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	querySession = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	lastInput    = windows.NewLazySystemDLL("user32.dll").NewProc("GetLastInputInfo")
	tickCount    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
)

// Idle reads the last input time in the interactive session of the calling process.
func Idle() (time.Duration, error) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		return 0, errors.New("no interactive Windows session")
	}
	info := struct{ Size, Tick uint32 }{Size: 8}
	ok, _, err := lastInput.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, fmt.Errorf("read Windows input time: %w", err)
	}
	now, _, _ := tickCount.Call()
	return elapsedInputTime(uint32(now), info.Tick)
}

func elapsedInputTime(now, input uint32) (time.Duration, error) {
	// Both ticks are 32-bit. A value more than half a cycle behind could also
	// be a future timestamp supplied by synthetic input.
	elapsed := now - input
	if elapsed > math.MaxInt32 {
		return 0, errors.New("invalid Windows input timestamp")
	}
	return time.Duration(elapsed) * time.Millisecond, nil
}

// wtsInfo is the prefix of WTSINFOEXW with the level-one data. The union starts
// at offset eight because WTSINFOEX_LEVEL1_W contains LARGE_INTEGER members.
type wtsInfo struct {
	Level     uint32
	_         uint32
	SessionID uint32
	State     int32
	Flags     int32
}

// Locked queries the interactive Windows session that owns this process.
func Locked() (bool, error) {
	const (
		currentSession = 0xffffffff
		sessionInfoEx  = 25
	)
	var buffer unsafe.Pointer
	var size uint32
	ok, _, err := querySession.Call(0, currentSession, sessionInfoEx,
		uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return false, fmt.Errorf("query Windows session: %w", err)
	}
	if buffer == nil {
		return false, errors.New("missing Windows session data")
	}
	defer windows.WTSFreeMemory(uintptr(buffer))
	if size < uint32(unsafe.Sizeof(wtsInfo{})) {
		return false, errors.New("incomplete Windows session data")
	}
	return windowsSessionLocked(*(*wtsInfo)(buffer))
}

func windowsSessionLocked(info wtsInfo) (bool, error) {
	if info.Level != 1 || info.SessionID == 0 {
		return false, errors.New("no interactive Windows session")
	}
	switch info.Flags {
	case 0: // WTS_SESSIONSTATE_LOCK
		return true, nil
	case 1: // WTS_SESSIONSTATE_UNLOCK
		return false, nil
	default:
		return false, errors.New("unknown Windows session lock flag")
	}
}
