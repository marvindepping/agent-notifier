package setup

import (
	"encoding/base64"
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/marvindepping/agent-notifier/internal/focus"
)

// PowerShell also recognizes the four Unicode single quotation marks as
// delimiters. Prefix each with an ASCII apostrophe to keep it literal.
var powerShellQuote = strings.NewReplacer("'", "''", "‘", "'‘", "’", "'’", "‚", "'‚", "‛", "'‛")
var literalPowerShellHook = regexp.MustCompile(`^& '((?:[^'‘’‚‛\r\n]|'['‘’‚‛])+)' ([a-z0-9-]+(?: [a-z0-9-]+)*)$`)
var portableProgramPath = regexp.MustCompile(`^[a-zA-Z0-9._~:/-]+$`)

func powerShellHook(bin, args string) string {
	return "& '" + powerShellQuote.Replace(bin) + "' " + args
}

// Accept exactly one literal Agent Notifier binary followed by plain words. Each
// integration checks its exact argument string before claiming ownership.
func parsePowerShellHook(command string) (args string, ok bool) {
	m := literalPowerShellHook.FindStringSubmatch(command)
	if m == nil {
		return "", false
	}
	// Escapes can occur only in directory names when the basename matches.
	name := baseName(m[1])
	return m[2], strings.EqualFold(name, "agent-notifier.exe") || name == "agent-notifier"
}

const encodedPowerShellArgs = " -NoProfile -NonInteractive -EncodedCommand "
const legacyPowerShellPrefix = "powershell.exe" + encodedPowerShellArgs

// Windows resolves this from its system directory. The default models Windows in
// the cross-platform hook format tests.
var encodedPowerShellPrefix = "C:/Windows/System32/WindowsPowerShell/v1.0/powershell.exe" + encodedPowerShellArgs
var encodedShellError error

// The unquoted program must parse identically in cmd, PowerShell and Git Bash.
func windowsCommand(bin, args string) string {
	path := strings.ReplaceAll(bin, `\`, "/")
	if portableProgramPath.MatchString(path) {
		return path + " " + args
	}
	return encodedPowerShellHook(bin, args)
}

func encodedPowerShellHook(bin, args string) string {
	return encodedPowerShellPrefix + focus.EncodePS(powerShellHook(bin, args))
}

func parseEncodedPowerShellHook(command string) (args string, ok bool) {
	encoded, ok := strings.CutPrefix(command, encodedPowerShellPrefix)
	if !ok {
		encoded, ok = strings.CutPrefix(command, legacyPowerShellPrefix)
		if !ok {
			return "", false
		}
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	script := string(utf16.Decode(units))
	if focus.EncodePS(script) != encoded {
		return "", false
	}
	return parsePowerShellHook(script)
}
