package codextrust

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The test binary doubles as a stand-in for `codex app-server` when FAKE_CODEX_STATE is set.
// It keeps the user's trust table in a JSON file and answers the calls this package makes.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_CODEX_STATE") != "" {
		if len(os.Args) > 1 && os.Args[1] == "--version" {
			fmt.Println("codex 0.0")
			os.Exit(0)
		}
		fakeServer(filepath.Join(os.Getenv("CODEX_HOME"), "config.toml"))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fakeState struct {
	Hooks  []Hook         `json:"hooks"` // hooks with their current hash; trust is derived
	Trust  map[string]any `json:"trust"`
	Broken bool           `json:"broken"` // config fails to load
	Writes int            `json:"writes"`
	// BreakOnWrite makes a write produce a config Codex cannot load, as Codex's own writer
	// does for some files.
	BreakOnWrite bool `json:"break_on_write"`
}

func load(path string) fakeState {
	var s fakeState
	data, _ := os.ReadFile(path)
	json.Unmarshal(data, &s)
	if s.Trust == nil {
		s.Trust = map[string]any{}
	}
	return s
}

func (s fakeState) version() string {
	data, _ := json.Marshal(s.Trust)
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func fakeServer(path string) {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var req struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || req.ID == nil {
			continue
		}
		s := load(path)
		var result any = map[string]any{}
		var failure string
		switch req.Method {
		case "initialize":
			result = map[string]string{"codexHome": filepath.Dir(path)}
		case "hooks/list":
			var errs []map[string]string
			hooks := []Hook{}
			if s.Broken {
				errs = append(errs, map[string]string{"path": "config.toml", "message": "duplicate key"})
			} else {
				for _, h := range s.Hooks {
					h.Status = "untrusted"
					if t, ok := s.Trust[h.Key].(map[string]any); ok && t["trusted_hash"] == h.Hash {
						h.Status = "trusted"
					}
					hooks = append(hooks, h)
				}
			}
			result = map[string]any{"data": []any{map[string]any{"cwd": "/", "hooks": hooks, "errors": errs, "warnings": []string{}}}}
		case "config/read":
			if s.Broken {
				failure = "config.toml: key with no value"
				break
			}
			result = map[string]any{"layers": []any{map[string]any{
				"name": map[string]any{"type": "user", "file": path}, "version": s.version(),
				"config": map[string]any{"hooks": map[string]any{"state": s.Trust}},
			}}}
		case "config/value/write":
			if s.Broken {
				failure = "config.toml: key with no value"
				break
			}
			var p struct {
				Mode    string         `json:"mergeStrategy"`
				Value   map[string]any `json:"value"`
				Version string         `json:"expectedVersion"`
			}
			json.Unmarshal(req.Params, &p)
			live := path == os.Getenv("FAKE_CODEX_STATE")
			if live && os.Getenv("FAKE_CODEX_CONFLICT") != "" {
				os.WriteFile(path, []byte(`{"user":"concurrent edit"}`), 0o600)
				failure = "Configuration was modified since last read."
				break
			}
			if p.Version != "" && p.Version != s.version() {
				failure = "Configuration was modified since last read."
				break
			}
			if p.Mode == "replace" {
				s.Trust = p.Value
			} else {
				for k, v := range p.Value {
					s.Trust[k] = v
				}
			}
			s.Writes++
			if s.BreakOnWrite {
				s.Broken = true
			}
			data, _ := json.Marshal(s)
			os.WriteFile(path, data, 0o600)
			result = map[string]any{"version": s.version()}
			if live && os.Getenv("FAKE_CODEX_COMMENT") != "" {
				os.WriteFile(path, append(data, '\n'), 0o600) // Same settings, new bytes.
			}
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": *req.ID}
		if failure != "" {
			e := map[string]any{"message": failure}
			if failure == "Configuration was modified since last read." {
				e["data"] = map[string]any{"config_write_error_code": "configVersionConflict"}
			}
			resp["error"] = e
		} else {
			resp["result"] = result
		}
		out, _ := json.Marshal(resp)
		fmt.Println(string(out))
	}
}

func fake(t *testing.T, s fakeState) (bin, statePath string) {
	t.Helper()
	dir := t.TempDir()
	statePath = filepath.Join(dir, "config.toml")
	data, _ := json.Marshal(s)
	os.WriteFile(statePath, data, 0o600)
	t.Setenv("FAKE_CODEX_STATE", statePath)
	t.Setenv("CODEX_HOME", dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe, statePath
}

var ours = []Hook{
	{Key: "/u/.codex/hooks.json:stop:0:0", Command: "/bin/agent-notifier hook codex done", Hash: "sha256:a"},
	{Key: `C:\Users\me\.codex\hooks.json:pre_tool_use:0:0`, Command: "/bin/agent-notifier hook codex question", Hash: "sha256:b"},
}

func TestTrustAndUntrustThroughCodex(t *testing.T) {
	foreign := map[string]any{"/other:stop:0:0": map[string]any{"trusted_hash": "sha256:keep"}}
	bin, state := fake(t, fakeState{Hooks: ours, Trust: foreign})
	hooks, err := List(bin, "/")
	if err != nil || len(hooks) != 2 || hooks[0].Trusted() {
		t.Fatalf("list: %v %+v", err, hooks)
	}
	if err := Trust(bin, "/", hooks); err != nil {
		t.Fatal(err)
	}
	hooks, _ = List(bin, "/")
	for _, h := range hooks {
		if !h.Trusted() {
			t.Fatalf("not trusted: %+v", h)
		}
	}
	n, err := Untrust(bin, "/", ours)
	if err != nil || n != 2 {
		t.Fatalf("untrust: %d %v", n, err)
	}
	s := load(state)
	if len(s.Trust) != 1 || s.Trust["/other:stop:0:0"] == nil {
		t.Fatalf("foreign trust lost or ours left: %v", s.Trust)
	}
}

func TestBrokenConfigIsAFailure(t *testing.T) {
	bin, _ := fake(t, fakeState{Hooks: ours, Broken: true})
	if _, err := List(bin, "/"); err == nil || !strings.Contains(err.Error(), "duplicate key") {
		t.Fatalf("a listing with errors must fail, got %v", err)
	}
	if err := Trust(bin, "/", ours); err == nil {
		t.Fatal("trust must fail when Codex cannot load its config")
	}
}

func TestTrustRollsBackWhenCodexDoesNotConfirm(t *testing.T) {
	// Codex reports a different hash than the one written, so the hook stays untrusted.
	listed := []Hook{{Key: ours[0].Key, Command: ours[0].Command, Hash: "sha256:changed"}}
	bin, state := fake(t, fakeState{Hooks: listed})
	err := Trust(bin, "/", []Hook{ours[0]})
	if err == nil {
		t.Fatal("unconfirmed trust must fail")
	}
	if s := load(state); len(s.Trust) != 0 {
		t.Fatalf("trust table not rolled back: %v", s.Trust)
	}
}

func TestABrokenWriteIsRejectedBeforeEditing(t *testing.T) {
	foreign := map[string]any{"/other:stop:0:0": map[string]any{"trusted_hash": "sha256:keep"}}
	bin, state := fake(t, fakeState{Hooks: ours, Trust: foreign, BreakOnWrite: true})
	before, _ := os.ReadFile(state)
	if err := Trust(bin, "/", ours); err == nil || !strings.Contains(err.Error(), "private copy") {
		t.Fatalf("trust after a broken write: %v", err)
	}
	if after, _ := os.ReadFile(state); string(after) != string(before) {
		t.Fatal("config not restored after a broken trust write")
	}
	// Uninstall rewrites the table; a broken result is undone too.
	bin, state = fake(t, fakeState{Hooks: ours, Trust: map[string]any{
		ours[0].Key: map[string]any{"trusted_hash": "sha256:a"}, "/other:stop:0:0": map[string]any{"trusted_hash": "sha256:keep"}},
		BreakOnWrite: true})
	before, _ = os.ReadFile(state)
	if _, err := Untrust(bin, "/", ours[:1]); err == nil || !strings.Contains(err.Error(), "private copy") {
		t.Fatalf("untrust after a broken write: %v", err)
	}
	if after, _ := os.ReadFile(state); string(after) != string(before) {
		t.Fatal("config not restored after a broken untrust write")
	}
}

func TestVersionConflictPreservesConcurrentEdit(t *testing.T) {
	bin, state := fake(t, fakeState{Hooks: ours})
	t.Setenv("FAKE_CODEX_CONFLICT", "1")
	err := Trust(bin, "/", ours)
	if err == nil || !strings.Contains(err.Error(), "modified since last read") {
		t.Fatalf("want conflict, got %v", err)
	}
	data, _ := os.ReadFile(state)
	if string(data) != `{"user":"concurrent edit"}` {
		t.Fatalf("lost concurrent config edit: %q", data)
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(state), ".agent-notifier-config-backup-*"))
	if err != nil || len(files) != 0 {
		t.Fatal("unexpected backup for rejected write:", files, err)
	}
}

func TestUntrustPreservesReassignedPosition(t *testing.T) {
	replacement := Hook{Key: ours[0].Key, Hash: "sha256:foreign", Command: "other-hook"}
	bin, state := fake(t, fakeState{Hooks: []Hook{replacement}, Trust: map[string]any{
		replacement.Key: map[string]any{"trusted_hash": replacement.Hash},
	}})
	original, _ := os.ReadFile(state)
	if _, err := Untrust(bin, "/", ours[:1]); err == nil {
		t.Fatal("accepted a different hook at the selected position")
	}
	after, _ := os.ReadFile(state)
	if string(after) != string(original) {
		t.Fatal("changed the replacement hook's trust")
	}
}

func TestGuardRejectsUnreadableOriginal(t *testing.T) {
	// Reading a directory as a config file fails even in elevated test runners.
	err := (*client)(nil).guardedWrite("", t.TempDir(), "version", "replace", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "for backup") {
		t.Fatalf("want backup read failure before launching a writer, got %v", err)
	}
}

func TestConflictDoesNotRemoveNewConfig(t *testing.T) {
	bin, state := fake(t, fakeState{})
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_CODEX_CONFLICT", "1")
	if err := Trust(bin, "/", ours); err == nil {
		t.Fatal("expected a version conflict")
	}
	got, err := os.ReadFile(state)
	if err != nil || string(got) != `{"user":"concurrent edit"}` {
		t.Fatal("concurrently created config was lost")
	}
}

func TestPostWriteVerificationPreservesFormattingEdit(t *testing.T) {
	bin, state := fake(t, fakeState{Hooks: []Hook{}}) // No hook can confirm trust.
	before, _ := os.ReadFile(state)
	t.Setenv("FAKE_CODEX_COMMENT", "1")
	err := Trust(bin, "/", ours)
	data, _ := os.ReadFile(state)
	if err == nil || !strings.HasSuffix(string(data), "\n") || load(state).Writes != 1 {
		t.Fatalf("lost intervening edit: %q, %v", data, err)
	}
	checkRecoveryBackup(t, state, before, err)
}

func checkRecoveryBackup(t *testing.T, state string, original []byte, issue error) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(state), ".agent-notifier-config-backup-*"))
	if err != nil || len(files) != 1 || !strings.Contains(issue.Error(), files[0]) {
		t.Fatalf("missing recovery location: %v, %v", files, issue)
	}
	data, err := os.ReadFile(files[0])
	if err != nil || string(data) != string(original) {
		t.Fatal("original configuration backup unavailable")
	}
}

func TestOwnKeepsOnlyOurHooksFromOurFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hooks.json")
	os.WriteFile(file, []byte("{}"), 0o600)
	hooks := []Hook{
		{Key: file + ":stop:0:0", Command: "/bin/agent-notifier hook codex done"},
		{Key: "/other/hooks.json:stop:0:0", Source: file, Command: "/bin/agent-notifier hook codex question"},
		{Key: "/other/hooks.json:stop:1:0", Source: "/other/hooks.json", Command: "/bin/agent-notifier hook codex done"},
		{Key: file + ":pre_tool_use:0:0", Command: "/bin/other-tool"},
	}
	isOurs := func(c string) bool { return strings.Contains(c, "agent-notifier hook codex") }
	own := Own(hooks, file, isOurs)
	if len(own) != 2 || own[0].Key != hooks[0].Key || own[1].Key != hooks[1].Key {
		t.Fatalf("own = %+v", own)
	}
}
