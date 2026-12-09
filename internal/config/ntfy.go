package config

import (
	"errors"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	NtfySummary        = "summary"
	NtfyFull           = "full"
	DefaultIdleMinutes = 2
)

var errInvalidIdleMinutes = errors.New("ntfy.idle_minutes must be a positive whole number")

// Ntfy holds the optional mobile delivery settings. An empty topic disables it.
type Ntfy struct {
	Topic       string `json:"topic"`
	Server      string `json:"server"`
	Mode        string `json:"mode"`
	TokenFile   string `json:"token_file,omitempty"`
	LockedOnly  bool   `json:"locked_only"`
	IdleOnly    bool   `json:"idle_only"`
	IdleMinutes int    `json:"idle_minutes"`
}

// Validate also checks settings edited directly in config.json.
func (n Ntfy) Validate() error {
	var idleErr error
	if n.IdleOnly && n.IdleMinutes <= 0 {
		idleErr = errInvalidIdleMinutes
	}
	return errors.Join(validateNtfyTopic(n.Topic), validateNtfyServer(n.Server),
		validateNtfyMode(n.Mode), validateNtfyTokenFile(n.TokenFile), idleErr)
}

func ntfySetting(name, help string, field func(*Ntfy) *string, validate func(string) error) Setting {
	return Setting{Name: name, Help: help,
		get: func(c *Config) string { return *field(&c.Ntfy) },
		set: func(c *Config, v string) error {
			v = strings.TrimSpace(v)
			if err := validate(v); err != nil {
				return err
			}
			*field(&c.Ntfy) = v
			return nil
		}}
}

var ntfyTopic = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validateNtfyTopic(v string) error {
	if v != "" && !ntfyTopic.MatchString(v) {
		return errors.New("ntfy.topic must use up to 64 letters, digits, hyphens or underscores")
	}
	return nil
}

func validateNtfyServer(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" ||
		strings.Contains(v, "#") || (u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return errors.New("ntfy.server must be a server URL such as https://ntfy.sh")
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	loopback := ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return errors.New("ntfy.server requires HTTPS, or HTTP on loopback")
	}
	return nil
}

func validateNtfyMode(v string) error {
	if v != NtfySummary && v != NtfyFull {
		return errors.New("ntfy.mode must be summary or full")
	}
	return nil
}

func validateNtfyTokenFile(v string) error {
	if v != "" && !filepath.IsAbs(v) {
		return errors.New("ntfy.token_file must be an absolute path")
	}
	return nil
}
