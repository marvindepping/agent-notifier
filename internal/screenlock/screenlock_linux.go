package screenlock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

const loginService = "org.freedesktop.login1"

// Locked reads the lock hint for the current user's primary graphical session.
func Locked() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return false, fmt.Errorf("connect to the system bus: %w", err)
	}
	defer bus.Close()

	session, err := displaySession(ctx, bus)
	if err != nil {
		return false, err
	}
	hint, err := session.GetProperty(loginService + ".Session.LockedHint")
	if err != nil {
		return false, fmt.Errorf("read the logind lock hint: %w", err)
	}
	locked, ok := hint.Value().(bool)
	if !ok {
		return false, errors.New("invalid logind lock hint")
	}
	return locked, nil
}

func displaySession(ctx context.Context, bus *dbus.Conn) (dbus.BusObject, error) {
	var user dbus.ObjectPath
	manager := bus.Object(loginService, "/org/freedesktop/login1")
	if err := manager.CallWithContext(ctx, loginService+".Manager.GetUser", 0, uint32(os.Geteuid())).Store(&user); err != nil {
		return nil, fmt.Errorf("find the logind user: %w", err)
	}
	display, err := bus.Object(loginService, user).GetProperty(loginService + ".User.Display")
	if err != nil {
		return nil, fmt.Errorf("find the logind display session: %w", err)
	}
	var session struct {
		ID   string
		Path dbus.ObjectPath
	}
	if err := display.Store(&session); err != nil || session.ID == "" || !session.Path.IsValid() || session.Path == "/" {
		return nil, errors.New("no logind graphical session for the current user")
	}
	return bus.Object(loginService, session.Path), nil
}
