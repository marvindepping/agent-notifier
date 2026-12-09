// Package config holds Agent Notifier's settings (config dir) and runtime state (state dir).
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config is the user's settings file. Missing fields keep their defaults.
type Config struct {
	// Sound turns all banner sounds on or off; Sounds picks one per event.
	Sound  bool   `json:"sound"`
	Events Events `json:"events"`
	Sounds Sounds `json:"sounds"`
	Agents Agents `json:"agents"`
	Ntfy   Ntfy   `json:"ntfy"`
	// ShowMessage shows the agent's text under the title; off, banners show only that
	// something happened (useful while sharing the screen).
	ShowMessage bool `json:"show_message"`
	// MinDuration skips "done" for turns shorter than this, counted from the prompt,
	// such as "30s". "0s" notifies for every turn.
	MinDuration string `json:"min_duration"`
	// Scripted also notifies for non-interactive runs (`claude -p`, Agent SDK, `codex exec`).
	Scripted bool `json:"scripted"`
	// Subagents also notifies for subagents and helper threads.
	Subagents bool `json:"subagents"`
}

type Events struct {
	Done       bool `json:"done"`
	Question   bool `json:"question"`
	Permission bool `json:"permission"`
}

// Sounds names the sound per event: a system sound name (see `agent-notifier sounds`),
// "default" for the system's notification sound, or "none" for silence.
type Sounds struct {
	Done       string `json:"done"`
	Question   string `json:"question"`
	Permission string `json:"permission"`
}

type Agents struct {
	Claude      bool `json:"claude"`
	Codex       bool `json:"codex"`
	Copilot     bool `json:"copilot"`
	OpenCode    bool `json:"opencode"`
	Antigravity bool `json:"antigravity"`
	Grok        bool `json:"grok"`
}

// Default is the configuration without a settings file.
func Default() Config {
	return Config{
		Sound:       true,
		Events:      Events{Done: true, Question: true, Permission: true},
		Sounds:      DefaultSounds(),
		Agents:      Agents{Claude: true, Codex: true, Copilot: true, OpenCode: true, Antigravity: true, Grok: true},
		Ntfy:        Ntfy{Server: "https://ntfy.sh", Mode: NtfySummary, IdleMinutes: DefaultIdleMinutes},
		ShowMessage: true,
		MinDuration: "0s",
	}
}

// goos is runtime.GOOS; tests set it to check another system's defaults.
var goos = runtime.GOOS

// DefaultSounds gives each event a different sound from the system's own set.
func DefaultSounds() Sounds {
	switch goos {
	case "darwin":
		return Sounds{Done: "Hero", Question: "Funk", Permission: "Glass"}
	case "windows":
		return Sounds{Done: "Default", Question: "IM", Permission: "Reminder"}
	}
	return Sounds{Done: "complete", Question: "message-new-instant", Permission: "dialog-warning"}
}

// SoundFor is the sound for an event kind ("done", "question", "permission"), or "" when
// sounds are off.
func (c Config) SoundFor(kind string) string {
	if !c.Sound {
		return ""
	}
	name := "default"
	switch kind {
	case "done":
		name = c.Sounds.Done
	case "question":
		name = c.Sounds.Question
	case "permission":
		name = c.Sounds.Permission
	}
	if name == "" || strings.EqualFold(name, "none") {
		return ""
	}
	return name
}

// MinTurn is MinDuration as a duration; invalid or negative values mean no minimum.
func (c Config) MinTurn() time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(c.MinDuration))
	if err != nil || d < 0 {
		return 0
	}
	return d
}

// Dir is where the settings and the click key live. AGENT_NOTIFIER_CONFIG_DIR overrides it.
func Dir() string {
	if dir := os.Getenv("AGENT_NOTIFIER_CONFIG_DIR"); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "agent-notifier")
}

// StateDir holds the spool, log, mute and per-session notification state.
// AGENT_NOTIFIER_STATE_DIR overrides it.
func StateDir() string {
	if dir := os.Getenv("AGENT_NOTIFIER_STATE_DIR"); dir != "" {
		return dir
	}
	if goos == "linux" {
		if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
			return filepath.Join(dir, "agent-notifier")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "state", "agent-notifier")
		}
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "agent-notifier")
}

// Path is the settings file.
func Path() string { return filepath.Join(Dir(), "config.json") }

// Load reads the settings file; a missing or unreadable file yields the defaults.
func Load() Config {
	cfg := Default()
	data, err := os.ReadFile(Path())
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default()
	}
	return cfg
}

// WriteDefault creates the settings file with the defaults unless it exists.
func WriteDefault() error {
	if _, err := os.Stat(Path()); err == nil {
		return nil
	}
	data, _ := json.MarshalIndent(Default(), "", "  ")
	return WriteFileAtomic(Path(), append(data, '\n'), 0o644)
}

// mutePath stores the time until which Agent Notifier stays silent.
func mutePath() string { return filepath.Join(StateDir(), "mute-until") }

// MuteUntil silences all banners until t.
func MuteUntil(t time.Time) error {
	return WriteFileAtomic(mutePath(), []byte(t.UTC().Format(time.RFC3339)), 0o644)
}

// Unmute ends a mute.
func Unmute() error {
	err := os.Remove(mutePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// MutedUntil reports the end of the current mute, or the zero time when not muted.
func MutedUntil(now time.Time) time.Time {
	data, err := os.ReadFile(mutePath())
	if err != nil {
		return time.Time{}
	}
	until, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil || !until.After(now) {
		return time.Time{}
	}
	return until.Local()
}

// Key is the per-install secret that signs click data. It is created on first use.
func Key() ([]byte, error) {
	path := filepath.Join(Dir(), "click.key")
	if data, err := os.ReadFile(path); err == nil {
		if key, err := hex.DecodeString(strings.TrimSpace(string(data))); err == nil && len(key) == 32 {
			return key, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err == nil {
		// The file exists but holds no valid key: replace it, and the newest write wins.
		if err := WriteFileAtomic(path, []byte(hex.EncodeToString(key)), 0o600); err != nil {
			return nil, err
		}
		return readKey(path)
	}
	// Exclusive create: when two processes start at once, the first key stays the key.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, werr := f.WriteString(hex.EncodeToString(key))
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return nil, werr
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	return readKey(path)
}

// readKey reads the key file, waiting briefly for a concurrent writer.
func readKey(path string) ([]byte, error) {
	for range 20 {
		if data, err := os.ReadFile(path); err == nil {
			if key, err := hex.DecodeString(strings.TrimSpace(string(data))); err == nil && len(key) == 32 {
				return key, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, errors.New("click key unreadable: " + path)
}

// WriteFileAtomic writes data to a temp file beside path and renames it into place.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
