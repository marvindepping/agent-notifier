package screenlock

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const mutterIdleService = "org.gnome.Mutter.IdleMonitor"

// Idle prefers a desktop input counter before trying the logind idle hint.
func Idle() (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if idle, err := mutterIdle(ctx); err == nil {
		return idle, nil
	}
	if os.Getenv("XDG_SESSION_TYPE") == "x11" && os.Getenv("DISPLAY") != "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		if idle, err := x11Idle(ctx); err == nil {
			return idle, nil
		}
	}
	return logindIdle(ctx)
}

func mutterIdle(ctx context.Context) (time.Duration, error) {
	bus, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return 0, err
	}
	defer bus.Close()
	if err := bus.Auth(nil); err != nil {
		return 0, err
	}
	if err := bus.Hello(); err != nil {
		return 0, err
	}
	monitor := bus.Object(mutterIdleService, "/org/gnome/Mutter/IdleMonitor/Core")
	var ms uint64
	if err := monitor.CallWithContext(ctx, mutterIdleService+".GetIdletime", dbus.FlagNoAutoStart).Store(&ms); err != nil {
		return 0, err
	}
	return idleMilliseconds(ms)
}

func x11Idle(ctx context.Context) (time.Duration, error) {
	out, err := exec.CommandContext(ctx, "xssstate", "-i").Output()
	if err != nil {
		return 0, err
	}
	ms, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return idleMilliseconds(ms)
}

func idleMilliseconds(ms uint64) (time.Duration, error) {
	if ms > uint64(math.MaxInt64/int64(time.Millisecond)) {
		return 0, errors.New("invalid Linux input time")
	}
	return time.Duration(ms) * time.Millisecond, nil
}

func logindIdle(ctx context.Context) (time.Duration, error) {
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return 0, fmt.Errorf("connect to the system bus: %w", err)
	}
	defer bus.Close()
	session, err := displaySession(ctx, bus)
	if err != nil {
		return 0, err
	}
	var props map[string]dbus.Variant
	if err := session.CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, loginService+".Session").Store(&props); err != nil {
		return 0, fmt.Errorf("read the logind idle hint: %w", err)
	}
	idle, ok := props["IdleHint"].Value().(bool)
	if !ok {
		return 0, errors.New("invalid logind idle hint")
	}
	if !idle {
		return 0, nil
	}
	since, ok := props["IdleSinceHintMonotonic"].Value().(uint64)
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now); err != nil {
		return 0, err
	}
	micros := uint64(now.Nano() / int64(time.Microsecond))
	if !ok || since == 0 || since > micros {
		return 0, errors.New("invalid logind idle timestamp")
	}
	// This is when the desktop reported idle, so the real input can be older.
	return time.Duration(micros-since) * time.Microsecond, nil
}
