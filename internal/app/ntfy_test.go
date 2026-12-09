package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/logx"
	"github.com/marvindepping/agent-notifier/internal/notify"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

func TestWorkNtfyContent(t *testing.T) {
	tests := []struct {
		name        string
		mode        string
		showMessage bool
		title, body string
	}{
		{"summary", config.NtfySummary, true, "[Claude] ✅", "Claude has finished the task."},
		{"full", config.NtfyFull, true, "[Claude] ✅ app", "Private project update."},
		{"full with message hidden", config.NtfyFull, false, "[Claude] ✅ app", "Claude has finished the task."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
			t.Setenv("CURSOR_CODE_REMOTE", "")
			pushed := make(chan map[string]string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var msg map[string]string
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
					t.Error(err)
				}
				pushed <- msg
			}))
			defer server.Close()
			cfg := config.Default()
			cfg.Ntfy.Topic, cfg.Ntfy.Server, cfg.Ntfy.Mode = "test-topic", server.URL, tc.mode
			cfg.ShowMessage = tc.showMessage
			if err := config.Save(cfg); err != nil {
				t.Fatal(err)
			}
			file, err := spool.Write("hook", done("Private project update."))
			if err != nil {
				t.Fatal(err)
			}
			desktopErr := errors.New("desktop unavailable")
			if err := work(file, func(note notify.Note) error {
				if note.Title != "[Claude] ✅ app" || note.Click == "" {
					t.Errorf("desktop note %+v", note)
				}
				// Desktop backends can wait for a click. Push must arrive before they return.
				select {
				case msg := <-pushed:
					want := map[string]string{"topic": "test-topic", "title": tc.title, "message": tc.body}
					if !reflect.DeepEqual(msg, want) {
						t.Errorf("push = %v, want %v", msg, want)
					}
				case <-time.After(5 * time.Second):
					t.Error("push waited for the desktop backend")
				}
				return desktopErr
			}); !errors.Is(err, desktopErr) {
				t.Fatalf("worker error = %v, want %v", err, desktopErr)
			}
		})
	}
}

func TestWorkNtfyOptInAndFilters(t *testing.T) {
	isolate(t)
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	t.Setenv("CURSOR_CODE_REMOTE", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected push")
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Ntfy.Server = server.URL
	run := func(wantDesktop bool) {
		t.Helper()
		if err := config.Save(cfg); err != nil {
			t.Fatal(err)
		}
		file, err := spool.Write("hook", done("Private project update."))
		if err != nil {
			t.Fatal(err)
		}
		posted := false
		if err := work(file, func(notify.Note) error { posted = true; return nil }); err != nil || posted != wantDesktop {
			t.Fatalf("desktop posted = %v, want %v, error %v", posted, wantDesktop, err)
		}
	}
	run(true)
	cfg.Ntfy.Topic = "test-topic"
	cfg.Events.Done = false
	run(false)
	cfg.Events.Done = true
	if err := config.MuteUntil(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	run(false)
}

func TestNtfyFailureKeepsDesktopAndReportsError(t *testing.T) {
	isolate(t)
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	t.Setenv("CURSOR_CODE_REMOTE", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "private response text", http.StatusForbidden)
	}))
	defer server.Close()
	cfg := config.Default()
	cfg.Ntfy.Topic, cfg.Ntfy.Server = "test-topic", server.URL
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	file, err := spool.Write("hook", done("Private project update."))
	if err != nil {
		t.Fatal(err)
	}
	posts := 0
	post := func(notify.Note) error { posts++; return nil }
	if err := work(file, post); err != nil || posts != 1 {
		t.Fatalf("worker error %v, desktop posts %d", err, posts)
	}
	log, err := os.ReadFile(logx.Path())
	if err != nil || !strings.Contains(string(log), "ntfy: server returned HTTP 403") ||
		strings.Contains(string(log), "private response text") {
		t.Fatalf("unexpected worker log %q (%v)", log, err)
	}
	if err := test("question", post); err == nil || !strings.Contains(err.Error(), "ntfy: server returned HTTP 403") || posts != 2 {
		t.Fatalf("test error %v, desktop posts %d", err, posts)
	}
}
