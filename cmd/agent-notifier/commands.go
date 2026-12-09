package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/marvindepping/agent-notifier/internal/app"
	"github.com/marvindepping/agent-notifier/internal/codextrust"
	"github.com/marvindepping/agent-notifier/internal/config"
	"github.com/marvindepping/agent-notifier/internal/event"
	"github.com/marvindepping/agent-notifier/internal/logx"
	"github.com/marvindepping/agent-notifier/internal/setup"
	"github.com/marvindepping/agent-notifier/internal/version"
	"golang.org/x/term"
)

func install(args []string) error {
	integrations := setup.Integrations()
	selected := make(map[string]bool)
	hooks := true
	trust := "ask"
	for _, a := range args {
		switch a {
		case "--no-hooks":
			hooks = false
		case "--trust-codex":
			trust = "yes"
		case "--no-trust-codex":
			trust = "no"
		default:
			if !slices.ContainsFunc(integrations, func(i setup.Integration) bool { return i.InstallFlag() == a }) {
				return fmt.Errorf("unknown option %q", a)
			}
			selected[a] = true
		}
	}
	if err := config.WriteDefault(); err != nil {
		return err
	}
	if _, err := config.Key(); err != nil {
		return err
	}
	msg, err := setup.InstallSystem()
	if err != nil {
		return fmt.Errorf("system integration: %w", err)
	}
	fmt.Println(msg)
	if !hooks {
		return nil
	}
	bin, err := setup.HookBinary()
	if err != nil {
		return fmt.Errorf("hook executable: %w", err)
	}
	var problems []error
	found := false
	for _, integration := range integrations {
		if len(selected) == 0 {
			detected, err := integration.Detected()
			if err != nil {
				problems = append(problems, err)
				continue
			}
			if !detected {
				continue
			}
		} else if !selected[integration.InstallFlag()] {
			continue
		}
		found = true
		res, err := integration.Apply(integration.File, bin)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", integration.Agent.Label(), err))
			continue
		}
		fmt.Printf("%s: %s in %s\n", integration.Agent.Label(), changed(res.Changed), res.File)
		if integration.Flag == "--grok-window" {
			fmt.Println("  The Agents Window shares this hook file with earlier Cursor versions.")
		}
		if integration.Agent == event.Claude || integration.Agent == event.Codex {
			warnOthers(res.File)
		}
		if integration.Agent == event.Codex {
			if err := trustCodex(trust, bin); err != nil {
				problems = append(problems, fmt.Errorf("Codex hook trust: %w", err))
			}
		}
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	if !found {
		fmt.Println("No supported agent configuration found. Use an agent flag from \"agent-notifier help\" to install its hooks.")
	}
	fmt.Println(`Done. Run "agent-notifier test" to see a banner.`)
	return nil
}

// trustCodex makes sure Codex runs Agent Notifier's hooks. Codex only runs hooks a person has
// trusted; with the user's yes, Codex itself records the trust through its app server, and
// Agent Notifier checks each hook with Codex afterwards.
func trustCodex(mode, hookBinary string) error {
	bin, bundled := codextrust.FindBinary()
	manual := func() {
		shell := "a terminal"
		if runtime.GOOS == "windows" {
			shell = "PowerShell"
		}
		fmt.Printf("  Codex runs new hooks only after you trust them once. In %s, run:\n", shell)
		fmt.Println("    " + setup.ManualCodexCommand(bin, bundled))
		fmt.Println("  then open /hooks, trust the Agent Notifier hooks and quit with /quit.")
	}
	if bin == "" {
		manual()
		if mode == "yes" {
			return errors.New("Codex was not found")
		}
		return nil
	}
	home, _ := os.UserHomeDir()
	hooks, err := codextrust.List(bin, home)
	if err != nil {
		manual()
		if mode == "yes" {
			return err
		}
		fmt.Println("  Could not ask Codex about its hooks:", err)
		return nil
	}
	own := ownCodexHooks(hooks, hookBinary)
	if len(own) != len(setup.CodexHooks) {
		err := errors.New("Codex did not list all Agent Notifier hooks; check that hooks are enabled")
		if mode == "yes" {
			return err
		}
		fmt.Println(" ", err)
		return nil
	}
	var pending []codextrust.Hook
	for _, h := range own {
		if !h.Trusted() {
			pending = append(pending, h)
		}
	}
	if len(pending) == 0 {
		fmt.Println("  Codex trusts the Agent Notifier hooks.")
		return nil
	}
	switch mode {
	case "no":
		manual()
		return nil
	case "ask":
		if !interactive() {
			manual()
			return nil
		}
		fmt.Printf("  Codex only runs hooks you trust. Trust these %s now?\n", hookCount(len(pending)))
		for _, h := range pending {
			fmt.Println("    " + h.Command)
		}
		fmt.Print("  Trust them? [Y/n] ")
		answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
		a := strings.ToLower(strings.TrimSpace(answer))
		// Enter means yes; no answer at all (input closed) means no.
		if (err != nil && a == "") || (a != "" && a != "y" && a != "yes" && a != "j" && a != "ja") {
			fmt.Println()
			manual()
			return nil
		}
	}
	if err := codextrust.Trust(bin, home, pending); err != nil {
		manual()
		return err
	}
	fmt.Printf("  Codex now trusts %s.\n", hookCount(len(pending)))
	return nil
}

// ownCodexHooks keeps the hooks Agent Notifier installed in Codex's user hooks file; with bin
// set, only those that run exactly that binary.
func ownCodexHooks(hooks []codextrust.Hook, bin string) []codextrust.Hook {
	return codextrust.Own(hooks, setup.CodexHooksFile(), func(command string) bool {
		agent, kind, ok := setup.ParseOurs(command)
		if !ok || agent != "codex" {
			return false
		}
		return bin == "" || command == setup.Command(bin, agent, kind)
	})
}

// interactive reports whether a person can answer on stdin.
func interactive() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// Remove trust before removing registrations. The latter identify our keys for a retry.
func removeCodexHooks(file string) (setup.Result, error) {
	if err := removeCodexTrust(file); err != nil {
		return setup.Result{File: file}, fmt.Errorf("hooks kept for retry: %w", err)
	}
	return setup.RemoveHooks(file)
}

func removeCodexTrust(file string) error {
	count := setup.CountOurs(file)
	if count == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(file), "config.toml")); errors.Is(err, os.ErrNotExist) {
		return nil // No user trust file exists, even if Codex has already been uninstalled.
	} else if err != nil {
		return err
	}
	bin, _ := codextrust.FindBinary()
	if bin == "" {
		return errors.New("Codex was not found; make it available and rerun agent-notifier uninstall")
	}
	home, _ := os.UserHomeDir()
	hooks, err := codextrust.List(bin, home)
	if err != nil {
		return err
	}
	own := ownCodexHooks(hooks, "")
	if len(own) != count {
		return fmt.Errorf("Codex did not list all Agent Notifier hooks in %s; check that hooks are enabled and retry", file)
	}
	n, err := codextrust.Untrust(bin, home, own)
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Printf("Removed %s from Codex's trust settings.\n", hookCount(n))
	}
	return nil
}

func hookCount(n int) string {
	if n == 1 {
		return "1 Agent Notifier hook"
	}
	return fmt.Sprintf("%d Agent Notifier hooks", n)
}

func changed(c bool) string {
	if c {
		return "added"
	}
	return "already in place"
}

// warnOthers points out other notification hooks that would show a second banner.
func warnOthers(file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	text := string(data)
	for _, marker := range []string{"claude-notifier-on-", "notifier-gate/", "terminal-notifier", "agent-notifications"} {
		if strings.Contains(text, marker) {
			fmt.Printf("  Note: %s also contains another notifier (%q). Remove it to avoid double banners.\n", file, marker)
			return
		}
	}
}

func uninstall() error {
	var problems []error
	for _, integration := range setup.Integrations() {
		file := integration.File
		remove := integration.Remove
		// An unrelated harness may already have a different config format or a
		// plugin under the same name. Only uninstall identifiable registrations.
		switch integration.Agent {
		case event.Codex:
			remove = removeCodexHooks
		case event.Copilot, event.Grok, event.Antigravity:
			if integration.Count(file) == 0 {
				continue
			}
		}
		res, err := remove(file)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", integration.Agent.Label(), err))
			continue
		}
		if res.Changed {
			fmt.Println("Removed Agent Notifier hooks from", file)
		}
		if len(res.Shifted) > 0 && integration.Agent == event.Codex {
			fmt.Printf("  Other hooks moved up in %s (%s); Codex will ask to trust them again.\n", file, strings.Join(res.Shifted, ", "))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	if err := setup.RemoveSystem(); err != nil {
		return err
	}
	fmt.Println("Removed the system integration. Settings stay in", config.Dir())
	return nil
}

func test(kind string) error { return app.Test(kind) }

func mute(d time.Duration) error {
	if d <= 0 {
		return fmt.Errorf("duration must be positive")
	}
	until := time.Now().Add(d)
	if err := config.MuteUntil(until); err != nil {
		return err
	}
	fmt.Println("Muted until", until.Format("15:04"))
	return nil
}

func unmute() error {
	if err := config.Unmute(); err != nil {
		return err
	}
	fmt.Println("Unmuted")
	return nil
}

func status() {
	fmt.Printf("Agent Notifier %s (%s/%s)\n", version.Version, runtime.GOOS, runtime.GOARCH)
	fmt.Println("settings:", config.Path())
	if until := config.MutedUntil(time.Now()); !until.IsZero() {
		fmt.Println("muted until", until.Local().Format("15:04"))
	}
	for _, integration := range setup.Integrations() {
		fmt.Printf("%s: %d Agent Notifier registrations in %s\n", integration.Agent.Label(), integration.Count(integration.File), integration.File)
	}
	fmt.Println(setup.SystemStatus())
	fmt.Println("log:", logx.Path())
}

func printVersion() { fmt.Println("agent-notifier", version.Version) }

func configCmd(args []string) error {
	if len(args) == 0 {
		cfg := config.Load()
		fmt.Println("settings:", config.Path())
		for _, st := range config.Settings {
			fmt.Printf("  %-18s %-12s %s\n", st.Name, st.Value(cfg), st.Help)
		}
		fmt.Println(`Change one with "agent-notifier config set <name> <value>".`)
		return nil
	}
	switch args[0] {
	case "get":
		if len(args) != 2 {
			return fmt.Errorf("usage: agent-notifier config get <name>")
		}
		v, err := config.Get(args[1])
		if err == nil {
			fmt.Println(v)
		}
		return err
	case "set":
		if len(args) != 3 {
			return fmt.Errorf("usage: agent-notifier config set <name> <value>")
		}
		if err := config.Set(args[1], args[2]); err != nil {
			return err
		}
		v, _ := config.Get(args[1])
		fmt.Printf("%s = %s\n", args[1], v)
		return nil
	case "reset":
		if err := config.Reset(); err != nil {
			return err
		}
		fmt.Println("Settings reset to the defaults.")
		return nil
	case "path":
		fmt.Println(config.Path())
		return nil
	}
	return fmt.Errorf("unknown config command %q (get, set, reset, path)", args[0])
}

func soundsCmd() {
	cfg := config.Load()
	current := map[string][]string{}
	for kind, name := range map[string]string{"done": cfg.Sounds.Done, "question": cfg.Sounds.Question, "permission": cfg.Sounds.Permission} {
		current[strings.ToLower(name)] = append(current[strings.ToLower(name)], kind)
	}
	fmt.Println("Sounds on this system (set one with: agent-notifier config set sounds.done <name>):")
	for _, name := range config.AvailableSounds() {
		mark := ""
		if kinds := current[strings.ToLower(name)]; len(kinds) > 0 {
			sort.Strings(kinds)
			mark = "  ← " + strings.Join(kinds, ", ")
		}
		fmt.Printf("  %s%s\n", name, mark)
	}
	fmt.Println(`Also: "default" (the system's notification sound) and "none". To hear an event's sound: agent-notifier test question`)
}
