package screenlock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// Idle reads the current console's time since its last hardware input.
func Idle() (time.Duration, error) {
	var console syscall.Stat_t
	if err := syscall.Stat("/dev/console", &console); err != nil || console.Uid != uint32(os.Geteuid()) {
		return 0, errors.New("no macOS console session for the current user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-r", "-c", "IOHIDSystem", "-d", "1", "-l").Output()
	if err != nil {
		return 0, fmt.Errorf("read macOS HID input time: %w", err)
	}
	return hidIdleDuration(data)
}

var hidIdleTime = regexp.MustCompile(`(?m)^[ \t]*"HIDIdleTime"[ \t]*=[ \t]*([0-9]+)[ \t]*$`)

func hidIdleDuration(data []byte) (time.Duration, error) {
	match := hidIdleTime.FindSubmatch(data)
	if match == nil {
		return 0, errors.New("missing macOS HID input time")
	}
	ns, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil {
		return 0, errors.New("invalid macOS HID input time")
	}
	return time.Duration(ns), nil
}

// Locked reads the current user's console session from the I/O registry.
func Locked() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	registry, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-n", "Root", "-d1", "-a").Output()
	if err != nil {
		return false, fmt.Errorf("read macOS console sessions: %w", err)
	}
	extract := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "IOConsoleUsers", "json", "-o", "-", "--", "-")
	extract.Stdin = bytes.NewReader(registry)
	sessions, err := extract.Output()
	if err != nil {
		return false, fmt.Errorf("extract macOS console sessions: %w", err)
	}
	return consoleLocked(sessions, os.Geteuid(), time.Now().Unix())
}

func consoleLocked(data []byte, uid int, now int64) (bool, error) {
	var sessions []struct {
		UID                *int  `json:"kCGSSessionUserIDKey"`
		OnConsole          bool  `json:"kCGSSessionOnConsoleKey"`
		LockScreen         bool  `json:"CGSSessionScreenIsLocked"`
		PasswordRequiredAt int64 `json:"CGSSessionScreenLockedTime"`
	}
	if err := json.Unmarshal(data, &sessions); err != nil {
		return false, errors.New("invalid macOS console session data")
	}
	for _, session := range sessions {
		if session.UID != nil && *session.UID == uid && session.OnConsole {
			// The lock screen can appear before macOS requires authentication.
			return session.LockScreen && session.PasswordRequiredAt > 0 && session.PasswordRequiredAt <= now, nil
		}
	}
	return false, errors.New("no macOS console session for the current user")
}
