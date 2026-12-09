// Package ntfy publishes Agent Notifier events to an optional mobile push topic.
package ntfy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/screenlock"
)

var client = &http.Client{
	Timeout: 3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type message struct {
	Topic   string `json:"topic"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// Publish sends only the display text and the topic. The caller has applied the event filters.
func Publish(cfg config.Ntfy, ev event.Event) error {
	return publish(cfg, ev, screenlock.Locked, screenlock.Idle)
}

func publish(cfg config.Ntfy, ev event.Event, screenLocked func() (bool, error), idleTime func() (time.Duration, error)) error {
	if cfg.Topic == "" {
		return nil
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	msg := message{Topic: cfg.Topic, Title: ev.SummaryTitle(), Message: ev.Kind.Fallback(ev.Agent)}
	if cfg.Mode == config.NtfyFull {
		msg.Title, msg.Message = ev.Title(), ev.Body()
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimSuffix(cfg.Server, "/")+"/", bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid ntfy server URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.TokenFile != "" {
		token, err := readToken(cfg.TokenFile)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	allowed, err := allowedByRules(cfg, screenLocked, idleTime)
	if !allowed {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("request timed out")
		}
		return errors.New("request failed (check the ntfy server and TLS settings)")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func allowedByRules(cfg config.Ntfy, screenLocked func() (bool, error), idleTime func() (time.Duration, error)) (bool, error) {
	var lockErr, idleErr error
	if cfg.LockedOnly {
		locked, err := screenLocked()
		if err == nil && locked {
			return true, nil
		}
		if err != nil {
			lockErr = fmt.Errorf("screen lock state unavailable: %w", err)
		}
	}
	if cfg.IdleOnly {
		idle, err := idleTime()
		if err == nil && idle/time.Minute >= time.Duration(cfg.IdleMinutes) {
			return true, nil
		}
		if err != nil {
			idleErr = fmt.Errorf("input idle time unavailable: %w", err)
		}
	}
	return !cfg.LockedOnly && !cfg.IdleOnly, errors.Join(lockErr, idleErr)
}

func readToken(path string) (string, error) {
	const maxBytes = 4096
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return "", errors.New("ntfy.token_file must point to a readable token file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("could not open ntfy.token_file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return "", errors.New("could not read ntfy.token_file")
	}
	token := strings.TrimSpace(string(data))
	if token == "" || strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r >= 127 }) {
		return "", errors.New("ntfy.token_file must contain one access token")
	}
	return token, nil
}
