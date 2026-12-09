// Package notify shows a banner with the system's own notification service and returns
// the click to package focus: UserNotifications on macOS (through Agent Notifier.app), toast
// notifications on Windows and WSL, freedesktop notifications over D-Bus on Linux.
package notify

// Note is one banner.
type Note struct {
	// ID identifies the session; a newer banner of the same session replaces the older one.
	ID    string
	Title string
	Body  string
	// Sound is a sound name from the settings, "default", or "" for silence.
	Sound string
	// Click carries the signed session information on every platform.
	Click string
}

// Log receives diagnostic lines; the worker points it at Agent Notifier's log.
var Log = func(string, ...any) {}
