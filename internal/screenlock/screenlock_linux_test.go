package screenlock

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
	"golang.org/x/sys/unix"
)

func TestLinuxDesktopState(t *testing.T) {
	dbusDaemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is needed for an isolated bus")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dbusDaemon, "--session", "--nofork", "--nopidfile",
		"--address=unix:tmpdir="+t.TempDir(), "--print-address=1")
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		cmd.Wait()
	}()
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() || scanner.Text() == "" {
		t.Fatal("isolated bus did not print its address")
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", scanner.Text())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", scanner.Text())
	t.Setenv("DISPLAY", "")
	bus, err := dbus.Connect(scanner.Text(), dbus.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	if reply, err := bus.RequestName(loginService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("register mock logind: %v, %v", reply, err)
	}

	manager := dbus.ObjectPath("/org/freedesktop/login1")
	user := manager + "/user/test"
	session := manager + "/session/test"
	methods := map[string]any{"GetUser": func(uid uint32) (dbus.ObjectPath, *dbus.Error) {
		if uid != uint32(os.Geteuid()) {
			return "/", dbus.MakeFailedError(fmt.Errorf("wrong UID %d", uid))
		}
		return user, nil
	}}
	if err := bus.ExportMethodTable(methods, manager, loginService+".Manager"); err != nil {
		t.Fatal(err)
	}
	type display struct {
		ID   string
		Path dbus.ObjectPath
	}
	profile, err := prop.Export(bus, user, prop.Map{
		loginService + ".User": {"Display": {Value: display{"test", session}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	props, err := prop.Export(bus, session, prop.Map{
		loginService + ".Session": {
			"LockedHint": {Value: false}, "IdleHint": {Value: false}, "IdleSinceHintMonotonic": {Value: uint64(0)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if locked, err := Locked(); err != nil || locked {
		t.Fatalf("unlocked session: %t, %v", locked, err)
	}
	props.SetMust(loginService+".Session", "LockedHint", true)
	if locked, err := Locked(); err != nil || !locked {
		t.Fatalf("locked session: %t, %v", locked, err)
	}
	if idle, err := Idle(); err != nil || idle != 0 {
		t.Fatalf("active logind session: %v, %v", idle, err)
	}
	x11Tools := t.TempDir()
	if err := os.WriteFile(filepath.Join(x11Tools, "xssstate"), []byte("#!/bin/sh\nprintf '61250\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", x11Tools)
	t.Setenv("DISPLAY", ":1")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "")
	if idle, err := Idle(); err != nil || idle != 0 {
		t.Fatalf("an unidentified display used the X11 counter: %v, %v", idle, err)
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if idle, err := Idle(); err != nil || idle != 61_250*time.Millisecond {
		t.Fatalf("native X11 idle time: %v, %v", idle, err)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if idle, err := Idle(); err != nil || idle != 0 {
		t.Fatalf("XWayland used the X11 counter: %v, %v", idle, err)
	}
	t.Setenv("DISPLAY", "")
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now); err != nil {
		t.Fatal(err)
	}
	props.SetMust(loginService+".Session", "IdleHint", true)
	props.SetMust(loginService+".Session", "IdleSinceHintMonotonic", uint64((now.Nano()-int64(time.Second))/int64(time.Microsecond)))
	if idle, err := Idle(); err != nil || idle < time.Second {
		t.Fatalf("idle logind session: %v, %v", idle, err)
	}
	profile.SetMust(loginService+".User", "Display", display{"", "/"})
	if locked, err := Locked(); err == nil || locked {
		t.Fatalf("missing graphical session: %t, %v", locked, err)
	}
	if _, err := Idle(); err == nil {
		t.Fatal("used logind without a graphical session")
	}
	if reply, err := bus.RequestName(mutterIdleService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("register mock Mutter: %v, %v", reply, err)
	}
	if err := bus.ExportMethodTable(map[string]any{
		"GetIdletime": func() (uint64, *dbus.Error) { return 61_250, nil },
	}, "/org/gnome/Mutter/IdleMonitor/Core", mutterIdleService); err != nil {
		t.Fatal(err)
	}
	if idle, err := Idle(); err != nil || idle != 61_250*time.Millisecond {
		t.Fatalf("Mutter idle time: %v, %v", idle, err)
	}
}
