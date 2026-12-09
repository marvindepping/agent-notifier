// Package version is Agent Notifier's version. Release builds set it with
// -ldflags "-X github.com/marvindepping/agent-notifier/internal/version.Version=v0.1.0";
// builds from `go install …@version` report the module version instead.
package version

import "runtime/debug"

var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		Version = info.Main.Version
	}
}
