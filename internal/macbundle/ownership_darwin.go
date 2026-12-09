package macbundle

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// CheckOwnership recognizes bundles created by Agent Notifier, including earlier
// versions. Only an absent bundle returns an error matching os.ErrNotExist.
func CheckOwnership() error {
	_, err := inspectBundle(Path())
	return err
}

func inspectBundle(path string) (os.FileInfo, error) {
	root, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	invalid := fmt.Errorf("%s is not a recognized Agent Notifier installation", path)
	if !root.IsDir() {
		return nil, invalid
	}
	for _, name := range []string{"Contents", "Contents/MacOS", "Contents/Resources"} {
		info, err := os.Lstat(filepath.Join(path, name))
		if err != nil || !info.IsDir() {
			return nil, invalid
		}
	}
	for _, name := range []string{"Contents/Info.plist", "Contents/MacOS/agent-notifier", "Contents/Resources/source.sha256", "Contents/Resources/AppIcon.icns"} {
		info, err := os.Lstat(filepath.Join(path, name))
		if err != nil || !info.Mode().IsRegular() || (name == "Contents/MacOS/agent-notifier" && info.Mode().Perm()&0o100 == 0) {
			return nil, invalid
		}
	}
	receipt, err := os.ReadFile(filepath.Join(path, "Contents/Resources/source.sha256"))
	if err != nil || len(receipt) != sha256.Size*2 {
		return nil, invalid
	}
	var hash [sha256.Size]byte
	if _, err := hex.Decode(hash[:], receipt); err != nil {
		return nil, invalid
	}
	data, err := os.ReadFile(filepath.Join(path, "Contents/Info.plist"))
	if err != nil {
		return nil, invalid
	}
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Entries []struct {
				XMLName xml.Name
				Value   string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(data, &plist); err != nil {
		return nil, invalid
	}
	values := make(map[string]string)
	entries := plist.Dict.Entries
	for i := 0; i+1 < len(entries); i += 2 {
		if entries[i].XMLName.Local == "key" && entries[i+1].XMLName.Local == "string" {
			values[entries[i].Value] = entries[i+1].Value
		}
	}
	if values["CFBundleIdentifier"] != BundleID || values["CFBundleExecutable"] != "agent-notifier" {
		return nil, invalid
	}
	// All supported releases embed their main package path and sign the complete
	// bundle locally. The receipt alone identifies only the pre-signing source.
	build, err := buildinfo.ReadFile(filepath.Join(path, "Contents", "MacOS", "agent-notifier"))
	if err != nil || build.Path != "github.com/marvindepping/agent-notifier/cmd/agent-notifier" {
		return nil, invalid
	}
	if err := exec.Command("/usr/bin/codesign", "--verify", "--strict", path).Run(); err != nil {
		return nil, invalid
	}
	return root, nil
}

// discardBundle is called only after moving a bundle into a private directory.
// If another program replaced it during the move, preserve the displaced item.
func discardBundle(moved string, expected os.FileInfo) error {
	info, err := inspectBundle(moved)
	if err == nil && os.SameFile(info, expected) {
		return os.RemoveAll(moved)
	}
	if err := unix.RenamexNp(moved, Path(), unix.RENAME_EXCL); err == nil {
		return fmt.Errorf("%s was changed concurrently and has been left in place", Path())
	}
	return fmt.Errorf("%s was changed concurrently; the displaced item is preserved at %s", Path(), moved)
}
