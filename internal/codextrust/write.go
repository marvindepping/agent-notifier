package codextrust

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
)

// Missing and empty files are different snapshots.
func readConfig(file string) ([]byte, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func matchesFile(file string, want []byte) bool {
	got, err := readConfig(file)
	return err == nil && (want == nil) == (got == nil) && bytes.Equal(want, got)
}

// Codex's TOML writer has produced unreadable files for some valid commented tables.
// Exercise the exact edit on a private copy first; only Codex writes the live config.
func preview(bin, mode string, original []byte, change map[string]any) ([]byte, error) {
	dir, err := os.MkdirTemp("", "agent-notifier-codex-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "config.toml")
	if original != nil {
		if err := os.WriteFile(file, original, 0o600); err != nil {
			return nil, err
		}
	}
	c, err := startIn(bin, dir)
	if err != nil {
		return nil, err
	}
	defer c.close()
	// Relative paths resolve against the temporary home, so its semantic version
	// can differ from the live version even though we copied the same bytes.
	written, err := c.writeState(mode, change, file, "")
	if err != nil {
		return nil, err
	}
	expected, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	// Replaying the same idempotent edit forces Codex to parse the TOML it just wrote.
	// Unlike config/read this doesn't try to load user-relative model instructions,
	// agent definitions or other resources that belong only to the live profile.
	again, err := c.writeState(mode, change, file, written)
	if err != nil {
		return nil, err
	}
	if again != written {
		return nil, errors.New("Codex did not reproduce the hook trust configuration")
	}
	return expected, nil
}

func (c *client) verifyState(want map[string]any) error {
	got, _, _, err := c.userState()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(got, want) {
		return errors.New("Codex did not confirm the requested hook trust table")
	}
	return nil
}

// guardedWrite uses Codex's version check for both the edit and any compensation.
// Its version describes parsed settings, so also compare bytes before compensating:
// comments and formatting can change without changing the version.
func (c *client) guardedWrite(bin, file, version, mode string, before, change map[string]any, check func() error) error {
	if file == "" || version == "" {
		return errors.New("Codex did not identify a versioned user configuration file")
	}
	original, err := readConfig(file)
	if err != nil {
		return fmt.Errorf("reading the Codex configuration for backup: %w", err)
	}
	want := change
	if mode == "upsert" {
		want = maps.Clone(before)
		maps.Copy(want, change)
	}
	expected, err := preview(bin, mode, original, change)
	if err != nil {
		return fmt.Errorf("Codex could not verify the edit on a private copy: %w", err)
	}
	var backup string
	if original != nil {
		f, err := os.CreateTemp(filepath.Dir(file), ".agent-notifier-config-backup-*")
		if err != nil {
			return err
		}
		backup = f.Name()
		_, writeErr := f.Write(original)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			os.Remove(backup)
			return fmt.Errorf("backing up the Codex configuration: %w", err)
		}
	}
	defer func() {
		if backup != "" {
			os.Remove(backup)
		}
	}()
	if !matchesFile(file, original) {
		return errors.New("Codex configuration changed during setup; retry with the new settings")
	}
	written, err := c.writeState(mode, change, file, version)
	if errors.Is(err, errVersionConflict) {
		return err // Codex rejected the stale version without applying this write.
	}
	if err == nil {
		err = c.verifyState(want)
		if err == nil {
			err = check()
		}
		if err == nil {
			return nil
		}
	}
	if matchesFile(file, original) {
		return err
	}
	if written != "" && matchesFile(file, expected) {
		// Codex itself restores the trust table and rejects any intervening version.
		// Preview the reverse edit too, including a reload of the resulting config.
		if _, undo := preview(bin, "replace", expected, before); undo == nil && matchesFile(file, expected) {
			if _, undo = c.writeState("replace", before, file, written); undo == nil {
				undo = c.verifyState(before)
			}
			if undo == nil {
				if original != nil && !matchesFile(file, original) {
					path := backup
					backup = ""
					return fmt.Errorf("%w; Codex restored the previous hook trust settings; original file bytes saved in %s", err, path)
				}
				return fmt.Errorf("%w; Codex restored the previous hook trust settings", err)
			}
			err = errors.Join(err, fmt.Errorf("restoring hook trust: %w", undo))
		}
	}
	if backup != "" {
		path := backup
		backup = "" // Keep it when the live outcome is unknown or another edit intervened.
		return fmt.Errorf("%w; inspect %s before retrying; original bytes saved in %s", err, file, path)
	}
	return fmt.Errorf("%w; inspect %s before retrying (it did not exist before setup)", err, file)
}
