package screenlock

import (
	"testing"
	"time"
	"unsafe"
)

func TestElapsedInputTime(t *testing.T) {
	if idle, err := elapsedInputTime(40, 0xfffffff0); err != nil || idle != 56*time.Millisecond {
		t.Fatalf("idle across tick wrap = %v, %v", idle, err)
	}
	if _, err := elapsedInputTime(40, 41); err == nil {
		t.Fatal("accepted a future input timestamp")
	}
}

func TestWindowsLockFlags(t *testing.T) {
	if offset := unsafe.Offsetof(wtsInfo{}.Flags); offset != 16 {
		t.Fatalf("Windows SessionFlags offset = %d, want 16", offset)
	}
	tests := []struct {
		name    string
		info    wtsInfo
		locked  bool
		unknown bool
	}{
		{"locked", wtsInfo{Level: 1, SessionID: 2, Flags: 0}, true, false},
		{"unlocked", wtsInfo{Level: 1, SessionID: 2, Flags: 1}, false, false},
		{"unknown", wtsInfo{Level: 1, SessionID: 2, Flags: -1}, false, true},
		{"service", wtsInfo{Level: 1, SessionID: 0}, false, true},
		{"unknown level", wtsInfo{Level: 2, SessionID: 2}, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := windowsSessionLocked(tc.info)
			if got != tc.locked || (err != nil) != tc.unknown {
				t.Fatalf("windowsSessionLocked = %t, %v", got, err)
			}
		})
	}
}
