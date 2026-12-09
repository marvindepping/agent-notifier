//go:build !darwin || !cgo

// Package macapp is the macOS side of Agent Notifier.app. Builds without cgo or for other
// systems get these stand-ins.
package macapp

import "errors"

const Supported = false

func SetLogger(func(string, ...any)) {}

func Deliver(Note, func(string)) error {
	return errors.New("this build has no native macOS notifications (built without cgo)")
}

func WaitForClick(func(string)) {}

func Permission(bool) string { return "unsupported" }
