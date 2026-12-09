// Package assets embeds the Agent Notifier icon in the formats each platform needs.
// The files are generated from icon.svg and icon-macos.svg by scripts/icons.sh.
package assets

import _ "embed"

//go:embed icon.icns
var ICNS []byte

//go:embed icon-256.png
var PNG256 []byte

//go:embed icon-512.png
var PNG512 []byte

//go:embed icon.ico
var ICO []byte
