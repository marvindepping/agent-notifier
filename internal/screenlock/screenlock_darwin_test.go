package screenlock

import (
	"testing"
	"time"
)

func TestHIDIdleDuration(t *testing.T) {
	if idle, err := hidIdleDuration([]byte("    \"HIDIdleTime\" = 60500000000\n")); err != nil || idle != 60*time.Second+500*time.Millisecond {
		t.Fatalf("idle = %v, %v", idle, err)
	}
	for _, invalid := range []string{"", `"HIDIdleTime" = -1`, `"HIDIdleTime" = 9223372036854775808`} {
		if _, err := hidIdleDuration([]byte(invalid)); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestConsoleLocked(t *testing.T) {
	tests := []struct {
		name, data string
		locked     bool
		unknown    bool
	}{
		{"locked", `[{"kCGSSessionUserIDKey":501,"kCGSSessionOnConsoleKey":true,"CGSSessionScreenIsLocked":true,"CGSSessionScreenLockedTime":150}]`, true, false},
		{"grace period", `[{"kCGSSessionUserIDKey":501,"kCGSSessionOnConsoleKey":true,"CGSSessionScreenIsLocked":true,"CGSSessionScreenLockedTime":151}]`, false, false},
		{"no password required", `[{"kCGSSessionUserIDKey":501,"kCGSSessionOnConsoleKey":true,"CGSSessionScreenIsLocked":true}]`, false, false},
		{"unlocked", `[{"kCGSSessionUserIDKey":501,"kCGSSessionOnConsoleKey":true}]`, false, false},
		{"switched user", `[{"kCGSSessionUserIDKey":501,"CGSSessionScreenIsLocked":true,"CGSSessionScreenLockedTime":150},{"kCGSSessionUserIDKey":502,"kCGSSessionOnConsoleKey":true}]`, false, true},
		{"invalid flag", `[{"kCGSSessionUserIDKey":501,"kCGSSessionOnConsoleKey":true,"CGSSessionScreenIsLocked":"true"}]`, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := consoleLocked([]byte(tc.data), 501, 150)
			if got != tc.locked || (err != nil) != tc.unknown {
				t.Fatalf("consoleLocked = %t, %v", got, err)
			}
		})
	}
}
