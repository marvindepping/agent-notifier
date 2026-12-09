//go:build !darwin && !linux && !windows

package notify

import "errors"

func Post(Note) error { return errors.New("notifications are not supported on this system") }
