//go:build darwin

// Package macbundle creates and refreshes ~/Applications/Agent Notifier.app, the small app that
// owns Agent Notifier's notification permission and icon on macOS. It holds a copy of the
// agent-notifier binary, signed ad hoc on this Mac (no Apple developer account needed).
package macbundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/marvindepping/agent-notifier/assets"
	"github.com/marvindepping/agent-notifier/internal/version"
)

const (
	BundleID   = "io.github.marvindepping.agent-notifier"
	Name       = "Agent Notifier"
	lsregister = "/System/Library/Frameworks/CoreServices.framework/Versions/A/Frameworks/LaunchServices.framework/Versions/A/Support/lsregister"
)

// Dir is where the app lives. AGENT_NOTIFIER_APP_DIR overrides it (tests).
func Dir() string {
	if dir := os.Getenv("AGENT_NOTIFIER_APP_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Applications")
}

// Path is the app bundle.
func Path() string { return filepath.Join(Dir(), Name+".app") }

// Binary is the agent-notifier copy inside the bundle.
func Binary() string { return filepath.Join(Path(), "Contents", "MacOS", "agent-notifier") }

// InBundle reports whether the running program is a binary inside an .app bundle.
func InBundle() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.HasSuffix(filepath.Dir(exe), filepath.Join(".app", "Contents", "MacOS"))
}

func infoPlist() string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>` + BundleID + `</string>
	<key>CFBundleName</key><string>` + Name + `</string>
	<key>CFBundleDisplayName</key><string>` + Name + `</string>
	<key>CFBundleExecutable</key><string>agent-notifier</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>` + strings.TrimPrefix(version.Version, "v") + `</string>
	<key>CFBundleVersion</key><string>1</string>
	<key>LSMinimumSystemVersion</key><string>13.0</string>
	<key>LSUIElement</key><true/>
	<key>NSAppleEventsUsageDescription</key><string>Agent Notifier selects the terminal tab of the session you clicked.</string>
</dict>
</plist>
`
}

func fileHash(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil
	}
	return h.Sum(nil)
}

// sourceFile records the hash of the binary the bundle was made from; codesign changes
// the copy, so the copy itself cannot be compared.
func sourceFile() string { return filepath.Join(Path(), "Contents", "Resources", "source.sha256") }

// Current reports whether the bundle exists and was made from this program and icon.
func Current(exe string) bool {
	if err := CheckOwnership(); err != nil {
		return false
	}
	return currentContents(exe)
}

func currentContents(exe string) bool {
	want := fileHash(exe)
	got, err := os.ReadFile(sourceFile())
	if want == nil || err != nil || string(got) != hex.EncodeToString(want) {
		return false
	}
	icon, err := os.ReadFile(filepath.Join(Path(), "Contents", "Resources", "AppIcon.icns"))
	return err == nil && bytes.Equal(icon, assets.ICNS)
}

// Ensure creates or refreshes the bundle from exe when it is missing or outdated.
// The bundle is assembled beside the target under a lock and renamed into place, so
// concurrent workers never see a half-copied app.
func Ensure(exe string) error {
	return ensure(exe, func() { _ = exec.Command(lsregister, "-f", Path()).Run() })
}

func ensure(exe string, register func()) error {
	if Current(exe) {
		return nil
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(Dir(), "."+Name+".lock"))
	if err != nil {
		return err
	}
	defer unlock()
	existing, err := inspectBundle(Path())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existing != nil && currentContents(exe) {
		return nil
	}
	tmp, err := os.MkdirTemp(Dir(), "."+Name+"-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	app := filepath.Join(tmp, Name+".app")
	if err := assemble(app, exe); err != nil {
		os.RemoveAll(app)
		return err
	}
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		os.RemoveAll(app)
		return fmt.Errorf("codesign: %v: %s", err, out)
	}
	if _, err := inspectBundle(app); err != nil {
		os.RemoveAll(app)
		return fmt.Errorf("verify prepared app: %w", err)
	}
	flags := uint32(unix.RENAME_EXCL)
	if existing != nil {
		current, err := inspectBundle(Path())
		if err != nil || !os.SameFile(current, existing) {
			os.RemoveAll(app)
			return fmt.Errorf("%s changed while preparing the update", Path())
		}
		flags = unix.RENAME_SWAP
	}
	if err := unix.RenamexNp(app, Path(), flags); err != nil {
		os.RemoveAll(app) // The operation failed, so this is still the freshly built bundle.
		return err
	}
	if existing != nil {
		if err := discardBundle(app, existing); err != nil {
			return err
		}
	}
	register()
	return nil
}

func assemble(app, exe string) error {
	for _, dir := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(app, "Contents", dir), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(infoPlist()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Resources", "AppIcon.icns"), assets.ICNS, 0o644); err != nil {
		return err
	}
	// Notifications play named sounds from the app's own resources; the system sounds are
	// copied in so every event can have its own.
	for _, dir := range []string{"/System/Library/Sounds", "/Library/Sounds"} {
		for _, pattern := range []string{"*.aiff", "*.aif", "*.wav", "*.caf"} {
			sounds, _ := filepath.Glob(filepath.Join(dir, pattern))
			for _, src := range sounds {
				if data, err := os.ReadFile(src); err == nil {
					_ = os.WriteFile(filepath.Join(app, "Contents", "Resources", filepath.Base(src)), data, 0o644)
				}
			}
		}
	}
	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(app, "Contents", "MacOS", "agent-notifier"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(dst, hash), src); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(app, "Contents", "Resources", "source.sha256"), []byte(hex.EncodeToString(hash.Sum(nil))), 0o644)
}

// Remove deletes only an identified installation. Refresh and removal use the same lock.
func Remove() error {
	unlock, err := lock(filepath.Join(Dir(), "."+Name+".lock"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()
	existing, err := inspectBundle(Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(Dir(), "."+Name+"-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	moved := filepath.Join(tmp, Name+".app")
	if err := os.Rename(Path(), moved); err != nil {
		return err
	}
	return discardBundle(moved, existing)
}

func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errors.New("timed out waiting for " + path)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
