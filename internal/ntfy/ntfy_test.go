package ntfy

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
)

func TestPublishChecksEnabledRules(t *testing.T) {
	unavailable := errors.New("no session")
	tests := []struct {
		name               string
		lockRule, idleRule bool
		locked             bool
		idle               time.Duration
		lockErr, idleErr   error
		wantErr            error
		wantRequest        int32
	}{
		{name: "off", wantRequest: 1},
		{name: "locked", lockRule: true, locked: true, wantRequest: 1},
		{name: "unlocked", lockRule: true},
		{name: "lock unavailable", lockRule: true, lockErr: unavailable, wantErr: unavailable},
		{name: "idle threshold met", idleRule: true, idle: 2 * time.Minute, wantRequest: 1},
		{name: "active", idleRule: true, idle: 2*time.Minute - time.Millisecond},
		{name: "idle unavailable", idleRule: true, idleErr: unavailable, wantErr: unavailable},
		{name: "lock alone suffices", lockRule: true, idleRule: true, locked: true, wantRequest: 1},
		{name: "idle alone suffices", lockRule: true, idleRule: true, idle: 3 * time.Minute, wantRequest: 1},
		{name: "idle succeeds despite unknown lock", lockRule: true, idleRule: true, lockErr: unavailable, idle: 2 * time.Minute, wantRequest: 1},
		{name: "neither rule matches", lockRule: true, idleRule: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				requests.Add(1)
			}))
			defer server.Close()
			cfg := config.Ntfy{
				Topic: "test-topic", Server: server.URL, Mode: config.NtfySummary,
				LockedOnly: tc.lockRule, IdleOnly: tc.idleRule, IdleMinutes: 2,
			}
			ev := event.Event{Agent: event.Codex, Kind: event.Done}
			err := publish(cfg, ev, func() (bool, error) {
				if !tc.lockRule {
					t.Fatal("queried the lock when its rule was off")
				}
				return tc.locked, tc.lockErr
			}, func() (time.Duration, error) {
				if !tc.idleRule || tc.locked {
					t.Fatal("queried idle time without a need for the idle rule")
				}
				return tc.idle, tc.idleErr
			})
			if !errors.Is(err, tc.wantErr) || requests.Load() != tc.wantRequest {
				t.Fatalf("error %v, requests %d", err, requests.Load())
			}
		})
	}
}

func TestPublishRequest(t *testing.T) {
	const token = "tk_test"
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong publish method, path, content type or authorization")
		}
		var got message
		want := message{Topic: "test-topic", Title: "[OpenCode] ❓ Überprüfung", Message: "Was ist der nächste Schritt?"}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got != want {
			t.Errorf("message = %+v, want %+v (%v)", got, want, err)
		}
	}))
	defer server.Close()

	cfg := config.Ntfy{Topic: "test-topic", Server: server.URL + "/", Mode: config.NtfyFull, TokenFile: tokenFile}
	ev := event.Event{Agent: event.OpenCode, Kind: event.Question, Chat: "Überprüfung", Message: "Was ist der nächste Schritt?"}
	if err := Publish(cfg, ev); err != nil {
		t.Fatal(err)
	}
}

func TestPublishRejectsUnsafeConfigAndRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("notification reached redirect destination")
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	cfg := config.Ntfy{Topic: "test-topic", Server: server.URL, Mode: config.NtfyFull}
	ev := event.Event{Agent: event.Codex, Kind: event.Permission, Chat: "Internal chat", Message: "Private request"}
	if err := Publish(cfg, ev); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("redirect: %v", err)
	}
	cfg.Mode = "ful"
	if err := Publish(cfg, ev); err == nil || !strings.Contains(err.Error(), "ntfy.mode") {
		t.Fatalf("invalid mode: %v", err)
	}
	cfg.Mode, cfg.Server = config.NtfyFull, server.URL+"/wrong-topic"
	if err := Publish(cfg, ev); err == nil || !strings.Contains(err.Error(), "ntfy.server") {
		t.Fatalf("topic URL as server: %v", err)
	}
	cfg.Server, cfg.TokenFile = server.URL, filepath.Join(t.TempDir(), "missing-token")
	if err := Publish(cfg, ev); err == nil || !strings.Contains(err.Error(), "ntfy.token_file") {
		t.Fatalf("missing token: %v", err)
	}
}
