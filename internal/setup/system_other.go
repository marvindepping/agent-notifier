//go:build !darwin && !linux && !windows

package setup

func InstallSystem() (string, error) { return "No system integration on this platform.", nil }

func RemoveSystem() error { return nil }

func SystemStatus() string { return "system integration: unsupported" }
