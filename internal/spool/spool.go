// Package spool hands work between Agent Notifier processes through private files: the hook
// writes an envelope and exits at once; the detached worker reads and deletes it.
package spool

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
)

// Version is the envelope format; a worker ignores envelopes it does not understand.
const Version = 1

// Envelope is what the hook knew when it fired.
type Envelope struct {
	V     int    `json:"v"`
	Agent string `json:"agent"`
	Kind  string `json:"kind"`
	// TTY and Ancestors describe the agent process, read by the hook while it still runs.
	TTY       string          `json:"tty,omitempty"`
	Ancestors []int           `json:"ancestors,omitempty"`
	Scripted  bool            `json:"scripted,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

// Dir is the private spool directory.
func Dir() string { return filepath.Join(config.StateDir(), "spool") }

// Write stores v as a new private file in the spool and returns its path.
func Write(prefix string, v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return "", err
	}
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	path := filepath.Join(Dir(), prefix+"-"+time.Now().UTC().Format("20060102T150405")+"-"+hex.EncodeToString(suffix)+".json")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	return path, f.Close()
}

// Take reads a spool file into v and deletes it. Only files inside the spool are accepted.
func Take(path string, v any) error {
	clean := filepath.Clean(path)
	if filepath.Dir(clean) != filepath.Clean(Dir()) || !strings.HasSuffix(clean, ".json") {
		return errors.New("not a spool file: " + path)
	}
	data, err := os.ReadFile(clean)
	os.Remove(clean)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Prune deletes spool files older than maxAge, left behind by workers that never ran.
func Prune(maxAge time.Duration) {
	entries, err := os.ReadDir(Dir())
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(Dir(), e.Name()))
		}
	}
}
