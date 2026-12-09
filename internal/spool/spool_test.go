package spool

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestWriteTakeIsPrivateAndOneShot(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", t.TempDir())
	path, err := Write("hook", Envelope{V: Version, Agent: "claude", Kind: "done", Payload: []byte(`{"a":1}`)})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	dir, _ := os.Stat(Dir())
	if runtime.GOOS != "windows" && (info.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700) {
		t.Fatalf("modes: file %v dir %v", info.Mode().Perm(), dir.Mode().Perm())
	}
	var env Envelope
	if err := Take(path, &env); err != nil || env.Agent != "claude" || string(env.Payload) != `{"a":1}` {
		t.Fatalf("take: %v %+v", err, env)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("spool file not deleted")
	}
}

func TestTakeRejectsOutsideFiles(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", t.TempDir())
	outside := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(outside, []byte(`{}`), 0o600)
	var v map[string]any
	if err := Take(outside, &v); err == nil {
		t.Fatal("accepted a file outside the spool")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("deleted a file outside the spool")
	}
}

func TestPrune(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_STATE_DIR", t.TempDir())
	path, _ := Write("hook", Envelope{V: Version})
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(path, old, old)
	fresh, _ := Write("hook", Envelope{V: Version})
	Prune(24 * time.Hour)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("old file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("fresh file removed")
	}
}
