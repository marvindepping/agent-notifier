// Package logx appends Agent Notifier's diagnostics to a small rotating log in the state dir.
package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
)

const maxBytes = 256 << 10

// Path is the log file.
func Path() string { return filepath.Join(config.StateDir(), "agent-notifier.log") }

// Printf appends one line. Errors are ignored: logging must never break a notification.
func Printf(format string, args ...any) {
	path := Path()
	if info, err := os.Stat(path); err == nil && info.Size() > maxBytes {
		os.Rename(path, path+".1")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d %s\n", time.Now().Format(time.RFC3339), os.Getpid(), fmt.Sprintf(format, args...))
}
