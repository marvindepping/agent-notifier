package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("AGENT_NOTIFIER_CONFIG_DIR", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", filepath.Join(t.TempDir(), "state"))
}

func TestLoadKeepsDefaultsForMissingFields(t *testing.T) {
	isolate(t)
	if err := WriteFileAtomic(Path(), []byte(`{"sound": false, "events": {"done": false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Load()
	if cfg.Sound || cfg.Events.Done {
		t.Fatalf("explicit false values lost: %+v", cfg)
	}
	if !cfg.Events.Question || !cfg.Agents.Claude || cfg.Scripted {
		t.Fatalf("defaults lost: %+v", cfg)
	}
}

func TestLoadBrokenFileYieldsDefaults(t *testing.T) {
	isolate(t)
	if err := WriteFileAtomic(Path(), []byte(`{broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	if Load() != Default() {
		t.Fatal("broken file should yield the defaults")
	}
}

func TestMute(t *testing.T) {
	isolate(t)
	now := time.Now()
	if !MutedUntil(now).IsZero() {
		t.Fatal("muted without a mute")
	}
	if err := MuteUntil(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if MutedUntil(now).IsZero() {
		t.Fatal("mute not applied")
	}
	if !MutedUntil(now.Add(2 * time.Hour)).IsZero() {
		t.Fatal("mute did not expire")
	}
	if err := Unmute(); err != nil || !MutedUntil(now).IsZero() {
		t.Fatal("unmute failed")
	}
	if err := Unmute(); err != nil {
		t.Fatal("second unmute should be a no-op")
	}
}

func TestKeyIsStableAndPrivate(t *testing.T) {
	isolate(t)
	a, err := Key()
	if err != nil || len(a) != 32 {
		t.Fatalf("key: %v %d", err, len(a))
	}
	b, _ := Key()
	if string(a) != string(b) {
		t.Fatal("key changed between calls")
	}
	info, err := os.Stat(filepath.Join(Dir(), "click.key"))
	if runtime.GOOS == "windows" {
		return // Windows has no Unix permission bits.
	}
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", info.Mode().Perm(), err)
	}
}

func TestNewSettingsDefaultForOldFiles(t *testing.T) {
	isolate(t)
	// A file written by an earlier version lacks the newer fields.
	WriteFileAtomic(Path(), []byte(`{"sound": true, "events": {"done": true, "question": true, "permission": true}}`), 0o644)
	cfg := Load()
	if !cfg.ShowMessage || cfg.MinTurn() != 0 || cfg.Sounds != DefaultSounds() {
		t.Fatalf("new fields not defaulted: %+v", cfg)
	}
	if cfg.Ntfy != (Ntfy{Server: "https://ntfy.sh", Mode: NtfySummary, IdleMinutes: 2}) {
		t.Fatalf("ntfy must start disabled in summary mode: %+v", cfg.Ntfy)
	}
}

func TestNtfySettings(t *testing.T) {
	isolate(t)
	tokenFile := filepath.Join(t.TempDir(), "token")
	settings := map[string]string{
		"ntfy.topic":        "agent-notifier_example-123",
		"ntfy.server":       "https://example.test/",
		"ntfy.mode":         NtfyFull,
		"ntfy.token_file":   tokenFile,
		"ntfy.locked_only":  "true",
		"ntfy.idle_only":    "true",
		"ntfy.idle_minutes": "1",
	}
	for key, value := range settings {
		if err := Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
		if got, err := Get(key); err != nil || got != value {
			t.Fatalf("%s = %q, want %q (%v)", key, got, value, err)
		}
	}
	for key, value := range map[string]string{
		"ntfy.topic":        "wrong/topic",
		"ntfy.server":       "http://example.test",
		"ntfy.mode":         "verbose",
		"ntfy.token_file":   "relative",
		"ntfy.idle_minutes": "0",
	} {
		if err := Set(key, value); err == nil {
			t.Errorf("accepted %s = %q", key, value)
		}
	}
	if err := Set("ntfy.topic", ""); err != nil || Load().Ntfy.Topic != "" {
		t.Fatalf("clearing the topic did not disable ntfy: %v", err)
	}
}

func TestAdditionalAgentSettingsInOldConfig(t *testing.T) {
	isolate(t)
	if err := WriteFileAtomic(Path(), []byte(`{"agents":{"claude":false,"codex":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"copilot", "opencode", "antigravity", "grok"} {
		key := "agents." + agent
		if v, err := Get(key); err != nil || v != "true" {
			t.Fatalf("%s initially %q: %v", key, v, err)
		}
		if err := Set(key, "false"); err != nil {
			t.Fatal(err)
		}
		if v, _ := Get(key); v != "false" {
			t.Fatalf("%s setting lost", key)
		}
	}
	if Load().Agents.Claude || !Load().Agents.Codex {
		t.Fatal("existing agent preferences changed")
	}
}

func TestSetAndGet(t *testing.T) {
	isolate(t)
	if err := Set("min_duration", "30"); err != nil {
		t.Fatal(err)
	}
	if v, _ := Get("min_duration"); v != "30s" {
		t.Fatalf("min_duration = %q", v)
	}
	if Load().MinTurn() != 30*time.Second {
		t.Fatal("MinTurn not 30s")
	}
	if err := Set("subagents", "on"); err != nil || !Load().Subagents {
		t.Fatalf("subagents: %v", err)
	}
	if err := Set("show_message", "maybe"); err == nil {
		t.Fatal("accepted a non-boolean")
	}
	if err := Set("min_duration", "soon"); err == nil {
		t.Fatal("accepted a non-duration")
	}
	if err := Set("nope", "1"); err == nil {
		t.Fatal("accepted an unknown setting")
	}
	if err := Set("sounds.done", "none"); err != nil || Load().Sounds.Done != "none" {
		t.Fatalf("silencing a sound: %v", err)
	}
	if v, _ := Get("sounds.done"); v != "none" {
		t.Fatalf("none reads back as %q", v)
	}
	if Load().SoundFor("done") != "" {
		t.Fatal("silenced event still has a sound")
	}
	if err := Set("sounds.done", "default"); err != nil {
		t.Fatal(err)
	}
	if err := Set("sound", "false"); err != nil || Load().SoundFor("question") != "" {
		t.Fatal("sound off should silence every event")
	}
	if err := Reset(); err != nil || Load() != Default() {
		t.Fatal("reset")
	}
}

func TestSoundNames(t *testing.T) {
	if runtime.GOOS == "darwin" {
		if !SoundAvailable("Hero") || SoundFile("Hero") == "" {
			t.Fatal("system sound Hero not found")
		}
		if SoundAvailable("NoSuchSound") {
			t.Fatal("accepted an unknown sound")
		}
	}
	defer func(old string) { goos = old }(goos)
	goos = "windows"
	if !SoundAvailable("reminder") || SoundAvailable("Hero") || DefaultSounds().Done != "Default" {
		t.Fatal("windows sounds")
	}
	goos = "linux"
	if !SoundAvailable("anything-in-a-theme") {
		t.Fatal("linux accepts theme names")
	}
}

func TestSoundNameIsCanonical(t *testing.T) {
	isolate(t)
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sound names")
	}
	if err := Set("sounds.question", "ping"); err != nil {
		t.Fatal(err)
	}
	if v, _ := Get("sounds.question"); v != "Ping" {
		t.Fatalf("stored %q, want the system spelling Ping", v)
	}
}

func TestSetKeepsAnUnreadableFile(t *testing.T) {
	isolate(t)
	WriteFileAtomic(Path(), []byte(`{"sound": false,`), 0o644)
	if err := Set("subagents", "true"); err == nil {
		t.Fatal("must not overwrite an unreadable settings file")
	}
	if data, _ := os.ReadFile(Path()); string(data) != `{"sound": false,` {
		t.Fatal("file changed")
	}
}
