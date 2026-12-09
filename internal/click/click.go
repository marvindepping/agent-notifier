// Package click encodes where a banner click should go. The data is signed with a
// per-install key: on Windows the click arrives through an agent-notifier:// link, which any web
// page could also open, so unsigned data is ignored and every field is validated again.
package click

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/origin"
)

var b64 = base64.RawURLEncoding

// Encode signs an origin as "<payload>.<signature>", both base64url.
func Encode(o origin.Origin, key []byte) (string, error) {
	data, err := json.Marshal(o)
	if err != nil {
		return "", err
	}
	payload := b64.EncodeToString(data)
	return payload + "." + b64.EncodeToString(sign(payload, key)), nil
}

func sign(payload string, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

var ErrInvalid = errors.New("invalid click data")

// Open verifies a click with this installation's key before any desktop action.
func Open(token string) (origin.Origin, error) {
	key, err := config.Key()
	if err != nil {
		return origin.Origin{}, err
	}
	return Decode(token, key)
}

// Decode checks the signature and every field, and returns the origin to act on.
func Decode(token string, key []byte) (origin.Origin, error) {
	payload, signature, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || len(token) > 16<<10 {
		return origin.Origin{}, ErrInvalid
	}
	got, err := b64.DecodeString(signature)
	if err != nil || !hmac.Equal(got, sign(payload, key)) {
		return origin.Origin{}, ErrInvalid
	}
	data, err := b64.DecodeString(payload)
	if err != nil {
		return origin.Origin{}, ErrInvalid
	}
	var o origin.Origin
	if json.Unmarshal(data, &o) != nil {
		return origin.Origin{}, ErrInvalid
	}
	return sanitize(o), nil
}

var (
	sessionID         = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z-]{7,63}$`)
	openCodeSessionID = regexp.MustCompile(`^ses_[0-9A-Za-z]{1,64}$`)
	ttyPath           = regexp.MustCompile(`^/dev/(ttys?\d+|pts/\d+)$`)
	tmuxPane          = regexp.MustCompile(`^%\d+$`)
)

// sanitize drops every field that does not pass validation, so a bad field can only
// remove a step from the click, never add one.
func sanitize(o origin.Origin) origin.Origin {
	agent := event.Agent(o.Agent)
	if !agent.Valid() {
		o.Agent = ""
	}
	if !sessionID.MatchString(o.Session) && !(agent == event.OpenCode && openCodeSessionID.MatchString(o.Session)) {
		o.Session = ""
	}
	if _, ok := origin.Info(o.Editor); !ok {
		o.Editor, o.Chat, o.Window = "", false, ""
	}
	if o.Session == "" || (agent != event.Claude && agent != event.Codex) {
		o.Chat = false
	}
	o.Cwd = existingPath(o.Cwd, false)
	o.Window = existingPath(o.Window, false)
	if !origin.ValidBundleID(o.TermApp) {
		o.TermApp = ""
	}
	if !ttyPath.MatchString(o.TTY) {
		o.TTY = ""
	}
	if !tmuxPane.MatchString(o.TmuxPane) {
		o.TmuxPane, o.TmuxSocket = "", ""
	}
	o.TmuxSocket = existingPath(o.TmuxSocket, true)
	ancestors := o.Ancestors[:0]
	for _, pid := range o.Ancestors {
		if pid > 4 && len(ancestors) < 16 {
			ancestors = append(ancestors, pid)
		}
	}
	o.Ancestors = ancestors
	return o
}

// existingPath keeps an absolute, existing path (a socket when socket is set), else "".
func existingPath(path string, socket bool) string {
	if path == "" || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if socket && info.Mode()&os.ModeSocket == 0 {
		return ""
	}
	return filepath.Clean(path)
}
