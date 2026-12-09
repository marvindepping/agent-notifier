//go:build darwin && cgo

// Package macapp is the macOS side of Agent Notifier.app: it posts notifications through the
// UserNotifications framework and receives clicks. It must run inside the app bundle,
// whose identity owns the notification permission and icon.
package macapp

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Cocoa -framework UserNotifications
#include <stdlib.h>
void abRun(int mode, const char *ident, const char *title, const char *body, const char *click, const char *sound, double timeout);
*/
import "C"

import (
	"errors"
	"runtime"
	"unsafe"
)

// Cocoa must run on the main thread; package init runs there.
func init() { runtime.LockOSThread() }

// Supported reports whether this build can post native notifications.
const Supported = true

var (
	onClick  func(string)
	logf     = func(string, ...any) {}
	failure  string
	authCode = -1
)

//export goClick
func goClick(token *C.char) {
	if onClick != nil {
		onClick(C.GoString(token))
	}
}

//export goLog
func goLog(s *C.char) { logf("macapp: %s", C.GoString(s)) }

//export goFailed
func goFailed(s *C.char) { failure = C.GoString(s) }

//export goStatus
func goStatus(code C.int) { authCode = int(code) }

func run(mode int, n Note, timeout float64) {
	cs := []*C.char{C.CString(n.ID), C.CString(n.Title), C.CString(n.Body), C.CString(n.Click), C.CString(n.Sound)}
	defer func() {
		for _, s := range cs {
			C.free(unsafe.Pointer(s))
		}
	}()
	C.abRun(C.int(mode), cs[0], cs[1], cs[2], cs[3], cs[4], C.double(timeout))
}

// SetLogger sends framework messages to the given log function.
func SetLogger(f func(string, ...any)) { logf = f }

// Deliver posts a notification. A click that arrives while it runs goes to click.
// Run only from the bundle's binary, on the main goroutine.
func Deliver(n Note, click func(string)) error {
	onClick = click
	failure = ""
	// The first delivery may wait for the user to answer the permission prompt.
	run(1, n, 120)
	if failure != "" {
		return errors.New(failure)
	}
	return nil
}

// WaitForClick runs when a notification click launched the app.
func WaitForClick(click func(string)) {
	onClick = click
	run(0, Note{}, 10)
}

// Permission reports "authorized", "denied", "not determined" or "provisional".
// ask requests the permission first, which shows the system prompt once.
func Permission(ask bool) string {
	mode := 2
	if ask {
		mode = 3
	}
	authCode = -1
	run(mode, Note{}, 120)
	switch authCode {
	case 0:
		return "not determined"
	case 1:
		return "denied"
	case 2:
		return "authorized"
	case 3, 4:
		return "provisional"
	}
	return "unknown"
}
