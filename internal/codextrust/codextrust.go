// Package codextrust finds the Codex program and manages trust for Agent Notifier's hooks through
// Codex's own app server: Codex runs a hook only after it was trusted, and the trust is
// written and checked by Codex itself, exactly as its /hooks screen does.
package codextrust

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Hook is one hook as Codex reports it.
type Hook struct {
	Key     string `json:"key"`
	Command string `json:"command"`
	Hash    string `json:"currentHash"`
	Status  string `json:"trustStatus"`
	Source  string `json:"sourcePath"`
}

// Trusted reports whether Codex runs the hook.
func (h Hook) Trusted() bool { return h.Status == "trusted" }

// Own keeps the hooks that come from hooksFile (by Codex's source path or key) and whose
// command isOurs accepts: Agent Notifier trusts and untrusts only its own entries.
func Own(hooks []Hook, hooksFile string, isOurs func(command string) bool) []Hook {
	var own []Hook
	for _, h := range hooks {
		fromFile := strings.HasPrefix(h.Key, hooksFile+":")
		if !fromFile && h.Source != "" {
			a, errA := os.Stat(h.Source)
			b, errB := os.Stat(hooksFile)
			fromFile = errA == nil && errB == nil && os.SameFile(a, b)
		}
		if fromFile && isOurs(h.Command) {
			own = append(own, h)
		}
	}
	return own
}

// FindBinary returns a working codex program. bundled is set for the copy inside an editor
// extension, which needs --no-daemon to run in a terminal.
func FindBinary() (path string, bundled bool) {
	if p, err := exec.LookPath("codex"); err == nil && works(p) {
		return p, false
	}
	home, _ := os.UserHomeDir()
	exe := "codex"
	if runtime.GOOS == "windows" {
		exe = "codex.exe"
	}
	var found []string
	for _, editor := range []string{".vscode", ".vscode-insiders", ".cursor", ".windsurf", ".vscode-oss"} {
		matches, _ := filepath.Glob(filepath.Join(home, editor, "extensions", "openai.chatgpt-*", "bin", "*", exe))
		found = append(found, matches...)
	}
	// The newest extension version first.
	sort.Slice(found, func(i, j int) bool { return modTime(found[i]).After(modTime(found[j])) })
	for _, p := range found {
		if works(p) {
			return p, true
		}
	}
	return "", false
}

func modTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func works(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, path, "--version").Run() == nil
}

// client talks JSON-RPC to one `codex app-server` process.
type client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  *bufio.Scanner
	nextID int
	ctx    context.Context
	cancel context.CancelFunc
}

func start(bin string) (*client, error) {
	return startIn(bin, "")
}

func startIn(bin, configHome string) (*client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	cmd := exec.CommandContext(ctx, bin, "app-server")
	if configHome != "" {
		cmd.Dir = configHome
		cmd.Env = append(cmd.Environ(), "CODEX_HOME="+configHome)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 64<<10), 32<<20)
	c := &client{cmd: cmd, stdin: stdin, lines: lines, nextID: 1, ctx: ctx, cancel: cancel}
	result, err := c.call("initialize", map[string]any{"clientInfo": map[string]any{"name": "agent-notifier", "version": "1"}})
	if err != nil {
		c.close()
		return nil, err
	}
	if configHome != "" {
		var init struct{ CodexHome string }
		if err := json.Unmarshal(result, &init); err != nil || !sameDirectory(init.CodexHome, configHome) {
			c.close()
			return nil, errors.New("Codex did not select the temporary user layer")
		}
	}
	if err := c.send(map[string]any{"jsonrpc": "2.0", "method": "initialized"}); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func sameDirectory(a, b string) bool {
	first, errA := os.Stat(a)
	second, errB := os.Stat(b)
	return errA == nil && errB == nil && first.IsDir() && os.SameFile(first, second)
}

func (c *client) close() {
	c.stdin.Close()
	_ = c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	c.cancel()
}

func (c *client) send(v any) error {
	data, _ := json.Marshal(v)
	_, err := c.stdin.Write(append(data, '\n'))
	return err
}

var errVersionConflict = errors.New("Codex configuration version conflict")

func (c *client) call(method string, params any) (json.RawMessage, error) {
	id := c.nextID
	c.nextID++
	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for c.lines.Scan() {
		var msg struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string          `json:"message"`
				Data    json.RawMessage `json:"data"`
			} `json:"error"`
		}
		if json.Unmarshal(c.lines.Bytes(), &msg) != nil || msg.ID == nil || *msg.ID != id {
			continue
		}
		if msg.Error != nil {
			var data struct {
				WriteError string `json:"config_write_error_code"`
			}
			if json.Unmarshal(msg.Error.Data, &data) == nil && data.WriteError == "configVersionConflict" {
				return nil, fmt.Errorf("%w: %s", errVersionConflict, msg.Error.Message)
			}
			return nil, fmt.Errorf("codex %s: %s", method, msg.Error.Message)
		}
		return msg.Result, nil
	}
	if c.ctx.Err() != nil {
		return nil, errors.New("codex did not answer in time")
	}
	return nil, errors.New("codex app server ended without an answer")
}

// list returns the hooks Codex sees from dir. Errors Codex reports while loading its
// configuration count as failure: an empty list from a broken config proves nothing.
func (c *client) list(dir string) ([]Hook, error) {
	result, err := c.call("hooks/list", map[string]any{"cwds": []string{dir}})
	if err != nil {
		return nil, err
	}
	var listing struct {
		Data []struct {
			Hooks  []Hook `json:"hooks"`
			Errors []struct {
				Message string `json:"message"`
				Path    string `json:"path"`
			} `json:"errors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result, &listing); err != nil {
		return nil, fmt.Errorf("codex hooks/list: %w", err)
	}
	seen := map[string]bool{}
	var hooks []Hook
	for _, d := range listing.Data {
		if len(d.Errors) > 0 {
			return nil, fmt.Errorf("codex reports a problem in %s: %s", d.Errors[0].Path, d.Errors[0].Message)
		}
		for _, h := range d.Hooks {
			if !seen[h.Key] {
				seen[h.Key] = true
				hooks = append(hooks, h)
			}
		}
	}
	return hooks, nil
}

// userState reads the trust table of the user's config.toml with its version, so a
// later write fails instead of overwriting a change made in between.
func (c *client) userState() (state map[string]any, file, version string, err error) {
	result, err := c.call("config/read", map[string]any{"includeLayers": true})
	if err != nil {
		return nil, "", "", err
	}
	var read struct {
		Layers []struct {
			Name struct {
				Type string `json:"type"`
				File string `json:"file"`
			} `json:"name"`
			Version string `json:"version"`
			Config  struct {
				Hooks struct {
					State map[string]any `json:"state"`
				} `json:"hooks"`
			} `json:"config"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(result, &read); err != nil {
		return nil, "", "", fmt.Errorf("codex config/read: %w", err)
	}
	for _, l := range read.Layers {
		if l.Name.Type == "user" {
			if l.Config.Hooks.State == nil {
				l.Config.Hooks.State = map[string]any{}
			}
			return l.Config.Hooks.State, l.Name.File, l.Version, nil
		}
	}
	return nil, "", "", errors.New("Codex did not report its user configuration layer")
}

func (c *client) writeState(mode string, value map[string]any, file, version string) (string, error) {
	params := map[string]any{"keyPath": "hooks.state", "mergeStrategy": mode, "value": value, "filePath": file}
	if version != "" {
		params["expectedVersion"] = version
	}
	result, err := c.call("config/value/write", params)
	if err != nil {
		return "", err
	}
	var receipt struct{ Version string }
	if json.Unmarshal(result, &receipt) != nil || receipt.Version == "" {
		return "", errors.New("Codex did not confirm the written configuration version")
	}
	return receipt.Version, nil
}

// List asks Codex which hooks it sees from dir.
func List(bin, dir string) ([]Hook, error) {
	c, err := start(bin)
	if err != nil {
		return nil, err
	}
	defer c.close()
	return c.list(dir)
}

// Trust has Codex record the hooks as trusted, then checks that Codex still loads its
// configuration and confirms every hook by key and hash.
func Trust(bin, dir string, hooks []Hook) error {
	c, err := start(bin)
	if err != nil {
		return err
	}
	defer c.close()
	before, file, version, err := c.userState()
	if err != nil {
		return err
	}
	value := map[string]any{}
	for _, h := range hooks {
		if h.Key == "" || !strings.HasPrefix(h.Hash, "sha256:") {
			return fmt.Errorf("unexpected hook data from codex: %+v", h)
		}
		value[h.Key] = map[string]any{"trusted_hash": h.Hash}
	}
	return c.guardedWrite(bin, file, version, "upsert", before, value, func() error {
		after, err := c.list(dir)
		if err != nil {
			return err
		}
		trusted := map[string]string{}
		for _, h := range after {
			if h.Trusted() {
				trusted[h.Key] = h.Hash
			}
		}
		for _, h := range hooks {
			if trusted[h.Key] != h.Hash {
				return fmt.Errorf("codex does not confirm trust for %s", h.Key)
			}
		}
		return nil
	})
}

// Untrust removes trust only for the same hooks that were identified for removal.
// Afterwards Codex must still load its configuration and list its hooks.
func Untrust(bin, dir string, selected []Hook) (int, error) {
	c, err := start(bin)
	if err != nil {
		return 0, err
	}
	defer c.close()
	state, file, version, err := c.userState()
	if err != nil {
		return 0, err
	}
	listed, err := c.list(dir)
	if err != nil {
		return 0, err
	}
	current := make(map[string]Hook, len(listed))
	for _, h := range listed {
		current[h.Key] = h
	}
	removed := 0
	next := maps.Clone(state)
	for _, h := range selected {
		at := current[h.Key]
		if h.Hash == "" || at.Hash != h.Hash || at.Command != h.Command {
			return 0, fmt.Errorf("Codex hook changed at %s; retry uninstall", h.Key)
		}
		entry, _ := state[h.Key].(map[string]any)
		if entry["trusted_hash"] != h.Hash {
			if h.Trusted() {
				return 0, fmt.Errorf("Codex trust changed at %s; retry uninstall", h.Key)
			}
			continue // A stale hash at this position cannot identify one of our hooks.
		}
		delete(next, h.Key)
		removed++
	}
	if removed == 0 {
		return 0, nil
	}
	err = c.guardedWrite(bin, file, version, "replace", state, next, func() error {
		_, err := c.list(dir)
		return err
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}
