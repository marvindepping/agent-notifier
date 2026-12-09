package config

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Setting is one entry of `agent-notifier config`.
type Setting struct {
	Name string
	Help string
	get  func(*Config) string
	set  func(*Config, string) error
}

func boolSetting(name, help string, field func(*Config) *bool) Setting {
	return Setting{Name: name, Help: help,
		get: func(c *Config) string { return strconv.FormatBool(*field(c)) },
		set: func(c *Config, v string) error {
			b, err := parseBool(v)
			if err != nil {
				return err
			}
			*field(c) = b
			return nil
		}}
}

func soundSetting(name, help string, field func(*Config) *string) Setting {
	return Setting{Name: name, Help: help,
		get: func(c *Config) string { return *field(c) },
		set: func(c *Config, v string) error {
			v = strings.TrimSpace(v)
			switch {
			case v == "" || strings.EqualFold(v, "none") || strings.EqualFold(v, "off"):
				v = "none"
			case strings.EqualFold(v, "default"):
				v = "default"
			default:
				name, ok := canonicalSound(v)
				if !ok {
					return fmt.Errorf("unknown sound %q; `agent-notifier sounds` lists the ones on this system", v)
				}
				v = name
			}
			*field(c) = v
			return nil
		}}
}

// Settings lists every setting `agent-notifier config` can show and change.
var Settings = []Setting{
	boolSetting("sound", "play a sound with each banner", func(c *Config) *bool { return &c.Sound }),
	soundSetting("sounds.done", "sound when an agent is done", func(c *Config) *string { return &c.Sounds.Done }),
	soundSetting("sounds.question", "sound when an agent asks a question", func(c *Config) *string { return &c.Sounds.Question }),
	soundSetting("sounds.permission", "sound when an agent needs permission", func(c *Config) *string { return &c.Sounds.Permission }),
	boolSetting("events.done", "banner when an agent is done", func(c *Config) *bool { return &c.Events.Done }),
	boolSetting("events.question", "banner when an agent asks a question", func(c *Config) *bool { return &c.Events.Question }),
	boolSetting("events.permission", "banner when an agent needs permission", func(c *Config) *bool { return &c.Events.Permission }),
	boolSetting("agents.claude", "banners for Claude Code", func(c *Config) *bool { return &c.Agents.Claude }),
	boolSetting("agents.codex", "banners for Codex", func(c *Config) *bool { return &c.Agents.Codex }),
	boolSetting("agents.copilot", "banners for GitHub Copilot CLI", func(c *Config) *bool { return &c.Agents.Copilot }),
	boolSetting("agents.opencode", "banners for OpenCode", func(c *Config) *bool { return &c.Agents.OpenCode }),
	boolSetting("agents.antigravity", "banners for Google Antigravity", func(c *Config) *bool { return &c.Agents.Antigravity }),
	boolSetting("agents.grok", "banners for Grok Build", func(c *Config) *bool { return &c.Agents.Grok }),
	boolSetting("show_message", "show the agent's message in the banner", func(c *Config) *bool { return &c.ShowMessage }),
	{Name: "min_duration", Help: `skip "done" for turns shorter than this (e.g. 30s, 2m; 0s = always)`,
		get: func(c *Config) string { return c.MinDuration },
		set: func(c *Config, v string) error {
			v = strings.TrimSpace(v)
			if n, err := strconv.Atoi(v); err == nil {
				v = strconv.Itoa(n) + "s"
			}
			d, err := time.ParseDuration(v)
			if err != nil || d < 0 {
				return fmt.Errorf("%q is not a duration such as 30s or 2m", v)
			}
			c.MinDuration = d.String()
			return nil
		}},
	boolSetting("subagents", "also notify for subagents and helper threads", func(c *Config) *bool { return &c.Subagents }),
	boolSetting("scripted", "also notify for scripted runs (claude -p, Agent SDK, codex exec)", func(c *Config) *bool { return &c.Scripted }),
	ntfySetting("ntfy.topic", "topic for mobile push (empty disables it)", func(n *Ntfy) *string { return &n.Topic }, validateNtfyTopic),
	ntfySetting("ntfy.server", "ntfy server URL", func(n *Ntfy) *string { return &n.Server }, validateNtfyServer),
	ntfySetting("ntfy.mode", "mobile content: summary or full", func(n *Ntfy) *string { return &n.Mode }, validateNtfyMode),
	ntfySetting("ntfy.token_file", "optional absolute path to the ntfy access token file", func(n *Ntfy) *string { return &n.TokenFile }, validateNtfyTokenFile),
	boolSetting("ntfy.locked_only", "allow mobile pushes while the screen is locked", func(c *Config) *bool { return &c.Ntfy.LockedOnly }),
	boolSetting("ntfy.idle_only", "allow mobile pushes after a period without input", func(c *Config) *bool { return &c.Ntfy.IdleOnly }),
	{Name: "ntfy.idle_minutes", Help: "minutes without input before the idle rule allows mobile pushes",
		get: func(c *Config) string { return strconv.Itoa(c.Ntfy.IdleMinutes) },
		set: func(c *Config, v string) error {
			minutes, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || minutes <= 0 {
				return errInvalidIdleMinutes
			}
			c.Ntfy.IdleMinutes = minutes
			return nil
		}},
}

func find(name string) (Setting, error) {
	for _, s := range Settings {
		if s.Name == name {
			return s, nil
		}
	}
	names := make([]string, 0, len(Settings))
	for _, s := range Settings {
		names = append(names, s.Name)
	}
	return Setting{}, fmt.Errorf("unknown setting %q; settings are: %s", name, strings.Join(names, ", "))
}

// Get returns a setting's current value.
func Get(name string) (string, error) {
	s, err := find(name)
	if err != nil {
		return "", err
	}
	cfg := Load()
	return s.get(&cfg), nil
}

// Value returns a setting's value in cfg (for listing).
func (s Setting) Value(cfg Config) string { return s.get(&cfg) }

// Set changes one setting and saves the file.
func Set(name, value string) error {
	s, err := find(name)
	if err != nil {
		return err
	}
	if data, err := os.ReadFile(Path()); err == nil {
		var probe Config
		if json.Unmarshal(data, &probe) != nil {
			return fmt.Errorf("%s is not valid JSON; fix it or run `agent-notifier config reset`", Path())
		}
	}
	cfg := Load()
	if err := s.set(&cfg, value); err != nil {
		return err
	}
	return Save(cfg)
}

// Save writes the settings file.
func Save(cfg Config) error {
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return WriteFileAtomic(Path(), append(data, '\n'), 0o644)
}

// Reset writes the defaults.
func Reset() error { return Save(Default()) }

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "on", "yes", "1":
		return true, nil
	case "false", "off", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q is not true or false", v)
}

// soundDirs are where macOS keeps sounds a notification can use.
func soundDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{home + "/Library/Sounds", "/Library/Sounds", "/System/Library/Sounds"}
}

// AvailableSounds lists the sound names available on this system.
func AvailableSounds() []string {
	switch goos {
	case "windows":
		return []string{"Default", "IM", "Mail", "Reminder", "SMS", "Looping.Alarm", "Looping.Call"}
	case "darwin":
		seen := map[string]bool{}
		var names []string
		for _, dir := range soundDirs() {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				name := e.Name()
				for _, ext := range []string{".aiff", ".aif", ".wav", ".caf"} {
					if strings.HasSuffix(strings.ToLower(name), ext) {
						base := name[:len(name)-len(ext)]
						if !seen[base] {
							seen[base] = true
							names = append(names, base)
						}
					}
				}
			}
		}
		sort.Strings(names)
		return names
	}
	return []string{"bell", "complete", "dialog-information", "dialog-warning", "dialog-error", "message",
		"message-new-instant", "message-new-email", "alarm-clock-elapsed", "phone-incoming-call"}
}

// SoundAvailable reports whether name is one of AvailableSounds (case-insensitive). On Linux
// any name is accepted, since sound themes differ.
func SoundAvailable(name string) bool {
	_, ok := canonicalSound(name)
	return ok
}

// canonicalSound returns the sound's name as the system spells it.
func canonicalSound(name string) (string, bool) {
	if goos == "linux" {
		return name, name != ""
	}
	for _, s := range AvailableSounds() {
		if strings.EqualFold(s, name) {
			return s, true
		}
	}
	return "", false
}

// SoundFile is the file of a macOS sound name, or "" when none is found.
func SoundFile(name string) string {
	for _, dir := range soundDirs() {
		for _, ext := range []string{".aiff", ".aif", ".wav", ".caf"} {
			path := dir + "/" + name + ext
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}
