package notify

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"net/url"
	"regexp"
	"strings"
)

// AUMID is the application identity Windows shows toasts under; install registers its
// display name and icon.
const AUMID = "agent-notifier"

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// ToastXML builds the toast. With a click token, a click opens agent-notifier://click, which
// Windows hands to the registered agent-notifier.exe.
func ToastXML(n Note, withClick bool) string {
	head := `<toast>`
	if withClick && n.Click != "" {
		head = `<toast activationType="protocol" launch="` + xmlText("agent-notifier://click?d="+url.QueryEscape(n.Click)) + `">`
	}
	audio := `<audio silent="true"/>`
	if n.Sound != "" {
		audio = `<audio src="ms-winsoundevent:Notification.` + winSound(n.Sound) + `"/>`
	}
	return head + `<visual><binding template="ToastGeneric"><text>` + xmlText(n.Title) + `</text><text>` +
		xmlText(n.Body) + `</text></binding></visual>` + audio + `</toast>`
}

// toastTag keeps one toast per session: Windows limits tags to 64 characters.
func toastTag(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// ToastScript is the Windows PowerShell 5.1 script that shows the toast. The XML travels
// base64-encoded, so no quoting can break the script.
func ToastScript(n Note, withClick bool) string {
	payload := base64.StdEncoding.EncodeToString([]byte(ToastXML(n, withClick)))
	return `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + payload + `')))
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
$toast.Tag = '` + toastTag(n.ID) + `'
$toast.Group = 'agent-notifier'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('` + AUMID + `').Show($toast)
`
}

var winSoundName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.]{0,40}$`)

// winSound maps a settings name to a Windows notification sound ("Reminder", "Looping.Alarm").
func winSound(name string) string {
	if strings.EqualFold(name, "default") || !winSoundName.MatchString(name) {
		return "Default"
	}
	return name
}
