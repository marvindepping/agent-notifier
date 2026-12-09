// Agent Notifier shows desktop notifications for coding agents and brings
// you back to the session when you click one.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/marvindepping/agent-notifier/internal/app"
	"github.com/marvindepping/agent-notifier/internal/logx"
)

const usage = `Agent Notifier — desktop notifications for coding agents

Usage:
  agent-notifier install [--claude] [--codex] [--copilot] [--opencode] [--antigravity] [--grok] [--grok-window]
                         [--no-hooks] [--trust-codex|--no-trust-codex]
                                         set up notifications and agent hooks
  agent-notifier uninstall               remove hooks and system integration
  agent-notifier test [done|question|permission]
                                         send a sample notification to configured channels
  agent-notifier config                  list the settings
  agent-notifier config set <name> <value>
                                         change a setting, e.g. min_duration 30s
  agent-notifier config get|reset|path     read one setting, restore defaults, show the file
  agent-notifier sounds                  list the sounds you can pick
  agent-notifier mute [duration]          stay silent, e.g. 30m, 2h (default 1h)
  agent-notifier unmute                  end a mute
  agent-notifier status                  show what is set up
  agent-notifier version

Agent hooks receive the event on stdin.
`

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "hook":
			hook(args[1:], "")
			return
		// Antigravity requires a JSON acknowledgement on stdout. Both replies
		// defer to the agent's usual stop and permission handling.
		case "antigravity-stop":
			hook([]string{"antigravity", "done"}, `{"decision":"stop"}`)
			return
		case "antigravity-question":
			hook([]string{"antigravity", "question"}, `{"decision":"allow"}`)
			return
		}
	}
	if len(args) == 0 && bundleClickLaunch() {
		return
	}
	if len(args) == 0 {
		fmt.Print(usage)
		return
	}
	var err error
	switch args[0] {
	case "work":
		err = need(args, 2, func() error { return app.Work(args[1]) })
	case "click":
		hideConsole()
		err = need(args, 2, func() error { return app.Click(args[1]) })
	case "deliver":
		err = need(args, 2, func() error { return deliver(args[1]) })
	case "permission":
		err = permission(len(args) > 1 && args[1] == "--ask")
	case "install":
		err = install(args[1:])
	case "uninstall":
		err = uninstall()
	case "test":
		kind := "done"
		if len(args) > 1 {
			kind = args[1]
		}
		err = test(kind)
	case "mute":
		d := time.Hour
		if len(args) > 1 {
			if d, err = time.ParseDuration(args[1]); err != nil {
				err = fmt.Errorf("%q is not a duration such as 30m or 2h", args[1])
				break
			}
		}
		err = mute(d)
	case "unmute":
		err = unmute()
	case "status":
		status()
	case "config":
		err = configCmd(args[1:])
	case "sounds":
		soundsCmd()
	case "version", "--version", "-v":
		printVersion()
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", args[0], usage)
		os.Exit(2)
	}
	if err != nil {
		// Background commands have no terminal; the log is where their errors show.
		if args[0] == "work" || args[0] == "click" || args[0] == "deliver" {
			logx.Printf("%s: %v", args[0], err)
		}
		fmt.Fprintln(os.Stderr, "agent-notifier:", err)
		os.Exit(1)
	}
}

func need(args []string, n int, f func() error) error {
	if len(args) < n {
		return fmt.Errorf("%s needs an argument", args[0])
	}
	return f()
}

// hook must never harm the agent: in Claude Code and Codex, exit code 2 from a hook means
// "block", and anything on stdout may be read as a decision. So it writes nothing, always
// exits 0, and a watchdog ends it if stdin is never closed.
func hook(args []string, reply string) {
	time.AfterFunc(2500*time.Millisecond, func() { os.Exit(0) })
	// A stalled input, a failed spool write and a panic must receive the same
	// passive response. Emit it once, before reading stdin.
	if reply != "" {
		fmt.Fprintln(os.Stdout, reply)
	}
	defer func() {
		recover()
		os.Exit(0)
	}()
	if len(args) < 2 {
		return
	}
	if os.Getenv("AGENT_NOTIFIER_TEST_HOOK_PANIC") == "1" {
		panic("test panic")
	}
	if err := app.Hook(args[0], args[1], os.Stdin); err != nil {
		app.LogHookError(args[0], args[1], err)
	}
}
