//go:build !darwin

package main

import "errors"

func bundleClickLaunch() bool { return false }

func deliver(string) error { return errors.New("deliver is macOS only") }

func permission(bool) error { return errors.New("permission is macOS only") }
