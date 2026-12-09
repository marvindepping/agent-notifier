//go:build !darwin && !linux && !windows

package screenlock

import (
	"errors"
	"time"
)

func Locked() (bool, error) {
	return false, errors.New("screen lock detection is unavailable on this platform")
}

func Idle() (time.Duration, error) {
	return 0, errors.New("input idle detection is unavailable on this platform")
}
