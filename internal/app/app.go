// Package app is Agent Notifier's pipeline: the hook hands an envelope to a detached worker,
// which delivers the notification. A desktop click comes back through Click.
package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/agents/antigravity"
	"github.com/marvindepping/agent-notifier/internal/agents/claude"
	"github.com/marvindepping/agent-notifier/internal/agents/codex"
	"github.com/marvindepping/agent-notifier/internal/agents/copilot"
	"github.com/marvindepping/agent-notifier/internal/agents/grok"
	"github.com/marvindepping/agent-notifier/internal/agents/opencode"
	"github.com/marvindepping/agent-notifier/internal/click"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/detach"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/focus"
	"github.com/marvindepping/agent-notifier/internal/logx"
	"github.com/marvindepping/agent-notifier/internal/notify"
	"github.com/marvindepping/agent-notifier/internal/ntfy"
	"github.com/marvindepping/agent-notifier/internal/origin"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

// MaxPayload bounds what a hook reads from stdin.
const MaxPayload = 8 << 20

func init() {
	focus.Log = logx.Printf
	notify.Log = logx.Printf
}

// Hook is the registered hook command. It only records the payload and the agent's
// process facts, starts the worker and returns; the caller exits 0 whatever happens.
func Hook(agent, kind string, stdin io.Reader) error {
	payload, err := io.ReadAll(io.LimitReader(stdin, MaxPayload+1))
	if err != nil {
		return err
	}
	if len(payload) > MaxPayload {
		return errors.New("payload too large")
	}
	tty, ancestors := origin.Probe(os.Getppid())
	file, err := spool.Write("hook", spool.Envelope{
		V: spool.Version, Agent: agent, Kind: kind, TTY: tty, Ancestors: ancestors, Payload: payload,
		Scripted: origin.Scripted(agent, ancestors),
	})
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return detach.Start(exe, "work", file)
}

// Work delivers a hook event through the configured channels.
func Work(file string) error { return work(file, notify.Post) }

func work(file string, post func(notify.Note) error) error {
	spool.Prune(24 * time.Hour)
	var env spool.Envelope
	if err := spool.Take(file, &env); err != nil {
		return err
	}
	if env.V != spool.Version {
		return fmt.Errorf("unknown envelope version %d", env.V)
	}
	// Lets tests prove the hook returns while its worker still runs.
	if d, err := time.ParseDuration(os.Getenv("AGENT_NOTIFIER_TEST_WORKER_SLEEP")); err == nil {
		time.Sleep(d)
		logx.Printf("test worker done %s %s", env.Agent, env.Kind)
		return nil
	}
	cfg := config.Load()
	ev, chat, skip, err := prepare(env, os.Getenv, time.Now(), cfg)
	if err != nil || skip != "" {
		if skip != "" && env.Kind != KindStart {
			logx.Printf("%s %s skipped: %s", env.Agent, env.Kind, skip)
		}
		return err
	}
	desktopErr, _ := postEvent(ev, cfg.Ntfy, func() error {
		o := eventOrigin(env, os.Getenv, ev, chat)
		note, err := desktopNote(ev, o, cfg.SoundFor(string(ev.Kind)), env.Agent+":"+ev.SessionID)
		if err != nil {
			return err
		}
		logx.Printf("%s %s %s: %q", env.Agent, env.Kind, short(o.Session), note.Title)
		return post(note)
	})
	return desktopErr
}

// KindStart is the hook kind for a submitted prompt: it records when the turn began, for
// the min_duration setting, and never shows a banner.
const KindStart = "start"

// prepare applies the filters and text settings shared by all delivery channels.
func prepare(env spool.Envelope, getenv func(string) string, now time.Time, cfg config.Config) (ev event.Event, chat bool, skip string, err error) {
	agent, kind := event.Agent(env.Agent), event.Kind(env.Kind)
	if agent == event.Grok && (kind == "window-start" || kind == "window-done") {
		kind = event.Kind(strings.TrimPrefix(env.Kind, "window-"))
	}
	if !agent.Valid() || (kind != KindStart && !kind.Valid()) {
		return ev, false, "", fmt.Errorf("unknown agent or kind: %s %s", env.Agent, env.Kind)
	}
	if kind != KindStart {
		if until := config.MutedUntil(now); !until.IsZero() {
			return ev, false, "muted until " + until.Local().Format("15:04"), nil
		}
		if !enabled(cfg, agent, kind) {
			return ev, false, "turned off in settings", nil
		}
	}
	if env.Scripted && !cfg.Scripted {
		return ev, false, "scripted run", nil
	}
	ev, chat, skip, err = buildEvent(env, cfg, getenv)
	if err != nil || skip != "" {
		return ev, chat, skip, err
	}
	if kind == KindStart {
		return ev, chat, "turn started", recordStart(env.Agent, ev.SessionID, now)
	}
	if kind == event.Done {
		if min := cfg.MinTurn(); min > 0 {
			if started := turnStart(string(agent), ev.SessionID); !started.IsZero() && now.Sub(started) < min {
				return ev, chat, fmt.Sprintf("short turn (%s, minimum %s)", now.Sub(started).Round(time.Second), min), nil
			}
		}
	}
	if !cfg.ShowMessage {
		ev.Message = ""
	}
	return ev, chat, "", nil
}

func eventOrigin(env spool.Envelope, getenv func(string) string, ev event.Event, chat bool) origin.Origin {
	o := origin.Detect(getenv, env.TTY, env.Ancestors, env.Agent, ev.SessionID, ev.Cwd, chat)
	if env.Agent == string(event.Grok) && env.Kind == "window-done" {
		// Native window hooks can lack the integrated terminal's VSCODE_* variables.
		o.Editor, o.Chat, o.TermApp = origin.GrokBuild, false, ""
		o.Window = origin.WindowFolder(origin.GrokBuild, ev.Cwd)
	}
	return o
}

func desktopNote(ev event.Event, o origin.Origin, sound, id string) (notify.Note, error) {
	key, err := config.Key()
	if err != nil {
		return notify.Note{}, err
	}
	token, err := click.Encode(o, key)
	if err != nil {
		return notify.Note{}, err
	}
	return notify.Note{
		ID: id, Title: ev.Title(), Body: ev.Body(), Sound: sound, Click: token,
	}, nil
}

func postEvent(ev event.Event, mobile config.Ntfy, desktop func() error) (desktopErr, mobileErr error) {
	if mobile.Topic == "" {
		return desktop(), nil
	}
	sent := make(chan error, 1)
	go func() {
		err := ntfy.Publish(mobile, ev)
		if err != nil {
			err = fmt.Errorf("ntfy: %w", err)
			logx.Printf("%v", err)
		}
		sent <- err
	}()
	desktopErr = desktop()
	return desktopErr, <-sent
}

// buildEvent decodes each harness's native wire format before common duration,
// privacy and click handling. Only the two editor links supported by focus can set chat.
func buildEvent(env spool.Envelope, cfg config.Config, getenv func(string) string) (event.Event, bool, string, error) {
	agent, kind := event.Agent(env.Agent), event.Kind(env.Kind)
	if agent == event.Claude || agent == event.Codex {
		p, err := agents.Parse(env.Payload)
		if err != nil {
			return event.Event{}, false, "", fmt.Errorf("payload: %w", err)
		}
		if agent == event.Claude && p.Imported {
			return event.Event{}, false, "not a Claude Code session", nil
		}
		if kind == KindStart {
			return event.Event{SessionID: p.SessionID}, false, "", nil
		}
		if agent == event.Codex {
			r := codex.Build(kind, p, cfg)
			return r.Event, r.Session.Editor(), r.Skip, nil
		}
		r := claude.Build(kind, p, cfg, getenv)
		if r.Held {
			logx.Printf("claude done HOLD %s | %s", short(p.SessionID), r.Log)
		}
		return r.Event, claude.ChatLink(getenv), r.Skip, nil
	}
	var build func(event.Kind, []byte, config.Config) (event.Event, string, error)
	switch agent {
	case event.Copilot:
		build = copilot.Build
	case event.OpenCode:
		build = opencode.Build
	case event.Antigravity:
		build = antigravity.Build
	case event.Grok:
		build = grok.Build
	default:
		return event.Event{}, false, "", fmt.Errorf("unknown agent: %s", agent)
	}
	ev, skip, err := build(kind, env.Payload, cfg)
	return ev, false, skip, err
}

func enabled(cfg config.Config, agent event.Agent, kind event.Kind) bool {
	var on bool
	switch agent {
	case event.Claude:
		on = cfg.Agents.Claude
	case event.Codex:
		on = cfg.Agents.Codex
	case event.Copilot:
		on = cfg.Agents.Copilot
	case event.OpenCode:
		on = cfg.Agents.OpenCode
	case event.Antigravity:
		on = cfg.Agents.Antigravity
	case event.Grok:
		on = cfg.Agents.Grok
	}
	if !on {
		return false
	}
	switch kind {
	case event.Done:
		return cfg.Events.Done
	case event.Question:
		return cfg.Events.Question
	case event.Permission:
		return cfg.Events.Permission
	}
	return false
}

// Click carries out a click from its signed data: a bare token (macOS) or an
// agent-notifier://click?d=<token> link (Windows).
func Click(arg string) error {
	token := strings.TrimSpace(arg)
	if strings.HasPrefix(strings.ToLower(token), "agent-notifier:") {
		u, err := url.Parse(token)
		if err != nil {
			return click.ErrInvalid
		}
		token = u.Query().Get("d")
	}
	o, err := click.Open(token)
	if err != nil {
		return err
	}
	logx.Printf("click %s %s editor=%s chat=%v window=%q term=%s", o.Agent, short(o.Session), o.Editor, o.Chat, o.Window, o.TermApp)
	focus.Run(o)
	return nil
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// LogHookError records why a hook could not hand over its event.
func LogHookError(agent, kind string, err error) { logx.Printf("hook %s %s: %v", agent, kind, err) }

// Test sends a sample notification. A desktop click returns to the calling terminal.
func Test(kind string) error { return test(kind, notify.Post) }

func test(kind string, post func(notify.Note) error) error {
	k := event.Kind(kind)
	if !k.Valid() {
		return fmt.Errorf("unknown kind %q (done, question, permission)", kind)
	}
	cwd, _ := os.Getwd()
	messages := map[event.Kind]string{
		event.Done:       "Agent Notifier works. A click on this banner brings you back to the terminal you ran the test in.",
		event.Question:   "Should Agent Notifier also tell you when an agent asks a question? It just did.",
		event.Permission: "Bash: agent-notifier test permission",
	}
	ev := event.Event{Agent: event.Claude, Kind: k, Cwd: cwd, Chat: "Agent Notifier test", Message: messages[k]}
	cfg := config.Load()
	desktopErr, mobileErr := postEvent(ev, cfg.Ntfy, func() error {
		tty, ancestors := origin.Probe(os.Getppid())
		o := origin.Detect(os.Getenv, tty, ancestors, "claude", "", cwd, false)
		note, err := desktopNote(ev, o, cfg.SoundFor(kind), "agent-notifier:test")
		if err != nil {
			return err
		}
		return post(note)
	})
	return errors.Join(desktopErr, mobileErr)
}

// Turn starts are small files named after a hash of agent and session, holding Unix nanoseconds.
func startFile(agent, session string) string {
	sum := sha256.Sum256([]byte(agent + ":" + session))
	return filepath.Join(config.StateDir(), "turns", hex.EncodeToString(sum[:8]))
}

func recordStart(agent, session string, now time.Time) error {
	if session == "" {
		return nil
	}
	pruneStarts(now)
	return config.WriteFileAtomic(startFile(agent, session), []byte(strconv.FormatInt(now.UnixNano(), 10)), 0o600)
}

func turnStart(agent, session string) time.Time {
	data, err := os.ReadFile(startFile(agent, session))
	if err != nil {
		return time.Time{}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// pruneStarts removes start records older than a week.
func pruneStarts(now time.Time) {
	dir := filepath.Dir(startFile("", ""))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 7*24*time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
