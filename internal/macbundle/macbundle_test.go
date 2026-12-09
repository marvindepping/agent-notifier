//go:build darwin

package macbundle

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func buildAgentNotifier(t *testing.T, version string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "agent-notifier")
	flags := "-s -w -X github.com/marvindepping/agent-notifier/internal/version.Version=" + version
	if out, err := exec.Command("go", "build", "-ldflags", flags, "-o", exe, "../../cmd/agent-notifier").CombinedOutput(); err != nil {
		t.Fatalf("build Agent Notifier: %v: %s", err, out)
	}
	return exe
}

func signFixture(t *testing.T, app string) {
	t.Helper()
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatalf("sign fixture: %v: %s", err, out)
	}
}

func TestEnsureBuildsAndRefreshes(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
	old := buildAgentNotifier(t, "v0.0.1")
	if Current(old) {
		t.Fatal("current before creation")
	}
	if err := ensure(old, func() {}); err != nil {
		t.Fatal(err)
	}
	if !Current(old) {
		t.Fatal("not current after Ensure")
	}
	plist, _ := os.ReadFile(filepath.Join(Path(), "Contents", "Info.plist"))
	if len(plist) == 0 {
		t.Fatal("no Info.plist")
	}
	for _, want := range []string{
		"<key>CFBundleIdentifier</key><string>io.github.marvindepping.agent-notifier</string>",
		"<key>CFBundleName</key><string>Agent Notifier</string>",
		"<key>CFBundleDisplayName</key><string>Agent Notifier</string>",
		"<key>CFBundleExecutable</key><string>agent-notifier</string>",
	} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("missing bundle metadata %q", want)
		}
	}
	// A changed binary makes the bundle outdated, and Ensure replaces it.
	exe := buildAgentNotifier(t, "v0.0.2")
	if Current(exe) {
		t.Fatal("current with a changed binary")
	}
	if err := ensure(exe, func() {}); err != nil || !Current(exe) {
		t.Fatalf("refresh failed: %v", err)
	}
	entries, _ := os.ReadDir(Dir())
	for _, e := range entries {
		if e.IsDir() && e.Name() != Name+".app" {
			t.Errorf("leftover %s", e.Name())
		}
	}
	// A missing source and a signable non-Agent Notifier source both leave the
	// existing app available.
	for _, invalid := range []string{filepath.Join(t.TempDir(), "missing"), "/usr/bin/true"} {
		if err := ensure(invalid, func() { t.Fatal("registered an invalid replacement") }); err == nil || !Current(exe) {
			t.Fatal("failed update lost the installed app", err)
		}
	}
	for range 2 {
		if err := Remove(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(Path()); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("owned bundle still present", err)
		}
	}
}

func TestForeignAppIsPreserved(t *testing.T) {
	exe := buildAgentNotifier(t, "v0.0.1")
	for _, conflict := range []string{"foreign directory", "bundle symlink", "executable symlink", "resource directory symlink", "foreign identifier", "invalid receipt", "non-Agent Notifier executable", "not executable", "broken signature"} {
		t.Run(conflict, func(t *testing.T) {
			t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
			actual := Path()
			if conflict == "bundle symlink" {
				actual = filepath.Join(t.TempDir(), "elsewhere.app")
				if err := os.Symlink(actual, Path()); err != nil {
					t.Fatal(err)
				}
			}
			input := exe
			if conflict == "non-Agent Notifier executable" {
				input = "/usr/bin/true"
			}
			if err := assemble(actual, input); err != nil {
				t.Fatal(err)
			}
			signFixture(t, actual)
			marker := filepath.Join(actual, "Contents/Info.plist")
			switch conflict {
			case "foreign directory":
				if err := os.RemoveAll(filepath.Join(actual, "Contents")); err != nil {
					t.Fatal(err)
				}
				marker = filepath.Join(actual, "user-owned")
				if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "executable symlink":
				if err := os.Remove(Binary()); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(exe, Binary()); err != nil {
					t.Fatal(err)
				}
			case "resource directory symlink":
				resources := filepath.Join(actual, "Contents/Resources")
				target := filepath.Join(t.TempDir(), "resources")
				if err := os.Rename(resources, target); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, resources); err != nil {
					t.Fatal(err)
				}
			case "foreign identifier":
				if err := os.WriteFile(filepath.Join(actual, "Contents/Info.plist"), []byte("<plist><dict/></plist>"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "invalid receipt":
				if err := os.WriteFile(sourceFile(), []byte("foreign"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "not executable":
				if err := os.Chmod(Binary(), 0o644); err != nil {
					t.Fatal(err)
				}
			case "broken signature":
				// The package path, receipt, plist identity and icon remain valid.
				if err := os.WriteFile(filepath.Join(actual, "Contents/Resources/unsealed"), []byte("keep"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(marker)
			if err != nil {
				t.Fatal(err)
			}
			if Current(exe) || CheckOwnership() == nil {
				t.Fatal("foreign app recognized")
			}
			if err := ensure(exe, func() { t.Fatal("registered a foreign app") }); err == nil {
				t.Fatal("installation accepted the foreign app")
			}
			if err := Remove(); err == nil {
				t.Fatal("removal accepted the foreign app")
			}
			if _, err := os.Lstat(Path()); err != nil {
				t.Fatal("foreign bundle path lost", err)
			}
			if data, err := os.ReadFile(marker); err != nil || !bytes.Equal(data, before) {
				t.Fatal("foreign path or contents lost", err)
			}
		})
	}
}

func TestDiscardRestoresAChangedPath(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
	exe := buildAgentNotifier(t, "v0.0.1")
	original, moved := filepath.Join(Dir(), "original.app"), filepath.Join(Dir(), "moved.app")
	if err := assemble(original, exe); err != nil {
		t.Fatal(err)
	}
	signFixture(t, original)
	expected, err := inspectBundle(original)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	other, err := os.Lstat(moved)
	if err != nil {
		t.Fatal(err)
	}
	if err := discardBundle(moved, expected); err == nil {
		t.Fatal("concurrent change not reported")
	}
	restored, err := os.Lstat(Path())
	if err != nil || !os.SameFile(restored, other) {
		t.Fatal("displaced bundle was lost", err)
	}
}

func TestFailedBundleSwapPreservesInstallation(t *testing.T) {
	t.Setenv("AGENT_NOTIFIER_APP_DIR", t.TempDir())
	exe := buildAgentNotifier(t, "v0.0.1")
	if err := ensure(exe, func() {}); err != nil {
		t.Fatal(err)
	}
	// A user-immutable bundle cannot be renamed, even by its owner.
	if err := unix.Chflags(Path(), unix.UF_IMMUTABLE); err != nil {
		t.Skip("filesystem does not allow the user-immutable flag:", err)
	}
	t.Cleanup(func() {
		if err := unix.Chflags(Path(), 0); err != nil {
			t.Error(err)
		}
	})
	if err := ensure(buildAgentNotifier(t, "v0.0.2"), func() { t.Fatal("registered a failed update") }); err == nil || !Current(exe) {
		t.Fatal("failed atomic swap lost the previous app", err)
	}
}
